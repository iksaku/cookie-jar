use laravel::http::UploadedFile;
use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;
use laravel::storage;
use serde_json::{Value, json};

use crate::models::{Jar, JarImage, User};

fn photo(image: &JarImage) -> Value {
    json!({ "id": image.id, "url": format!("/photos/{}", image.id), "created_at": image.created_at })
}

#[laravel::auth::page(home)]
pub async fn index(user: Authenticated<User>) -> laravel::Result<Page> {
    let photos: Vec<Value> = JarImage::query()
        .filter(JarImage::user_id.eq(user.id))
        .order_by(JarImage::created_at.desc())
        .order_by(JarImage::id.desc())
        .get()
        .await?
        .iter()
        .map(photo)
        .collect();
    Ok(inertia::render(
        "Dashboard",
        props! { photos, name => &user.name },
    ))
}

#[laravel::input]
#[validate(authenticated)]
pub struct Upload {
    #[validate(
        required,
        image,
        mimes("jpg", "png", "webp", "gif"),
        max_kilobytes(10240)
    )]
    photo: UploadedFile,
}

pub async fn store(user: Authenticated<User>, form: Valid<Upload>) -> laravel::Result<Json<Value>> {
    let jar = Jar::first_or_create(Jar::name.eq("cookies"), create!(Jar { .. })).await?;
    let disk = laravel::config().filesystems.default.clone();
    let path = form
        .photo
        .store(format!("jars/cookies/{}", user.id))
        .disk(&disk)
        .await?;
    let image = create!(JarImage {
        jar_id: jar.id,
        user_id: user.id,
        path: &path,
        disk: &disk
    })
    .await;
    match image {
        Ok(image) => Ok(Json(photo(&image))),
        Err(error) => {
            // Do not leave an untracked object if the database write fails.
            storage::disk(&disk)?.delete(&path).await?;
            Err(error)
        }
    }
}

pub async fn show(user: Authenticated<User>, Params(id): Params<i64>) -> laravel::Result<Response> {
    let image = JarImage::query()
        .filter(JarImage::id.eq(id) & JarImage::user_id.eq(user.id))
        .first()
        .await?
        .or_abort(404)?;
    Ok((
        [("cache-control", "private, no-store")],
        storage::disk(&image.disk)?.response(&image.path)?,
    )
        .into_response())
}
