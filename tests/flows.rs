use app::models::{Jar, JarImage, User};
use laravel::http::client::Attachment;
use laravel::model::create;
use laravel::storage;
use laravel::testing::prelude::*;

#[test]
fn sockudo_launcher_guards_production_and_passes_only_socket_configuration() {
    let command = |allow: bool, connection: &str| {
        let mut command = std::process::Command::new(env!("CARGO_BIN_EXE_cookie-jar"));
        command
            .arg("sockudo:start")
            .current_dir("/")
            .env_clear()
            .envs([
                ("APP_ENV", "production"),
                ("APP_BASE_PATH", env!("CARGO_MANIFEST_DIR")),
                ("APP_URL", "https://gallery.example.test"),
                ("BROADCAST_CONNECTION", connection),
                (
                    "SOCKUDO_ALLOW_MEMORY_DRIVERS",
                    if allow { "true" } else { "false" },
                ),
                ("SOCKUDO_BINARY", "/usr/bin/env"),
                ("SOCKUDO_HOST", "127.0.0.2"),
                ("SOCKUDO_PORT", "19090"),
                ("SOCKUDO_LISTEN_HOST", "127.0.0.1"),
                ("SOCKUDO_LISTEN_PORT", "18081"),
                ("SOCKUDO_APP_ID", "fixture-id"),
                ("SOCKUDO_APP_KEY", "fixture-key"),
                ("SOCKUDO_APP_SECRET", "fixture-secret"),
                ("UNRELATED_SECRET", "must-not-reach-child"),
            ]);
        command.output().unwrap()
    };
    let denied = command(false, "sockudo");
    assert!(!denied.status.success());
    let denied_output = String::from_utf8_lossy(&denied.stdout).to_string()
        + &String::from_utf8_lossy(&denied.stderr);
    assert!(denied_output.contains("SOCKUDO_ALLOW_MEMORY_DRIVERS"));
    assert!(!denied_output.contains("fixture-secret"));
    let disabled = command(false, "discard");
    assert!(disabled.status.success());
    assert!(!String::from_utf8_lossy(&disabled.stdout).contains("SOCKUDO_DEFAULT_APP_SECRET="));
    let allowed = command(true, "sockudo");
    assert!(allowed.status.success());
    let output = String::from_utf8(allowed.stdout).unwrap();
    let environment: std::collections::BTreeMap<_, _> = output
        .lines()
        .filter_map(|line| line.split_once('='))
        .collect();
    assert_eq!(environment.get("ENVIRONMENT"), Some(&"production"));
    assert_eq!(environment.get("PUSH_ALLOW_MEMORY_DRIVERS"), Some(&"true"));
    assert_eq!(
        environment.get("SOCKUDO_DEFAULT_APP_ID"),
        Some(&"fixture-id")
    );
    assert_eq!(
        environment.get("SOCKUDO_DEFAULT_APP_KEY"),
        Some(&"fixture-key")
    );
    assert_eq!(
        environment.get("SOCKUDO_DEFAULT_APP_SECRET"),
        Some(&"fixture-secret")
    );
    assert_eq!(
        environment.get("SOCKUDO_DEFAULT_APP_ALLOWED_ORIGINS"),
        Some(&"https://gallery.example.test")
    );
    assert_eq!(environment.get("HOST"), Some(&"127.0.0.1"));
    assert_eq!(environment.get("PORT"), Some(&"18081"));
    assert!(!environment.contains_key("UNRELATED_SECRET"));
    assert!(!environment.contains_key("APP_BASE_PATH"));
}

#[laravel::test]
async fn login_logout_and_private_routes(app: Application) -> laravel::Result<()> {
    app.get("/dashboard").await.assert_redirect_to("/login");
    app.get("/register").await.assert_not_found();
    app.post("/register")
        .json(json!({}))
        .await
        .assert_not_found();
    let user = User::factory().create().await?;
    app.post("/login")
        .json(json!({"email": user.email, "password": "incorrect"}))
        .await
        .assert_status(422)
        .assert_guest();
    let response = app
        .post("/login")
        .form([("email", user.email.as_str()), ("password", "password")])
        .await;
    response
        .assert_redirect_to("/dashboard")
        .assert_authenticated_as(&user);
    app.get("/dashboard")
        .with_cookies_from(&response)
        .await
        .assert_ok();
    let logout = app.post("/logout").with_cookies_from(&response).await;
    logout.assert_redirect_to("/login").assert_guest();
    app.get("/dashboard")
        .with_cookies_from(&logout)
        .await
        .assert_redirect_to("/login");
    Ok(())
}

#[laravel::test]
async fn upload_list_and_download_are_owned_and_newest_first(
    app: Application,
) -> laravel::Result<()> {
    let disk = storage::fake("local")?;
    let broadcasts = laravel::broadcast::fake();
    let user = User::factory().create().await?;
    let other = User::factory().create().await?;
    app.post("/photos").json(json!({})).await.assert_status(401);
    let first = app
        .post("/photos")
        .acting_as(&user)
        .header("X-Socket-ID", "123.456")
        .attach("photo", Attachment::from_path("tests/fixtures/cookie.png"))
        .await;
    first.assert_ok();
    let id = first.json()["id"].as_i64().unwrap();
    let image = JarImage::find_or_fail(id).await?;
    assert_eq!(image.user_id, Some(user.id));
    let events = broadcasts.broadcast_named("PhotoSaved");
    assert_eq!(events.len(), 1);
    assert_eq!(
        events[0].channels,
        [format!("private-users.{}.photos", user.id)]
    );
    assert_eq!(events[0].payload, json!({}));
    assert_eq!(events[0].socket.as_deref(), Some("123.456"));
    assert!(!events[0].queued);
    assert_eq!(image.disk, "local");
    disk.assert_exists(&image.path).await;
    app.get(format!("/photos/{id}"))
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_header("content-type", "image/png")
        .assert_header("cache-control", "private, no-store");
    app.get(format!("/photos/{id}"))
        .acting_as(&other)
        .await
        .assert_not_found();
    app.get(format!("/photos/{id}"))
        .await
        .assert_redirect_to("/login");
    let second = app
        .post("/photos")
        .acting_as(&user)
        .attach("photo", Attachment::from_path("tests/fixtures/cookie.png"))
        .await;
    second.assert_ok();
    let second_id = second.json()["id"].as_i64().unwrap();
    create!(JarImage {
        jar_id: image.jar_id,
        user_id: other.id,
        path: "other.png",
        disk: "local"
    })
    .await?;
    // Unclaimed PHP photos are never silently assigned to a user.
    create!(JarImage {
        jar_id: image.jar_id,
        path: "legacy.png",
        disk: "public"
    })
    .await?;
    app.get("/dashboard")
        .acting_as(&user)
        .await
        .assert_see_html("data-server-rendered")
        .assert_see_in_order(&[
            &format!("data-photo-id=\"{second_id}\""),
            &format!("data-photo-id=\"{id}\""),
        ])
        .assert_dont_see("other.png")
        .assert_dont_see("legacy.png")
        .assert_inertia()
        .component("Dashboard")
        .has_count("photos", 2)
        .equals("photos.0.id", second_id)
        .equals("photos.1.id", id)
        .missing("photos.0.path")
        .missing("password");
    Ok(())
}

#[laravel::test]
async fn invalid_uploads_do_not_create_records(app: Application) -> laravel::Result<()> {
    let _disk = storage::fake("local")?;
    let user = User::factory().create().await?;
    app.post("/photos")
        .acting_as(&user)
        .json(json!({}))
        .await
        .assert_status(422);
    app.post("/photos")
        .acting_as(&user)
        .header("Accept", "application/json")
        .attach(
            "photo",
            Attachment::from_path("tests/fixtures/not-an-image.jpg"),
        )
        .await
        .assert_status(422);
    app.assert_database_empty("jar_images").await;
    app.assert_database_empty("jars").await;
    Ok(())
}

#[laravel::test]
async fn deleting_a_photo_preserves_other_photos_and_rejects_unsafe_requests(
    app: Application,
) -> laravel::Result<()> {
    let local = storage::fake("local")?;
    let public = storage::fake("public")?;
    let broadcasts = laravel::broadcast::fake();
    let owner = User::factory().create().await?;
    let other = User::factory().create().await?;
    let upload = app
        .post("/photos")
        .acting_as(&owner)
        .attach("photo", Attachment::from_path("tests/fixtures/cookie.png"))
        .await;
    upload.assert_ok();
    let id = upload.json()["id"].as_i64().unwrap();
    let image = JarImage::find_or_fail(id).await?;
    let legacy = create!(JarImage {
        jar_id: image.jar_id,
        user_id: owner.id,
        path: "jars/cookies/legacy.png",
        disk: "public"
    })
    .await?;
    public.put(&legacy.path, "legacy bytes").await?;
    // The same key on a different disk is a separate photo.
    local.put(&legacy.path, "keep local bytes").await?;
    let keep = create!(JarImage {
        jar_id: image.jar_id,
        user_id: other.id,
        path: &legacy.path,
        disk: "local"
    })
    .await?;
    app.delete(format!("/photos/{id}"))
        .json(json!({}))
        .await
        .assert_status(401);
    app.delete(format!("/photos/{id}"))
        .acting_as(&other)
        .await
        .assert_not_found();
    app.delete(format!("/photos/{id}"))
        .acting_as(&owner)
        .header("Sec-Fetch-Site", "cross-site")
        .json(json!({}))
        .await
        .assert_status(419);
    local.assert_exists(&image.path).await;
    app.assert_model_exists(&image).await;
    app.delete(format!("/photos/{id}"))
        .acting_as(&owner)
        .header("X-Socket-ID", "123.456")
        .await
        .assert_ok();
    local.assert_missing(&image.path).await;
    app.assert_model_missing(&image).await;
    app.delete(format!("/photos/{id}"))
        .acting_as(&owner)
        .await
        .assert_not_found();
    app.get(format!("/photos/{id}"))
        .acting_as(&owner)
        .await
        .assert_not_found();
    let events = broadcasts.broadcast_named("PhotoDeleted");
    assert_eq!(events.len(), 1);
    assert_eq!(events[0].payload, json!({}));
    assert_eq!(
        events[0].channels,
        [format!("private-users.{}.photos", owner.id)]
    );
    assert_eq!(events[0].socket.as_deref(), Some("123.456"));
    app.delete(format!("/photos/{}", legacy.id))
        .acting_as(&owner)
        .await
        .assert_ok();
    public.assert_missing(&legacy.path).await;
    assert_eq!(local.get(&keep.path).await?.as_ref(), b"keep local bytes");
    app.assert_model_exists(&keep).await;

    let foreign_path = format!("jars/cookies/{}/unreferenced.png", other.id);
    local.put(&foreign_path, "other owner's file").await?;
    for path in [
        "../database.sqlite",
        "jars/cookies/../other.png",
        "jars//cookies/other.png",
        foreign_path.as_str(),
    ] {
        let unsafe_image = create!(JarImage {
            jar_id: image.jar_id,
            user_id: owner.id,
            path,
            disk: "local"
        })
        .await?;
        app.delete(format!("/photos/{}", unsafe_image.id))
            .acting_as(&owner)
            .await
            .assert_status(409);
        app.assert_model_exists(&unsafe_image).await;
    }
    let shared = create!(JarImage {
        jar_id: image.jar_id,
        user_id: owner.id,
        path: &keep.path,
        disk: "local"
    })
    .await?;
    app.delete(format!("/photos/{}", shared.id))
        .acting_as(&owner)
        .await
        .assert_status(409);
    assert_eq!(local.get(&keep.path).await?.as_ref(), b"keep local bytes");
    let unclaimed = create!(JarImage {
        jar_id: image.jar_id,
        path: "jars/cookies/unclaimed.png",
        disk: "public"
    })
    .await?;
    app.delete(format!("/photos/{}", unclaimed.id))
        .acting_as(&owner)
        .await
        .assert_not_found();

    let blocked = create!(JarImage {
        jar_id: image.jar_id,
        user_id: owner.id,
        path: "jars/cookies/directory",
        disk: "local"
    })
    .await?;
    local.make_directory(&blocked.path).await?;
    app.delete(format!("/photos/{}", blocked.id))
        .acting_as(&owner)
        .await
        .assert_status(500);
    app.assert_model_exists(&blocked).await;
    let missing = create!(JarImage {
        jar_id: image.jar_id,
        user_id: owner.id,
        path: "jars/cookies/missing.png",
        disk: "local"
    })
    .await?;
    app.delete(format!("/photos/{}", missing.id))
        .acting_as(&owner)
        .await
        .assert_ok();
    app.assert_model_missing(&missing).await;
    assert_eq!(
        local.get(&foreign_path).await?.as_ref(),
        b"other owner's file"
    );
    assert_eq!(broadcasts.broadcast_named("PhotoDeleted").len(), 3);
    Ok(())
}

#[laravel::test]
async fn legacy_schema_names_and_foreign_keys_remain_usable(
    _app: Application,
) -> laravel::Result<()> {
    let jar = create!(Jar { name: "old-jar" }).await?;
    let image = create!(JarImage {
        jar_id: jar.id,
        path: "jars/cookies/old.png",
        disk: "public"
    })
    .await?;
    assert_eq!(image.user_id, None);
    Ok(())
}

fn realtime_app() -> Application {
    app::testing::configure()
        .with_envs([
            ("BROADCAST_CONNECTION", "sockudo"),
            ("SOCKUDO_APP_ID", "local-poc"),
            ("SOCKUDO_APP_KEY", "local-poc-key"),
            ("SOCKUDO_APP_SECRET", "local-poc-secret"),
            ("SOCKUDO_HOST", "127.0.0.2"),
            ("SOCKUDO_PORT", "19090"),
            ("SOCKUDO_SCHEME", "http"),
            ("SOCKUDO_TIMEOUT", "1"),
            ("SOCKUDO_PUBLIC_HOST", "gallery.example.test"),
            ("SOCKUDO_PUBLIC_PORT", "443"),
            ("SOCKUDO_PUBLIC_TLS", "true"),
        ])
        .create()
}

#[laravel::test(app = realtime_app)]
async fn private_photo_subscriptions_require_the_owner(app: Application) -> laravel::Result<()> {
    let owner = User::factory().create().await?;
    let other = User::factory().create().await?;
    let channel = format!("private-users.{}.photos", owner.id);
    let request = json!({ "socket_id": "123.456", "channel_name": channel });
    app.post("/broadcasting/auth")
        .json(&request)
        .await
        .assert_status(403);
    app.post("/broadcasting/auth")
        .acting_as(&other)
        .json(&request)
        .await
        .assert_status(403);
    let allowed = app
        .post("/broadcasting/auth")
        .acting_as(&owner)
        .json(&request)
        .await;
    allowed.assert_ok();
    assert!(
        allowed.json()["auth"]
            .as_str()
            .unwrap()
            .starts_with("local-poc-key:")
    );
    app.get("/dashboard")
        .acting_as(&owner)
        .await
        .assert_ok()
        .assert_dont_see("local-poc-secret")
        .assert_inertia()
        .equals("realtime.key", "local-poc-key")
        .equals("realtime.host", "gallery.example.test")
        .equals("realtime.port", 443)
        .equals("realtime.tls", true);

    let _disk = storage::fake("local")?;
    let http = laravel::http::client::fake();
    app.post("/photos")
        .acting_as(&owner)
        .header("X-Socket-ID", "123.456")
        .attach("photo", Attachment::from_path("tests/fixtures/cookie.png"))
        .await
        .assert_ok();
    http.assert_sent(|request| {
        request
            .url()
            .starts_with("http://127.0.0.2:19090/apps/local-poc/events?")
            && request.url().contains("auth_key=local-poc-key")
            && request.data()
                == json!({
                    "name": "PhotoSaved",
                    "channels": [channel],
                    "data": "{}",
                    "socket_id": "123.456",
                })
    });
    Ok(())
}
