package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/webtest"
)

func TestDeletePhoto(t *testing.T) {
	bundle, err := embedded.ReadFile("bootstrap/ssr/renderer.js")
	if err != nil {
		t.Fatal(err)
	}
	app := trial(t, string(bundle))
	root := filepath.Join(os.Getenv("APP_BASE_PATH"), "storage/app")
	conn, err := sql.Open("sqlite", filepath.Join(root, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	guest := webtest.New(t, app).WithHeader("Accept", "application/json")
	login := func(email string) *webtest.Client {
		client := webtest.New(t, app).WithoutRedirects()
		client.Post("/login", url.Values{"email": {email}, "password": {"trial-password"}}).AssertRedirect("/dashboard")
		return client.WithHeader("Accept", "application/json")
	}
	alice, bob := login("alice@example.test"), login("bob@example.test")
	image := webtest.FakeImage("photo", "cookie.png", 9, 5)
	if _, err := conn.Exec(`CREATE TRIGGER reject_upload BEFORE INSERT ON jar_images BEGIN SELECT RAISE(ABORT,'blocked'); END`); err != nil {
		t.Fatal(err)
	}
	alice.Upload("/photos", nil, image).AssertStatus(500)
	if files, err := filepath.Glob(filepath.Join(root, "private/jars/cookies/1/*")); err != nil || len(files) != 0 {
		t.Fatalf("rolled back upload left files: %v, %v", files, err)
	}
	if _, err := conn.Exec("DROP TRIGGER reject_upload"); err != nil {
		t.Fatal(err)
	}
	type photo struct {
		ID  int64  `json:"id"`
		URL string `json:"url"`
	}
	saved := alice.Upload("/photos", nil, image).AssertOK().JSON[photo]()
	var path, created string
	if err := conn.QueryRow("SELECT path,created_at FROM jar_images WHERE id = ?", saved.ID).Scan(&path, &created); err != nil {
		t.Fatal(err)
	}
	if len(created) != len("2026-01-01T00:00:00.000000000+00:00") || created[10] != 'T' {
		t.Fatalf("upload timestamp cannot sort with Rust rows: %s", created)
	}
	guest.Delete(saved.URL).AssertUnauthorized()
	bob.Delete(saved.URL).AssertNotFound()
	alice.WithHeader("Sec-Fetch-Site", "cross-site").Delete(saved.URL).AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	alice.Get(saved.URL).AssertOK()
	deleted := alice.WithHeader("X-Socket-ID", "123.456").Delete(saved.URL).AssertOK().JSON[map[string]int64]()
	if len(deleted) != 1 || deleted["id"] != saved.ID {
		t.Fatalf("unexpected deletion response: %v", deleted)
	}
	alice.Delete(saved.URL).AssertNotFound()
	alice.Get(saved.URL).AssertNotFound()
	if _, err := os.Stat(filepath.Join(root, "private", path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file: %v", err)
	}

	seed := func(owner any, disk, key string) string {
		t.Helper()
		row, err := conn.Exec(`INSERT INTO jar_images(jar_id,user_id,disk,path,created_at,updated_at) VALUES(1,?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, owner, disk, key)
		if err != nil {
			t.Fatal(err)
		}
		id, err := row.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/photos/%d", id)
	}
	const legacy = "jars/cookies/legacy.png"
	for _, disk := range []string{"private", "public"} {
		file := filepath.Join(root, disk, legacy)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(disk), 0600); err != nil {
			t.Fatal(err)
		}
	}
	keep := seed(2, "local", legacy)
	alice.Delete(seed(1, "public", legacy)).AssertOK()
	if _, err := os.Stat(filepath.Join(root, "public", legacy)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted legacy file: %v", err)
	}
	alice.Delete(seed(1, "local", legacy)).AssertStatus(409)
	bob.Get(keep).AssertOK().AssertSee("private")
	for _, key := range []string{"../database.sqlite", "jars/cookies/../other.png", "jars//cookies/other.png", "jars/cookies/2/other.png", "jars/cookies/1/nested/file", `jars/cookies/1\other.png`, "jars/cookies/."} {
		alice.Delete(seed(1, "local", key)).AssertStatus(409)
	}
	alice.Delete(seed(1, "unknown", legacy)).AssertStatus(409)
	alice.Delete(seed(nil, "public", "jars/cookies/unclaimed.png")).AssertNotFound()
	missing := seed(1, "local", "jars/cookies/missing.png")
	alice.Delete(missing).AssertOK()
	alice.Delete(missing).AssertNotFound()
	const directory = "jars/cookies/blocked"
	if err := os.Mkdir(filepath.Join(root, "private", directory), 0700); err != nil {
		t.Fatal(err)
	}
	alice.Delete(seed(1, "local", directory)).AssertStatus(500)
	var count int
	if err := conn.QueryRow("SELECT COUNT(*) FROM jar_images WHERE path = ?", directory).Scan(&count); err != nil || count != 1 {
		t.Fatalf("storage failure should preserve the row: count=%d, err=%v", count, err)
	}

	// A deferred reference fails at COMMIT, after storage has removed the file.
	protected := alice.Upload("/photos", nil, image).AssertOK().JSON[photo]()
	if _, err := conn.Exec(`CREATE TABLE pinned(photo_id INTEGER REFERENCES jar_images(id) DEFERRABLE INITIALLY DEFERRED);
		INSERT INTO pinned VALUES(?)`, protected.ID); err != nil {
		t.Fatal(err)
	}
	alice.Delete(protected.URL).AssertStatus(500)
	if body := alice.Get(protected.URL).AssertOK().Body; body != string(image.Content) {
		t.Fatal("failed commit did not restore the original file")
	}
}
