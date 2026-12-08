"""Installer contract with real archives/checksums/files, no host installation."""
import hashlib
import io
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class SockudoInstallTest(unittest.TestCase):
    def test_verified_repeat_install_and_failures_preserve_active_version(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            tools = root / "tools"
            tools.mkdir()
            local = root / "local"
            units = root / "units"
            units.mkdir()
            binary = b'#!/bin/sh\nprintf "sockudo 5.3.0\\n"\n'
            archive = root / "release.tgz"
            with tarfile.open(archive, "w:gz") as tar:
                info = tarfile.TarInfo("sockudo")
                info.size = len(binary)
                info.mode = 0o755
                tar.addfile(info, io.BytesIO(binary))
            script = (ROOT / "deploy/install-sockudo").read_text()
            # Relocate privileged destinations and replace only privilege/network/host checks.
            script = script.replace('[[ $EUID == 0 && $# == 0 ]]', '[[ $# == 0 ]]')
            script = script.replace('/usr/local', str(local)).replace('/etc/systemd/system/', str(units) + '/')
            script = script.replace('export PATH=/usr/sbin:/usr/bin:/sbin:/bin', f'export PATH={tools}:/usr/sbin:/usr/bin:/sbin:/bin')
            script = script.replace('cf815ea065659b352f09532a8e4049cda19089202a8ff7ae996558d7d965e9e5', hashlib.sha256(archive.read_bytes()).hexdigest())
            script = script.replace('c2d1f34d26db614ca98047b36d88a81b17915991d1d2ef0963f6070503c86ac4', hashlib.sha256(binary).hexdigest())
            installer = root / "install-sockudo"
            installer.write_text(script)
            for name in ("cookie-jar-sockudo.service", "sockudo.LICENSE"):
                (root / name).write_bytes((ROOT / "deploy" / name).read_bytes())
            (units / "cookie-jar.service").write_text("existing host unit")
            stubs = {
                "dpkg-query": '#!/bin/sh\n[ "$3" = "${MISSING_PACKAGE:-}" ] || printf installed\n',
                "apt-get": '#!/bin/sh\nprintf "%s\\n" "$*" >> "$APT_LOG"\n',
                "getent": '#!/bin/sh\nexit 0\n',
                "runuser": '#!/bin/sh\nwhile [ "$1" != -- ]; do shift; done\nshift\nexec "$@"\n',
                "install": '#!/bin/bash\nargs=(); while (($#)); do case "$1" in -o|-g) shift 2;; *) args+=("$1"); shift;; esac; done\nexec /usr/bin/install "${args[@]}"\n',
                "curl": '#!/bin/sh\nwhile [ "$1" != --output ]; do shift; done\ncp "$ARCHIVE" "$2"\n',
                "ldd": '#!/bin/sh\nif [ "${MISSING_LIBRARY:-}" = 1 ]; then echo "libssl.so.3 => not found"; else echo "libc.so.6 => /lib/libc.so.6"; fi\n',
                "systemctl": '#!/bin/sh\n[ "$*" = daemon-reload ]\n',
            }
            for name, source in stubs.items():
                tool = tools / name
                tool.write_text(source)
                tool.chmod(0o755)
            apt_log = root / "apt.log"
            env = {**os.environ, "ARCHIVE": str(archive), "APT_LOG": str(apt_log)}

            def run(**overrides):
                return subprocess.run(["bash", str(installer)], env={**env, **overrides}, capture_output=True, text=True)

            active = local / "bin/sockudo"
            version = local / "lib/sockudo/5.3.0"
            for _ in range(2):
                result = run()
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(active.resolve(), version / "sockudo")
                self.assertEqual(active.read_bytes(), binary)
                self.assertEqual(active.stat().st_mode & 0o777, 0o755)
                self.assertEqual((units / "cookie-jar-sockudo.service").read_bytes(), (ROOT / "deploy/cookie-jar-sockudo.service").read_bytes())
                self.assertEqual((version / "LICENSE").read_bytes(), (ROOT / "deploy/sockudo.LICENSE").read_bytes())
                self.assertEqual((units / "cookie-jar.service").read_text(), "existing host unit")
            self.assertFalse(apt_log.exists())
            self.assertEqual(run(MISSING_PACKAGE="libssl3t64").returncode, 0)
            self.assertEqual(apt_log.read_text().splitlines(), [
                "update", "install -y --no-install-recommends --no-remove --no-upgrade libssl3t64",
            ])

            # Failed upgrade must not change the active link or installed units.
            old = local / "lib/sockudo/previous"
            version.rename(old)
            active.unlink()
            active.symlink_to(old / "sockudo")
            unit_before = (units / "cookie-jar.service").read_bytes()
            broken = root / "broken.tgz"
            broken.write_bytes(b"corrupt download")
            for overrides in ({"ARCHIVE": str(broken)}, {"MISSING_LIBRARY": "1"}):
                self.assertNotEqual(run(**overrides).returncode, 0)
                self.assertEqual(active.resolve(), old / "sockudo")
                self.assertFalse(version.exists())
                self.assertEqual((units / "cookie-jar.service").read_bytes(), unit_before)
                self.assertEqual(list((local / "lib/sockudo").glob(".install-*")), [])

            # Refuse a tampered cached binary rather than trusting its directory/version string.
            self.assertEqual(run().returncode, 0)
            (version / "sockudo").write_bytes(binary + b"# modified\n")
            self.assertNotEqual(run().returncode, 0)


if __name__ == "__main__":
    unittest.main()
