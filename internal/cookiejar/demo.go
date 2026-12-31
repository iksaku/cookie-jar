package cookiejar

import (
	"context"
	"errors"
	"os"
	"time"
	"unicode/utf8"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

type demoUserCommand struct{}

func (demoUserCommand) Name() string { return "demo:user" }
func (demoUserCommand) Description() string {
	return "Create the presentation account without resetting its password"
}
func (demoUserCommand) Run(ctx context.Context, c *console.Console) error {
	const email = "yo@jorgeglz.io"
	const unchanged = "Presentation account already exists; password unchanged."
	exists, err := db.Table("users").Where("email", "=", email).Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		c.Line(unchanged)
		return nil
	}
	password, ok := os.LookupEnv("DEMO_PASSWORD")
	if !ok {
		return errors.New("set DEMO_PASSWORD for this command only")
	}
	if len(password) > 72 || !utf8.ValidString(password) || utf8.RuneCountInString(password) < 12 {
		return errors.New("DEMO_PASSWORD must have at least 12 characters and at most 72 bytes")
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05.000000+00:00")
	result, err := db.Exec(ctx, `INSERT INTO users(name,email,password,created_at,updated_at)
		VALUES('Jorge',?,?,?,?) ON CONFLICT(email) DO NOTHING`, email, hashed, now, now)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		c.Line(unchanged)
	} else {
		c.Line("Presentation account created: " + email)
	}
	return nil
}
