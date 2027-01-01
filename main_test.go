package main

import (
	"bytes"
	"context"
	"database/sql"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/cookiejar"
	"go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/webtest"
	"golang.org/x/crypto/bcrypt"
)

func trial(t *testing.T, bundle string) *laravel.App {
	t.Helper()
	root := t.TempDir()
	for _, path := range []string{"storage/app/private", "storage/app/public", "public/build"} {
		if err := os.MkdirAll(filepath.Join(root, path), 0700); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := os.ReadFile("public/build/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "public/build/manifest.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "storage/app/database.sqlite")
	for key, value := range map[string]string{"APP_BASE_PATH": root, "APP_ENV": "testing", "APP_KEY": "base64:MTIzNDU2Nzg5MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTI=", "APP_URL": "http://localhost", "DATABASE_URL": "sqlite:" + path, "BROADCAST_CONNECTION": "discard", "INERTIA_SSR": "true", "FILESYSTEM_DISK": "local", "CACHE_STORE": "memory", "BCRYPT_ROUNDS": "4", "OTEL_SDK_DISABLED": "true"} {
		t.Setenv(key, value)
	}
	views, _ := fs.Sub(embedded, "resources/go-views")
	opts, closeRenderer, err := cookiejar.Options(bundle, views)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeRenderer)
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	if err := app.Call(context.Background(), console.New(nil, &bytes.Buffer{}, &bytes.Buffer{}), "go:migrate", "--force"); err != nil {
		t.Fatal(err)
	}
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	hash, err := bcrypt.GenerateFromPassword([]byte("trial-password"), 4)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Alice", "Bob"} {
		if _, err := conn.Exec(`INSERT INTO users(id,name,email,password,created_at,updated_at)
			VALUES(?,?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, i+1, name, strings.ToLower(name)+"@example.test", string(hash)); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

func TestLoginThrottling(t *testing.T) {
	app := trial(t, "")
	client := webtest.New(t, app).WithoutRedirects()
	form := url.Values{"email": {"alice@example.test"}, "password": {"wrong"}}
	for range 5 {
		client.WithHeader("Accept", "application/json").Post("/login", form).AssertStatus(422)
	}
	form.Set("password", "trial-password")
	client.WithHeader("Accept", "application/json").Post("/login", form).AssertStatus(429)
	client.From("/login").Post("/login", form).AssertRedirectBackWithErrors("email")
}

func TestTrialAuthSSRAndPrivacy(t *testing.T) {
	bundle, err := embedded.ReadFile("bootstrap/ssr/renderer.js")
	if err != nil {
		t.Fatal(err)
	}
	app := trial(t, string(bundle))
	alice := webtest.New(t, app)
	bob := webtest.New(t, app)
	login := alice.Get("/login").AssertOK().AssertSee("data-server-rendered").AssertSee("Qué gusto verte")
	if strings.Count(login.Body, "<title") != 1 {
		t.Fatal("expected exactly one login title")
	}
	alice.WithHeader("Accept", "application/json").Post("/broadcasting/auth", url.Values{}).AssertForbidden()
	alice.WithoutRedirects().Get("/dashboard").AssertRedirect("/login")
	alice.WithHeader("Accept", "application/json").Post("/login", url.Values{"email": {"alice@example.test"}, "password": {"wrong"}}).AssertStatus(422).AssertSee("credentials")
	alice.Post("/login", url.Values{"email": {"ALICE@example.test"}, "password": {"trial-password"}}).AssertRedirect("/dashboard").AssertSee("Alice").AssertSee("data-server-rendered")
	bob.Post("/login", url.Values{"email": {"bob@example.test"}, "password": {"trial-password"}}).AssertRedirect("/dashboard").AssertSee("Bob")
	// An invalid image must not create a tracked or untracked file.
	alice.WithHeader("Accept", "application/json").Upload("/photos", nil, webtest.File{Field: "photo", Name: "bad.png", Content: []byte("not an image")}).AssertStatus(422)
	image := webtest.FakeImage("photo", "valid.png", 9, 5)
	saved := alice.WithHeader("Accept", "application/json").Upload("/photos", nil, image).AssertOK().JSON[struct {
		URL string `json:"url"`
	}]()
	if body := alice.Get(saved.URL).AssertOK().AssertHeader("Cache-Control", "private, no-store").Body; body != string(image.Content) {
		t.Fatal("private download differs from uploaded bytes")
	}
	bob.Get(saved.URL).AssertNotFound()
	alice.Get("/dashboard").AssertSee("data-server-rendered").AssertSee(saved.URL)
	alice.Post("/logout", url.Values{}).AssertRedirect("/login")
	alice.WithoutRedirects().Get("/dashboard").AssertRedirect("/login")
	alice.WithoutRedirects().Get(saved.URL).AssertRedirect("/login")
	guest := webtest.New(t, app)
	// Another tab cannot rely on the first tab's already-consumed logout flash.
	guest.Get("/login").AssertOK().AssertSee(`"clearHistory":true`)
	guest.Get("/login").AssertOK().AssertSee(`"clearHistory":true`)
	guest.Get("/register").AssertNotFound()
	bob.Get("/dashboard").AssertSee("Bob").AssertDontSee("Alice")
}

func TestSSRFailureFallsBackAndNextPageRecovers(t *testing.T) {
	app := trial(t, `globalThis.renderPage=async p=>{if(p.component==='Login')throw Error('no');return {head:[],body:'<div id="app" data-server-rendered="true">recovered</div>'}}`)
	client := webtest.New(t, app)
	client.Get("/login").AssertOK().AssertDontSee("data-server-rendered").AssertSee("data-page")
	client.Get("/missing").AssertNotFound().AssertSee("recovered")
}
