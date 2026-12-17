package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveHermesProjectTarget(t *testing.T) {
	project := hermesTestRoot(t)
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{".hermes/skills", ".agents/skills"} {
		t.Run(entry, func(t *testing.T) {
			got, err := ResolveHermesProjectTarget(project, entry, "demo")
			if err != nil || got != filepath.Join(project, filepath.FromSlash(entry), "demo") {
				t.Fatalf("resolve = %q, %v", got, err)
			}
		})
	}
	for _, entry := range []string{"", "../skills", ".codex/skills", ".hermes/skills/../skills"} {
		if _, err := ResolveHermesProjectTarget(project, entry, "demo"); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("entry %q accepted: %v", entry, err)
		}
	}
	if _, err := ResolveHermesProjectTarget(project, ".hermes/skills", "../demo"); err == nil {
		t.Fatal("invalid identifier accepted")
	}
	subdir := filepath.Join(project, "subdir")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveHermesProjectTarget(subdir, ".hermes/skills", "demo"); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("nested project expanded to ancestor: %v", err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(project, ".hermes")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveHermesProjectTarget(project, ".hermes/skills", "demo"); err == nil {
		t.Fatal("symlink parent accepted")
	}
}
