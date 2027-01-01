package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncidentRehearsal(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	storage := filepath.Join(app, "storage/app")
	photos := filepath.Join(storage, "private")
	database := filepath.Join(storage, "database.sqlite")
	backup := filepath.Join(root, "recovery")
	backupDB := filepath.Join(backup, "database.sqlite")
	const key = "jars/cookies/7/a.png"
	image := filepath.Join(photos, key)
	saved := filepath.Join(backup, "photos", key)
	env := filepath.Join(root, "app.env")
	config := filepath.Join(root, "scope.json")
	plan := filepath.Join(root, "before.json")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		check(os.MkdirAll(filepath.Dir(path), 0700))
		check(os.WriteFile(path, []byte(data), 0600))
	}
	read := func(path string) string { t.Helper(); data, err := os.ReadFile(path); check(err); return string(data) }
	write(image, "isolated fixture")
	write(saved, read(image))
	write(filepath.Join(photos, "unrelated.txt"), "keep")
	write(env, "DB_CONNECTION=sqlite\nDATABASE_URL=\"sqlite://"+database+"?mode=rwc\"\nFILESYSTEM_DISK=local\n")
	data, err := json.Marshal(map[string]any{"enabled": true, "exclusive_demo": true, "app_base": app, "database": database, "app_env": env, "photo_root": photos, "manifest_root": root})
	check(err)
	write(config, string(data))
	db, err := sql.Open("sqlite", database)
	check(err)
	_, err = db.Exec(`CREATE TABLE users(id INTEGER PRIMARY KEY,email TEXT,password TEXT);
 INSERT INTO users VALUES(7,'yo@jorgeglz.io','test-hash');
 CREATE TABLE jars(id INTEGER PRIMARY KEY,name TEXT);
 INSERT INTO jars VALUES(3,'cookies');
 CREATE TABLE jar_images(id INTEGER PRIMARY KEY,jar_id INTEGER,user_id INTEGER,path TEXT,disk TEXT);
 INSERT INTO jar_images VALUES(9,3,7,'jars/cookies/7/a.png','local');`)
	check(err)
	check(db.Close())
	original := read(database)
	write(backupDB, original)
	invoke := func(ok bool, action string, extra ...string) {
		t.Helper()
		err := run(append([]string{action, "--scope", config, "--manifest", plan}, extra...))
		if (err == nil) != ok {
			t.Fatalf("%s: expected success=%t, got %v", action, ok, err)
		}
	}
	wipe := func(ok bool) {
		t.Helper()
		invoke(ok, "wipe", "--app-stopped", "--recovery-dir", backup, "--confirm", "wipe:"+database+":1")
	}
	invoke(true, "plan")
	invoke(false, "plan")
	if contents := read(plan); strings.Contains(contents, "test-hash") || !strings.Contains(contents, "3897a340c84914f9ecbcfddc671a5c39fd335972d7f1a6253ac0c1b6ab7b251f") {
		t.Fatal("expected the legacy account fingerprint only")
	}
	invoke(false, "wipe", "--recovery-dir", backup, "--confirm", "wipe:"+database+":1")
	invoke(false, "wipe", "--app-stopped", "--recovery-dir", backup, "--confirm", "wrong")
	write(saved, "wrong backup")
	wipe(false)
	write(saved, read(image))
	write(config, strings.Replace(string(data), `"exclusive_demo":true`, `"exclusive_demo":false`, 1))
	wipe(false)
	write(config, string(data))
	check(os.Remove(image))
	check(os.Symlink(saved, image))
	wipe(false)
	check(os.Remove(image))
	write(image, read(saved))
	db, err = sql.Open("sqlite", database)
	check(err)
	_, err = db.Exec(`UPDATE jar_images SET path='../outside.png'`)
	check(err)
	check(db.Close())
	invoke(false, "plan", "--manifest", filepath.Join(root, "unsafe.json"))
	write(database, original)
	wipe(true)
	if _, err := os.Lstat(image); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("photo not removed")
	}
	if read(backupDB) != original || read(saved) != "isolated fixture" || read(filepath.Join(photos, "unrelated.txt")) != "keep" {
		t.Fatal("backup or unrelated data changed")
	}
	db, err = sql.Open("sqlite", database)
	check(err)
	var valid bool
	check(db.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM jar_images) AND EXISTS(SELECT 1 FROM users WHERE id=7 AND email='yo@jorgeglz.io' AND password='test-hash') AND EXISTS(SELECT 1 FROM jars WHERE id=3 AND name='cookies')`).Scan(&valid))
	check(db.Close())
	if !valid {
		t.Fatal("unexpected remaining records")
	}
	write(database, read(backupDB))
	write(image, read(saved))
	invoke(true, "verify")
	wipe(false)
	write(image, "corruption")
	invoke(false, "verify")
}
