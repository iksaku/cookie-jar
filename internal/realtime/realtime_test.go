package realtime_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"app/internal/realtime"
	"go.laravel.com/config"
)

func settings(host string) *config.Env {
	return config.NewEnv(map[string]string{
		"BROADCAST_CONNECTION": "sockudo", "SOCKUDO_APP_ID": "trial", "SOCKUDO_APP_KEY": "trial-key", "SOCKUDO_APP_SECRET": "test-only-secret",
		"SOCKUDO_HOST": host, "SOCKUDO_PORT": "8080", "SOCKUDO_PUBLIC_HOST": "gallery.example.test", "SOCKUDO_PUBLIC_PORT": "443", "SOCKUDO_PUBLIC_TLS": "true",
	})
}

func TestOwnerAuthorizationAndEmptyExcludedEvent(t *testing.T) {
	events := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var published map[string]any
		if err := json.Unmarshal(data, &published); err != nil {
			t.Error(err)
		}
		events <- published
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	cfg, err := realtime.FromEnv(settings(strings.TrimPrefix(server.URL, "http://")))
	if err != nil {
		t.Fatal(err)
	}
	public, _ := json.Marshal(cfg.Public())
	if strings.Contains(string(public), "secret") || strings.Contains(string(public), server.URL) {
		t.Fatal("private publisher configuration leaked")
	}
	out, err := cfg.Authorize(context.Background(), 7, "123.456", "private-users.7.photos")
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("test-only-secret"))
	_, _ = mac.Write([]byte("123.456:private-users.7.photos"))
	if got := out.(map[string]any)["auth"]; got != "trial-key:"+hex.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("invalid owner signature: %v", got)
	}
	for _, channel := range []string{"private-users.8.photos", "users.7.photos", "private-users.07.photos", "private-users.7.photos\n"} {
		if _, err := cfg.Authorize(context.Background(), 7, "123.456", channel); !errors.Is(err, realtime.ErrForbidden) {
			t.Errorf("authorized %q", channel)
		}
	}
	if _, err := cfg.Authorize(context.Background(), 7, "bad", "private-users.7.photos"); !errors.Is(err, realtime.ErrForbidden) {
		t.Fatal("invalid socket authorized")
	}
	for name, publish := range map[string]func(context.Context, int64, string) error{
		"PhotoSaved": cfg.PublishPhotoSaved, "PhotoDeleted": cfg.PublishPhotoDeleted,
	} {
		if err := publish(t.Context(), 7, "123.456"); err != nil {
			t.Fatal(err)
		}
		published := <-events
		if published["name"] != name || published["socket_id"] != "123.456" || published["data"] != "{}" {
			t.Fatalf("unexpected event: %#v", published)
		}
		channels := published["channels"].([]any)
		if len(channels) != 1 || channels[0] != "private-users.7.photos" {
			t.Fatalf("unexpected audience: %v", channels)
		}
	}
	if err := cfg.PublishPhotoDeleted(t.Context(), 7, "malformed"); err != nil {
		t.Fatal(err)
	}
	if event := <-events; event["socket_id"] != nil {
		t.Fatalf("invalid socket excluded: %v", event)
	}
}

func TestPublisherDeadlineAndDisabledMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	cfg, err := realtime.FromEnv(settings(u.Host))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = cfg.PublishPhotoDeleted(context.Background(), 7, "")
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("unbounded publisher: %v %s", err, time.Since(start))
	}
	disabled, err := realtime.FromEnv(config.NewEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if disabled.Public() != nil || disabled.PublishPhotoSaved(t.Context(), 7, "") != nil || disabled.PublishPhotoDeleted(t.Context(), 7, "") != nil {
		t.Fatal("disabled adapter active")
	}
	if _, err := disabled.Authorize(context.Background(), 7, "1.2", "private-users.7.photos"); !errors.Is(err, realtime.ErrForbidden) {
		t.Fatal("disabled auth allowed")
	}
}
