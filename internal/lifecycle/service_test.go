package lifecycle_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/catalog"
	"github.com/AllenMuu/skill-manager/internal/lifecycle"
	"github.com/AllenMuu/skill-manager/internal/operation"
	"github.com/AllenMuu/skill-manager/internal/resource"
	"github.com/AllenMuu/skill-manager/internal/skillrepo"
)

func TestTargetBindingCarriesContextIntoPreview(t *testing.T) {
	root, project, skill := fixture(t)
	path := filepath.Join(project, ".codex", "skills", skill.Identifier)
	context := operation.TargetContext{Agent: string(adapter.Codex), Scope: "project", TargetRoot: project, TargetPath: path, Entry: ".codex/skills"}
	data, _ := json.Marshal(map[string]any{"Target": adapter.Codex, "Skill": skill, "Context": context})
	var binding lifecycle.TargetBinding
	if err := json.Unmarshal(data, &binding); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.ProjectJournal(project), nil)
	plan, err := svc.PreviewMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}, lifecycle.Options{TargetBindings: []lifecycle.TargetBinding{binding}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.TargetContexts) != 1 || plan.TargetContexts[0] != context {
		t.Fatalf("contexts = %#v", plan.TargetContexts)
	}
	if _, err := svc.ApplyMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}, plan, true, lifecycle.Options{TargetBindings: []lifecycle.TargetBinding{binding}}); err != nil {
		t.Fatal(err)
	}
	items, err := svc.List(project)
	if err != nil || len(items) != 1 {
		t.Fatalf("inventory = %#v, %v", items, err)
	}
	encoded, _ := json.Marshal(items[0])
	var item struct {
		TargetContext *operation.TargetContext `json:"targetContext"`
	}
	if err := json.Unmarshal(encoded, &item); err != nil {
		t.Fatal(err)
	}
	if item.TargetContext == nil || *item.TargetContext != context {
		t.Fatalf("inventory context = %#v", item.TargetContext)
	}
	resync, err := svc.PreviewResync(lifecycle.ResyncProject, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(resync.Plan.TargetContexts) != 1 || resync.Plan.TargetContexts[0] != context {
		t.Fatalf("resync contexts = %#v", resync.Plan.TargetContexts)
	}
	if _, err := svc.ApplyResync(resync, true); err != nil {
		t.Fatal(err)
	}
	remove, err := svc.PreviewRemove(project, adapter.Codex, skill.Identifier)
	if err != nil {
		t.Fatal(err)
	}
	if len(remove.TargetContexts) != 1 || remove.TargetContexts[0] != context {
		t.Fatalf("remove contexts = %#v", remove.TargetContexts)
	}
}

func TestTargetBindingCannotAuthorizeDifferentDestination(t *testing.T) {
	root, project, skill := fixture(t)
	destination := filepath.Join(project, ".agents", "skills", skill.Identifier)
	context := &operation.TargetContext{Agent: string(adapter.Codex), Scope: "project", TargetRoot: project, TargetPath: destination, Entry: ".agents/skills"}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.ProjectJournal(project), nil)
	options := lifecycle.Options{TargetBindings: []lifecycle.TargetBinding{{Target: adapter.Codex, Skill: skill, Context: context}}}
	if _, err := svc.PreviewMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}, options); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("untrusted destination changed: %v", err)
	}
}

type recordingSkillHandler struct {
	resource.SkillHandler
	actions []resource.LifecycleAction
}

func (h *recordingSkillHandler) PlanLifecycle(request resource.LifecycleRequest) (resource.LifecyclePlan, error) {
	plan, err := h.SkillHandler.PlanLifecycle(request)
	if err == nil {
		h.actions = append(h.actions, plan.(resource.SkillLifecyclePlan).Action)
	}
	return plan, err
}

func TestServiceCoordinatesActivationThroughResourceHandlerPlan(t *testing.T) {
	root, project, skill := fixture(t)
	handler := &recordingSkillHandler{}
	svc := lifecycle.NewWithResourceHandler(
		filepath.Join(root, "library"),
		operation.New(filepath.Join(root, "journal.json")),
		func(operation.Plan) bool { return true },
		handler,
	)
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	if len(handler.actions) == 0 {
		t.Fatal("activation bypassed ResourceHandler.PlanLifecycle")
	}
	for _, action := range handler.actions {
		if action != resource.LifecycleActivate {
			t.Fatalf("handler actions = %v, want activation only", handler.actions)
		}
	}
}

func TestAddCreatesAbsoluteLinksForSelectedTargetsAndWarnsOnCompatibility(t *testing.T) {
	root, project, skill := fixture(t)
	var preview operation.Plan
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(p operation.Plan) bool { preview = p; return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []adapter.Target{adapter.ClaudeCode, adapter.Codex} {
		a, _ := adapter.For(target)
		path := a.ProjectSkillPath(project, skill.Identifier)
		got, err := os.Readlink(path)
		if err != nil || got != skill.SourcePath || !filepath.IsAbs(got) {
			t.Fatalf("%s link = %q, %v", target, got, err)
		}
	}
	if len(preview.Warnings) != 1 {
		t.Fatalf("warnings = %#v, want one compatibility warning", preview.Warnings)
	}
}

func TestCopyOnlyActivationCopiesGlobalAndProjectSkillsWithoutChangingSources(t *testing.T) {
	for _, global := range []bool{false, true} {
		name := "project"
		if global {
			name = "global"
		}
		t.Run(name, func(t *testing.T) {
			root, project, skill := fixture(t)
			home := filepath.Join(root, "home")
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			sourceBefore, err := operation.FingerprintPath(skill.SourcePath)
			if err != nil {
				t.Fatal(err)
			}
			var preview operation.Plan
			journal := operation.New(filepath.Join(root, "journal.json"))
			service := lifecycle.New(filepath.Join(root, "library"), journal, func(plan operation.Plan) bool { preview = plan; return true })
			service.Materialization = adapter.MaterializeCopyOnly
			var destination string
			if global {
				target, _ := adapter.ForAgent(adapter.Codex)
				destination = target.GlobalSkillPath(home, skill.Identifier)
				if _, err := service.AddGlobalMany(home, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); err != nil {
					t.Fatalf("AddGlobalMany() error = %v", err)
				}
			} else {
				target, _ := adapter.For(adapter.Codex)
				destination = target.ProjectSkillPath(project, skill.Identifier)
				if _, err := service.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); err != nil {
					t.Fatalf("AddMany() error = %v", err)
				}
			}
			if len(preview.Changes) != 1 || preview.Changes[0].Action != "copy Skill tree" || !strings.Contains(preview.Changes[0].Detail, "copy-only") {
				t.Fatalf("preview = %#v, want copy-only materialization", preview)
			}
			info, err := os.Lstat(destination)
			if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("destination = %#v, %v; want a copied directory", info, err)
			}
			if got, err := os.ReadFile(filepath.Join(destination, "SKILL.md")); err != nil || string(got) != "---\nname: demo\ndescription: demo\n---\n" {
				t.Fatalf("copied Skill content = %q, %v", got, err)
			}
			recorded, ok, err := journal.RecordedMaterialization(destination)
			if err != nil || !ok || recorded.Method != "copy" || recorded.Source != skill.SourcePath {
				t.Fatalf("RecordedMaterialization() = %#v, %v, %v; want journal-owned copy", recorded, ok, err)
			}
			var inventory []lifecycle.Item
			if global {
				inventory, err = service.ListGlobal(home)
			} else {
				inventory, err = service.List(project)
			}
			if err != nil || !hasStatus(inventory, skill.Identifier, lifecycle.Managed) {
				t.Fatalf("inventory = %#v, %v; want journal-owned copy as managed", inventory, err)
			}
			managedItemFound := false
			for _, item := range inventory {
				if item.Identifier == skill.Identifier && item.Path == destination {
					managedItemFound = item.Materialization == "copy" && item.SourcePath == skill.SourcePath
				}
			}
			if !managedItemFound {
				t.Fatalf("inventory omitted copy ownership details for %s: %#v", destination, inventory)
			}
			if global {
				if _, err := service.RemoveGlobal(home, adapter.Codex, skill.Identifier); err != nil {
					t.Fatalf("RemoveGlobal() copy error = %v", err)
				}
			} else if _, err := service.Remove(project, adapter.Codex, skill.Identifier); err != nil {
				t.Fatalf("Remove() copy error = %v", err)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("remove left copy at destination: %v", err)
			}
			if err := service.Undo(); err != nil {
				t.Fatalf("Undo() removal error = %v", err)
			}
			if _, err := os.Lstat(destination); err != nil {
				t.Fatalf("Undo() did not restore copied activation: %v", err)
			}
			sourceAfter, err := operation.FingerprintPath(skill.SourcePath)
			if err != nil || sourceAfter != sourceBefore {
				t.Fatalf("source changed: before=%s after=%s err=%v", sourceBefore, sourceAfter, err)
			}
			if err := service.Undo(); err != nil {
				t.Fatalf("Undo() activation error = %v", err)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("Undo left copy at destination: %v", err)
			}
			if _, ok, err := journal.RecordedMaterialization(destination); err != nil || ok {
				t.Fatalf("Undo left copy journal ownership: ok=%v err=%v", ok, err)
			}
		})
	}
}

func TestCopyOnlyBatchFailureRollsBackPublishedDestinations(t *testing.T) {
	root, project, first := fixture(t)
	second := writeSkill(t, filepath.Join(root, "library", "second"), "second")
	firstBefore, err := operation.FingerprintPath(first.SourcePath)
	if err != nil {
		t.Fatal(err)
	}
	secondBefore, err := operation.FingerprintPath(second.SourcePath)
	if err != nil {
		t.Fatal(err)
	}
	target, _ := adapter.For(adapter.Codex)
	journal := operation.New(filepath.Join(root, "journal.json"))
	service := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	service.Materialization = adapter.MaterializeCopyOnly
	service.BeforePublish = func(stage string) error {
		if stage == "add-many-published" {
			return errors.New("injected failure after first copy")
		}
		return nil
	}
	if _, err := service.AddMany(project, []catalog.Skill{first, second}, []adapter.Target{adapter.Codex}); err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("AddMany() error = %v, want injected failure", err)
	}
	for _, skill := range []catalog.Skill{first, second} {
		if _, err := os.Lstat(target.ProjectSkillPath(project, skill.Identifier)); !os.IsNotExist(err) {
			t.Fatalf("failed batch left %s destination: %v", skill.Identifier, err)
		}
	}
	for _, check := range []struct{ path, before string }{{first.SourcePath, firstBefore}, {second.SourcePath, secondBefore}} {
		after, err := operation.FingerprintPath(check.path)
		if err != nil || after != check.before {
			t.Fatalf("source %s changed: before=%s after=%s err=%v", check.path, check.before, after, err)
		}
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("failed batch journal latest exists=%v err=%v; want no committed operation", ok, err)
	}
}

func TestResyncAppliesOnlyJournalOwnedPlacementsAsOneUndoableScopeOperation(t *testing.T) {
	root, project, skill := fixture(t)
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	secondSource := filepath.Join(root, "second-source")
	if err := os.MkdirAll(secondSource, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secondSource, "SKILL.md"), []byte("---\nname: other\ndescription: other\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repository, err := skillrepo.Open(filepath.Join(root, "library"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.AddVersion("other", secondSource, skillrepo.VersionMetadata{Key: "v1", Version: "1"}, true); err != nil {
		t.Fatal(err)
	}
	catalogSkills, _, err := catalog.Discover(filepath.Join(root, "library"))
	if err != nil {
		t.Fatal(err)
	}
	var other catalog.Skill
	for _, candidate := range catalogSkills {
		if candidate.Identifier == "other" {
			other = candidate
		}
	}
	if other.Identifier == "" {
		t.Fatal("second repository Skill was not discovered")
	}
	journal := operation.New(filepath.Join(project, ".skill-manager", "journal.json"))
	service := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	if _, err := service.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddMany(project, []catalog.Skill{other}, []adapter.Target{adapter.ClaudeCode}); err != nil {
		t.Fatal(err)
	}
	unmanagedPath := filepath.Join(project, ".pi", "skills", "unmanaged")
	if err := os.MkdirAll(unmanagedPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unmanagedPath, "SKILL.md"), []byte("---\nname: unmanaged\ndescription: local\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	service.Materialization = adapter.MaterializeCopyOnly
	preview, err := service.PreviewResync(lifecycle.ResyncProject, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Plan.Changes) != 2 {
		t.Fatalf("resync planned %d changes, want only two managed placements: %+v", len(preview.Plan.Changes), preview.Plan.Changes)
	}
	if len(preview.Options.TargetSelections[skill.Identifier]) != 1 || preview.Options.TargetSelections[skill.Identifier][0] != adapter.Codex ||
		len(preview.Options.TargetSelections[other.Identifier]) != 1 || preview.Options.TargetSelections[other.Identifier][0] != adapter.ClaudeCode {
		t.Fatalf("resync target mapping = %#v", preview.Options.TargetSelections)
	}
	if _, err := service.ApplyResync(preview, true); err != nil {
		t.Fatal(err)
	}
	codex, _ := adapter.For(adapter.Codex)
	claude, _ := adapter.For(adapter.ClaudeCode)
	for _, destination := range []string{codex.ProjectSkillPath(project, skill.Identifier), claude.ProjectSkillPath(project, other.Identifier)} {
		info, err := os.Lstat(destination)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("resync destination %s = %v, %v; want managed copy", destination, info, err)
		}
	}
	for _, destination := range []string{codex.ProjectSkillPath(project, other.Identifier), claude.ProjectSkillPath(project, skill.Identifier)} {
		if _, err := os.Lstat(destination); !os.IsNotExist(err) {
			t.Fatalf("resync enabled an unselected target %s: %v", destination, err)
		}
	}
	if _, err := os.Stat(filepath.Join(unmanagedPath, "SKILL.md")); err != nil {
		t.Fatalf("unmanaged Skill was changed: %v", err)
	}
	if err := service.Undo(); err != nil {
		t.Fatal(err)
	}
	for _, destination := range []string{codex.ProjectSkillPath(project, skill.Identifier), claude.ProjectSkillPath(project, other.Identifier)} {
		info, err := os.Lstat(destination)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("Undo did not restore prior managed link %s: %v, %v", destination, info, err)
		}
	}
}

func TestResyncPreservesDifferentVersionsPerEntryAndUndoRestoresEachBinding(t *testing.T) {
	root, project, firstSkill := fixture(t)
	firstSource := filepath.Join(root, "demo-v1")
	if err := os.Rename(firstSkill.SourcePath, firstSource); err != nil {
		t.Fatal(err)
	}
	repository, err := skillrepo.Open(filepath.Join(root, "library"))
	if err != nil {
		t.Fatal(err)
	}
	firstEntry, err := repository.AddVersion("demo", firstSource, skillrepo.VersionMetadata{Key: "v1", Version: "1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	firstSkill, err = resource.NewSkillHandler().Resolve(filepath.Join(root, "library"), "demo", firstEntry.Key)
	if err != nil {
		t.Fatal(err)
	}
	secondSource := filepath.Join(root, "demo-v2")
	if err := os.MkdirAll(secondSource, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secondSource, "SKILL.md"), []byte("---\nname: demo\ndescription: second version\n---\n\nsecond\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := repository.AddVersion("demo", secondSource, skillrepo.VersionMetadata{Key: "v2", Version: "2"}, false)
	if err != nil {
		t.Fatal(err)
	}
	secondSkill, err := resource.NewSkillHandler().Resolve(filepath.Join(root, "library"), "demo", second.Key)
	if err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(project, ".skill-manager", "journal.json"))
	service := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	if _, err := service.AddMany(project, []catalog.Skill{firstSkill}, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddMany(project, []catalog.Skill{secondSkill}, []adapter.Target{adapter.ClaudeCode}); err != nil {
		t.Fatal(err)
	}
	batchStore := operation.NewBatchStore(filepath.Join(root, "batches"))
	service.BatchStore = batchStore
	service.Materialization = adapter.MaterializeCopyOnly
	preview, err := service.PreviewResync(lifecycle.ResyncProject, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Plan.Changes) != 2 || len(preview.Options.TargetBindings) != 2 {
		t.Fatalf("per-entry resync plan = %#v bindings=%#v", preview.Plan.Changes, preview.Options.TargetBindings)
	}
	if _, err := service.ApplyResync(preview, true); err != nil {
		t.Fatal(err)
	}
	batches, err := batchStore.List()
	if err != nil || len(batches) != 1 || batches[0].Status != operation.BatchCommitted || len(batches[0].Steps) != 2 {
		t.Fatalf("durable resync batches = %#v, err %v", batches, err)
	}
	codex, _ := adapter.For(adapter.Codex)
	claude, _ := adapter.For(adapter.ClaudeCode)
	for path, expected := range map[string]string{
		codex.ProjectSkillPath(project, "demo"):  firstSkill.SourcePath,
		claude.ProjectSkillPath(project, "demo"): secondSkill.SourcePath,
	} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("resync destination %s = %v %v, want copy", path, info, err)
		}
		content, err := os.ReadFile(filepath.Join(path, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(expected, "SKILL.md"))
		if err != nil || string(content) != string(want) {
			t.Fatalf("entry %s has wrong version content", path)
		}
	}
	if err := service.Undo(); err != nil {
		t.Fatal(err)
	}
	batches, err = batchStore.List()
	if err != nil || len(batches) != 2 || batches[1].Kind != "undo" || batches[1].Status != operation.BatchCommitted {
		t.Fatalf("durable Undo batches = %#v, err %v", batches, err)
	}
	for path, expected := range map[string]string{
		codex.ProjectSkillPath(project, "demo"):  firstSkill.SourcePath,
		claude.ProjectSkillPath(project, "demo"): secondSkill.SourcePath,
	} {
		got, err := os.Readlink(path)
		if err != nil || got != expected {
			t.Fatalf("Undo binding for %s = %q, %v; want %q", path, got, err, expected)
		}
	}
}

func TestLifecycleWriteIsBlockedByOverlappingPendingBatch(t *testing.T) {
	root, project, skill := fixture(t)
	store := operation.NewBatchStore(filepath.Join(root, "batches"))
	codex, _ := adapter.For(adapter.Codex)
	destination := codex.ProjectSkillPath(project, skill.Identifier)
	if _, err := store.Prepare(operation.Batch{ID: "pending", Kind: "interrupted", Scope: "project", Resources: []string{filepath.Dir(destination)}}); err != nil {
		t.Fatal(err)
	}
	service := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(project, ".skill-manager", "journal.json")), func(operation.Plan) bool { return true })
	service.BatchStore = store
	if _, err := service.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); !errors.Is(err, operation.ErrPendingBatch) {
		t.Fatalf("activation with overlapping recovery batch = %v, want ErrPendingBatch", err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("blocked activation changed its destination: %v", err)
	}
}

func TestResyncPreviewRejectsChangedDestination(t *testing.T) {
	root, project, skill := fixture(t)
	journal := operation.New(filepath.Join(project, ".skill-manager", "journal.json"))
	service := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	if _, err := service.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	preview, err := service.PreviewResync(lifecycle.ResyncProject, project)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := adapter.For(adapter.Codex)
	destination := path.ProjectSkillPath(project, skill.Identifier)
	if err := os.Remove(destination); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplyResync(preview, true); !errors.Is(err, lifecycle.ErrPlanChanged) {
		t.Fatalf("stale resync apply = %v", err)
	}
}

func TestAddRequiresConfirmationAndRefusesUnmanagedDestination(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Add error = %v, want unsafe path", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("unmanaged path was changed: %v", err)
	}

	otherRoot, otherProject, otherSkill := fixture(t)
	svc = lifecycle.New(filepath.Join(otherRoot, "library"), operation.New(filepath.Join(otherRoot, "journal.json")), func(operation.Plan) bool { return false })
	if _, err := svc.Add(otherProject, otherSkill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrNotConfirmed) {
		t.Fatalf("Add error = %v, want confirmation refusal", err)
	}
	path = a.ProjectSkillPath(otherProject, otherSkill.Identifier)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("unconfirmed path changed: %v", err)
	}
}

func TestAddRejectsConflictChangedDuringConfirmation(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "original.txt"), []byte("original unmanaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool {
		if err := os.RemoveAll(destination); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte("new owner"), 0o644); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}, lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Add() error = %v, want unsafe path", err)
	}
	if got, readErr := os.ReadFile(destination); readErr != nil || string(got) != "new owner" {
		t.Fatalf("new owner changed: %q, %v", got, readErr)
	}
	if _, ok, journalErr := journal.Latest(); journalErr != nil || ok {
		t.Fatalf("Add() journal state = ok=%v err=%v, want no entry", ok, journalErr)
	}
	assertCapturedOriginal(t, journal, "original.txt", "original unmanaged")
}

func TestAddPreservesLateOwnerAndStagedOriginalWhenDiscardFails(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("original owner"), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	svc.BeforeDiscard = func() error {
		if err := os.Remove(destination); err != nil {
			return err
		}
		if err := os.WriteFile(destination, []byte("late owner"), 0o644); err != nil {
			return err
		}
		return errors.New("discard failure")
	}
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}, lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}); err == nil {
		t.Fatal("Add unexpectedly succeeded")
	}
	if got, err := os.ReadFile(destination); err != nil || string(got) != "late owner" {
		t.Fatalf("late owner = %q, %v", got, err)
	}
	recovery, err := filepath.Glob(destination + ".skill-manager-recovery-*")
	if err != nil || len(recovery) != 1 {
		t.Fatalf("recovery paths = %#v, %v", recovery, err)
	}
	if got, err := os.ReadFile(recovery[0]); err != nil || string(got) != "original owner" {
		t.Fatalf("staged original = %q, %v", got, err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("failed operation journal latest = ok=%v err=%v", ok, err)
	}
}

func TestAddManyRejectsConflictChangedDuringConfirmation(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, one.Identifier)
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "original.txt"), []byte("original unmanaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool {
		if err := os.RemoveAll(destination); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte("new owner"), 0o644); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}, lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("AddMany() error = %v, want unsafe path", err)
	}
	if got, readErr := os.ReadFile(destination); readErr != nil || string(got) != "new owner" {
		t.Fatalf("new owner changed: %q, %v", got, readErr)
	}
	if _, err := os.Lstat(a.ProjectSkillPath(project, two.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("second destination after rejected AddMany() = %v, want absent", err)
	}
	if _, ok, journalErr := journal.Latest(); journalErr != nil || ok {
		t.Fatalf("AddMany() journal state = ok=%v err=%v, want no entry", ok, journalErr)
	}
	assertCapturedOriginal(t, journal, "original.txt", "original unmanaged")
}

func TestAddManyRejectsSourceEditedDuringConfirmation(t *testing.T) {
	root, project, skill := fixture(t)
	script := filepath.Join(skill.SourcePath, "script.sh")
	if err := os.WriteFile(script, []byte("reviewed"), 0o644); err != nil {
		t.Fatal(err)
	}
	digest, err := operation.FingerprintPath(skill.SourcePath)
	if err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool {
		if err := os.WriteFile(script, []byte("changed"), 0o644); err != nil {
			t.Fatal(err)
		}
		return true
	})
	_, err = svc.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}, lifecycle.Options{ExpectedSourceFingerprints: map[string]string{skill.SourcePath: digest}})
	if !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("AddMany error = %v", err)
	}
	a, _ := adapter.For(adapter.Codex)
	if _, err := os.Lstat(a.ProjectSkillPath(project, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("destination changed: %v", err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("journal changed: %v %v", ok, err)
	}
}

func TestAddManyRejectsSourceDeletedDuringConfirmationWithoutOptionalFingerprints(t *testing.T) {
	root, project, skill := fixture(t)
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool {
		if err := os.RemoveAll(skill.SourcePath); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if _, err := svc.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); err == nil {
		t.Fatal("deleted source accepted")
	}
	a, _ := adapter.For(adapter.Codex)
	if _, err := os.Lstat(a.ProjectSkillPath(project, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("dangling link published: %v", err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("journal changed: %v %v", ok, err)
	}
}

func TestAddManyDeclineLeavesNoPartialLinks(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "j.json")), func(operation.Plan) bool { return false })
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}); !errors.Is(err, operation.ErrNotConfirmed) {
		t.Fatalf("err=%v", err)
	}
	for _, id := range []string{one.Identifier, two.Identifier} {
		if _, err := os.Lstat(filepath.Join(project, ".codex", "skills", id)); !os.IsNotExist(err) {
			t.Fatalf("%s created", id)
		}
	}
}

func TestAddManySecondPublicationFailureRollsBack(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	journal := operation.New(filepath.Join(root, "j.json"))
	if err := journal.Record("baseline", nil, nil); err != nil {
		t.Fatal(err)
	}
	baseline, err := os.ReadFile(journal.Path)
	if err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	calls := 0
	svc.BeforePublish = func(string) error {
		calls++
		if calls == 2 {
			return errors.New("second")
		}
		return nil
	}
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}); err == nil {
		t.Fatal("expected failure")
	}
	for _, id := range []string{one.Identifier, two.Identifier} {
		if _, err := os.Lstat(filepath.Join(project, ".codex", "skills", id)); !os.IsNotExist(err) {
			t.Fatalf("%s remains", id)
		}
	}
	if got, readErr := os.ReadFile(journal.Path); readErr != nil || string(got) != string(baseline) {
		t.Fatalf("journal after interrupted publication = %q, %v; want unchanged %q", got, readErr, baseline)
	}
}

func TestAddManyRollbackRestoresReplacedPathWhenLaterPublicationFails(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	a, _ := adapter.For(adapter.Codex)
	first := a.ProjectSkillPath(project, one.Identifier)
	if err := os.MkdirAll(first, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(first, "original"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	svc.BeforePublish = func(string) error { return errors.New("publication interrupted") }
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}, lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}); err == nil {
		t.Fatal("expected publication failure")
	}
	if got, readErr := os.ReadFile(filepath.Join(first, "original")); readErr != nil || string(got) != "original" {
		t.Fatalf("replaced path was not restored: %q, %v", got, readErr)
	}
	if info, err := os.Lstat(first); err != nil || !info.IsDir() {
		t.Fatalf("first path after rollback = %#v, %v", info, err)
	}
	if _, err := os.Lstat(a.ProjectSkillPath(project, two.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("second path after rollback = %v, want absent", err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("failed batch journal state = ok=%v err=%v, want no entry", ok, err)
	}
}

func TestAddManyRollbackPreservesConcurrentEditToEarlierPublication(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	a, _ := adapter.For(adapter.Codex)
	first := a.ProjectSkillPath(project, one.Identifier)
	second := a.ProjectSkillPath(project, two.Identifier)
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	calls := 0
	svc.BeforePublish = func(string) error {
		calls++
		if calls != 2 {
			return nil
		}
		if err := os.Remove(first); err != nil {
			return err
		}
		if err := os.WriteFile(first, []byte("concurrent edit"), 0o644); err != nil {
			return err
		}
		return errors.New("second publication interrupted")
	}
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}); err == nil {
		t.Fatal("expected second publication failure")
	}
	if got, err := os.ReadFile(first); err != nil || string(got) != "concurrent edit" {
		t.Fatalf("concurrent owner was overwritten during rollback: %q, %v", got, err)
	}
	if _, err := os.Lstat(second); !os.IsNotExist(err) {
		t.Fatalf("unpublished second destination remains: %v", err)
	}
}

func TestAddManyPreservesLateOwnerWhileRollingBackEarlierPublication(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	a, _ := adapter.For(adapter.Codex)
	late := a.ProjectSkillPath(project, two.Identifier)
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	called := 0
	svc.BeforePublish = func(string) error {
		called++
		if called == 1 {
			if err := os.WriteFile(late, []byte("late owner"), 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("AddMany error = %v, want unsafe path", err)
	}
	if got, readErr := os.ReadFile(late); readErr != nil || string(got) != "late owner" {
		t.Fatalf("late owner changed: %q, %v", got, readErr)
	}
	if _, err := os.Lstat(a.ProjectSkillPath(project, one.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("earlier publication was not rolled back: %v", err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("failed batch journal state = ok=%v err=%v, want no entry", ok, err)
	}
}

func TestAddDoesNotFollowSkillsParentSwappedBeforeFinalPublish(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, skill.Identifier)
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	recoverableParent := parent + "-recoverable"
	external := t.TempDir()
	sentinel := filepath.Join(external, "sentinel")
	if err := os.WriteFile(sentinel, []byte("external owner"), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	svc.BeforeFinalPublish = func() error {
		if err := os.Rename(parent, recoverableParent); err != nil {
			return err
		}
		return os.Symlink(external, parent)
	}

	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Add() error = %v, want unsafe path", err)
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "external owner" {
		t.Fatalf("external sentinel changed: %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(external, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("external destination was published: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(recoverableParent, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("managed link remained in recoverable parent: %v", err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("parent-swap journal state = ok=%v err=%v, want no entry", ok, err)
	}
}

func TestAddManyAggregatesCompatibilityWarningsBeforeConfirmation(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	var plan operation.Plan
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "j.json")), func(p operation.Plan) bool { plan = p; return false })
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}); !errors.Is(err, operation.ErrNotConfirmed) {
		t.Fatal(err)
	}
	if len(plan.Warnings) != 2 {
		t.Fatalf("warnings=%#v", plan.Warnings)
	}
}

func TestPreviewAddManyDoesNotModifyFilesystemOrJournal(t *testing.T) {
	root, project, skill := fixture(t)
	journal := operation.New(filepath.Join(root, "journal.json"))
	before := filesystemState(t, root)
	svc := lifecycle.New(filepath.Join(root, "library"), journal, nil)

	plan, err := svc.PreviewAddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 1 {
		t.Fatalf("preview changes = %#v, want one change", plan.Changes)
	}
	if after := filesystemState(t, root); after != before {
		t.Fatalf("activation preview changed filesystem\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestPreviewRemoveDoesNotModifyFilesystemOrJournal(t *testing.T) {
	root, project, skill := fixture(t)
	journal := operation.New(filepath.Join(root, "journal.json"))
	if _, err := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true }).Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	before := filesystemState(t, root)
	svc := lifecycle.New(filepath.Join(root, "library"), journal, nil)

	plan, err := svc.PreviewRemove(project, adapter.Codex, skill.Identifier)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 1 {
		t.Fatalf("preview changes = %#v, want one change", plan.Changes)
	}
	if after := filesystemState(t, root); after != before {
		t.Fatalf("remove preview changed filesystem\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func filesystemState(t *testing.T, root string) string {
	t.Helper()
	var state strings.Builder
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&state, "%s|%s", relative, info.Mode())
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&state, "|link=%s", target)
		} else if info.Mode().IsRegular() {
			contents, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&state, "|bytes=%x", contents)
		}
		state.WriteByte('\n')
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return state.String()
}

func TestListRemoveAndUndoKeepLibrary(t *testing.T) {
	root, project, skill := fixture(t)
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	a, _ := adapter.For(adapter.Codex)
	unmanaged := filepath.Join(filepath.Dir(a.ProjectSkillPath(project, skill.Identifier)), "local")
	if err := os.MkdirAll(unmanaged, 0o755); err != nil {
		t.Fatal(err)
	}
	items, err := svc.List(project)
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(items, skill.Identifier, lifecycle.Managed) || !hasStatus(items, "local", lifecycle.Unmanaged) {
		t.Fatalf("inventory = %#v", items)
	}
	if _, err := svc.Remove(project, adapter.Codex, skill.Identifier); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(a.ProjectSkillPath(project, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("managed link was not removed: %v", err)
	}
	if _, err := os.Stat(skill.SourcePath); err != nil {
		t.Fatalf("library skill removed: %v", err)
	}
	if _, err := svc.Remove(project, adapter.Codex, "local"); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("remove unmanaged = %v", err)
	}
	if err := svc.Undo(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(a.ProjectSkillPath(project, skill.Identifier)); err != nil || got != skill.SourcePath {
		t.Fatalf("undo link = %q, %v", got, err)
	}
}

func TestListReportsOrphanedLibraryLink(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(skill.SourcePath, path); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(skill.SourcePath); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	items, err := svc.List(project)
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(items, skill.Identifier, lifecycle.Orphaned) {
		t.Fatalf("inventory = %#v", items)
	}
}

func TestListSkipsUnsupportedSymlinkSkillsLocation(t *testing.T) {
	root, project, _ := fixture(t)
	external := filepath.Join(root, "external-skills")
	if err := os.MkdirAll(filepath.Join(external, "local"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project, ".foo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(project, ".foo", "skills")); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	items, err := svc.List(project)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Target == "foo" {
			t.Fatalf("unsupported symlink location was inventoried: %#v", item)
		}
	}
}

func TestAdoptRefusesConflictThenReplacesProjectDirectoryWithManagedLink(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	library := filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	writeSkill(t, filepath.Join(library, "demo"), "demo")
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); !errors.Is(err, lifecycle.ErrConflict) {
		t.Fatalf("adopt conflict = %v", err)
	}
	if _, err := os.Stat(local.SourcePath); err != nil {
		t.Fatalf("project skill changed on conflict: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(library, "demo")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); err != nil {
		t.Fatal(err)
	}
	repository, err := skillrepo.Open(library)
	if err != nil {
		t.Fatalf("Open(adopted repository) error = %v", err)
	}
	entry, err := repository.Resolve("demo", "")
	if err != nil {
		t.Fatalf("Resolve(adopted Skill) error = %v", err)
	}
	if got, err := os.Readlink(local.SourcePath); err != nil || got != entry.Path {
		t.Fatalf("adopted link = %q, %v", got, err)
	}
	if entry.Version != "unknown" || entry.Metadata.SourceType != "local-adoption" {
		t.Fatalf("adopted version metadata = %#v", entry.Metadata)
	}
	assertNoAdoptionStages(t, filepath.Dir(local.SourcePath))
}

func TestAdoptPersistsDurableBatchForNewLibraryVersionLink(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	library := filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	journal := operation.New(filepath.Join(root, "journal.json"))
	service := lifecycle.New(library, journal, func(operation.Plan) bool { return true })
	service.BatchStore = operation.NewBatchStore(filepath.Join(root, "batches"))

	if _, err := service.Adopt(project, adapter.Codex, "demo"); err != nil {
		t.Fatalf("Adopt() error = %v", err)
	}
	batch, ok, err := service.BatchStore.Get(service.LastBatchID)
	if err != nil || !ok {
		t.Fatalf("Get(adoption batch) = (%#v, %v), want persisted batch", batch, err)
	}
	if batch.Status != operation.BatchCommitted || len(batch.Steps) != 2 {
		t.Fatalf("adoption batch = %#v, want committed batch with copy and link steps", batch)
	}
	linkTarget, err := os.Readlink(local.SourcePath)
	if err != nil {
		t.Fatalf("Readlink(adopted path) error = %v", err)
	}
	var linkStep *operation.BatchStep
	for i := range batch.Steps {
		if filepath.Clean(batch.Steps[i].Resource) == filepath.Clean(local.SourcePath) {
			linkStep = &batch.Steps[i]
		}
	}
	linkFingerprint, fingerprintErr := operation.FingerprintPath(linkTarget)
	if fingerprintErr != nil {
		t.Fatal(fingerprintErr)
	}
	if linkStep == nil || linkStep.ExpectedAfter != "symlink\x00"+linkTarget+"\x00"+linkFingerprint {
		t.Fatalf("adoption link step = %#v, want the published library-version link", linkStep)
	}
}

func TestForkMakesIndependentCopyWithoutChangingLibrary(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Fork(project, adapter.Codex, skill.Identifier); err != nil {
		t.Fatal(err)
	}
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("forked path = %#v, %v", info, err)
	}
	if err := os.WriteFile(filepath.Join(path, "local.txt"), []byte("independent"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(skill.SourcePath, "local.txt")); !os.IsNotExist(err) {
		t.Fatalf("library changed by fork: %v", err)
	}
}

func TestExecutableSkillContentIsOpaqueDuringCopySnapshotRollbackAndUndo(t *testing.T) {
	root, project, skill := fixture(t)
	marker := filepath.Join(root, "executed")
	script := filepath.Join(skill.SourcePath, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}

	// An interrupted copy must roll back to the managed link and leave no
	// executable side effect or extra journal entry.
	svc.BeforePublish = func(string) error { return errors.New("interrupt") }
	if _, err := svc.Fork(project, adapter.Codex, skill.Identifier); err == nil {
		t.Fatal("interrupted fork unexpectedly succeeded")
	}
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rollback path = %#v, %v; want managed link", info, err)
	}
	assertNoAdoptionStages(t, filepath.Dir(path))
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("executable ran during rollback; marker stat error = %v", err)
	}
	entry, ok, err := journal.Latest()
	if err != nil || !ok || entry.Operation != "activate" {
		t.Fatalf("journal after interrupted fork = %#v, ok=%v err=%v; want prior activation only", entry, ok, err)
	}

	// A successful copy and its journal snapshot preserve executable bytes and
	// mode, and undo restores the original link without invoking the file.
	svc.BeforePublish = nil
	if _, err := svc.Fork(project, adapter.Codex, skill.Identifier); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(path, "run.sh"))
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("copied executable metadata = %#v, %v", info, err)
	}
	contents, err := os.ReadFile(filepath.Join(path, "run.sh"))
	if err != nil || string(contents) != "#!/bin/sh\ntouch "+marker+"\n" {
		t.Fatalf("copied executable contents = %q, %v", contents, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("executable ran during copy or snapshot; marker stat error = %v", err)
	}
	if err := svc.Undo(); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(path); err != nil || target != skill.SourcePath {
		t.Fatalf("undo path = %q, %v; want managed link", target, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("executable ran during undo; marker stat error = %v", err)
	}
}

func TestAddRejectsSkillOutsideConfiguredLibraryAndUnsafeIdentifier(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	skill.SourcePath = filepath.Join(root, "elsewhere", "demo")
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("outside source = %v", err)
	}
	skill.SourcePath = filepath.Join(root, "library", "demo")
	skill.Identifier = "../escape"
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("unsafe identifier = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "escape")); !os.IsNotExist(err) {
		t.Fatalf("unsafe identifier wrote outside target: %v", err)
	}
}

func TestManagedOperationsRejectLinkToDifferentLibraryEntry(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "library", "other"), path); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Remove(project, adapter.Codex, skill.Identifier); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("remove wrong target = %v", err)
	}
	if _, err := svc.Fork(project, adapter.Codex, skill.Identifier); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("fork wrong target = %v", err)
	}
}

func TestAddStagesAllTargetsBeforeWriting(t *testing.T) {
	root, project, skill := fixture(t)
	codex, _ := adapter.For(adapter.Codex)
	blocked := codex.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("add = %v", err)
	}
	claude, _ := adapter.For(adapter.ClaudeCode)
	if _, err := os.Lstat(claude.ProjectSkillPath(project, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("earlier target changed after later failure: %v", err)
	}
}

func TestForkManyStagesAllTargetsBeforeReplacingLinks(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	codex, _ := adapter.For(adapter.Codex)
	if err := os.Remove(codex.ProjectSkillPath(project, skill.Identifier)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(codex.ProjectSkillPath(project, skill.Identifier), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ForkMany(project, skill.Identifier, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("fork many = %v", err)
	}
	claude, _ := adapter.For(adapter.ClaudeCode)
	if info, err := os.Lstat(claude.ProjectSkillPath(project, skill.Identifier)); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("earlier link changed after later failure: %#v, %v", info, err)
	}
}

func TestUndoUsesServiceConfirmation(t *testing.T) {
	root, project, skill := fixture(t)
	confirmed := true
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return confirmed })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	confirmed = false
	if err := svc.Undo(); !errors.Is(err, lifecycle.ErrNotConfirmed) {
		t.Fatalf("Undo = %v", err)
	}
}

func TestAddRevalidatesDestinationAfterConfirmation(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, skill.Identifier)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool {
		if err := os.MkdirAll(destination, 0o755); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Add = %v", err)
	}
	if info, err := os.Stat(destination); err != nil || !info.IsDir() {
		t.Fatalf("new unmanaged destination changed: %#v, %v", info, err)
	}
}

func TestRemoveRevalidatesLinkAfterConfirmation(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, skill.Identifier)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	svc = lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool {
		if err := os.Remove(destination); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte("owned"), 0o644); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if _, err := svc.Remove(project, adapter.Codex, skill.Identifier); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Remove = %v", err)
	}
	if data, err := os.ReadFile(destination); err != nil || string(data) != "owned" {
		t.Fatalf("replacement was changed: %q, %v", data, err)
	}
}

func TestRemoveRejectsProjectParentSwapBeforeAnchoredMutation(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	a, _ := adapter.For(adapter.Codex)
	destination := a.ProjectSkillPath(project, skill.Identifier)
	external := filepath.Join(root, "external", "skills")
	if err := os.MkdirAll(external, 0o755); err != nil {
		t.Fatal(err)
	}
	externalTarget := filepath.Join(root, "external", "original")
	if err := os.MkdirAll(externalTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	externalPath := filepath.Join(external, skill.Identifier)
	if err := os.Symlink(externalTarget, externalPath); err != nil {
		t.Fatal(err)
	}
	swapped := false
	svc.BeforePublish = func(step string) error {
		if step != "remove-before" || swapped {
			return nil
		}
		swapped = true
		codexRoot := filepath.Dir(filepath.Dir(destination))
		if err := os.Rename(codexRoot, codexRoot+".real"); err != nil {
			return err
		}
		return os.Symlink(filepath.Dir(external), codexRoot)
	}
	if _, err := svc.Remove(project, adapter.Codex, skill.Identifier); err == nil {
		t.Fatal("Remove unexpectedly succeeded after parent swap")
	}
	if got, err := os.Readlink(externalPath); err != nil || got != externalTarget {
		t.Fatalf("external owner changed: %q, %v", got, err)
	}
}

func TestAdoptRevalidatesLibraryConflictAfterConfirmation(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool {
		writeSkill(t, filepath.Join(library, "demo"), "demo")
		return true
	})
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); !errors.Is(err, lifecycle.ErrConflict) {
		t.Fatalf("Adopt = %v", err)
	}
	if _, err := os.Stat(local.SourcePath); err != nil {
		t.Fatalf("project source changed: %v", err)
	}
}

func TestAddRequiresExistingEligibleConfiguredLibrarySkill(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if err := os.RemoveAll(skill.SourcePath); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing source = %v", err)
	}
	if err := os.WriteFile(skill.SourcePath, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("file source = %v", err)
	}
	if err := os.Remove(skill.SourcePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(skill.SourcePath, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("invalid source = %v", err)
	}
}

func TestForkManyRejectsDuplicateTargets(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ForkMany(project, skill.Identifier, []adapter.Target{adapter.Codex, adapter.Codex}); err == nil {
		t.Fatal("fork with a repeated target unexpectedly succeeded")
	}
	a, _ := adapter.For(adapter.Codex)
	if got, err := os.Readlink(a.ProjectSkillPath(project, skill.Identifier)); err != nil || got != skill.SourcePath {
		t.Fatalf("partial fork was not rolled back: %q, %v", got, err)
	}
}

func TestAddRejectsDuplicateTargetsBeforeMutation(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex, adapter.Codex}); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Add = %v", err)
	}
	a, _ := adapter.For(adapter.Codex)
	if _, err := os.Lstat(a.ProjectSkillPath(project, skill.Identifier)); !os.IsNotExist(err) {
		t.Fatalf("duplicate activation mutated target: %v", err)
	}
}

func TestForkManyRestoresAllLinksWhenSecondPublicationFails(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc.BeforePublish = func(string) error {
		calls++
		if calls == 2 {
			return errors.New("publish failure")
		}
		return nil
	}
	if _, err := svc.ForkMany(project, skill.Identifier, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); err == nil {
		t.Fatal("ForkMany unexpectedly succeeded")
	}
	for _, target := range []adapter.Target{adapter.ClaudeCode, adapter.Codex} {
		a, _ := adapter.For(target)
		if got, err := os.Readlink(a.ProjectSkillPath(project, skill.Identifier)); err != nil || got != skill.SourcePath {
			t.Fatalf("%s not restored: %q, %v", target, got, err)
		}
	}
}

func TestForkManyRejectsSecondProjectParentSwapWithoutExternalMutation(t *testing.T) {
	root, project, skill := fixture(t)
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(root, "external", "skills")
	if err := os.MkdirAll(external, 0o755); err != nil {
		t.Fatal(err)
	}
	externalTarget := filepath.Join(root, "external", "owner")
	if err := os.MkdirAll(externalTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	externalPath := filepath.Join(external, skill.Identifier)
	if err := os.Symlink(externalTarget, externalPath); err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc.BeforePublish = func(step string) error {
		if step != "fork-published" {
			return nil
		}
		calls++
		if calls != 1 {
			return nil
		}
		codexRoot := filepath.Join(project, ".codex")
		if err := os.Rename(codexRoot, codexRoot+".real"); err != nil {
			return err
		}
		return os.Symlink(filepath.Dir(external), codexRoot)
	}
	if _, err := svc.ForkMany(project, skill.Identifier, []adapter.Target{adapter.ClaudeCode, adapter.Codex}); err == nil {
		t.Fatal("ForkMany unexpectedly succeeded after parent swap")
	}
	if got, err := os.Readlink(externalPath); err != nil || got != externalTarget {
		t.Fatalf("external owner changed: %q, %v", got, err)
	}
	claude, _ := adapter.For(adapter.ClaudeCode)
	if got, err := os.Readlink(claude.ProjectSkillPath(project, skill.Identifier)); err != nil || got != skill.SourcePath {
		t.Fatalf("first fork target was not restored: %q, %v", got, err)
	}
}

func TestAdoptRefusesProjectEditAfterCopyIsStaged(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(step string) error {
		if step == "adopt-staged" {
			return os.WriteFile(filepath.Join(local.SourcePath, "edit"), []byte("user"), 0o644)
		}
		return nil
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Adopt = %v", err)
	}
	if _, err := os.Lstat(local.SourcePath); err != nil {
		t.Fatalf("project skill was removed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(local.SourcePath, "edit")); err != nil || string(got) != "user" {
		t.Fatalf("concurrent edit was not preserved: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(library, "demo")); !os.IsNotExist(err) {
		t.Fatalf("staged library copy was retained: %v", err)
	}
}

func TestAdoptPreservesLibraryEditAfterVerifiedPublication(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(step string) error {
		if step != "adopt-staged" {
			return nil
		}
		if err := os.WriteFile(filepath.Join(library, "demo", "user-note.txt"), []byte("keep me"), 0o644); err != nil {
			return err
		}
		return errors.New("stop after concurrent library edit")
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); err == nil {
		t.Fatal("Adopt unexpectedly succeeded after the library edit")
	}
	if got, err := os.ReadFile(filepath.Join(library, "demo", "user-note.txt")); err != nil || string(got) != "keep me" {
		t.Fatalf("concurrent library edit was removed: %q, %v", got, err)
	}
	if _, err := os.Lstat(local.SourcePath); err != nil {
		t.Fatalf("original project Skill was removed: %v", err)
	}
}

func TestAdoptRejectsProjectParentSwapBeforeLinkPublication(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	external := filepath.Join(root, "external", "skills")
	if err := os.MkdirAll(external, 0o755); err != nil {
		t.Fatal(err)
	}
	externalTarget := filepath.Join(root, "external", "owner")
	if err := os.MkdirAll(externalTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	externalPath := filepath.Join(external, "demo")
	if err := os.Symlink(externalTarget, externalPath); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(step string) error {
		if step != "adopt-staged" {
			return nil
		}
		codexRoot := filepath.Join(project, ".codex")
		if err := os.Rename(codexRoot, codexRoot+".real"); err != nil {
			return err
		}
		return os.Symlink(filepath.Dir(external), codexRoot)
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); err == nil {
		t.Fatal("Adopt unexpectedly succeeded after parent swap")
	}
	if got, err := os.Readlink(externalPath); err != nil || got != externalTarget {
		t.Fatalf("external owner changed: %q, %v", got, err)
	}
	if _, err := os.Stat(local.SourcePath); err != nil {
		t.Fatalf("original project tree missing: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(library, "demo")); !os.IsNotExist(err) {
		t.Fatalf("library copy remained after rejected adoption: %v", err)
	}
}

func TestAdoptPreservesEditCreatedAfterProjectTreeMovesAside(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(step string) error {
		if step == "adopt-moved" {
			if err := os.MkdirAll(local.SourcePath, 0o755); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(local.SourcePath, "edit"), []byte("user"), 0o644)
		}
		return nil
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Adopt = %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(local.SourcePath, "edit")); err != nil || string(got) != "user" {
		t.Fatalf("post-move edit was not preserved: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(library, "demo")); !os.IsNotExist(err) {
		t.Fatalf("library copy was retained: %v", err)
	}
}

func TestAdoptPreservesMovedOriginalWhenDestinationIsRecreated(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	if err := os.WriteFile(filepath.Join(local.SourcePath, "resource"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(step string) error {
		if step == "adopt-moved" {
			if err := os.MkdirAll(local.SourcePath, 0o755); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(local.SourcePath, "edit"), []byte("user"), 0o644)
		}
		return nil
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Adopt = %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(local.SourcePath, "edit")); err != nil || string(got) != "user" {
		t.Fatalf("concurrent edit = %q, %v", got, err)
	}
	matches, err := filepath.Glob(local.SourcePath + ".skill-manager-recovery-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("recovery path = %#v, %v", matches, err)
	}
	if got, err := os.ReadFile(filepath.Join(matches[0], "resource")); err != nil || string(got) != "original" {
		t.Fatalf("original resource = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(matches[0], "SKILL.md")); err != nil {
		t.Fatalf("original SKILL.md missing: %v", err)
	}
	assertNoAdoptionStages(t, filepath.Dir(local.SourcePath))
}

func TestAdoptKeepsPreviousStageWhenRecoveryPublicationFails(t *testing.T) {
	root := t.TempDir()
	project, library := filepath.Join(root, "project"), filepath.Join(root, "library")
	local := writeSkill(t, filepath.Join(project, ".codex", "skills", "demo"), "demo")
	if err := os.WriteFile(filepath.Join(local.SourcePath, "resource"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(library, operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(step string) error {
		switch step {
		case "adopt-moved":
			if err := os.MkdirAll(local.SourcePath, 0o755); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(local.SourcePath, "edit"), []byte("user"), 0o644)
		case "adopt-recovery":
			return errors.New("recovery publication failure")
		}
		return nil
	}
	if _, err := svc.Adopt(project, adapter.Codex, "demo"); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("Adopt = %v", err)
	}
	stages, err := filepath.Glob(filepath.Join(filepath.Dir(local.SourcePath), ".skill-manager-stage-*", "previous"))
	if err != nil || len(stages) != 1 {
		t.Fatalf("unrecovered previous = %#v, %v", stages, err)
	}
	if got, err := os.ReadFile(filepath.Join(stages[0], "resource")); err != nil || string(got) != "original" {
		t.Fatalf("previous resource = %q, %v", got, err)
	}
}

func assertNoAdoptionStages(t *testing.T, parent string) {
	t.Helper()
	stages, err := filepath.Glob(filepath.Join(parent, ".skill-manager-stage-*"))
	if err != nil || len(stages) != 0 {
		t.Fatalf("stages = %#v, %v", stages, err)
	}
}

func fixture(t *testing.T) (string, string, catalog.Skill) {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "project")
	skill := writeSkill(t, filepath.Join(root, "library", "demo"), "demo")
	skill.Compatibility = []string{string(adapter.ClaudeCode)}
	return root, project, skill
}
func writeSkill(t *testing.T, dir, id string) catalog.Skill {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: demo\ndescription: demo\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return catalog.Skill{Identifier: id, SourcePath: dir}
}

func assertCapturedOriginal(t *testing.T, journal *operation.Journal, name, want string) {
	t.Helper()
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(journal.Path), ".skill-manager-journal", "*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("captured prior content = %#v, %v; want one recoverable snapshot", backups, err)
	}
	if got, err := os.ReadFile(filepath.Join(backups[0], name)); err != nil || string(got) != want {
		t.Fatalf("captured prior content = %q, %v", got, err)
	}
}
func hasStatus(items []lifecycle.Item, id string, status lifecycle.Status) bool {
	for _, item := range items {
		if item.Identifier == id && item.Status == status {
			return true
		}
	}
	return false
}

func TestAddReplaceStrategyRequiresForce(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	_, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}, lifecycle.Options{Conflict: lifecycle.ConflictReplace})
	if err == nil || !errors.Is(err, lifecycle.ErrForceRequired) {
		t.Fatalf("Add error = %v, want force requirement", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("unmanaged path was changed: %v", err)
	}
}

func TestAddReplaceForceReplacesUnmanagedDirectoryAndUndoRestores(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(path, "SKILL.md")
	if err := os.WriteFile(original, []byte("unmanaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	var preview operation.Plan
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(p operation.Plan) bool { preview = p; return true })
	opts := lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}, opts); err != nil {
		t.Fatal(err)
	}
	got, err := os.Readlink(path)
	if err != nil || got != skill.SourcePath {
		t.Fatalf("link = %q, %v; want link to %s", got, err, skill.SourcePath)
	}
	if len(preview.Changes) != 1 || preview.Changes[0].Action != "replace conflicting path with absolute link" {
		t.Fatalf("changes = %#v, want one replace change", preview.Changes)
	}
	if err := svc.Undo(); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(original)
	if err != nil || string(restored) != "unmanaged" {
		t.Fatalf("undo restored %q, %v; want original unmanaged content", restored, err)
	}
	if _, err := os.Lstat(path); err != nil || infoIsLink(t, path) {
		t.Fatalf("path after undo = %v", err)
	}
}

func TestAddManyReplaceForceReplacesConflictingLinks(t *testing.T) {
	root, project, one := fixture(t)
	two := writeSkill(t, filepath.Join(root, "library", "two"), "two")
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, two.Identifier)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("plain file"), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := operation.New(filepath.Join(root, "j.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, func(operation.Plan) bool { return true })
	opts := lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}
	if _, err := svc.AddMany(project, []catalog.Skill{one, two}, []adapter.Target{adapter.Codex}, opts); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{one.Identifier, two.Identifier} {
		if _, err := os.Readlink(filepath.Join(project, ".codex", "skills", id)); err != nil {
			t.Fatalf("%s not a link: %v", id, err)
		}
	}
	if err := svc.Undo(); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || string(restored) != "plain file" {
		t.Fatalf("undo restored %q, %v; want original file content", restored, err)
	}
}

func TestAddManyReplacementKeepsContentEditedAfterPlanReview(t *testing.T) {
	root, project, skill := fixture(t)
	target, _ := adapter.For(adapter.Codex)
	destination := target.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	ownerPath := filepath.Join(destination, "owner.txt")
	if err := os.WriteFile(ownerPath, []byte("reviewed"), 0o644); err != nil {
		t.Fatal(err)
	}
	approved, err := operation.FingerprintPath(destination)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ownerPath, []byte("edited after review"), 0o644); err != nil {
		t.Fatal(err)
	}
	service := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return true })
	options := lifecycle.Options{
		Conflict: lifecycle.ConflictReplace, Force: true,
		ExpectedConflictFingerprints: map[string]string{destination: approved},
	}
	if _, err := service.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}, options); !errors.Is(err, lifecycle.ErrUnsafePath) {
		t.Fatalf("AddMany edited conflict error = %v, want stale conflict", err)
	}
	if got, err := os.ReadFile(ownerPath); err != nil || string(got) != "edited after review" {
		t.Fatalf("edited conflict content = %q, %v; it must remain intact", got, err)
	}
}

func TestAddReplaceNotConfirmedLeavesConflict(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), func(operation.Plan) bool { return false })
	opts := lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}
	if _, err := svc.Add(project, skill, []adapter.Target{adapter.Codex}, opts); !errors.Is(err, operation.ErrNotConfirmed) {
		t.Fatalf("Add error = %v, want confirmation refusal", err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("conflicting directory changed: %v", err)
	}
}

func infoIsLink(t *testing.T, path string) bool {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode()&os.ModeSymlink != 0
}

func TestPreviewManyIsReadOnlyAndApplyManyRequiresConfirmation(t *testing.T) {
	root, project, skill := fixture(t)
	targets := []adapter.Target{adapter.Codex}
	journal := operation.New(filepath.Join(root, "journal.json"))
	svc := lifecycle.New(filepath.Join(root, "library"), journal, nil)

	plan, err := svc.PreviewMany(project, []catalog.Skill{skill}, targets)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(project, ".codex", "skills", skill.Identifier)
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("preview created link: %v", err)
	}
	if _, ok, err := journal.Latest(); err != nil || ok {
		t.Fatalf("preview journal state = (%v, %v), want no entry", ok, err)
	}
	if _, err := svc.ApplyMany(project, []catalog.Skill{skill}, targets, plan, false); !errors.Is(err, operation.ErrNotConfirmed) {
		t.Fatalf("unconfirmed apply error = %v", err)
	}
	if _, err := svc.ApplyMany(project, []catalog.Skill{skill}, targets, plan, true); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(link); err != nil || got != skill.SourcePath {
		t.Fatalf("link = %q, %v", got, err)
	}
	if _, ok, err := journal.Latest(); err != nil || !ok {
		t.Fatalf("successful apply journal state = (%v, %v), want entry", ok, err)
	}
}

func TestApplyManyRejectsChangedPlanWithoutReplacingDestination(t *testing.T) {
	root, project, skill := fixture(t)
	targets := []adapter.Target{adapter.Codex}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "journal.json")), nil)
	plan, err := svc.PreviewMany(project, []catalog.Skill{skill}, targets)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(project, ".codex", "skills", skill.Identifier)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("user data"), 0o644); err != nil {
		t.Fatal(err)
	}
	current, err := svc.ApplyMany(project, []catalog.Skill{skill}, targets, plan, true)
	if !errors.Is(err, lifecycle.ErrPlanChanged) {
		t.Fatalf("apply error = %v, want plan changed", err)
	}
	if len(current.Changes) != 1 || current.Changes[0].Action != "refuse conflicting destination" {
		t.Fatalf("updated plan = %#v", current)
	}
	contents, err := os.ReadFile(link)
	if err != nil || string(contents) != "user data" {
		t.Fatalf("destination contents = %q, %v", contents, err)
	}
}

func TestAddManyRestoresConflictWhenReplacementPublishFails(t *testing.T) {
	root, project, skill := fixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.ProjectSkillPath(project, skill.Identifier)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("user-owned content"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := lifecycle.New(filepath.Join(root, "library"), operation.New(filepath.Join(root, "j.json")), func(operation.Plan) bool { return true })
	svc.BeforePublish = func(string) error { return errors.New("publish denied") }
	options := lifecycle.Options{Conflict: lifecycle.ConflictReplace, Force: true}
	if _, err := svc.AddMany(project, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}, options); err == nil {
		t.Fatal("AddMany unexpectedly succeeded")
	}
	contents, err := os.ReadFile(path)
	if err != nil || string(contents) != "user-owned content" {
		t.Fatalf("conflicting destination after failed replacement = %q, %v", contents, err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("original destination was not restored: %v", err)
	}
}
