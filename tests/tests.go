package tests

import (
	"os"
	"path/filepath"
	"testing"

	"app/internal/cookiejar"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
)

func New(t testing.TB, overrides ...map[string]string) *laraveltest.Client {
	t.Helper()
	root := config.Root()
	bundle, err := os.ReadFile(filepath.Join(root, "bootstrap/ssr/renderer.js"))
	if err != nil {
		t.Fatal(err)
	}
	return newClient(t, string(bundle), overrides, laraveltest.RefreshDatabase)
}

// Commit failures cannot surface inside RefreshDatabase's outer transaction.
func WithCommits(t testing.TB) *laraveltest.Client {
	t.Helper()
	return newClient(t, "", []map[string]string{{"INERTIA_SSR": "false"}})
}

func WithRenderer(t testing.TB, bundle string) *laraveltest.Client {
	t.Helper()
	return newClient(t, bundle, nil, laraveltest.RefreshDatabase)
}

func newClient(t testing.TB, bundle string, overrides []map[string]string, options ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	root := config.Root()
	tmp := t.TempDir()
	env := config.ReadTestingEnv(tmp).With(map[string]string{
		"APP_BASE_PATH": root, "APP_ENV": "testing", "APP_URL": "http://localhost", "APP_KEY": crypt.GenerateKey(config.Default().App.Cipher),
		"DATABASE_URL": "sqlite:" + filepath.Join(tmp, "test.sqlite"), "FILESYSTEM_DISK": "local", "CACHE_STORE": "memory",
		"BROADCAST_CONNECTION": "discard", "BCRYPT_ROUNDS": "4", "INERTIA_SSR": "true", "OTEL_SDK_DISABLED": "true",
	})
	for _, vars := range overrides {
		env = env.With(vars)
	}
	opts, closeRenderer, err := cookiejar.Options(env, bundle, os.DirFS(filepath.Join(root, "resources/go-views")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeRenderer)
	client := laraveltest.New(t, opts, append(options, laraveltest.FakeDisk("local", "public"))...)
	client.Command("go:migrate --force").AssertSuccessful()
	return client
}
