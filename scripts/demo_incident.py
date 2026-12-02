#!/usr/bin/env python3
"""Opt-in incident rehearsal. Only deletes manifest-listed photo rows and files."""
import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import shlex
import sqlite3
import sys
from urllib.parse import unquote


def require(condition, message):
    if not condition:
        raise ValueError(message)


def absolute(value):
    path = Path(value)
    require(path.is_absolute(), "All scope paths must be absolute")
    return path.resolve()


def load_scope(filename):
    scope = json.loads(Path(filename).read_text())
    require(scope.get("enabled") is True and scope.get("exclusive_demo") is True,
            "Scope must explicitly enable this exclusive demo")
    for key in ("app_base", "app_env", "database", "photo_root", "manifest_root"):
        scope[key] = absolute(scope[key])
    require(scope["database"].is_file(), "Demo database must already exist")
    storage = (scope["app_base"] / "storage").resolve()
    require(scope["database"] == storage / "app/database.sqlite", "Unexpected database path")
    require(scope["photo_root"] == storage / "app/private", "Unexpected private photo directory")
    require(scope["photo_root"].is_dir(), "Photo directory must already exist")
    require(not scope["manifest_root"].is_relative_to(storage), "Manifests must live outside storage")
    # Read only the non-secret settings we need. Never source an arbitrary env file as shell code.
    settings = {}
    for line in scope["app_env"].read_text().splitlines():
        key, sep, raw = line.partition("=")
        if sep and key.strip() in ("DATABASE_URL", "FILESYSTEM_DISK", "DB_CONNECTION"):
            words = shlex.split(raw, comments=True)
            require(len(words) == 1, "Use literal env values without interpolation")
            settings[key.strip()] = words[0]
    require(settings.get("DB_CONNECTION") == "sqlite" and settings.get("FILESYSTEM_DISK") == "local",
            "App must explicitly use SQLite and local storage")
    url = settings.get("DATABASE_URL", "")
    require(url.startswith("sqlite://"), "Expected sqlite:// DATABASE_URL")
    database = Path(unquote(url.removeprefix("sqlite://").split("?", 1)[0]))
    if not database.is_absolute():
        database = scope["app_base"] / database
    require(database.resolve() == scope["database"], "App DATABASE_URL differs from the scoped database")
    return scope


def photo_file(root, key):
    parts = PurePosixPath(key)
    require(not parts.is_absolute() and parts.as_posix() == key and ".." not in parts.parts,
            "Unsafe photo key")
    path = root
    for part in parts.parts:
        path = path / part
        require(not path.is_symlink(), "Symlinks inside the photo tree are forbidden")
    require(path.resolve().is_relative_to(root.resolve()) and path.is_file(), "Photo missing or outside scope")
    return path


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def connect(path, writable=False):
    connection = sqlite3.connect(path.as_uri() + ("?mode=rw" if writable else "?mode=ro"), uri=True)
    connection.row_factory = sqlite3.Row
    connection.execute("PRAGMA foreign_keys=ON")
    return connection


def snapshot(connection, photos):
    require(connection.execute("PRAGMA integrity_check").fetchone()[0] == "ok", "SQLite integrity check failed")
    users = [dict(row) for row in connection.execute("SELECT * FROM users ORDER BY id")]
    require(len(users) == 1 and users[0]["email"] == "yo@jorgeglz.io", "Expected only the presentation account")
    prefix = f'jars/cookies/{users[0]["id"]}/'
    jars = [dict(row) for row in connection.execute("SELECT * FROM jars ORDER BY id")]
    require(all(jar["name"] == "cookies" for jar in jars), "Non-demo jar found")
    rows = [dict(row) for row in connection.execute("SELECT * FROM jar_images ORDER BY id")]
    keys = set()
    for row in rows:
        require(row["user_id"] == users[0]["id"] and row["disk"] == "local" and row["path"].startswith(prefix),
                "Photo is not owned by the demo or lies outside its prefix")
        require(row["path"] not in keys, "Duplicate photo path")
        keys.add(row["path"])
        row["sha256"] = digest(photo_file(photos, row["path"]))
    # Preserve account identity without exporting password hashes into the manifest.
    return {"account_sha256": hashlib.sha256(json.dumps(users, sort_keys=True).encode()).hexdigest(),
            "jars": jars, "photos": rows}


def identity(scope):
    return {key: str(scope[key]) for key in ("database", "photo_root")}


def load_manifest(scope, filename):
    path = absolute(filename)
    require(path.parent == scope["manifest_root"], "Manifest must be directly inside manifest_root")
    manifest = json.loads(path.read_text())
    require(manifest["target"] == identity(scope), "Manifest target differs from configured scope")
    return path, manifest


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("plan", "wipe", "verify"))
    parser.add_argument("--scope", required=True)
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--recovery-dir", help="Extracted Snapshooter backup containing database.sqlite and photos/")
    parser.add_argument("--confirm", help="Exact string printed by plan")
    parser.add_argument("--app-stopped", action="store_true")
    args = parser.parse_args()
    scope = load_scope(args.scope)
    path = absolute(args.manifest)
    require(path.parent == scope["manifest_root"], "Manifest must be directly inside manifest_root")
    require(scope["manifest_root"].is_dir(), "Create manifest_root outside the dataset first")
    print(json.dumps(identity(scope), indent=2))
    with connect(scope["database"], writable=args.action == "wipe") as db:
        db.execute("BEGIN EXCLUSIVE" if args.action == "wipe" else "BEGIN")
        current = snapshot(db, scope["photo_root"])
        if args.action == "plan":
            require(current["photos"], "No demo photos to wipe")
            manifest = {"target": identity(scope), "snapshot": current}
            # Exclusive creation prevents replacing the incident record or a recovery file.
            with open(path, "x", opener=lambda p, flags: os.open(p, flags, 0o600)) as stream:
                json.dump(manifest, stream, indent=2)
                stream.flush()
                os.fsync(stream.fileno())
            print(f'Manifest saved. Photos: {len(current["photos"])}. No data deleted.')
            print(f'Confirmation: wipe:{scope["database"]}:{len(current["photos"])}')
            return
        path, manifest = load_manifest(scope, path)
        require(current == manifest["snapshot"], "Active records/files differ from manifest; stop and investigate")
        if args.action == "verify":
            print("Restoration verified: photo rows, IDs, file hashes, jars and account match manifest.")
            return
        require(args.app_stopped, "Stop the app and pass --app-stopped")
        require(args.confirm == f'wipe:{scope["database"]}:{len(current["photos"])}', "Wrong confirmation target")
        require(args.recovery_dir, "A readable, extracted recovery backup is required")
        recovery = absolute(args.recovery_dir)
        require(not recovery.is_relative_to((scope["app_base"] / "storage").resolve()), "Recovery must be outside storage")
        require(not (recovery / "database.sqlite").samefile(scope["database"]), "Recovery cannot be the active database")
        require(not (recovery / "photos").is_symlink(), "Recovery photos cannot point at active photos")
        with connect(recovery / "database.sqlite") as backup:
            require(snapshot(backup, recovery / "photos") == current, "Recovery backup does not match current demo")
        # Journal lives alongside the manifest, outside active photos and the backup.
        journal = path.with_suffix(path.suffix + ".incident")
        with open(journal, "x", opener=lambda p, flags: os.open(p, flags, 0o600)) as stream:
            stream.write(f"Recovery checked: {recovery}\nManifest SHA256: {digest(path)}\n")
            stream.flush()
            os.fsync(stream.fileno())
        for row in current["photos"]:
            photo_file(scope["photo_root"], row["path"]).unlink()
            db.execute("DELETE FROM jar_images WHERE id = ?", (row["id"],))
        db.commit()
        print(f'Wiped {len(current["photos"])} demo photos. Account, jars, config and backups preserved.')
        print("If interrupted, do not retry blindly: inspect manifest/journal and restore both datasets.")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, sqlite3.Error, KeyError) as error:
        print(f"Refused/failed: {error}", file=sys.stderr)
        sys.exit(1)
