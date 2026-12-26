//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/operation"
)

func TestFailedReplacementPreservesReplacedStageAndOriginal(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "skills")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(parent, "demo")
	if err := os.WriteFile(dest, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("stop after stage replacement")
	var stagePath string
	err = publishLink(root, dest, "/unused", true, operation.Snapshot{}, func(path string) error {
		stagePath = filepath.Dir(path)
		if err := os.Rename(stagePath, stagePath+"-old"); err != nil {
			return err
		}
		if err := os.Mkdir(stagePath, 0700); err != nil {
			return err
		}
		return sentinel
	}, nil, nil, nil)
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), stagePath) {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(stagePath); err != nil {
		t.Fatalf("replacement stage lost: %v", err)
	}
	if _, err := os.Stat(stagePath + "-old"); err != nil {
		t.Fatalf("original stage lost: %v", err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "original" {
		t.Fatalf("original = %q, %v", got, err)
	}
}

func TestFailedLinkPreservesParentOpenedByAnotherUser(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "new", "skills")
	sentinel := errors.New("stop before publication")
	var held *os.File
	err = publishLink(root, filepath.Join(parent, "demo"), "/unused", false, operation.Snapshot{}, nil, nil, func() error {
		var err error
		held, err = os.Open(parent)
		if err != nil {
			return err
		}
		return sentinel
	}, nil)
	if held != nil {
		defer held.Close()
	}
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), parent) {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(parent); err != nil {
		t.Fatalf("opened parent lost: %v", err)
	}
}

// A failed replacement must retain the candidate while restoring the prior owner.
func TestFailedCopyReplacementRetainsCandidateAndRestoresOriginal(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "skills")
	dest := filepath.Join(parent, "demo")
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(dest, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "SKILL.md"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	snapshots, err := journal.Capture([]string{dest})
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("stop with existing and candidate")
	var stagePath string
	err = publishSkillCopy(root, dest, source, true, snapshots[0], func(path string) error {
		stagePath = filepath.Dir(path)
		return nil
	}, func() error {
		if _, err := os.Stat(filepath.Join(stagePath, "existing", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(stagePath, "skill-copy", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), stagePath) {
		t.Fatalf("error = %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "SKILL.md")); err != nil || string(got) != "old" {
		t.Fatalf("original = %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(stagePath, "skill-copy", "SKILL.md")); err != nil || string(got) != "new" {
		t.Fatalf("candidate = %q, %v", got, err)
	}
}

func TestClosePreservingDoesNotRemoveStageReplacedAfterClose(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := openAnchoredPublicationDirectory(root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	stage, err := parent.NewStage()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Dir(stage.Path())
	if err := stage.ClosePreserving(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := stage.ClosePreserving(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("replacement stage lost: %v", err)
	}
	if _, err := os.Stat(path + "-old"); err != nil {
		t.Fatalf("original stage lost: %v", err)
	}
}

func TestCreatedParentReplacedBeforeOpenIsPreservedAndReported(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	parent := filepath.Join(root, "new")
	_, err = openAnchoredPublicationDirectoryWithHook(root, filepath.Join(parent, "skills"), true, func(created string) {
		if created != parent {
			t.Fatalf("unexpected created path: %s", created)
		}
		if err := os.Rename(parent, parent+"-old"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, parent); err != nil {
			t.Fatal(err)
		}
	})
	if !errors.Is(err, ErrUnsafePath) || !strings.Contains(err.Error(), parent) {
		t.Fatalf("error = %v", err)
	}
	if info, err := os.Lstat(parent); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("replacement lost: %v, %v", info, err)
	}
	if _, err := os.Stat(parent + "-old"); err != nil {
		t.Fatalf("created directory lost: %v", err)
	}
}

func TestStageCloseFailureRemainsObservableAndPreservesDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, err := openAnchoredPublicationDirectory(root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	stage, err := parent.NewStage()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Dir(stage.Path())
	concrete := stage.(*unixPublicationStage)
	if err := concrete.file.Close(); err != nil {
		t.Fatal(err)
	}
	err = reportCleanupError(stage.ClosePreserving())
	var closeFailure *cleanupFailure
	if !errors.Is(err, os.ErrClosed) || !errors.As(err, &closeFailure) {
		t.Fatalf("close error lost: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stage lost after close failure: %v", err)
	}
}
