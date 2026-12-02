use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().create("jar_images", |table| {
        table.id();
        table.foreign_id("jar_id").constrained().cascade_on_delete();
        table.string("path");
        table.timestamps();
    }).await
}
