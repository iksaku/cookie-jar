use laravel::console::{Console, command};
use laravel::model::create;

use crate::models::User;

/// Run the separately installed Sockudo executable with this application's credentials.
#[command("sockudo:start", long_running)]
pub async fn sockudo_start(console: &mut Console) -> laravel::Result<u8> {
    use laravel::config::broadcasting::ConnectionConfig;
    use std::os::unix::process::CommandExt;

    let config = laravel::config();
    if config.broadcasting.default != "reverb" {
        console.info("Sockudo is disabled; BROADCAST_CONNECTION is not reverb.");
        return Ok(0);
    }
    let sockudo = config.section::<crate::config::Sockudo>();
    if !config.app.env.is_local() && !sockudo.allow_memory_drivers {
        console.error("Single-node Sockudo requires SOCKUDO_ALLOW_MEMORY_DRIVERS=true outside local development; notifications are not durable.");
        return Ok(1);
    }
    if !std::path::Path::new(&sockudo.binary).is_absolute() {
        console.error("SOCKUDO_BINARY must be an absolute path readable by the service account.");
        return Ok(1);
    }
    let Some(ConnectionConfig::Reverb(connection)) = config.broadcasting.connections.get("reverb")
    else {
        console.error("Configure the reverb broadcast connection first.");
        return Ok(1);
    };
    if connection.app_id.is_empty() || connection.key.is_empty() || connection.secret.is_empty() {
        console.error("Set REVERB_APP_ID, REVERB_APP_KEY and REVERB_APP_SECRET.");
        return Ok(1);
    }
    let error = std::process::Command::new(&sockudo.binary)
        // Laravel has already loaded .env; do not let Sockudo discover unrelated config files.
        .current_dir("/")
        .env_clear()
        .env(
            "ENVIRONMENT",
            if config.app.env.is_local() {
                "development"
            } else {
                "production"
            },
        )
        .env("PUSH_ALLOW_MEMORY_DRIVERS", "true")
        .env("DEBUG", "false")
        .env("DEBUG_MODE", "false")
        .env("SHUTDOWN_GRACE_PERIOD", "20")
        .env("HOST", &sockudo.host)
        .env("PORT", sockudo.port.to_string())
        .env("SOCKUDO_DEFAULT_APP_ID", &connection.app_id)
        .env("SOCKUDO_DEFAULT_APP_KEY", &connection.key)
        .env("SOCKUDO_DEFAULT_APP_SECRET", &connection.secret)
        .env("SOCKUDO_DEFAULT_APP_ALLOWED_ORIGINS", &config.app.url)
        .env("SOCKUDO_DEFAULT_APP_ENABLE_CLIENT_MESSAGES", "false")
        .env("ADAPTER_DRIVER", "local")
        .env("APP_MANAGER_DRIVER", "memory")
        .env("CACHE_DRIVER", "memory")
        .env("QUEUE_DRIVER", "memory")
        .env("RATE_LIMITER_DRIVER", "memory")
        .env("METRICS_ENABLED", "false")
        .exec();
    console.error(format!("Could not launch Sockudo: {error}"));
    Ok(1)
}

/// Create the presentation account. Reads DEMO_PASSWORD without printing it; never resets an existing user.
#[command("demo:user")]
pub async fn demo_user(console: &mut Console) -> laravel::Result<u8> {
    if User::first_where(User::email.eq("yo@jorgeglz.io"))
        .await?
        .is_some()
    {
        console.info("Presentation account already exists; password unchanged.");
        return Ok(0);
    }
    let Ok(password) = std::env::var("DEMO_PASSWORD") else {
        console.error("Set DEMO_PASSWORD for this command only.");
        return Ok(1);
    };
    if password.chars().count() < 12 || password.len() > 72 {
        console.error("DEMO_PASSWORD must have at least 12 characters and at most 72 bytes.");
        return Ok(1);
    }
    create!(User {
        name: "Jorge",
        email: "yo@jorgeglz.io",
        password: &password
    })
    .await?;
    console.success("Presentation account created: yo@jorgeglz.io");
    Ok(0)
}
