package adapter_test

import (
	"errors"
	"os"
	"path/filepath"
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
	if _, err := adapter.PlaceFilesystem(plan, options); !errors.Is(err, adapter.ErrUnsafePath) {
		t.Fatalf("changed root = %v", err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("destination was published: %v", err)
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
