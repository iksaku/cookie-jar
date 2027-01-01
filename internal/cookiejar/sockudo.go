package cookiejar

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"syscall"

	"go.laravel.com/config"
	"go.laravel.com/console"
)

type sockudoCommand struct{}

func (sockudoCommand) Name() string { return "sockudo:start" }
func (sockudoCommand) Description() string {
	return "Replace this process with the separately installed Sockudo server"
}
func (sockudoCommand) Run(ctx context.Context, c *console.Console) error {
	cfg := config.From(ctx)
	env := config.ReadEnv(cfg.App.BasePath)
	if env.String("BROADCAST_CONNECTION", "discard") != "sockudo" {
		c.Line("Sockudo is disabled.")
		return nil
	}
	if cfg.App.Env != "local" && !env.Bool("SOCKUDO_ALLOW_MEMORY_DRIVERS", false) {
		return errors.New("single-node Sockudo requires SOCKUDO_ALLOW_MEMORY_DRIVERS=true outside local development")
	}
	binary := env.String("SOCKUDO_BINARY", "/usr/local/bin/sockudo")
	if !filepath.IsAbs(binary) {
		return errors.New("SOCKUDO_BINARY must be absolute")
	}
	values := map[string]string{
		"ENVIRONMENT": "production", "PUSH_ALLOW_MEMORY_DRIVERS": "true", "DEBUG": "false", "DEBUG_MODE": "false",
		// Sockudo closes WebSockets first. No load balancer needs time to drain this single node.
		"SHUTDOWN_GRACE_PERIOD": "0",
		"HOST":                  env.String("SOCKUDO_LISTEN_HOST", "127.0.0.1"), "PORT": strconv.Itoa(env.Int("SOCKUDO_LISTEN_PORT", 8080)),
		"SOCKUDO_DEFAULT_APP_ID": env.String("SOCKUDO_APP_ID", ""), "SOCKUDO_DEFAULT_APP_KEY": env.String("SOCKUDO_APP_KEY", ""), "SOCKUDO_DEFAULT_APP_SECRET": env.String("SOCKUDO_APP_SECRET", ""),
		"SOCKUDO_DEFAULT_APP_ALLOWED_ORIGINS": cfg.App.URL, "SOCKUDO_DEFAULT_APP_ENABLE_CLIENT_MESSAGES": "false",
		"ADAPTER_DRIVER": "local", "APP_MANAGER_DRIVER": "memory", "CACHE_DRIVER": "memory", "QUEUE_DRIVER": "memory", "RATE_LIMITER_DRIVER": "memory", "METRICS_ENABLED": "false",
	}
	if cfg.App.Env == "local" {
		values["ENVIRONMENT"] = "development"
	}
	if err := env.Err(); err != nil {
		return err
	}
	vars := make([]string, 0, len(values))
	for key, value := range values {
		vars = append(vars, key+"="+value)
	}
	if err := syscall.Chdir("/"); err != nil {
		return err
	}
	return syscall.Exec(binary, []string{binary}, vars)
}
