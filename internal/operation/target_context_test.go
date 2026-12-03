package operation_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/operation"
)

func TestTargetContextsPersistAndBindUndoConfirmation(t *testing.T) {
	root := t.TempDir()
	paths := []string{filepath.Join(root, ".hermes", "skills", "demo"), filepath.Join(root, ".agents", "skills", "demo")}
	contexts := []map[string]string{
		{"agent": "hermes", "entry": ".agents/skills", "scope": "project", "targetRoot": root, "targetPath": paths[1], "profile": "work"},
		{"agent": "hermes", "entry": ".hermes/skills", "scope": "project", "targetRoot": root, "targetPath": paths[0], "profile": "work"},
	}
	data, _ := json.Marshal(map[string]any{"operation": "activate", "targetContexts": contexts})
	var plan operation.Plan
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(root, "journal.json")
	j := operation.New(journalPath)
	before, err := j.Capture(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte("managed"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	after, err := j.Capture(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.RecordPlanWithEvidence(plan, before, after, nil, "batch-1", nil); err != nil {
		t.Fatal(err)
	}
	// The same targets in a different order identify the same batch.
	contexts[0], contexts[1] = contexts[1], contexts[0]
	reordered, _ := json.Marshal(map[string]any{"operation": "activate", "targetContexts": contexts})
	var retry operation.Plan
	if err := json.Unmarshal(reordered, &retry); err != nil {
		t.Fatal(err)
	}
	if err := j.RecordPlanWithEvidence(retry, before, after, nil, "batch-1", nil); err != nil {
		t.Fatalf("reordered retry: %v", err)
	}
	contexts[0], contexts[1] = contexts[1], contexts[0]
	// Reopen from disk and ensure preview is read-only and retains both targets.
	j = operation.New(journalPath)
	bytesBefore, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := j.PreviewUndo()
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(preview)
	var got struct {
		TargetContexts []map[string]string `json:"targetContexts"`
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.TargetContexts, contexts) {
		t.Fatalf("preview contexts = %#v, want %#v", got.TargetContexts, contexts)
	}
	bytesAfter, _ := os.ReadFile(journalPath)
	if !reflect.DeepEqual(bytesBefore, bytesAfter) {
		t.Fatal("preview modified journal")
	}
	var confirmed operation.Plan
	err = j.UndoLatest(func(p operation.Plan) bool { confirmed = p; return false })
	if !errors.Is(err, operation.ErrNotConfirmed) || !reflect.DeepEqual(preview, confirmed) {
		t.Fatalf("confirmation = %#v, error %v; preview %#v", confirmed, err, preview)
	}
	// A changed context with identical snapshots is not an idempotent retry.
	contexts[0]["profile"] = "other"
	data, _ = json.Marshal(map[string]any{"operation": "activate", "targetContexts": contexts})
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	if err := j.RecordPlanWithEvidence(plan, before, after, nil, "batch-1", nil); err == nil {
		t.Fatal("accepted same batch with different context")
	}
	bytesAfter, _ = os.ReadFile(journalPath)
	if !reflect.DeepEqual(bytesBefore, bytesAfter) {
		t.Fatal("rejected retry modified journal")
	}
	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(p, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	// Another writer changes only the saved context after the operator's
	// preview. The locked confirmation must see the new value and reject it.
	var entries []map[string]any
	if err := json.Unmarshal(bytesBefore, &entries); err != nil {
		t.Fatal(err)
	}
	saved := entries[0]["targetContexts"].([]any)
	saved[0].(map[string]any)["profile"] = "changed"
	changed, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journalPath, changed, 0600); err != nil {
		t.Fatal(err)
	}
	err = j.UndoLatest(func(current operation.Plan) bool { return reflect.DeepEqual(current, preview) })
	if !errors.Is(err, operation.ErrNotConfirmed) {
		t.Fatalf("changed context undo: %v", err)
	}
	actual, err := os.ReadFile(journalPath)
	if err != nil || !reflect.DeepEqual(actual, changed) {
		t.Fatalf("rejected undo modified journal: %v", err)
	}
	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(p, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(journalPath, bytesBefore, 0600); err != nil {
		t.Fatal(err)
	}
	if err := j.UndoLatest(func(current operation.Plan) bool { return reflect.DeepEqual(current, preview) }); err != nil {
		t.Fatalf("undo reviewed context: %v", err)
	}
	for _, p := range paths {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("undo destination %s: %v", p, err)
		}
	}
}

func TestTargetContextRejectsDuplicateAndUnrelatedSnapshots(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	for _, contexts := range [][]map[string]string{
		{{"agent": "codex", "scope": "project", "targetRoot": root, "targetPath": target}, {"agent": "codex", "scope": "project", "targetRoot": root, "targetPath": target}},
		{{"agent": "codex", "scope": "project", "targetRoot": root, "targetPath": filepath.Join(root, "other")}},
	} {
		data, _ := json.Marshal(map[string]any{"operation": "activate", "targetContexts": contexts})
		var plan operation.Plan
		if err := json.Unmarshal(data, &plan); err != nil {
			t.Fatal(err)
		}
		j := operation.New(filepath.Join(root, "journal.json"))
		snap := []operation.Snapshot{{Path: target}}
		if err := j.RecordPlan(plan, snap, snap); err == nil {
			t.Fatalf("accepted invalid contexts %#v", contexts)
		}
	}
}

func TestTargetContextRejectsDestinationOutsideRoot(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "project-other", "skills", "demo")
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	plan := operation.NewPlan("activate")
	plan.TargetContexts = []operation.TargetContext{{Agent: "codex", Scope: "project", TargetRoot: filepath.Join(root, "project"), TargetPath: target}}
	j := operation.New(filepath.Join(root, "journal.json"))
	snap := []operation.Snapshot{{Path: target}}
	if err := j.RecordPlan(plan, snap, snap); err == nil {
		t.Fatal("accepted a destination outside the declared root")
	}
	entry := operation.Entry{Version: "v1", ResourceKind: "skill", Operation: "activate", Before: snap, After: snap, TargetContexts: plan.TargetContexts}
	data, err := json.Marshal([]operation.Entry{entry})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(j.Path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := j.Latest(); err == nil {
		t.Fatal("loaded a destination outside the declared root")
	}
	got, err := os.ReadFile(j.Path)
	if err != nil || !reflect.DeepEqual(got, data) {
		t.Fatalf("rejected journal was changed: %v", err)
	}
}
