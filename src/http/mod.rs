mod auth;
mod photos;

use laravel::auth::{Authenticate, RedirectIfAuthenticated};
use laravel::inertia;
use laravel::prelude::*;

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
    fn configure(&self, config: inertia::Config) -> inertia::Config {
        config
            .encrypt_history(true)
            .ssr(crate::ssr::EmbeddedGateway { enabled: self.ssr })
    }

    fn error_page(&self) -> Option<&str> {
        Some("Error")
    }
}
