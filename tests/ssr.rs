use app::models::User;
use laravel::inertia;
use laravel::testing::prelude::*;

#[laravel::test]
async fn first_visits_render_vue_and_navigation_remains_json(
    app: Application,
) -> laravel::Result<()> {
    let login = app.get("/login").await;
    login
        .assert_ok()
        .assert_see_html("data-server-rendered")
        .assert_see_html("Qué gusto verte.</h1>")
        .assert_see_html("<title data-inertia=\"title\">Cookie Jar</title>")
        .assert_see_html("<form")
        .assert_see_html("id=\"password\"");
    app.get("/not-a-page")
        .await
        .assert_not_found()
        .assert_see_html("data-server-rendered")
        .assert_see_html("href=\"/dashboard\"")
        .assert_see("No pudimos abrir esta página.");
    let user = User::factory().create().await?;
    app.get("/dashboard")
        .acting_as(&user)
        .header("X-Inertia", "true")
        .header("X-Inertia-Version", &login.assert_inertia().page().version)
        .await
        .assert_ok()
        .assert_header("X-Inertia", "true")
        .assert_dont_see_html("<html")
        .assert_inertia()
        .component("Dashboard")
        .equals("name", &user.name);
    Ok(())
}

#[laravel::test]
async fn private_props_are_escaped_and_isolated_between_renders(
    app: Application,
) -> laravel::Result<()> {
    let payload = "</script><script>globalThis.injected=true</script>";
    let ana = User::factory()
        .state(move |user, _| user.name(payload))
        .create()
        .await?;
    let beatriz = User::factory()
        .state(|user, _| user.name("Beatriz"))
        .create()
        .await?;
    for _ in 0..3 {
        let (first, second) = tokio::join!(
            app.get("/dashboard").acting_as(&ana),
            app.get("/dashboard").acting_as(&beatriz),
        );
        first
            .assert_ok()
            .assert_see_html("data-server-rendered")
            .assert_see_html(
                "Hola, &lt;/script&gt;&lt;script&gt;globalThis.injected=true&lt;/script&gt;",
            )
            .assert_dont_see_html(payload)
            .assert_dont_see("Beatriz");
        second
            .assert_ok()
            .assert_see_html("data-server-rendered")
            .assert_see("Hola, Beatriz")
            .assert_dont_see("globalThis.injected")
            .assert_see("Tu primera galleta va aquí.");
    }
    Ok(())
}

fn without_ssr() -> Application {
    app::testing::configure()
        .with_env("INERTIA_SSR", "false")
        .create()
}

#[laravel::test(app = without_ssr)]
async fn ssr_can_be_disabled_without_changing_the_page_contract(app: Application) {
    app.get("/login")
        .await
        .assert_ok()
        .assert_see_html("<div id=\"app\"></div>")
        .assert_dont_see_html("data-server-rendered")
        .assert_inertia()
        .component("Login");
}

fn with_unrenderable_page() -> Application {
    app::testing::configure()
        .with_routing(|routing, _| {
            routing.web(|route| {
                route.get("/unrenderable", async || {
                    inertia::render("MissingComponent", ())
                });
            });
        })
        .create()
}

#[laravel::test(app = with_unrenderable_page)]
async fn renderer_failure_falls_back_and_the_next_page_recovers(app: Application) {
    app.get("/unrenderable")
        .await
        .assert_ok()
        .assert_see_html("<div id=\"app\"></div>")
        .assert_dont_see_html("data-server-rendered")
        .assert_see("MissingComponent");
    app.get("/login")
        .await
        .assert_ok()
        .assert_see_html("data-server-rendered")
        .assert_see_html("Qué gusto verte.</h1>");
}
