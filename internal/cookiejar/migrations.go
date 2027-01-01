package cookiejar

import (
	"context"
	"flag"
	"fmt"
	"slices"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/session"
)

// Laravel Go v0.7 hard-codes `migrations`, which belongs to the previous
// application. Keep our own forward-only ledger and never modify its history.
var migrations = []db.Migration{
	{Name: "2026_12_31_000001_cookie_jar", Run: migrateCookieJar},
	{Name: "2026_12_31_000002_go_sessions", Run: func(ctx context.Context) error {
		if exists, err := db.From(ctx).Schema().HasTable(ctx, "go_sessions"); err != nil || exists {
			return err
		}
		return session.CreateTable(ctx)
	}},
}

func migrateCookieJar(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, email TEXT NOT NULL UNIQUE,
		email_verified_at TEXT, password TEXT NOT NULL, remember_token TEXT,
		created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS jars (
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS jar_images (
		id INTEGER PRIMARY KEY AUTOINCREMENT, jar_id INTEGER NOT NULL REFERENCES jars(id) ON DELETE CASCADE,
		path TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
		user_id INTEGER REFERENCES users(id), disk TEXT NOT NULL DEFAULT 'public');
	CREATE INDEX IF NOT EXISTS jar_images_user_id_created_at_id_index ON jar_images(user_id, created_at, id)`)
	return err
}

type migrateCommand struct{ force bool }

func (*migrateCommand) Name() string        { return "go:migrate" }
func (*migrateCommand) Description() string { return "Apply pending Cookie Jar Go migrations" }
func (m *migrateCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&m.force, "force", false, "Run without asking in production")
}

func (m *migrateCommand) Run(ctx context.Context, c *console.Console) error {
	if ok, err := c.ConfirmToProceed(ctx, m.force); err != nil {
		return err
	} else if !ok {
		return console.Exit(1)
	}
	// The SQLite driver starts immediate transactions, serializing concurrent runs.
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `CREATE TABLE IF NOT EXISTS go_migrations (
			migration TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
			return err
		}
		for _, migration := range migrations {
			result, err := db.Exec(ctx, `INSERT INTO go_migrations(migration) VALUES(?) ON CONFLICT(migration) DO NOTHING`, migration.Name)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n == 0 {
				continue
			}
			if err := migration.Run(ctx); err != nil {
				return fmt.Errorf("%s: %w", migration.Name, err)
			}
		}
		// Existing tables and even a completed ledger can predate the current schema.
		for table, columns := range map[string][]string{
			"users":       {"id", "name", "email", "password", "remember_token", "created_at", "updated_at"},
			"jars":        {"id", "name", "created_at", "updated_at"},
			"jar_images":  {"id", "jar_id", "user_id", "path", "disk", "created_at", "updated_at"},
			"go_sessions": {"id", "user_id", "ip_address", "user_agent", "payload", "last_activity"},
		} {
			if ok, err := db.From(ctx).Schema().HasColumns(ctx, table, columns...); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("incompatible %s table: required columns: %v", table, columns)
			}
		}
		return nil
	})
	if err == nil {
		c.Line("Go migrations up to date.")
	}
	return err
}

type migrationStatusCommand struct{}

func (migrationStatusCommand) Name() string        { return "go:migrate:status" }
func (migrationStatusCommand) Description() string { return "List Cookie Jar Go migrations" }
func (migrationStatusCommand) Run(ctx context.Context, c *console.Console) error {
	var applied []string
	exists, err := db.From(ctx).Schema().HasTable(ctx, "go_migrations")
	if err != nil {
		return err
	}
	if exists {
		applied, err = db.Select[string](ctx, "SELECT migration FROM go_migrations")
		if err != nil {
			return err
		}
	}
	for _, migration := range migrations {
		status := "Pending"
		if slices.Contains(applied, migration.Name) {
			status = "Ran"
		}
		c.Line(migration.Name + "  " + status)
	}
	return nil
}
