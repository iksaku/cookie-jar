package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"time"

	sdk "github.com/sockudo/sockudo/server-sdks/sockudo-http-go/v2"
	sockudo "github.com/sockudo/sockudo/server-sdks/sockudo-laravel-go"
	"go.laravel.com/config"
)

var ErrForbidden = errors.New("private channel forbidden")
var socketPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

type Config struct {
	client *sockudo.Client
	public any
}

func FromEnv(env *config.Env) (Config, error) {
	if env.String("BROADCAST_CONNECTION", "discard") != "sockudo" {
		return Config{}, nil
	}
	conn := sockudo.ConnectionConfig{
		AppID: env.String("SOCKUDO_APP_ID", ""), Key: env.String("SOCKUDO_APP_KEY", ""), Secret: env.String("SOCKUDO_APP_SECRET", ""),
		Host: env.String("SOCKUDO_HOST", "127.0.0.1"), Port: env.Int("SOCKUDO_PORT", 8080), Scheme: env.String("SOCKUDO_SCHEME", "http"),
		Timeout: time.Duration(env.Int("SOCKUDO_TIMEOUT", 1)) * time.Second,
	}
	port := env.Int("SOCKUDO_PUBLIC_PORT", 8080)
	if port < 1 || port > 65535 {
		return Config{}, errors.New("invalid SOCKUDO_PUBLIC_PORT")
	}
	public := map[string]any{"key": conn.Key, "host": env.String("SOCKUDO_PUBLIC_HOST", "localhost"), "port": port, "tls": env.Bool("SOCKUDO_PUBLIC_TLS", false)}
	if err := env.Err(); err != nil {
		return Config{}, err
	}
	client, err := sockudo.NewClient(conn)
	return Config{client: client, public: public}, err
}

func (c Config) Public() any { return c.public }

func (c Config) Authorize(ctx context.Context, userID int64, socketID, channel string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.client == nil || userID < 1 || !socketPattern.MatchString(socketID) || channel != fmt.Sprintf("private-users.%d.photos", userID) {
		return nil, ErrForbidden
	}
	params := url.Values{"socket_id": {socketID}, "channel_name": {channel}}
	data, err := c.client.AuthorizePrivateChannel([]byte(params.Encode()))
	if err != nil {
		return nil, err
	}
	var result map[string]any
	err = json.Unmarshal(data, &result)
	return result, err
}

const (
	PhotoSaved   = "PhotoSaved"
	PhotoDeleted = "PhotoDeleted"
)

func (c Config) PublishPhotoSaved(ctx context.Context, userID int64, socketID string) error {
	return c.publish(ctx, userID, socketID, PhotoSaved)
}

func (c Config) PublishPhotoDeleted(ctx context.Context, userID int64, socketID string) error {
	return c.publish(ctx, userID, socketID, PhotoDeleted)
}

func (c Config) publish(ctx context.Context, userID int64, socketID, name string) error {
	if c.client == nil {
		return nil
	}
	if userID < 1 {
		return ErrForbidden
	}
	// A malformed optional exclusion must never block a valid stored photo.
	if !socketPattern.MatchString(socketID) {
		socketID = ""
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var exclusion *string
	if socketID != "" {
		exclusion = &socketID
	}
	_, err := c.client.TriggerWithParams(ctx, fmt.Sprintf("private-users.%d.photos", userID), name, map[string]any{}, sdk.TriggerParams{SocketID: exclusion})
	return err
}
