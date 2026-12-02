"""Runs the destructive rehearsal ONLY on temporary SQLite and local photo fixtures."""
import hashlib
import json
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "scripts/demo_incident.py"


class IncidentTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.app = self.root / "app"
        self.photos = self.app / "storage/app/private"
        self.photos.mkdir(parents=True)
        self.database = self.app / "storage/app/database.sqlite"
        with sqlite3.connect(self.database) as db:
            db.executescript("""
                CREATE TABLE users(id INTEGER PRIMARY KEY,email TEXT,password TEXT);
                INSERT INTO users VALUES(7,'yo@jorgeglz.io','test-hash');
                CREATE TABLE jars(id INTEGER PRIMARY KEY,name TEXT);
                INSERT INTO jars VALUES(3,'cookies');
                CREATE TABLE jar_images(id INTEGER PRIMARY KEY,jar_id INTEGER,user_id INTEGER,path TEXT,disk TEXT);
                INSERT INTO jar_images VALUES(9,3,7,'jars/cookies/7/a.png','local');
            """)
        image = self.photos / "jars/cookies/7/a.png"
        image.parent.mkdir(parents=True)
        image.write_bytes(b"isolated fixture")
        (self.photos / "unrelated.txt").write_text("keep")
        self.env = self.root / "app.env"
        self.env.write_text(f'DB_CONNECTION=sqlite\nDATABASE_URL="sqlite://{self.database}?mode=rwc"\nFILESYSTEM_DISK=local\n')
        self.manifests = self.root / "manifests"
        self.manifests.mkdir()
        self.manifest = self.manifests / "before.json"
        self.scope = self.root / "scope.json"
        self.settings = dict(enabled=True, exclusive_demo=True, app_base=str(self.app), app_env=str(self.env),
                             database=str(self.database), photo_root=str(self.photos), manifest_root=str(self.manifests))
        self.scope.write_text(json.dumps(self.settings))
        self.recovery = self.root / "recovery"
        self.recovery.mkdir()
        with sqlite3.connect(self.database) as source, sqlite3.connect(self.recovery / "database.sqlite") as target:
            source.backup(target)
        shutil.copytree(self.photos, self.recovery / "photos")

    def run_script(self, action, *args, ok=True):
        result = subprocess.run(["python3", str(SCRIPT), action, "--scope", str(self.scope),
                                 "--manifest", str(self.manifest), *args], capture_output=True, text=True)
        self.assertEqual(result.returncode == 0, ok, result.stdout + result.stderr)
        return result

    def wipe(self, **kwargs):
        return self.run_script("wipe", "--app-stopped", "--recovery-dir", str(self.recovery),
                               "--confirm", f"wipe:{self.database}:1", **kwargs)

    def test_wipe_preserves_recovery_account_and_unrelated_files_then_verifies_restoration(self):
        self.run_script("plan")
        backup_hash = hashlib.sha256((self.recovery / "database.sqlite").read_bytes()).hexdigest()
        self.wipe()
        with sqlite3.connect(self.database) as db:
            self.assertEqual(db.execute("SELECT count(*) FROM jar_images").fetchone()[0], 0)
            self.assertEqual(db.execute("SELECT email,password FROM users").fetchone(), ("yo@jorgeglz.io", "test-hash"))
            self.assertEqual(db.execute("SELECT count(*) FROM jars").fetchone()[0], 1)
        self.assertTrue((self.photos / "unrelated.txt").exists())
        self.assertFalse((self.photos / "jars/cookies/7/a.png").exists())
        self.assertEqual(hashlib.sha256((self.recovery / "database.sqlite").read_bytes()).hexdigest(), backup_hash)
        shutil.copyfile(self.recovery / "database.sqlite", self.database)
        shutil.copytree(self.recovery / "photos", self.photos, dirs_exist_ok=True)
        self.run_script("verify")
        (self.photos / "jars/cookies/7/a.png").write_bytes(b"corruption")
        self.run_script("verify", ok=False)

    def test_requires_matching_recovery_and_scope_and_confirmation(self):
        self.run_script("plan")
        self.run_script("wipe", ok=False)
        self.run_script("wipe", "--app-stopped", "--recovery-dir", str(self.recovery), "--confirm", "wrong", ok=False)
        (self.recovery / "photos/jars/cookies/7/a.png").write_bytes(b"wrong backup")
        self.wipe(ok=False)
        self.assertTrue((self.photos / "jars/cookies/7/a.png").exists())
        self.settings["exclusive_demo"] = False
        self.scope.write_text(json.dumps(self.settings))
        self.wipe(ok=False)

    def test_refuses_out_of_scope_and_symlink_files_before_deleting(self):
        self.run_script("plan")
        photo = self.photos / "jars/cookies/7/a.png"
        photo.unlink()
        photo.symlink_to(self.recovery / "photos/jars/cookies/7/a.png")
        self.wipe(ok=False)
        photo.unlink()
        with sqlite3.connect(self.database) as db:
            db.execute("UPDATE jar_images SET path='../outside.png'")
        self.wipe(ok=False)


if __name__ == "__main__":
    unittest.main()
