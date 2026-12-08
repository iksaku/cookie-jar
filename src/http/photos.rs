use laravel::http::UploadedFile;
use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;
use laravel::storage;
use serde_json::{Value, json};

use crate::models::{Jar, JarImage, User};

#[derive(laravel::event::Event)]
#[event(broadcast(private = "users.{user_id}.photos", immediately))]
pub struct PhotoSaved {
    pub(crate) user_id: i64,
}

fn photo(image: &JarImage) -> Value {
    json!({ "id": image.id, "url": format!("/photos/{}", image.id), "created_at": image.created_at })
}

#[laravel::auth::page(home)]
pub async fn index(user: Authenticated<User>) -> laravel::Result<Page> {
    let user_id = user.id;
    let photos = inertia::lazy(async move || {
        let photos: Vec<Value> = JarImage::query()
            .filter(JarImage::user_id.eq(user_id))
            .order_by(JarImage::created_at.desc())
            .order_by(JarImage::id.desc())
            .get()
            .await?
            .iter()
            .map(photo)
            .collect();
        Ok::<_, laravel::Error>(photos)
    });
    let photos = if laravel::config().broadcasting.default == "sockudo" {
        photos.live(inertia::on(&PhotoSaved { user_id })?)
    } else {
        photos
    };
    Ok(inertia::render(
        "Dashboard",
        props! { photos => photos, name => &user.name, photoChannel => format!("users.{user_id}.photos") },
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
        Ok(image) => {
            // A missed notification must not turn a persisted photo into a failed upload.
            let notification =
                laravel::broadcast::event(PhotoSaved { user_id: user.id }).to_others();
            if !matches!(
                tokio::time::timeout(std::time::Duration::from_secs(1), notification).await,
                Ok(Ok(()))
            ) {
                eprintln!(
                    "PhotoSaved notification unavailable; reconnect will reconcile the gallery."
                );
            }
            Ok(Json(photo(&image)))
        }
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
