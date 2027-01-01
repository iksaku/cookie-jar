//go:build releasecheck

package operations_test

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestExtractedRelease(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	release := filepath.Join(root, "release")
	storage := filepath.Join(root, "shared/storage")
	env := filepath.Join(root, "shared/app.env")
	check(os.Mkdir(release, 0700))
	check(os.MkdirAll(filepath.Join(storage, "app/private"), 0700))
	check(exec.Command("tar", "-xzf", "../../target/cookie-jar-linux-amd64.tar.gz", "-C", release).Run())
	writeFile(t, env, readFile(t, filepath.Join(release, ".env.example")), 0600)
	symlink(t, env, filepath.Join(release, ".env"))
	symlink(t, storage, filepath.Join(release, "storage"))

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	check(err)
	defer listener.Close()
	base := "http://" + listener.Addr().String()
	port := listener.Addr().(*net.TCPAddr).Port
	key := make([]byte, 32)
	rand.Read(key)
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), filepath.Join(release, "cookie-jar"), args...)
		cmd.Dir = release
		cmd.Env = []string{"PATH=/usr/bin:/bin", "APP_BASE_PATH=" + release, "APP_URL=" + base, fmt.Sprintf("SERVER_PORT=%d", port), "APP_KEY=base64:" + base64.StdEncoding.EncodeToString(key)}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd
	}
	check(command("go:migrate", "--force").Run())
	password := rand.Text()
	provision := command("demo:user")
	provision.Env = append(provision.Env, "DEMO_PASSWORD="+password)
	check(provision.Run())
	check(command("demo:user").Run())
	server := command("serve")
	check(listener.Close())
	check(server.Start())
	defer func() { server.Process.Kill(); server.Wait() }()
	jar, err := cookiejar.New(nil)
	check(err)
	client := http.Client{Jar: jar, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := client.Get(base + "/up")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatalf("health: %s", resp.Status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	request := func(method, path, contentType string, body io.Reader) string {
		t.Helper()
		req, err := http.NewRequest(method, base+path, body)
		check(err)
		if method != "GET" {
			for _, cookie := range jar.Cookies(req.URL) {
				if cookie.Name == "XSRF-TOKEN" {
					token, err := url.PathUnescape(cookie.Value)
					check(err)
					req.Header.Set("X-XSRF-TOKEN", token)
				}
			}
			if req.Header.Get("X-XSRF-TOKEN") == "" {
				t.Fatal("missing CSRF token")
			}
			if contentType != "" {
				req.Header.Set("Content-Type", contentType)
			}
			if path != "/login" {
				req.Header.Set("Accept", "application/json")
			}
		}
		resp, err := client.Do(req)
		check(err)
		defer resp.Body.Close()
		if method == "POST" && path == "/login" {
			location, err := resp.Location()
			check(err)
			if location.Path != "/dashboard" || resp.StatusCode/100 != 3 {
				t.Fatal("login did not redirect to dashboard")
			}
		} else if resp.StatusCode != 200 {
			t.Fatalf("%s %s: %s", method, path, resp.Status)
		}
		data, err := io.ReadAll(resp.Body)
		check(err)
		return string(data)
	}
	login := request("GET", "/login", "", nil)
	var manifest map[string]struct {
		File string
		CSS  []string
	}
	build := filepath.Join(release, "public/build")
	check(json.Unmarshal([]byte(readFile(t, filepath.Join(build, "manifest.json"))), &manifest))
	entry := manifest["resources/js/app.js"]
	if !strings.Contains(login, "data-server-rendered") || !strings.Contains(login, entry.File) {
		t.Fatal("missing SSR or script entry")
	}
	for _, asset := range append([]string{entry.File}, entry.CSS...) {
		if !strings.HasPrefix(asset, "assets/") || filepath.Clean(asset) != asset {
			t.Fatal("invalid asset path")
		}
		checkFile(t, filepath.Join(build, asset), request("GET", "/build/"+asset, "", nil))
	}
	form := url.Values{"email": {"yo@jorgeglz.io"}, "password": {password}}
	request("POST", "/login", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if !strings.Contains(request("GET", "/dashboard", "", nil), "Jorge") {
		t.Fatal("missing demo account")
	}
	fixture := readFile(t, "../fixtures/cookie.png")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("photo", "cookie.png")
	check(err)
	_, err = io.WriteString(part, fixture)
	check(err)
	check(writer.Close())
	var uploaded, deleted struct{ ID int64 }
	check(json.Unmarshal([]byte(request("POST", "/photos", writer.FormDataContentType(), &body)), &uploaded))
	path := fmt.Sprintf("/photos/%d", uploaded.ID)
	if uploaded.ID <= 0 || request("GET", path, "", nil) != fixture {
		t.Fatal("download differs from upload")
	}
	check(json.Unmarshal([]byte(request("DELETE", path, "", nil)), &deleted))
	if deleted != uploaded {
		t.Fatal("deleted different photo")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(storage, "app/database.sqlite")+"?mode=ro")
	check(err)
	defer db.Close()
	var count int
	check(db.QueryRow("SELECT count(*) FROM jar_images").Scan(&count))
	if count != 0 {
		t.Fatal("photo row remains")
	}
	check(filepath.WalkDir(filepath.Join(storage, "app/private"), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			return fmt.Errorf("unexpected file: %s", path)
		}
		return err
	}))
}
