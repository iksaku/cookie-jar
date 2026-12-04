use app::models::{Jar, JarImage, User};
use laravel::http::client::Attachment;
use laravel::model::create;
use laravel::storage;
use laravel::testing::prelude::*;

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
    let user = User::factory().create().await?;
    let other = User::factory().create().await?;
    app.post("/photos").json(json!({})).await.assert_status(401);
    let first = app
        .post("/photos")
        .acting_as(&user)
        .attach("photo", Attachment::from_path("tests/fixtures/cookie.png"))
        .await;
    first.assert_ok();
    let id = first.json()["id"].as_i64().unwrap();
    let image = JarImage::find_or_fail(id).await?;
    assert_eq!(image.user_id, Some(user.id));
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
