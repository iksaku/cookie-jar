package operations_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanSlateRepeatedlyClearsOnlyCookies(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	storage := filepath.Join(app, "storage/app")
	photos := filepath.Join(storage, "private/jars/cookies")
	writeFile(t, filepath.Join(photos, "unreferenced.jpg"), "unreferenced upload", 0644)
	writeFile(t, filepath.Join(photos, ".hidden.jpg"), "hidden upload", 0644)
	writeFile(t, filepath.Join(photos, "7/photo.jpg"), "referenced upload", 0644)
	preserved := map[string]string{
		filepath.Join(storage, "private/other.txt"): "not a cookie",
		filepath.Join(app, ".env"):                  "APP_KEY=fixture-key\n",
		filepath.Join(root, "backup.sqlite"):        "untouched backup",
	}
	for path, data := range preserved {
		writeFile(t, path, data, 0600)
	}
	database := filepath.Join(storage, "database.sqlite")
	sql := func(query string) string {
		t.Helper()
		cmd := exec.Command("/usr/bin/sqlite3", "-bail", database, query)
		cmd.Env = []string{"HOME=" + root}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("sqlite3: %v: %s", err, out)
		}
		return string(out)
	}
	sql(`
CREATE TABLE users(id INTEGER PRIMARY KEY,email TEXT,password TEXT);
INSERT INTO users VALUES(7,'demo@example.test','existing-hash');
CREATE TABLE rust_sessions(id TEXT PRIMARY KEY,payload TEXT);
INSERT INTO rust_sessions VALUES('existing-session','keep-session');
CREATE TABLE migrations(id INTEGER PRIMARY KEY,migration TEXT);
INSERT INTO migrations VALUES(1,'existing-schema');
CREATE TABLE jars(id INTEGER PRIMARY KEY,name TEXT);
INSERT INTO jars VALUES(3,'cookies'),(8,'second-jar');
CREATE TABLE jar_images(id INTEGER PRIMARY KEY,jar_id INTEGER,user_id INTEGER,path TEXT);
INSERT INTO jar_images VALUES(9,3,7,'jars/cookies/7/photo.jpg'),(12,8,NULL,'missing-file.jpg');`)

	const name = "cookie-jar-clean-slate"
	script := readFile(t, "../../bin/"+name)
	guardScript(t, strings.TrimPrefix(script, "#!/usr/bin/env bash\n"))
	command := filepath.Join(app, "bin", name)
	writeFile(t, command, script, 0755)
	tools := toolPath(t, root, "bash", "dirname", "readlink", "sqlite3", "rm")
	writeFile(t, filepath.Join(tools, "systemctl"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> services.log\n", 0755)
	link := filepath.Join(tools, name)
	symlink(t, command, link)
	for i := 1; i <= 2; i++ {
		cmd := exec.Command(link)
		cmd.Dir = root
		cmd.Env = []string{"PATH=" + tools, "HOME=" + root}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("clean slate %d: %v: %s", i, err, out)
		}
		checkFile(t, filepath.Join(root, "services.log"), strings.Repeat("stop cookie-jar\nstart cookie-jar\n", i))
		got := sql(`SELECT count(*) FROM jar_images;
SELECT count(*) FROM jars;
SELECT * FROM users;
SELECT * FROM rust_sessions;
SELECT * FROM migrations;
PRAGMA integrity_check;`)
		const want = `0
0
7|demo@example.test|existing-hash
existing-session|keep-session
1|existing-schema
ok
`
		if got != want {
			t.Fatalf("after clean slate %d: database rows %q, want %q", i, got, want)
		}
		checkAbsent(t, photos)
		for path, data := range preserved {
			checkFile(t, path, data)
		}
	}
}
