package cookiejar

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"

	"app/internal/realtime"
	"go.laravel.com/auth"
	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

func routes(route *routing.Router, live realtime.Config) {
	route.Get("/", func(*web.Request) *web.Response { return web.Redirect("/dashboard") })
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", func(r *web.Request) *web.Response {
			// Each tab must discard its own encrypted gallery history after logout.
			inertia.ClearHistory(r)
			return inertia.Render("Login")
		}).Name("login")
		route.Post("/login", login)
	})
	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/dashboard", func(r *web.Request) *web.Response {
			u := r.User[User]()
			photos := inertia.Lazy(func(ctx context.Context) ([]photo, error) { return listPhotos(ctx, u.ID) })
			if live.Public() != nil {
				photos = photos.Live(photoEvent{u.ID, realtime.PhotoSaved}, photoEvent{u.ID, realtime.PhotoDeleted})
			}
			return inertia.Render("Dashboard", inertia.Props{"name": u.Name, "photos": photos, "photoChannel": fmt.Sprintf("users.%d.photos", u.ID)})
		}).Name("dashboard")
		route.Post("/photos", func(r *web.Request) *web.Response { return upload(r, live) })
		route.Get("/photos/{id}", show)
		route.Delete("/photos/{id}", func(r *web.Request) *web.Response { return destroy(r, live) })
		route.Post("/logout", func(r *web.Request) *web.Response {
			if err := auth.Logout(r); err != nil {
				return web.Fail(err)
			}
			inertia.ClearHistory(r)
			return web.Redirect("/login")
		})
	})
	route.Post("/broadcasting/auth", func(r *web.Request) *web.Response {
		user := r.User[User]()
		if user == nil {
			return web.Abort(403)
		}
		form, err := r.Validate[channelAuth]()
		if err != nil {
			return web.Fail(err)
		}
		out, err := live.Authorize(r, user.ID, form.SocketID, form.ChannelName)
		if err != nil {
			return web.Abort(403)
		}
		return web.JSON(out)
	})
	route.Fallback(func(*web.Request) *web.Response { return web.Abort(404) })
}

type loginForm struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *loginForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)), rule.Field(&f.Password, rule.Required))
}
func login(r *web.Request) *web.Response {
	f, err := r.Validate[loginForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Attempt(r, f.Email, f.Password, false); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/dashboard")
}

type channelAuth struct {
	SocketID    string `json:"socket_id"`
	ChannelName string `json:"channel_name"`
}

func (f *channelAuth) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.SocketID, rule.Required, rule.Max(100)), rule.Field(&f.ChannelName, rule.Required, rule.Max(200)))
}

type photo struct {
	ID        int64  `json:"id"`
	URL       string `json:"url"`
	CreatedAt string `json:"created_at"`
}

func listPhotos(ctx context.Context, owner int64) ([]photo, error) {
	rows, err := db.Select[struct {
		ID        int64
		CreatedAt string
	}](ctx, "SELECT id, created_at FROM jar_images WHERE user_id = ? ORDER BY created_at DESC, id DESC", owner)
	photos := make([]photo, 0, len(rows))
	for _, row := range rows {
		photos = append(photos, photo{row.ID, fmt.Sprintf("/photos/%d", row.ID), row.CreatedAt})
	}
	return photos, err
}

type photoEvent struct {
	owner int64
	name  string
}

func (e photoEvent) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{broadcast.Private(fmt.Sprintf("users.%d.photos", e.owner))}
}
func (e photoEvent) BroadcastAs() string { return e.name }

const maxPhotoKB = 10240

// SQLite sorts the gallery as text. Match Rust's UTC separator and precision.
const sqliteTimestamp = "2006-01-02T15:04:05.000000000+00:00"

type uploadForm struct {
	Photo *web.Upload `json:"photo"`
}

func (f *uploadForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Photo, rule.Required, rule.Image, rule.Mimes("jpg", "png", "webp", "gif"), rule.Max(maxPhotoKB)))
}
func upload(r *web.Request, live realtime.Config) *web.Response {
	f, err := r.Validate[uploadForm]()
	if err != nil {
		return web.Fail(err)
	}
	owner := r.User[User]().ID
	diskName := config.From(r).Filesystems.Default
	disk := storage.From(r).Disk(diskName)
	path, err := f.Photo.Store(r, disk, fmt.Sprintf("jars/cookies/%d", owner))
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r).UTC().Format(sqliteTimestamp)
	var id int64
	var tx *db.TransactionObserver
	err = db.Transaction(r, func(ctx context.Context) error {
		tx, _ = db.ObserveTransaction(ctx)
		if _, err := db.Exec(ctx, "INSERT INTO jars(name,created_at,updated_at) VALUES('cookies',?,?) ON CONFLICT(name) DO NOTHING", now, now); err != nil {
			return err
		}
		result, err := db.Exec(ctx, "INSERT INTO jar_images(jar_id,user_id,path,disk,created_at,updated_at) SELECT id,?,?,?,?,? FROM jars WHERE name='cookies'", owner, path, diskName, now, now)
		if err != nil {
			return err
		}
		id, err = result.LastInsertId()
		return err
	})
	if err != nil {
		// A failed COMMIT can still have persisted the row. Keep its bytes if uncertain.
		if outcome, _ := tx.Outcome(); tx == nil || outcome == db.TransactionRolledBack {
			err = errors.Join(err, disk.Delete(context.WithoutCancel(r), path))
		} else {
			slog.ErrorContext(r, "Check retained upload against SQLite", "disk", diskName, "path", path, "id", id)
		}
		return web.Fail(err)
	}
	if err := live.PublishPhotoSaved(r, owner, r.Header.Get("X-Socket-ID")); err != nil {
		slog.WarnContext(r, "PhotoSaved unavailable; reconnect will reconcile gallery")
	}
	return web.JSON(photo{id, fmt.Sprintf("/photos/%d", id), now})
}
func show(r *web.Request) *web.Response {
	id, err := r.PathInt("id")
	if err != nil {
		return web.Abort(404)
	}
	rows, err := db.Select[struct {
		Path string
		Disk string
	}](r, "SELECT path,disk FROM jar_images WHERE id=? AND user_id=?", id, r.User[User]().ID)
	if err != nil {
		return web.Fail(err)
	}
	if len(rows) == 0 {
		return web.Abort(404)
	}
	return web.DiskFile(storage.From(r).Disk(rows[0].Disk), rows[0].Path).WithHeader("Cache-Control", "private, no-store")
}

func deletablePath(path string, owner int64) bool {
	key, ok := strings.CutPrefix(path, "jars/cookies/")
	if !ok || !fs.ValidPath(path) || strings.Contains(path, `\`) {
		return false
	}
	// Legacy PHP keys have no owner directory.
	dir, file, scoped := strings.Cut(key, "/")
	return !scoped || (dir == strconv.FormatInt(owner, 10) && !strings.Contains(file, "/"))
}

func destroy(r *web.Request, live realtime.Config) *web.Response {
	id, err := r.PathInt("id")
	if err != nil {
		return web.Abort(404)
	}
	owner := r.User[User]().ID
	var restore func() error
	err = db.Transaction(r, func(ctx context.Context) error {
		image, err := db.SelectOne[struct {
			Disk, Path string
			Shared     bool
		}](ctx, `SELECT disk, path, EXISTS (
			SELECT 1 FROM jar_images other WHERE other.disk = img.disk AND other.path = img.path AND other.id <> img.id
		) AS shared FROM jar_images img WHERE id = ? AND user_id = ?`, id, owner)
		if err != nil {
			return err
		}
		if image.Shared || (image.Disk != "local" && image.Disk != "public") || !deletablePath(image.Path, owner) {
			return web.Errorf(409, "Esta foto necesita revisión antes de eliminarse.")
		}
		disk := storage.From(ctx).Disk(image.Disk)
		data, readErr := disk.GetWithLimit(ctx, image.Path, maxPhotoKB*1024)
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			return readErr
		}
		result, err := db.Exec(ctx, "DELETE FROM jar_images WHERE id = ? AND user_id = ?", id, owner)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return errors.New("photo row was not deleted")
		}
		if err := disk.Delete(ctx, image.Path); err != nil {
			return err
		}
		// If commit fails, restore the file even if the client disconnected.
		if readErr == nil {
			restore = func() error { return disk.Put(context.WithoutCancel(r), image.Path, data) }
		}
		return nil
	})
	if err != nil {
		if restore != nil {
			err = errors.Join(err, restore())
		}
		return web.Fail(err)
	}
	if err := live.PublishPhotoDeleted(r, owner, r.Header.Get("X-Socket-ID")); err != nil {
		slog.WarnContext(r, "PhotoDeleted unavailable; reconnect will reconcile gallery")
	}
	return web.JSON(map[string]int64{"id": id})
}
