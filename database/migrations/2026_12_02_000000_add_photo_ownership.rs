use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().alter("jar_images", |table| {
        table.foreign_id("user_id").nullable().constrained();
        // The PHP application stored its photos on the public disk.
        table.string("disk").default("public");
        table.index(["user_id", "created_at", "id"]);
    }).await
}
