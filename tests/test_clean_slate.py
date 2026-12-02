"""Exercise the manual command only in an isolated, disposable application tree."""
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "bin/cookie-jar-clean-slate"


class CleanSlateTest(unittest.TestCase):
    def test_clears_all_cookies_repeatedly_without_erasing_login_or_other_data(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            app = root / "app"
            (app / "bin").mkdir(parents=True)
            storage = app / "storage"
            photos = storage / "app/private/jars/cookies"
            photos.mkdir(parents=True)
            (photos / "unreferenced.jpg").write_bytes(b"unreferenced upload")
            (photos / ".hidden.jpg").write_bytes(b"hidden upload")
            (photos / "7").mkdir()
            (photos / "7/photo.jpg").write_bytes(b"referenced upload")
            other = storage / "app/private/other.txt"
            other.write_bytes(b"not a cookie")
            config = app / ".env"
            config.write_text("APP_KEY=fixture-key\n")
            backup = root / "backup.sqlite"
            backup.write_bytes(b"untouched backup")
            database = storage / "app/database.sqlite"
            with sqlite3.connect(database) as db:
                db.executescript("""
                    CREATE TABLE users(id INTEGER PRIMARY KEY,email TEXT,password TEXT);
                    INSERT INTO users VALUES(7,'demo@example.test','existing-hash');
                    CREATE TABLE rust_sessions(id TEXT PRIMARY KEY,payload TEXT);
                    INSERT INTO rust_sessions VALUES('existing-session','keep-session');
                    CREATE TABLE migrations(id INTEGER PRIMARY KEY,migration TEXT);
                    INSERT INTO migrations VALUES(1,'existing-schema');
                    CREATE TABLE jars(id INTEGER PRIMARY KEY,name TEXT);
                    INSERT INTO jars VALUES(3,'cookies'),(8,'second-jar');
                    CREATE TABLE jar_images(id INTEGER PRIMARY KEY,jar_id INTEGER,user_id INTEGER,path TEXT);
                    INSERT INTO jar_images VALUES(9,3,7,'jars/cookies/7/photo.jpg'),
                                                 (12,8,NULL,'missing-file.jpg');
                """)
            command = app / "bin/cookie-jar-clean-slate"
            shutil.copyfile(SCRIPT, command)
            command.chmod(0o755)
            # Replace only systemd: SQLite and file deletion use the real commands.
            tools = root / "tools"
            tools.mkdir()
            systemctl = tools / "systemctl"
            systemctl.write_text("#!/bin/sh\nexit 0\n")
            systemctl.chmod(0o755)
            link = tools / "cookie-jar-clean-slate"
            link.symlink_to(command)
            env = {**os.environ, "PATH": f"{tools}:{os.environ['PATH']}"}
            for _ in range(2):
                result = subprocess.run([str(link)], cwd=root, env=env, capture_output=True, text=True)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                with sqlite3.connect(database) as db:
                    self.assertEqual(db.execute("SELECT count(*) FROM jar_images").fetchone(), (0,))
                    self.assertEqual(db.execute("SELECT count(*) FROM jars").fetchone(), (0,))
                    self.assertEqual(db.execute("SELECT * FROM users").fetchall(), [(7, "demo@example.test", "existing-hash")])
                    self.assertEqual(db.execute("SELECT * FROM rust_sessions").fetchall(), [("existing-session", "keep-session")])
                    self.assertEqual(db.execute("SELECT * FROM migrations").fetchall(), [(1, "existing-schema")])
                    self.assertEqual(db.execute("PRAGMA integrity_check").fetchone(), ("ok",))
                self.assertFalse(photos.exists())
                self.assertEqual(other.read_bytes(), b"not a cookie")
                self.assertEqual(config.read_text(), "APP_KEY=fixture-key\n")
                self.assertEqual(backup.read_bytes(), b"untouched backup")


if __name__ == "__main__":
    unittest.main()
