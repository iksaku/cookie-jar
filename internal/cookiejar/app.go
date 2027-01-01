package cookiejar

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"app/internal/realtime"
	"app/internal/ssr"
	"go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

type User struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (User) TableName() string        { return "users" }
func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func Options(env *config.Env, bundle string, views fs.FS) (laravel.Options, func(), error) {
	live, err := realtime.FromEnv(env)
	if err != nil {
		return laravel.Options{}, nil, err
	}
	renderer := ssr.New(bundle)
	enabled := env.Bool("INERTIA_SSR", true)
	options := laravel.Options{
		Env: env, Views: views, Drivers: []db.Driver{sqlite.Driver},
		Configure: func(cfg *config.Config, _ *config.Env) {
			// Go and Rust sessions have different encodings and must never share a cookie/table.
			cfg.Session.Driver = "database"
			cfg.Session.Table = "go_sessions"
			cfg.Session.Cookie = "cookie_jar_go_session"
			cfg.Database.Default = ""
			// Publish through the official Sockudo SDK directly.
			cfg.Broadcasting.Connection = "discard"
			cfg.Inertia.SSR = false // The root view calls embedded V8, never an HTTP SSR server.
			cfg.App.Debug = false   // Embedded Go views must not load the Rust template from disk.
			cfg.Filesystems.Disks["local"] = config.LocalDisk{Root: "storage/app/private"}
			cfg.Filesystems.Disks["public"] = config.LocalDisk{Root: "storage/app/public"}
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.TrustedProxies = env.List("TRUSTED_PROXIES")
			m.Web.Append(auth.Session[User]{}, inertia.Middleware{ErrorPage: "Error", EncryptHistory: true, Share: func(r *web.Request) (inertia.Props, error) { return inertia.Props{"realtime": live.Public()}, nil }})
		},
		Routes: laravel.Routes{Health: "/up", Web: func(route *routing.Router, _ *config.Config) { routes(route, live) }},
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return template.FuncMap{"embeddedPage": func(root inertia.Root) inertia.Root {
				if !enabled {
					return root
				}
				// Inertia's public Root contains the exact serialized page in its CSR script.
				// Render that payload so live metadata/history flags stay identical to JSON visits.
				_, payload, ok := strings.Cut(string(root.Body), `type="application/json">`)
				if !ok {
					return root
				}
				payload, _, ok = strings.Cut(payload, "</script>")
				if !ok || !json.Valid([]byte(payload)) {
					return root
				}
				out, err := renderer.Render(ctx, []byte(payload))
				if err != nil {
					slog.WarnContext(ctx, "Embedded V8 unavailable; rendering on the client")
					return root
				}
				// Vue supplies page titles. Keep Laravel's other tags and its fallback title.
				head := string(root.Head)
				for _, tag := range out.Head {
					if strings.HasPrefix(tag, "<title") {
						before, title, found := strings.Cut(head, "<title")
						if _, after, closed := strings.Cut(title, "</title>"); found && closed {
							head = before + after
						}
					}
				}
				root.Head = template.HTML(head + strings.Join(out.Head, "\n"))
				root.Body = template.HTML(out.Body)
				root.SSR = true
				return root
			}}
		},
		Commands: []laravel.Command{&migrateCommand{}, migrationStatusCommand{}, demoUserCommand{}, sockudoCommand{}},
	}
	if err := env.Err(); err != nil {
		renderer.Close()
		return laravel.Options{}, nil, fmt.Errorf("cookie jar configuration: %w", err)
	}
	return options, renderer.Close, nil
}
