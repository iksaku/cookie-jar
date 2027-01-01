package cookiejar

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"golang.org/x/crypto/bcrypt"
)

// Start before migration so we can exercise both empty and pre-Go databases.
func migrationApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	cfg := laraveltest.Config()
	cfg.App.BasePath = t.TempDir()
	cfg.Database.URL = "sqlite:cookie-jar.sqlite"
	cfg.Session.Table = "go_sessions"
	cfg.Hashing.Rounds = 4
	return laraveltest.New(t, laravel.Options{
		Config: cfg, Drivers: []db.Driver{sqlite.Driver},
		Commands: []laravel.Command{&migrateCommand{}, migrationStatusCommand{}, demoUserCommand{}},
	})
}

func TestGoMigrateFresh(t *testing.T) {
	app := migrationApp(t)
	ctx := app.Context()
	if status := app.Command("go:migrate:status").AssertSuccessful().Stdout; strings.Count(status, "Pending") != 2 {
		t.Fatal(status)
	}
	app.Command("go:migrate --force").AssertSuccessful()
	if status := app.Command("go:migrate:status").AssertSuccessful().Stdout; strings.Count(status, "Ran") != 2 {
		t.Fatal(status)
	}
	if _, err := db.Exec(ctx, `INSERT INTO jars(name,created_at,updated_at) VALUES('cookies','now','now');
		INSERT INTO jar_images(jar_id,path,created_at,updated_at) SELECT id,'legacy.jpg','now','now' FROM jars;
		INSERT INTO go_sessions(id,payload,last_activity) VALUES('s','data',CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if disk, err := db.SelectOne[string](ctx, "SELECT disk FROM jar_images WHERE user_id IS NULL"); err != nil || disk != "public" {
		t.Fatalf("legacy disk: %q, %v", disk, err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM jars"); err != nil {
		t.Fatal(err)
	}
	if n, err := db.SelectOne[int](ctx, "SELECT count(*) FROM jar_images"); err != nil || n != 0 {
		t.Fatalf("images after cascade: %d, %v", n, err)
	}
}

func TestGoMigrateRejectsIncompleteSchema(t *testing.T) {
	for table, column := range map[string]string{"jar_images": "disk", "go_sessions": "payload"} {
		t.Run(table, func(t *testing.T) {
			app := migrationApp(t)
			ctx := app.Context()
			app.Command("go:migrate --force").AssertSuccessful()
			if _, err := db.Exec(ctx, "ALTER TABLE "+table+" DROP COLUMN "+column); err != nil {
				t.Fatal(err)
			}
			for _, count := range []int{2, 0} {
				if count == 0 {
					if _, err := db.Exec(ctx, "DELETE FROM go_migrations"); err != nil {
						t.Fatal(err)
					}
				}
				app.Command("go:migrate --force").AssertFailed().AssertErrorOutputContains(table)
				if n, err := db.SelectOne[int](ctx, "SELECT count(*) FROM go_migrations"); err != nil || n != count {
					t.Fatalf("ledger changed: %d, %v", n, err)
				}
			}
		})
	}
}

func TestGoMigrateExisting(t *testing.T) {
	app := migrationApp(t)
	ctx := app.Context()
	_, err := db.Exec(ctx, `CREATE TABLE migrations(id INTEGER PRIMARY KEY,migration TEXT);
		INSERT INTO migrations VALUES(1,'old');
		CREATE TABLE users(id INTEGER PRIMARY KEY,name TEXT,email TEXT UNIQUE,password TEXT,remember_token TEXT,created_at TEXT,updated_at TEXT);
		INSERT INTO users VALUES(7,'Existing','yo@jorgeglz.io','old-hash','token','a','b');
		CREATE TABLE jars(id INTEGER PRIMARY KEY,name TEXT UNIQUE,created_at TEXT,updated_at TEXT);
		INSERT INTO jars VALUES(3,'cookies','a','b');
		CREATE TABLE jar_images(id INTEGER PRIMARY KEY,jar_id INTEGER,user_id INTEGER,path TEXT,disk TEXT,created_at DATETIME,updated_at DATETIME);
		INSERT INTO jar_images VALUES(4,3,7,'photo.jpg','local','2026-12-31T11:00:00.000000000+00:00','b');
		CREATE TABLE rust_sessions(id TEXT PRIMARY KEY,payload TEXT);
		INSERT INTO rust_sessions VALUES('rust','opaque');
		CREATE TABLE sessions(id TEXT PRIMARY KEY,payload TEXT);
		INSERT INTO sessions VALUES('php','legacy')`)
	if err != nil {
		t.Fatal(err)
	}
	app.Command("go:migrate --force").AssertSuccessful()
	app.Command("go:migrate --force").AssertSuccessful()
	t.Setenv("DEMO_PASSWORD", "")
	app.Command("demo:user").AssertSuccessful()
	ok, err := db.SelectOne[int](ctx, `SELECT (SELECT count(*) FROM migrations)=1 AND
		(SELECT migration FROM migrations WHERE id=1)='old' AND (SELECT count(*) FROM go_migrations)=2 AND
		(SELECT payload FROM sessions WHERE id='php')='legacy' AND (SELECT payload FROM rust_sessions WHERE id='rust')='opaque' AND
		EXISTS(SELECT 1 FROM users u JOIN jar_images i ON i.user_id=u.id JOIN jars j ON j.id=i.jar_id
		WHERE u.name='Existing' AND u.password='old-hash' AND u.remember_token='token' AND j.name='cookies'
		AND i.id=4 AND i.path='photo.jpg' AND i.disk='local')`)
	if err != nil || ok != 1 {
		t.Fatalf("existing data or ledger changed: %v", err)
	}
	later := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC).Format(sqliteTimestamp)
	if _, err := db.Exec(ctx, `INSERT INTO jar_images VALUES(5,3,7,'new.jpg','local',?,?)`, later, later); err != nil {
		t.Fatal(err)
	}
	photos, err := listPhotos(ctx, 7)
	if err != nil || len(photos) != 2 || photos[0].ID != 5 || photos[0].CreatedAt <= photos[1].CreatedAt {
		t.Fatalf("wrong mixed gallery order: %v, %v", photos, err)
	}
}

func TestDemoUserPassword(t *testing.T) {
	app := migrationApp(t)
	ctx := app.Context()
	app.Command("go:migrate --force").AssertSuccessful()
	for _, password := range []string{strings.Repeat("é", 11), strings.Repeat("é", 37)} {
		t.Setenv("DEMO_PASSWORD", password)
		app.Command("demo:user").AssertFailed().AssertOutputMissing(password).AssertErrorOutputMissing(password)
	}
	password := strings.Repeat("é", 36)
	t.Setenv("DEMO_PASSWORD", password)
	app.Command("demo:user").AssertSuccessful().AssertOutputMissing(password).AssertErrorOutputMissing(password)
	t.Setenv("DEMO_PASSWORD", "replacement-password")
	app.Command("demo:user").AssertSuccessful()
	hash, err := db.SelectOne[string](ctx, "SELECT password FROM users WHERE email='yo@jorgeglz.io' AND name='Jorge'")
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		t.Fatalf("missing account or password changed: %v", err)
	}
}
