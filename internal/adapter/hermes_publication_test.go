package adapter_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/operation"
	"github.com/AllenMuu/skill-manager/internal/resource"
)

func TestHermesPublicationRequiresSelectedProjectEntry(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	plan := resource.PlacementPlan{Resource: resource.ManagedResource{Version: "v1", ID: "demo", Kind: resource.Skill, Provenance: resource.Provenance{Source: source}}}
	destination := filepath.Join(project, ".agents", "skills", "demo")
	options := adapter.FilesystemPlacementOptions{Project: project, Target: adapter.Hermes, Destination: destination, Journal: operation.New(filepath.Join(t.TempDir(), "journal.json")), Confirm: func(operation.Plan) bool { return true }}
	options.HermesProjectEntry = ".hermes/skills"
	if _, err := adapter.PlaceFilesystem(plan, options); !errors.Is(err, adapter.ErrUnsafePath) {
		t.Fatalf("mismatched selection = %v", err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("mismatched destination modified: %v", err)
	}
	options.HermesProjectEntry = ".agents/skills"
	if _, err := adapter.PlaceFilesystem(plan, options); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(destination); err != nil || target != source {
		t.Fatalf("published target = %q, %v", target, err)
	}
	if _, err := os.Lstat(filepath.Join(project, ".hermes", "skills", "demo")); !os.IsNotExist(err) {
		t.Fatalf("other entry modified: %v", err)
	}
}

func TestHermesPublicationRejectsNativeRootChangeBeforePublish(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(project, ".hermes", "skills", "demo")
	plan := resource.PlacementPlan{Resource: resource.ManagedResource{Version: "v1", ID: "demo", Kind: resource.Skill, Provenance: resource.Provenance{Source: source}}}
	options := adapter.FilesystemPlacementOptions{Project: project, Target: adapter.Hermes, Destination: destination, Journal: operation.New(filepath.Join(t.TempDir(), "journal.json")), Confirm: func(operation.Plan) bool { return true }, BeforeFinalPublish: func() error { return os.Rename(filepath.Join(project, ".git"), filepath.Join(project, ".git-old")) }}
	options.HermesProjectEntry = ".hermes/skills"
	if _, err := adapter.PlaceFilesystem(plan, options); !errors.Is(err, adapter.ErrUnsafePath) || !strings.Contains(err.Error(), filepath.Join(project, ".hermes", "skills")) {
		t.Fatalf("changed root must report preserved parent: %v", err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("destination was published: %v", err)
	}
}

func TestHermesPublicationRootChangePreservesOtherEntryAcrossModes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mode     adapter.MaterializationMode
		fallback bool
	}{
		{"copy", adapter.MaterializeCopyOnly, false},
		{"auto fallback", adapter.MaterializeAuto, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(project, ".agents", "skills", "demo")
			if err := os.MkdirAll(other, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(other, "SKILL.md"), []byte("other"), 0600); err != nil {
				t.Fatal(err)
			}
			source := t.TempDir()
			if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("source"), 0600); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(project, ".hermes", "skills", "demo")
			journal := operation.New(filepath.Join(t.TempDir(), "journal.json"))
			options := adapter.FilesystemPlacementOptions{
				Project: project, Target: adapter.Hermes, Destination: destination,
				HermesProjectEntry: ".hermes/skills", Materialization: tc.mode, Journal: journal,
				Confirm:            func(operation.Plan) bool { return true },
				BeforeFinalPublish: func() error { return os.Rename(filepath.Join(project, ".git"), filepath.Join(project, ".git-old")) },
			}
			if tc.fallback {
				options.BeforeLink = func() error { return adapter.ErrLinkUnavailable }
			}
			plan := resource.PlacementPlan{Resource: resource.ManagedResource{Version: "v1", ID: "demo", Kind: resource.Skill, Provenance: resource.Provenance{Source: source}}}
			if _, err := adapter.PlaceFilesystem(plan, options); !errors.Is(err, adapter.ErrUnsafePath) || !strings.Contains(err.Error(), ".skill-manager-replace-") {
				t.Fatalf("changed root must report preserved stage: %v", err)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("destination was published: %v", err)
			}
			stages, err := filepath.Glob(filepath.Join(filepath.Dir(destination), ".skill-manager-replace-*", "skill-copy", "SKILL.md"))
			if err != nil || len(stages) != 1 {
				t.Fatalf("candidate evidence: %v, %v", stages, err)
			}
			if got, err := os.ReadFile(stages[0]); err != nil || string(got) != "source" {
				t.Fatalf("candidate = %q, %v", got, err)
			}
			if got, err := os.ReadFile(filepath.Join(other, "SKILL.md")); err != nil || string(got) != "other" {
				t.Fatalf("other entry = %q, %v", got, err)
			}
			if _, err := os.Stat(journal.Path); !os.IsNotExist(err) {
				t.Fatalf("journal = %v", err)
			}
		})
	}
}

func TestHermesPublicationRejectsParentReplacementAfterConfirmation(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(project, ".agents", "skills")
	if err := os.MkdirAll(parent, 0700); err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(parent, "demo")
	plan := resource.PlacementPlan{Resource: resource.ManagedResource{Version: "v1", ID: "demo", Kind: resource.Skill, Provenance: resource.Provenance{Source: source}}}
	options := adapter.FilesystemPlacementOptions{Project: project, Target: adapter.Hermes, Destination: destination, HermesProjectEntry: ".agents/skills", Journal: operation.New(filepath.Join(t.TempDir(), "journal.json")), Confirm: func(operation.Plan) bool {
		if err := os.Rename(parent, parent+"-old"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(parent, 0700); err != nil {
			t.Fatal(err)
		}
		return true
	}}
	if _, err := adapter.PlaceFilesystem(plan, options); !errors.Is(err, adapter.ErrUnsafePath) {
		t.Fatalf("replaced parent = %v", err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("replacement parent modified: %v", err)
	}
}

func TestHermesParentReplacementCleansOnlyOwnedSnapshot(t *testing.T) {
	for _, callerSnapshot := range []bool{false, true} {
		t.Run(map[bool]string{false: "publisher snapshot", true: "caller snapshot"}[callerSnapshot], func(t *testing.T) {
			project, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			parent := filepath.Join(project, ".agents", "skills")
			if err := os.MkdirAll(filepath.Join(parent, "demo"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(parent, "demo", "SKILL.md"), []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			source := t.TempDir()
			if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("new"), 0600); err != nil {
				t.Fatal(err)
			}
			journalDir := t.TempDir()
			journal := operation.New(filepath.Join(journalDir, "journal.json"))
			destination := filepath.Join(parent, "demo")
			options := adapter.FilesystemPlacementOptions{Project: project, Target: adapter.Hermes, Destination: destination, HermesProjectEntry: ".agents/skills", Journal: journal, Conflict: adapter.ConflictReplace, Force: true}
			var backup string
			if callerSnapshot {
				snapshots, err := journal.Capture([]string{destination})
				if err != nil {
					t.Fatal(err)
				}
				options.InitialSnapshot = &snapshots[0]
				backup = snapshots[0].Backup
			}
			options.Confirm = func(operation.Plan) bool {
				if err := os.Rename(parent, parent+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(parent, 0700); err != nil {
					t.Fatal(err)
				}
				return true
			}
			plan := resource.PlacementPlan{Resource: resource.ManagedResource{Version: "v1", ID: "demo", Kind: resource.Skill, Provenance: resource.Provenance{Source: source}}}
			if _, err := adapter.PlaceFilesystem(plan, options); !errors.Is(err, adapter.ErrUnsafePath) {
				t.Fatalf("replacement = %v", err)
			}
			if content, err := os.ReadFile(filepath.Join(parent+"-old", "demo", "SKILL.md")); err != nil || string(content) != "old" {
				t.Fatalf("old content = %q, %v", content, err)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("new destination = %v", err)
			}
			if _, err := os.Stat(journal.Path); !os.IsNotExist(err) {
				t.Fatalf("journal = %v", err)
			}
			entries, err := os.ReadDir(filepath.Join(journalDir, ".skill-manager-journal"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if callerSnapshot {
				if _, err := os.Stat(backup); err != nil {
					t.Fatalf("caller backup lost: %v", err)
				}
				if len(entries) != 1 {
					t.Fatalf("backup count = %d", len(entries))
				}
			} else if len(entries) != 0 {
				t.Fatalf("unreferenced backups = %d", len(entries))
			}
		})
	}
}
