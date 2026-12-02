use laravel::console::{Console, command};
use laravel::model::create;

use crate::models::User;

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
