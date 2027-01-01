// Command demo_incident rehearses photo loss on an explicitly scoped demo only.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unicode/utf16"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

type target struct {
	Database string `json:"database"`
	Photos   string `json:"photo_root"`
}
type scope struct {
	target
	Enabled   bool   `json:"enabled"`
	Exclusive bool   `json:"exclusive_demo"`
	Base      string `json:"app_base"`
	Env       string `json:"app_env"`
	Manifests string `json:"manifest_root"`
}
type row map[string]any
type snapshot struct {
	Account string `json:"account_sha256"`
	Jars    []row  `json:"jars"`
	Photos  []row  `json:"photos"`
}
type manifest struct {
	Target   target   `json:"target"`
	Snapshot snapshot `json:"snapshot"`
}

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "Refused/failed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || (args[0] != "plan" && args[0] != "verify" && args[0] != "wipe") {
		return errors.New("expected plan, verify or wipe")
	}
	action := args[0]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	config := flags.String("scope", "", "exclusive demo scope JSON")
	name := flags.String("manifest", "", "absolute manifest path")
	recovery := flags.String("recovery-dir", "", "extracted backup with database.sqlite and photos/")
	confirm := flags.String("confirm", "", "exact confirmation from plan")
	stopped := flags.Bool("app-stopped", false, "confirm the application has stopped")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	s, err := loadScope(*config)
	if err != nil {
		return err
	}
	if flags.NArg() != 0 || !filepath.IsAbs(*name) || filepath.Join(s.Manifests, filepath.Base(*name)) != *name {
		return errors.New("expected manifest directly inside manifest_root")
	}
	fmt.Printf("Database: %s\nPhotos: %s\n", s.Database, s.Photos)
	ctx := context.Background()
	db, err := open(ctx, s.Database, action == "wipe")
	if err != nil {
		return err
	}
	defer db.Close()
	defer db.ExecContext(ctx, "ROLLBACK")
	current, err := inspect(ctx, db, s.Photos)
	if err != nil {
		return err
	}
	count := len(current.Photos)
	if count == 0 {
		return errors.New("no demo photos")
	}
	confirmation := fmt.Sprintf("wipe:%s:%d", s.Database, count)
	record := manifest{s.target, current}
	if action == "plan" {
		data, err := json.MarshalIndent(record, "", "  ")
		if err != nil {
			return err
		}
		if err := create(*name, data); err != nil {
			return err
		}
		fmt.Printf("Manifest saved. No data deleted.\nConfirmation: %s\n", confirmation)
		return nil
	}
	info, err := os.Lstat(*name)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("expected a regular manifest file")
	}
	data, err := os.ReadFile(*name)
	if err != nil {
		return err
	}
	var saved manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if !json.Valid(data) || decoder.Decode(&saved) != nil || !reflect.DeepEqual(saved, record) {
		return errors.New("target, records or files differ from manifest")
	}
	if action == "verify" {
		fmt.Println("Restoration verified: photos, jars and account match manifest.")
		return nil
	}
	if !*stopped || *confirm != confirmation {
		return errors.New("stop the app and pass --app-stopped and the exact confirmation")
	}
	dir, err := absolute(*recovery)
	if err != nil {
		return err
	}
	backupPath := filepath.Join(dir, "database.sqlite")
	backupInfo, err := os.Lstat(backupPath)
	if err != nil {
		return err
	}
	active, err := os.Stat(s.Database)
	if err != nil {
		return err
	}
	photos := filepath.Join(dir, "photos")
	root, err := os.Lstat(photos)
	if err != nil || !root.IsDir() || !backupInfo.Mode().IsRegular() || os.SameFile(active, backupInfo) || inside(filepath.Dir(filepath.Dir(s.Database)), dir) {
		return errors.New("expected independent recovery database and photos outside storage")
	}
	backup, err := open(ctx, backupPath, false)
	if err != nil {
		return err
	}
	defer backup.Close()
	recovered, err := inspect(ctx, backup, photos)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(recovered, current) {
		return errors.New("backup differs from active demo")
	}
	journal := fmt.Sprintf("Recovery checked: %s\nManifest SHA256: %x\n", dir, sha256.Sum256(data))
	if err := create(*name+".incident", []byte(journal)); err != nil {
		return err
	}
	fmt.Println("If interrupted, inspect the journal and restore both datasets before retrying.")
	for _, photo := range current.Photos {
		path, err := photoPath(s.Photos, photo["path"].(string))
		if err != nil {
			return err
		}
		result, err := db.ExecContext(ctx, "DELETE FROM jar_images WHERE id = ?", photo["id"])
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.New("expected one photo row")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	fmt.Printf("Wiped %d demo photos.\n", count)
	return nil
}

func absolute(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("scope and recovery paths must be absolute")
	}
	return filepath.EvalSymlinks(path)
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err != nil || filepath.IsLocal(rel)
}

func loadScope(path string) (scope, error) {
	var s scope
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if jsonv2.Unmarshal(data, &s) != nil || !s.Enabled || !s.Exclusive {
		return s, errors.New("scope must explicitly enable an exclusive demo")
	}
	for _, p := range []*string{&s.Base, &s.Env, &s.Database, &s.Photos, &s.Manifests} {
		*p, err = absolute(*p)
		if err != nil {
			return s, err
		}
	}
	storage, err := absolute(filepath.Join(s.Base, "storage"))
	if err != nil {
		return s, err
	}
	if s.Database != filepath.Join(storage, "app/database.sqlite") || s.Photos != filepath.Join(storage, "app/private") || inside(storage, s.Manifests) {
		return s, errors.New("unexpected database, photo or manifest location")
	}
	env, err := godotenv.Read(s.Env)
	if err != nil {
		return s, errors.New("cannot read app environment")
	}
	raw, _, _ := strings.Cut(env["DATABASE_URL"], "?")
	raw, ok := strings.CutPrefix(raw, "sqlite://")
	if !ok || env["DB_CONNECTION"] != "sqlite" || env["FILESYSTEM_DISK"] != "local" || env["DB_WRITE_URL"] != "" || env["DB_READ_URL"] != "" {
		return s, errors.New("expected local storage and a single SQLite database")
	}
	db, err := url.PathUnescape(raw)
	if err != nil {
		return s, errors.New("invalid database URL")
	}
	if !filepath.IsAbs(db) {
		db = filepath.Join(s.Base, db)
	}
	if actual, err := absolute(db); err != nil || actual != s.Database {
		return s, errors.New("app database differs from scope")
	}
	return s, nil
}

func create(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func open(ctx context.Context, path string, writable bool) (*sql.Conn, error) {
	mode, begin := "ro", "BEGIN"
	if writable {
		mode, begin = "rw", "BEGIN EXCLUSIVE"
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode + "&_pragma=foreign_keys(1)&_texttotime=false"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, begin); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func inspect(ctx context.Context, db *sql.Conn, root string) (snapshot, error) {
	var snap snapshot
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return snap, errors.New("SQLite integrity check failed")
	}
	users, err := records(ctx, db, "SELECT * FROM users ORDER BY id")
	if err != nil {
		return snap, err
	}
	if len(users) != 1 || users[0]["email"] != "yo@jorgeglz.io" {
		return snap, errors.New("expected only the presentation account")
	}
	user, ok := users[0]["id"].(json.Number)
	if !ok {
		return snap, errors.New("invalid account id")
	}
	snap.Account, err = accountHash(users)
	if err != nil {
		return snap, err
	}
	snap.Jars, err = records(ctx, db, "SELECT * FROM jars ORDER BY id")
	if err != nil {
		return snap, err
	}
	for _, jar := range snap.Jars {
		if jar["name"] != "cookies" {
			return snap, errors.New("non-demo jar")
		}
	}
	snap.Photos, err = records(ctx, db, "SELECT * FROM jar_images ORDER BY id")
	if err != nil {
		return snap, err
	}
	seen := map[string]bool{}
	for _, photo := range snap.Photos {
		key, _ := photo["path"].(string)
		if photo["user_id"] != user || photo["disk"] != "local" || !strings.HasPrefix(key, "jars/cookies/"+user.String()+"/") || seen[key] {
			return snap, errors.New("duplicate or out-of-scope photo")
		}
		seen[key] = true
		path, err := photoPath(root, key)
		if err != nil {
			return snap, err
		}
		file, err := os.Open(path)
		if err != nil {
			return snap, err
		}
		h := sha256.New()
		_, err = io.Copy(h, file)
		file.Close()
		if err != nil {
			return snap, err
		}
		photo["sha256"] = fmt.Sprintf("%x", h.Sum(nil))
	}
	return snap, nil
}

func photoPath(root, key string) (string, error) {
	if !filepath.IsLocal(key) || filepath.Clean(key) != key {
		return "", errors.New("unsafe photo key")
	}
	path := root
	for part := range strings.SplitSeq(key, "/") {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 || (path == filepath.Join(root, key) && !info.Mode().IsRegular()) {
			return "", errors.New("unsafe photo file")
		}
	}
	return path, nil
}

func records(ctx context.Context, db *sql.Conn, query string) ([]row, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []row{}
	values := make([]any, len(names))
	dest := make([]any, len(names))
	for i := range values {
		dest[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		r := row{}
		for i, name := range names {
			switch v := values[i].(type) {
			case int64:
				r[name] = json.Number(fmt.Sprint(v))
			case nil, string:
				r[name] = v
			default:
				return nil, fmt.Errorf("unexpected type for %s", name)
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Existing manifests hash sorted ASCII JSON with spaces after commas and colons.
func accountHash(users []row) (string, error) {
	data, err := jsonv2.Marshal(users, jsonv2.Deterministic(true), jsontext.SpaceAfterColon(true), jsontext.SpaceAfterComma(true))
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, unit := range utf16.Encode([]rune(string(data))) {
		if unit < 127 {
			h.Write([]byte{byte(unit)})
		} else {
			fmt.Fprintf(h, `\u%04x`, unit)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
