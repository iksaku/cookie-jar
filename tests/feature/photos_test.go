package feature_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"app/database/factories"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

type photo struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

func TestGalleryOwnershipAndOrder(t *testing.T) {
	c := tests.New(t)
	owner, other := c.Create(factories.User), c.Create(factories.User)
	gallery := c.ActingAs(&owner)
	c.PostJSON("/photos", map[string]string{}).AssertUnauthorized()
	image := webtest.FakeImage("photo", "cookie.png", 9, 5)
	c.TravelTo(time.Date(2026, 12, 31, 11, 0, 0, 0, time.UTC))
	first := gallery.Upload("/photos", nil, image).AssertOK().JSON[photo]()
	c.AssertDatabaseHas("jar_images", db.Values{"id": first.ID, "disk": "local", "user_id": owner.ID, "created_at": "2026-12-31T11:00:00.000000000+00:00"})
	download := gallery.Get(first.URL).AssertOK().AssertHeader("Cache-Control", "private, no-store").AssertHeader("Content-Type", "image/png")
	if download.Body != string(image.Content) {
		t.Fatal("private download differs from uploaded bytes")
	}
	c.ActingAs(&other).Get(first.URL).AssertNotFound()
	c.WithoutRedirects().Get(first.URL).AssertRedirect("/login")
	c.Travel(time.Minute)
	second := gallery.Upload("/photos", nil, image).AssertOK().JSON[photo]()
	c.ActingAs(&other).Upload("/photos", nil, image).AssertOK()
	if _, err := db.Exec(c.Context(), `INSERT INTO jar_images(jar_id,path,created_at,updated_at) SELECT id,'legacy.png',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP FROM jars`); err != nil {
		t.Fatal(err)
	}
	gallery.Get("/dashboard").AssertOK().AssertSee("data-server-rendered").
		AssertSeeInOrder(fmt.Sprintf(`data-photo-id="%d"`, second.ID), fmt.Sprintf(`data-photo-id="%d"`, first.ID)).
		AssertInertia("Dashboard").AssertPropCount("photos", 2).AssertProp("photos.0.id", second.ID).AssertProp("photos.1.id", first.ID).
		AssertPropMissing("photos.0.path").AssertPropMissing("password").AssertDontSee("legacy.png")
}

func TestRejectedUploads(t *testing.T) {
	c := tests.New(t)
	owner := c.Create(factories.User)
	gallery := c.ActingAs(&owner).WithHeader("Accept", "application/json")
	bad, err := os.ReadFile("../fixtures/not-an-image.jpg")
	if err != nil {
		t.Fatal(err)
	}
	gallery.PostJSON("/photos", map[string]string{}).AssertStatus(422).AssertInvalid("photo")
	gallery.Upload("/photos", nil, webtest.File{Field: "photo", Name: "bad.jpg", Content: bad}).AssertStatus(422).AssertInvalid("photo")
	if _, err := db.Exec(c.Context(), `CREATE TRIGGER reject_upload BEFORE INSERT ON jar_images BEGIN SELECT RAISE(ABORT,'blocked'); END`); err != nil {
		t.Fatal(err)
	}
	gallery.Upload("/photos", nil, webtest.FakeImage("photo", "cookie.png", 9, 5)).AssertStatus(500)
	c.AssertDatabaseEmpty("jar_images").AssertDatabaseEmpty("jars")
	for path, err := range c.Disk("local").AllFiles(c.Context(), "") {
		t.Fatalf("unexpected file after rejected upload: %s (%v)", path, err)
	}
}

func TestDeletePhoto(t *testing.T) {
	c := tests.New(t)
	owner, other := c.Create(factories.User), c.Create(factories.User)
	gallery := c.ActingAs(&owner)
	image := webtest.FakeImage("photo", "cookie.png", 9, 5)
	saved := gallery.Upload("/photos", nil, image).AssertOK().JSON[photo]()
	path, err := db.SelectOne[string](c.Context(), "SELECT path FROM jar_images WHERE id=?", saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	c.DeleteJSON(saved.URL).AssertUnauthorized()
	c.ActingAs(&other).DeleteJSON(saved.URL).AssertNotFound()
	gallery.WithHeader("Sec-Fetch-Site", "cross-site").DeleteJSON(saved.URL).AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	c.Disk("local").AssertContents(path, string(image.Content))
	c.AssertDatabaseHas("jar_images", db.Values{"id": saved.ID})
	gallery.DeleteJSON(saved.URL).AssertOK().AssertExactJSON(map[string]int64{"id": saved.ID})
	c.Disk("local").AssertMissing(path)
	c.AssertDatabaseMissing("jar_images", db.Values{"id": saved.ID})
	gallery.DeleteJSON(saved.URL).AssertNotFound()
	gallery.Get(saved.URL).AssertNotFound()
}

func TestLegacyAndUnsafeDeletes(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	owner, other := c.Create(factories.User), c.Create(factories.User)
	gallery := c.ActingAs(&owner)
	now := "2026-12-31T12:00:00.000000000+00:00"
	jar, err := db.Table("jars").InsertGetID(ctx, db.Values{"name": "cookies", "created_at": now, "updated_at": now})
	if err != nil {
		t.Fatal(err)
	}
	seed := func(user any, disk, path string) string {
		t.Helper()
		id, err := db.Table("jar_images").InsertGetID(ctx, db.Values{"jar_id": jar, "user_id": user, "disk": disk, "path": path, "created_at": now, "updated_at": now})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/photos/%d", id)
	}
	const legacy = "jars/cookies/legacy.png"
	for _, disk := range []string{"local", "public"} {
		if err := c.Disk(disk).Put(ctx, legacy, []byte(disk)); err != nil {
			t.Fatal(err)
		}
	}
	keep := seed(other.ID, "local", legacy)
	gallery.DeleteJSON(seed(owner.ID, "public", legacy)).AssertOK()
	c.Disk("public").AssertMissing(legacy)
	gallery.DeleteJSON(seed(owner.ID, "local", legacy)).AssertStatus(409)
	c.ActingAs(&other).Get(keep).AssertOK().AssertSee("local")
	foreign := fmt.Sprintf("jars/cookies/%d/other.png", other.ID)
	if err := c.Disk("local").Put(ctx, foreign, []byte("other")); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../database.sqlite", "jars/cookies/../other.png", "jars//cookies/other.png", foreign, fmt.Sprintf("jars/cookies/%d/nested/file", owner.ID), `jars/cookies/a\other.png`, "jars/cookies/."} {
		gallery.DeleteJSON(seed(owner.ID, "local", key)).AssertStatus(409)
		c.AssertDatabaseHas("jar_images", db.Values{"path": key})
	}
	gallery.DeleteJSON(seed(owner.ID, "unknown", legacy)).AssertStatus(409)
	gallery.DeleteJSON(seed(nil, "public", "jars/cookies/unclaimed.png")).AssertNotFound()
	missing := seed(owner.ID, "local", "jars/cookies/missing.png")
	gallery.DeleteJSON(missing).AssertOK()
	gallery.DeleteJSON(missing).AssertNotFound()
	const directory = "jars/cookies/blocked"
	if err := c.Disk("local").MakeDirectory(ctx, directory); err != nil {
		t.Fatal(err)
	}
	gallery.DeleteJSON(seed(owner.ID, "local", directory)).AssertStatus(500)
	c.AssertDatabaseHas("jar_images", db.Values{"path": directory})
	c.Disk("local").AssertContents(foreign, "other").AssertContents(legacy, "local")
}

func TestDeleteRestoresFileOnCommitFailure(t *testing.T) {
	c := tests.WithCommits(t)
	owner := c.Create(factories.User)
	gallery := c.ActingAs(&owner)
	image := webtest.FakeImage("photo", "cookie.png", 9, 5)
	saved := gallery.Upload("/photos", nil, image).AssertOK().JSON[photo]()
	if _, err := db.Exec(c.Context(), `CREATE TABLE pinned(photo_id INTEGER REFERENCES jar_images(id) DEFERRABLE INITIALLY DEFERRED);
        INSERT INTO pinned VALUES(?)`, saved.ID); err != nil {
		t.Fatal(err)
	}
	gallery.DeleteJSON(saved.URL).AssertStatus(500)
	if gallery.Get(saved.URL).AssertOK().Body != string(image.Content) {
		t.Fatal("failed commit did not restore original bytes")
	}
}
