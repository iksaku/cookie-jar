use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::inertia::{self, Inertia, Page};
use laravel::prelude::*;
use laravel::rate_limit::{self, Limit};
use laravel::validation::ValidRequest;

use crate::models::User;

#[laravel::auth::page(login)]
pub async fn create() -> Page {
    inertia::render("Login", ())
}

#[laravel::input]
#[validate(anyone)]
pub struct Login {
    #[transform(lowercase)]
    #[validate(required, email, max_length(255))]
    email: String,
    #[validate(required)]
    password: Password,
}

pub async fn store(auth: Auth<User>, form: ValidRequest<Login>) -> laravel::Result<Redirect> {
    let key = format!("login:{}|{}", form.email, form.request().ip());
    let limit = Limit::per_minute(5);
    rate_limit::check(&key, limit).await??;
    if let Err(error) = auth.attempt(&form.email, &form.password).await {
        rate_limit::hit(&key, limit).await?;
        return Err(error);
    }
    rate_limit::clear(&key).await?;
    Ok(Redirect::to("/dashboard"))
}

pub async fn destroy(auth: Auth<User>, inertia: Inertia) -> laravel::Result<Redirect> {
    auth.logout().await?;
    inertia.clear_history();
    Ok(Redirect::to("/login"))
}
