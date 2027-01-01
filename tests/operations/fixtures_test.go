package operations_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func checkFile(t *testing.T, path, want string) {
	t.Helper()
	if readFile(t, path) != want {
		t.Errorf("unexpected contents of %s", path)
	}
}

func checkAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected %s to be absent, Lstat error: %v", path, err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// Never fall back to the host PATH if a stub is missing or misspelled.
func toolPath(t *testing.T, root string, commands ...string) string {
	t.Helper()
	tools := filepath.Join(root, "tools")
	if strings.ContainsRune(tools, os.PathListSeparator) {
		t.Fatalf("temporary directory cannot be a single PATH entry: %s", tools)
	}
	if err := os.Mkdir(tools, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range commands {
		symlink(t, "/usr/bin/"+name, filepath.Join(tools, name))
	}
	return tools
}

func guardScript(t *testing.T, script string) {
	t.Helper()
	// Reject new literal absolute destinations, including paths outside /usr and /etc.
	absolute := regexp.MustCompile(`(?m)(^|[[:space:]=<>])["']?/[[:alnum:]_.-]+`)
	if path := absolute.FindString(strings.ReplaceAll(script, ">/dev/null", "")); path != "" {
		t.Fatalf("unrelocated absolute path in test script: %q", path)
	}
	for _, unsafe := range []string{"PATH=", "/usr/local", "/etc/", "/sbin/", "/bin/"} {
		if strings.Contains(script, unsafe) {
			t.Fatalf("unexpected host reference %q in test script", unsafe)
		}
	}
}
