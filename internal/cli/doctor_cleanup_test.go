package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorGlobalCleanupPreviewConfirmationAndUndo(t *testing.T) {
	lib, _, config := e2eFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "skills", "demo")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(lib, "demo"), path); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(lib, "demo")); err != nil {
		t.Fatal(err)
	}
	out := runCLI(t, config, "doctor", "--global", "--json")
	if !strings.Contains(out, "managed") || !strings.Contains(out, path) || !strings.Contains(out, "global") {
		t.Fatalf("diagnostics: %s", out)
	}
	if err := runCLIErr(t, config, "doctor", "--global", "--cleanup", path); err == nil {
		t.Fatal("cleanup requires confirmation")
	}
	if _, err := os.Readlink(path); err != nil {
		t.Fatal("unconfirmed cleanup removed link", err)
	}
	runCLI(t, config, "doctor", "--global", "--cleanup", path, "--yes")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("cleanup did not remove link: %v", err)
	}
	runCLI(t, config, "undo", "--global", "--yes")
	if _, err := os.Readlink(path); err != nil {
		t.Fatal(err)
	}
	if err := runCLIErr(t, config, "doctor", "--global", "--project", home); err == nil {
		t.Fatal("mixed scopes accepted")
	}
}
