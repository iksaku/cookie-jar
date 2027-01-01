package cookiejar

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

func TestSockudoLauncher(t *testing.T) {
	// A successful sockudo:start replaces the child test process with /usr/bin/env.
	if os.Getenv("COOKIE_JAR_SOCKUDO_CHILD") == "1" {
		cfg := config.Default()
		cfg.App.BasePath = os.Getenv("APP_BASE_PATH")
		cfg.App.Env = config.Production
		cfg.App.URL = "https://gallery.example.test"
		cfg.App.Key = crypt.GenerateKey(cfg.App.Cipher)
		cfg.Database.URL = "sqlite:cookie-jar.sqlite"
		app, err := laravel.New(laravel.Options{
			Config: cfg, Drivers: []db.Driver{sqlite.Driver}, Commands: []laravel.Command{sockudoCommand{}},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer app.Close()
		if err := app.Call(t.Context(), console.New(nil, os.Stdout, os.Stderr), "sockudo:start"); err != nil {
			t.Fatal(err)
		}
		return
	}

	launch := func(connection string, allow bool) (string, error) {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSockudoLauncher$")
		cmd.Dir = t.TempDir()
		cmd.Env = []string{
			"COOKIE_JAR_SOCKUDO_CHILD=1", "APP_BASE_PATH=" + cmd.Dir,
			"BROADCAST_CONNECTION=" + connection, "SOCKUDO_ALLOW_MEMORY_DRIVERS=" + strconv.FormatBool(allow),
			"SOCKUDO_BINARY=/usr/bin/env", "SOCKUDO_HOST=127.0.0.2", "SOCKUDO_PORT=19090",
			"SOCKUDO_LISTEN_HOST=127.0.0.1", "SOCKUDO_LISTEN_PORT=18081",
			"SOCKUDO_APP_ID=fixture-id", "SOCKUDO_APP_KEY=fixture-key", "SOCKUDO_APP_SECRET=fixture-secret",
			"UNRELATED_SECRET=must-not-reach-child",
		}
		output, err := cmd.CombinedOutput()
		return string(output), err
	}

	denied, err := launch("sockudo", false)
	if err == nil || !strings.Contains(denied, "SOCKUDO_ALLOW_MEMORY_DRIVERS") || strings.Contains(denied, "fixture-secret") {
		t.Errorf("expected production refusal without credentials, got %v: %s", err, denied)
	}
	disabled, err := launch("discard", false)
	if err != nil || !strings.Contains(disabled, "Sockudo is disabled.") || strings.Contains(disabled, "fixture-secret") {
		t.Errorf("expected disabled launcher to exit without credentials, got %v: %s", err, disabled)
	}
	allowed, err := launch("sockudo", true)
	if err != nil {
		t.Fatalf("launch: %v: %s", err, allowed)
	}
	env := make(map[string]string)
	for line := range strings.Lines(allowed) {
		if key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "="); ok {
			env[key] = value
		}
	}
	for key, want := range map[string]string{
		"ENVIRONMENT": "production", "PUSH_ALLOW_MEMORY_DRIVERS": "true",
		"SHUTDOWN_GRACE_PERIOD": "0",
		"HOST":                  "127.0.0.1", "PORT": "18081",
		"SOCKUDO_DEFAULT_APP_ID": "fixture-id", "SOCKUDO_DEFAULT_APP_KEY": "fixture-key",
		"SOCKUDO_DEFAULT_APP_SECRET": "fixture-secret", "SOCKUDO_DEFAULT_APP_ALLOWED_ORIGINS": "https://gallery.example.test",
		"SOCKUDO_DEFAULT_APP_ENABLE_CLIENT_MESSAGES": "false",
	} {
		if env[key] != want {
			t.Errorf("incorrect or missing %s in Sockudo environment", key)
		}
	}
	for _, key := range []string{"UNRELATED_SECRET", "APP_BASE_PATH", "SOCKUDO_APP_SECRET", "COOKIE_JAR_SOCKUDO_CHILD"} {
		if _, ok := env[key]; ok {
			t.Errorf("launcher leaked %s", key)
		}
	}
}
