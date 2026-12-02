mod user;
pub use user::User;

use laravel::model::model;
use laravel::time::Timestamp;

#[model]
pub struct Jar {
    pub id: i64,
    pub name: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[model]
pub struct JarImage {
    pub id: i64,
    pub jar_id: i64,
    pub user_id: Option<i64>,
    pub path: String,
    pub disk: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
