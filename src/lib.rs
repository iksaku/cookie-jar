pub mod config;
mod console;
pub mod http;
pub mod models;
mod ssr;
pub mod testing;

use laravel::foundation::ApplicationBuilder;
use laravel::{Application, inertia, model};

laravel::db::migrations!(fn migrations = "database/migrations");

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_providers(|providers| {
            providers.add(sockudo_laravel::SockudoServiceProvider);
        })
        .with_migrations(migrations())
        .with_auth(|auth, _| {
            auth.session::<model::Users<models::User>>();
        })
        .with_routing(|routing, _| {
            routing
                .web(http::routes)
                .channels(http::channels)
                .health("/up");
        })
        .with_middleware(|middleware, config| {
            if let Some(proxies) = &config.section::<config::Deployment>().trusted_proxies {
                middleware.trust_proxies(proxies.split(',').map(str::trim));
            }
            middleware.web(|web| {
                web.append(inertia::middleware(http::HandleInertiaRequests {
                    ssr: config.inertia.ssr,
                }));
            });
        })
}
