package operations_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sockudoArchive(t *testing.T, binary string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "sockudo", Mode: 0755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(binary)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func sockudoInstaller(t *testing.T, archive, binary string) string {
	t.Helper()
	script := readFile(t, "../../deploy/install-sockudo")
	// Require the reviewed privilege check, paths and pinned checksums before running anything.
	replace := func(old, new string, count int) {
		t.Helper()
		if strings.Count(script, old) != count {
			t.Fatalf("installer changed: expected %d occurrences of %q", count, old)
		}
		script = strings.ReplaceAll(script, old, new)
	}
	replace("#!/usr/bin/env bash\n", "", 1)
	replace("export PATH=/usr/sbin:/usr/bin:/sbin:/bin\n", "", 1)
	replace("[[ $EUID == 0 && $# == 0 ]]", "[[ $# == 0 ]]", 1)
	replace("/usr/local/bin/sockudo", `"$LOCAL_BIN/sockudo"`, 1)
	replace("/usr/local/bin", `"$LOCAL_BIN"`, 1)
	replace("/usr/local/lib/sockudo", `"$ROOT/local/lib/sockudo"`, 4)
	replace("/etc/systemd/system/", `"$ROOT/units/"`, 1)
	replace("/usr/bin/env -i", "env -i", 1)
	replace("cf815ea065659b352f09532a8e4049cda19089202a8ff7ae996558d7d965e9e5", fmt.Sprintf("%x", sha256.Sum256([]byte(archive))), 1)
	replace("c2d1f34d26db614ca98047b36d88a81b17915991d1d2ef0963f6070503c86ac4", fmt.Sprintf("%x", sha256.Sum256([]byte(binary))), 1)
	guardScript(t, script)
	return script
}

func TestSockudoVerifiedRepeatInstallAndFailedUpgrade(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "local/bin")
	lib := filepath.Join(root, "local/lib/sockudo")
	units := filepath.Join(root, "units")
	const binary = "#!/bin/sh\nprintf 'sockudo 5.3.0\\n'\n"
	archive := sockudoArchive(t, binary)
	writeFile(t, filepath.Join(root, "release.tgz"), archive, 0600)
	writeFile(t, filepath.Join(root, "broken.tgz"), "corrupt download", 0600)
	writeFile(t, filepath.Join(root, "install-sockudo"), sockudoInstaller(t, archive, binary), 0600)
	const unit = "cookie-jar-sockudo.service"
	service := readFile(t, "../../deploy/"+unit)
	license := readFile(t, "../../deploy/sockudo.LICENSE")
	writeFile(t, filepath.Join(root, unit), service, 0644)
	writeFile(t, filepath.Join(root, "sockudo.LICENSE"), license, 0644)
	hostUnit := filepath.Join(units, "cookie-jar.service")
	writeFile(t, hostUnit, "existing host unit", 0644)

	tools := toolPath(t, root, "uname", "dirname", "readlink", "flock", "mktemp", "cp", "sha256sum", "tar", "gzip", "chmod", "grep", "mv", "ln", "rm", "env")
	stubs := map[string]string{
		"dpkg-query": `if [[ $3 != ${MISSING_PACKAGE:-} ]]; then printf installed; fi`,
		"apt-get":    `printf '%s\n' "$*" >> "$ROOT/apt.log"`,
		"getent":     `exit 0`,
		"runuser": `[[ $* == "-u www-data -g www-data -- env -i $ROOT/local/lib/sockudo/5.3.0/sockudo --version" ]]
shift 5
exec "$@"`,
		"install": `args=()
while (($#)); do
    case "$1" in
        -o|-g) shift 2;;
        *) args+=("$1"); shift;;
    esac
done
exec /usr/bin/install "${args[@]}"`,
		"curl": `[[ ${@: -2:1} == --output ]]
cp "${ARCHIVE:-release.tgz}" "${@: -1}"`,
		"ldd":       `if [[ ${MISSING_LIBRARY:-} == 1 ]]; then echo 'libssl.so.3 => not found'; else echo 'libc.so.6 => /lib/libc.so.6'; fi`,
		"systemctl": `[[ $* == daemon-reload ]]`,
	}
	for name, body := range stubs {
		writeFile(t, filepath.Join(tools, name), "#!/bin/bash\nset -eu\n"+body+"\n", 0755)
	}
	run := func(wantSuccess bool, overrides ...string) {
		t.Helper()
		cmd := exec.Command("/bin/bash", "install-sockudo")
		cmd.Dir = root
		cmd.Env = append([]string{"PATH=" + tools, "HOME=" + root, "ROOT=" + root, "LOCAL_BIN=" + bin}, overrides...)
		out, err := cmd.CombinedOutput()
		if err != nil && cmd.ProcessState == nil {
			t.Fatal(err)
		}
		if (err == nil) != wantSuccess || (!wantSuccess && cmd.ProcessState.ExitCode() != 1) {
			t.Fatalf("installer %v: want success=%t, got %v: %s", overrides, wantSuccess, err, out)
		}
	}
	active := filepath.Join(bin, "sockudo")
	version := filepath.Join(lib, "5.3.0")
	checkActive := func(dir string) {
		t.Helper()
		target, err := filepath.EvalSymlinks(active)
		if err != nil || target != filepath.Join(dir, "sockudo") {
			t.Fatalf("active link: got %q, want sockudo under %s: %v", target, dir, err)
		}
		checkFile(t, active, binary)
		info, err := os.Stat(active)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0755 {
			t.Errorf("active mode: %v, want 0755", info.Mode())
		}
		checkFile(t, filepath.Join(units, unit), service)
		checkFile(t, filepath.Join(dir, "LICENSE"), license)
		checkFile(t, hostUnit, "existing host unit")
	}
	for range 2 {
		run(true)
		checkActive(version)
	}
	aptLog := filepath.Join(root, "apt.log")
	checkAbsent(t, aptLog)
	run(true, "MISSING_PACKAGE=libssl3t64")
	checkFile(t, aptLog, "update\ninstall -y --no-install-recommends --no-remove --no-upgrade libssl3t64\n")

	old := filepath.Join(lib, "previous")
	if err := os.Rename(version, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(active); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(old, "sockudo"), active)
	for _, failure := range []string{"ARCHIVE=broken.tgz", "MISSING_LIBRARY=1"} {
		run(false, failure)
		checkActive(old)
		checkAbsent(t, version)
		entries, err := os.ReadDir(lib)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".install-") {
				t.Errorf("%s left staging directory %s", failure, entry.Name())
			}
		}
	}
	run(true)
	writeFile(t, filepath.Join(version, "sockudo"), binary+"# modified\n", 0755)
	run(false)
}
