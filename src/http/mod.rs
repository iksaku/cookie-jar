mod auth;
mod photos;

use laravel::auth::{Authenticate, RedirectIfAuthenticated};
use laravel::inertia;
use laravel::prelude::*;

pub fn channels(channels: &mut laravel::broadcast::Channels) {
    channels.private(
        "users.{owner}.photos",
        async |Params(owner): Params<i64>, user: Authenticated<crate::models::User>| {
            owner == user.id
        },
    );
}

pub fn routes(route: &mut Router) {
    route.get("/", async || Redirect::to("/dashboard"));
    route.middleware(RedirectIfAuthenticated).group(|route| {
        route.get("/login", auth::create);
        route.post("/login", auth::store);
    });
    route.middleware(Authenticate).group(|route| {
        route.get("/dashboard", photos::index);
        route.post("/photos", photos::store);
        route.get("/photos/{id}", photos::show);
        route.post("/logout", auth::destroy);
    });
    route.fallback(async || laravel::abort(404));
}

pub struct HandleInertiaRequests {
    pub ssr: bool,
}

impl inertia::Middleware for HandleInertiaRequests {
    async fn share(&self, _request: &Request) -> laravel::Result<inertia::Props> {
        use laravel::config::broadcasting::ConnectionConfig;
        let config = laravel::config();
        let realtime = if config.broadcasting.default == "reverb" {
            let sockudo = config.section::<crate::config::Sockudo>();
            match &config.broadcasting.connections["reverb"] {
                ConnectionConfig::Reverb(connection) => serde_json::json!({
                    "key": connection.key,
                    "host": sockudo.public_host,
                    "port": sockudo.public_port,
                    "tls": sockudo.public_tls,
                }),
                _ => serde_json::Value::Null,
            }
        } else {
            serde_json::Value::Null
        };
        Ok(inertia::props! { realtime })
    }

    fn configure(&self, config: inertia::Config) -> inertia::Config {
        config
            .encrypt_history(true)
            .ssr(crate::ssr::EmbeddedGateway { enabled: self.ssr })
    }

    fn error_page(&self) -> Option<&str> {
        Some("Error")
    }
}
