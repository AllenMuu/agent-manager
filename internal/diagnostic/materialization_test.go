package diagnostic_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/catalog"
	"github.com/AllenMuu/skill-manager/internal/diagnostic"
	"github.com/AllenMuu/skill-manager/internal/lifecycle"
	"github.com/AllenMuu/skill-manager/internal/operation"
)

func copyFixture(t *testing.T, global bool) (string, string, string, *operation.Journal, *lifecycle.Service) {
	t.Helper()
	root, library := t.TempDir(), t.TempDir()
	source := filepath.Join(library, "demo")
	mustWrite(t, filepath.Join(source, "SKILL.md"), "---\nname: demo\ndescription: demo\n---\n")
	j := operation.ProjectJournal(root)
	if global {
		j = operation.GlobalJournal(root)
	}
	svc := lifecycle.New(library, j, func(operation.Plan) bool { return true })
	svc.Materialization = adapter.MaterializeCopyOnly
	skill := catalog.Skill{Identifier: "demo", SourcePath: source}
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(root, "demo")
	var err error
	if global {
		path = a.GlobalSkillPath(root, "demo")
		_, err = svc.AddGlobalMany(root, []catalog.Skill{skill}, []adapter.Target{adapter.Codex})
	} else {
		_, err = svc.AddMany(root, []catalog.Skill{skill}, []adapter.Target{adapter.Codex})
	}
	if err != nil {
		t.Fatal(err)
	}
	return library, root, path, j, svc
}

func TestDoctorCopyEvidence(t *testing.T) {
	for _, global := range []bool{false, true} {
		for _, state := range []string{"healthy", "missing", "modified", "replaced", "baseline-free", "removed", "undone", "overwritten", "unrelated", "undo-removal", "replaced-link"} {
			t.Run(map[bool]string{false: "project/", true: "global/"}[global]+state, func(t *testing.T) {
				library, root, path, j, svc := copyFixture(t, global)
				want := "doctor.managed_copy"
				switch state {
				case "unrelated":
					if err := j.Record("unrelated", nil, nil); err != nil {
						t.Fatal(err)
					}
				case "undo-removal":
					remove := svc.Remove
					if global {
						remove = svc.RemoveGlobal
					}
					if _, err := remove(root, adapter.Codex, "demo"); err != nil {
						t.Fatal(err)
					}
					if err := svc.Undo(); err != nil {
						t.Fatal(err)
					}
				case "replaced-link":
					if err := os.RemoveAll(path); err != nil {
						t.Fatal(err)
					}
					mustLink(t, t.TempDir(), path)
					want = "doctor.replaced_managed_copy"
				case "missing":
					if err := os.RemoveAll(path); err != nil {
						t.Fatal(err)
					}
					want = "doctor.missing_managed_target"
				case "modified":
					mustWrite(t, filepath.Join(path, "SKILL.md"), "user edit")
					want = "doctor.changed_managed_copy"
				case "replaced":
					if err := os.RemoveAll(path); err != nil {
						t.Fatal(err)
					}
					mustWrite(t, path, "user file")
					want = "doctor.replaced_managed_copy"
				case "baseline-free":
					if err := os.Remove(j.Path); err != nil {
						t.Fatal(err)
					}
					want = "doctor.unmanaged_resource"
				case "removed":
					remove := svc.Remove
					if global {
						remove = svc.RemoveGlobal
					}
					if _, err := remove(root, adapter.Codex, "demo"); err != nil {
						t.Fatal(err)
					}
					want = ""
				case "undone":
					if err := svc.Undo(); err != nil {
						t.Fatal(err)
					}
					want = ""
				case "overwritten":
					before, err := j.Capture([]string{path})
					if err != nil {
						t.Fatal(err)
					}
					mustWrite(t, filepath.Join(path, "SKILL.md"), "independent")
					after, err := j.Capture([]string{path})
					if err != nil {
						t.Fatal(err)
					}
					if err := j.Record("fork", before, after); err != nil {
						t.Fatal(err)
					}
					want = "doctor.unmanaged_resource"
				}
				before := snapshotTree(t, root)
				scope := diagnostic.ProjectScope
				if global {
					scope = diagnostic.GlobalScope
				}
				findings, err := diagnostic.ScanScope(library, root, scope, j)
				if err != nil {
					t.Fatal(err)
				}
				found := ""
				for _, f := range findings {
					if f.Path == path {
						found = f.Code
						if f.Scope != scope || f.Target != "codex" {
							t.Fatalf("missing scope/target evidence: %#v", f)
						}
						expectedManagement := "unknown"
						if want == "doctor.managed_copy" {
							expectedManagement = "managed"
						}
						if f.Management != expectedManagement {
							t.Fatalf("ownership: %#v", f)
						}
						if state == "baseline-free" && f.Baseline != "" {
							t.Fatalf("invented baseline: %#v", f)
						}
					}
				}
				if found != want {
					t.Fatalf("finding=%q want=%q: %#v", found, want, findings)
				}
				if snapshotTree(t, root) != before {
					t.Fatal("scan wrote filesystem state")
				}
			})
		}
	}

}
func TestDoctorCleanupConfirmationStaleFailureAndUndo(t *testing.T) {
	for _, global := range []bool{false, true} {
		for _, change := range []string{"success", "declined", "edited", "journal", "failure", "batch-failure", "expired"} {
			t.Run(filepath.Join(map[bool]string{false: "project", true: "global"}[global], change), func(t *testing.T) {
				lib, root, path, j, svc := copyFixture(t, global)
				scope := diagnostic.ProjectScope
				if global {
					scope = diagnostic.GlobalScope
				}
				preview, err := diagnostic.PreviewCleanup(lib, root, scope, j, path)
				if err != nil {
					t.Fatal(err)
				}
				if len(preview.Plan.Changes) != 1 || preview.Plan.Changes[0].Path != path {
					t.Fatalf("preview: %#v", preview)
				}
				if change == "expired" {
					preview.ExpiresAt = time.Now().Add(-time.Minute)
				}
				if change == "edited" {
					mustWrite(t, filepath.Join(path, "SKILL.md"), "user edit")
				}
				if change == "journal" {
					if err := j.Record("unrelated", nil, nil); err != nil {
						t.Fatal(err)
					}
				}
				if change == "failure" {
					j.BeforeJournalDirectorySync = func() error { return errors.New("injected sync failure") }
				}
				var batches *operation.BatchStore
				if change == "batch-failure" {
					blocked := filepath.Join(t.TempDir(), "file")
					mustWrite(t, blocked, "blocked")
					batches = operation.NewBatchStore(filepath.Join(blocked, "batches"))
				}
				_, err = diagnostic.ApplyCleanup(lib, root, scope, j, preview, change != "declined", batches)
				if change != "success" {
					if err == nil {
						t.Fatal("expected refusal/failure")
					}
					if change == "failure" {
						if !errors.Is(err, operation.ErrJournalCommitted) {
							t.Fatalf("wrong failure: %v", err)
						}
						if _, err := os.Lstat(path); !os.IsNotExist(err) {
							t.Fatalf("committed deletion state misreported: %v", err)
						}
						entry, ok, err := j.Latest()
						if err != nil || !ok || entry.Operation != "remove" {
							t.Fatalf("no committed record: %#v %v", entry, err)
						}
						j.BeforeJournalDirectorySync = nil
						if err := svc.Undo(); err != nil {
							t.Fatal(err)
						}
						if _, err := os.Stat(path); err != nil {
							t.Fatal("committed failure could not be undone", err)
						}
					}
					if change != "failure" {
						if _, err := os.Stat(path); err != nil {
							t.Fatal("refusal removed target", err)
						}
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("target remains: %v", err)
				}
				if _, err := os.Stat(filepath.Join(lib, "demo", "SKILL.md")); err != nil {
					t.Fatal(err)
				}
				if err := svc.Undo(); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestDoctorCleanupRejectsWrongJournalAndUnmanagedTargets(t *testing.T) {
	lib, root, path, j, _ := copyFixture(t, true)
	wrongJournal := operation.ProjectJournal(root)
	bytes, err := os.ReadFile(j.Path)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, wrongJournal.Path, string(bytes))
	if _, err := diagnostic.PreviewCleanup(lib, root, diagnostic.GlobalScope, wrongJournal, path); err == nil {
		t.Fatal("cross-scope journal accepted")
	}
	for _, kind := range []string{"file", "directory", "dangling", "outside"} {
		t.Run(kind, func(t *testing.T) {
			candidate := filepath.Join(filepath.Dir(path), kind)
			switch kind {
			case "file":
				mustWrite(t, candidate, "user file")
			case "directory":
				mustWrite(t, filepath.Join(candidate, "SKILL.md"), "user skill")
			case "dangling":
				mustLink(t, filepath.Join(t.TempDir(), "absent"), candidate)
			case "outside":
				candidate = filepath.Join(t.TempDir(), "outside")
				mustWrite(t, candidate, "private")
			}
			before := snapshotTree(t, root)
			if _, err := diagnostic.PreviewCleanup(lib, root, diagnostic.GlobalScope, j, candidate); err == nil {
				t.Fatal("unowned/outside target accepted")
			}
			if snapshotTree(t, root) != before {
				t.Fatal("refusal changed tree")
			}
		})
	}
}
