//go:build darwin || linux

package cli_test

import (
	"bytes"
	"io"

	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/AllenMuu/skill-manager/internal/cli"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AllenMuu/skill-manager/internal/memory"
	"github.com/AllenMuu/skill-manager/internal/memorypipeline"
)

func resolverCLIFixture(t *testing.T) (configPath, project, id, proposalID string) {
	t.Helper()
	configuration, _, root := structuredCLIConfig(t)
	project, e := filepath.EvalSymlinks(root)
	if e != nil {
		t.Fatal(e)
	}
	id = "project-legacy-fixture"
	data, _ := json.Marshal([]memory.ProjectIdentity{{ID: id, Directory: project}})
	if e = os.WriteFile(configuration+".projects.json", data, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := memorypipeline.InitializeProject(project)
	if e != nil {
		t.Fatal(e)
	}
	ev := memorypipeline.RunEvidence{Ref: memorypipeline.RunEvidenceRef{ProjectID: id, Runtime: "fixture", NativeRunID: "legacy-proposal", CreatedAt: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)}, Status: "completed", SummaryText: "Legacy pipeline summary.", Discoveries: []string{"Stable pipeline proposal survives an alias."}}
	ref, e := memorypipeline.ReferenceFor(ev)
	if e != nil {
		t.Fatal(e)
	}
	ev.Ref = ref
	if _, e = store.ImportEvidence(t.Context(), ref); e != nil {
		t.Fatal(e)
	}
	extraction, e := memorypipeline.ExtractEvidence(ev)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Consolidate(t.Context(), extraction); e != nil {
		t.Fatal(e)
	}
	found, e := store.Search(t.Context(), id, "stable pipeline", 10)
	if e != nil || len(found) != 1 {
		t.Fatal(found, e)
	}
	proposal, e := store.Propose(t.Context(), id, found[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	return configuration, project, id, proposal.ID
}
func TestProjectV1UpgradeAliasUsesOneDatabaseAndSelectedWorktreeTasks(t *testing.T) {
	configPath, project, id, proposalID := resolverCLIFixture(t)
	run := func(args ...string) string {
		t.Helper()
		out, e := executeStructuredMemory(t, configPath, "", args...)
		if e != nil {
			t.Fatalf("%v: %s %v", args, out, e)
		}
		return out
	}
	original, e := os.ReadFile(configPath + ".projects.json")
	if e != nil {
		t.Fatal(e)
	}
	out := run("memory", "project", "registry", "upgrade")
	if !strings.Contains(out, id) || !strings.Contains(out, project) {
		t.Fatal(out)
	}
	unchanged, _ := os.ReadFile(configPath + ".projects.json")
	if string(original) != string(unchanged) {
		t.Fatal("upgrade preview wrote registry")
	}
	run("memory", "project", "registry", "upgrade", "--yes")
	// Exercise an actual linked worktree, not a basename/remote heuristic.
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", project, "-c", "core.hooksPath=/dev/null", "-c", "user.name=Resolver Fixture", "-c", "user.email=fixture@example.invalid"}, args...)...)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("git %v: %s %v", args, b, e)
		}
	}
	git("init", "--initial-branch=main")
	git("commit", "--allow-empty", "-m", "fixture")
	alias := filepath.Join(t.TempDir(), "linked-worktree")
	git("worktree", "add", "-b", "fixture-alias", alias)
	alias, e = filepath.EvalSymlinks(alias)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(filepath.Join(alias, ".agent-manager"), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(alias, ".agent-manager", "project.yaml"), []byte("schema_version: 1\nproject_id: "+id+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	out, e = executeStructuredMemory(t, configPath, "", "memory", "project", "resolve", "--target", alias)
	if !errors.Is(e, memory.ErrProjectUnresolved) || !strings.Contains(e.Error(), "alias add") {
		t.Fatalf("unregistered worktree: %s %v", out, e)
	}
	run("memory", "project", "alias", "add", id, "--project", alias, "--yes")
	run("memory", "add", "--project", project, "--type", "FACT", "--source", "fixture", "--content", "Canonical identity remains stable", "--yes")
	for _, selected := range []string{project, alias} {
		out = run("memory", "project", "resolve", "--target", selected)
		var resolution memory.ProjectResolution
		if e = json.Unmarshal([]byte(out), &resolution); e != nil || resolution.Projects[0].ID != id || resolution.Projects[0].PipelineRoot.Directory != project {
			t.Fatal(out, e)
		}
		out = run("memory", "search", "Canonical identity", "--project", selected)
		if !strings.Contains(out, "Canonical identity remains stable") {
			t.Fatal(out)
		}
		out = run("memory", "pipeline", "proposal", "list", "--project", selected)
		if !strings.Contains(out, proposalID) || !strings.Contains(out, "pending") {
			t.Fatal(out)
		}
		out = run("memory", "pipeline", "search", "stable pipeline", "--project", selected)
		if !strings.Contains(out, "survives an alias") {
			t.Fatal(out)
		}
		out = run("memory", "pipeline", "summary", "--project", selected)
		if !strings.Contains(out, "Legacy pipeline summary") {
			t.Fatal(out)
		}
		out = run("memory", "pipeline", "candidates", "list", "--project", selected)
		if strings.TrimSpace(out) != "[]" {
			t.Fatal(out)
		}
		taskSummary := "Canonical identity remains stable " + filepath.Base(selected)
		run("task", "init", "--project", selected, "--id", "resolver-task", "--summary", taskSummary)
		out = run("roles", "context", "resolver-task", "--project", selected, "--role", "planner", "--agent", "codex")
		if !strings.Contains(out, taskSummary) || !strings.Contains(out, "Legacy pipeline summary") || !strings.Contains(out, "Canonical identity remains stable") {
			t.Fatal(out)
		}
	}
	if _, e = os.Stat(filepath.Join(alias, ".agent-manager", "memory.db")); !os.IsNotExist(e) {
		t.Fatalf("alias created a second DB: %v", e)
	}
	run("memory", "pipeline", "init", "--project", alias, "--yes")
	if _, e = os.Stat(filepath.Join(alias, ".agent-manager", "memory.db")); !os.IsNotExist(e) {
		t.Fatal("alias init created a second DB")
	}
}
func TestPipelineInitCompatibilityPreviewExitAndNoDatabaseReads(t *testing.T) {
	configPath, _, project := structuredCLIConfig(t)
	if _, e := executeStructuredMemory(t, configPath, "", "memory", "project", "register", "--project", project, "--yes"); e != nil {
		t.Fatal(e)
	}
	database := filepath.Join(project, ".agent-manager", "memory.db")
	for _, args := range [][]string{
		{"memory", "project", "resolve", "--target", project},
		{"memory", "pipeline", "init", "--project", project, "--preview"},
		{"memory", "pipeline", "summary", "--project", project},
		{"memory", "pipeline", "search", "foo", "--project", project},
		{"memory", "pipeline", "proposal", "list", "--project", project},
		{"memory", "pipeline", "candidates", "list", "--project", project},
		{"roles", "context", "no-db", "--project", project, "--role", "planner", "--agent", "codex"},
	} {
		out, e := executeStructuredMemory(t, configPath, "", args...)
		if strings.Contains(strings.Join(args, " "), "pipeline") && args[2] != "init" {
			if !errors.Is(e, memorypipeline.ErrPipelineNotInitialized) {
				t.Fatal(args, out, e)
			}
		} else if e != nil {
			t.Fatal(args, out, e)
		}
		if args[1] == "pipeline" && args[2] == "init" && (!strings.Contains(out, "pipelineRoot") || !strings.Contains(out, "revision")) {
			t.Fatal(out)
		}
		if _, e = os.Stat(database); !os.IsNotExist(e) {
			t.Fatalf("read created DB: %v", args)
		}
	}
	for _, input := range []string{"", "n\n"} {
		if _, e := executeStructuredMemory(t, configPath, input, "memory", "pipeline", "init", "--project", project, "--confirm"); !errors.Is(e, memory.ErrNotConfirmed) {
			t.Fatal(e)
		}
	}
	if _, e := executeStructuredMemory(t, configPath, "", "memory", "pipeline", "init", "--project", project, "--expected-revision", "999"); !errors.Is(e, memory.ErrProjectStale) {
		t.Fatal(e)
	}
	out, e := executeStructuredMemory(t, configPath, "", "memory", "pipeline", "init", "--project", project)
	var initialized map[string]any
	if e != nil || json.Unmarshal([]byte(out), &initialized) != nil || initialized["initialized"] != true || initialized["pipelineRoot"] == nil {
		t.Fatal(out, e)
	}
	if _, e = os.Stat(database); e != nil {
		t.Fatal(e)
	}
}
func TestPipelinePhysicalMoveRequiresExplicitRebindAndKeepsPendingProposal(t *testing.T) {
	configPath, project, id, proposalID := resolverCLIFixture(t)
	run := func(args ...string) string {
		t.Helper()
		out, e := executeStructuredMemory(t, configPath, "", args...)
		if e != nil {
			t.Fatal(args, out, e)
		}
		return out
	}
	run("memory", "project", "registry", "upgrade", "--yes")
	moved := project + "-moved"
	if e := os.Rename(project, moved); e != nil {
		t.Fatal(e)
	}
	run("memory", "project", "relocate", id, "--project", moved, "--yes")
	if _, e := executeStructuredMemory(t, configPath, "", "memory", "pipeline", "init", "--project", moved); !errors.Is(e, memory.ErrProjectStale) {
		t.Fatal(e)
	}
	original, _ := os.ReadFile(configPath + ".projects.json")
	out := run("memory", "project", "pipeline", "rebind", id, "--project", moved)
	if !strings.Contains(out, proposalID) || !strings.Contains(out, "digest") {
		t.Fatal(out)
	}
	unchanged, _ := os.ReadFile(configPath + ".projects.json")
	if string(original) != string(unchanged) {
		t.Fatal("rebind preview mutated registry")
	}
	run("memory", "project", "pipeline", "rebind", id, "--project", moved, "--yes")
	out = run("memory", "pipeline", "proposal", "list", "--project", moved)
	if !strings.Contains(out, proposalID) || !strings.Contains(out, "pending") {
		t.Fatal(out)
	}
	clone := t.TempDir()
	run("memory", "project", "alias", "add", id, "--project", clone, "--yes")
	if _, e := executeStructuredMemory(t, configPath, "", "memory", "project", "pipeline", "rebind", id, "--project", clone, "--yes"); e == nil {
		t.Fatal("new clone rebound data root")
	}
	if _, e := os.Stat(filepath.Join(clone, ".agent-manager", "memory.db")); !os.IsNotExist(e) {
		t.Fatal("clone created DB")
	}
}
func TestNativeImportPreservesAliasCWDAndHashAndRejectsNestedForeign(t *testing.T) {
	configPath, project, id, _ := resolverCLIFixture(t)
	run := func(args ...string) string {
		t.Helper()
		out, e := executeStructuredMemory(t, configPath, "", args...)
		if e != nil {
			t.Fatal(args, out, e)
		}
		return out
	}
	run("memory", "project", "registry", "upgrade", "--yes")
	alias, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	run("memory", "project", "alias", "add", id, "--project", alias, "--yes")
	sources := t.TempDir()
	writeSession := func(name, cwd string) string {
		t.Helper()
		meta, _ := json.Marshal(map[string]any{"type": "session_meta", "timestamp": "2026-11-30T00:00:00Z", "payload": map[string]any{"id": name, "cwd": cwd, "timestamp": "2026-11-30T00:00:00Z"}})
		data := string(meta) + "\n" + `{"type":"event_msg","timestamp":"2026-11-30T00:01:00Z","payload":{"type":"task_complete"}}` + "\n"
		if e := os.WriteFile(filepath.Join(sources, name+".jsonl"), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
		sum := sha256.Sum256([]byte(data))
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	digests := map[string]string{"main": writeSession("main", project), "alias": writeSession("alias", alias)}
	imported := run("memory", "pipeline", "import", "--project", alias, "--codex-sessions-dir", sources)
	var refs []memorypipeline.RunEvidenceRef
	if e = json.Unmarshal([]byte(imported), &refs); e != nil || len(refs) != 2 {
		t.Fatal(imported, e)
	}
	for _, selected := range []string{project, alias} {
		for _, ref := range refs {
			out := run("memory", "pipeline", "evidence", ref.ID, "--project", selected, "--codex-sessions-dir", sources)
			var ev memorypipeline.RunEvidence
			if e = json.Unmarshal([]byte(out), &ev); e != nil {
				t.Fatal(e)
			}
			expectedCWD := project
			if ref.NativeRunID == "alias" {
				expectedCWD = alias
			}
			if ev.WorkspaceCWD != expectedCWD || ev.SourceDigest != digests[ref.NativeRunID] || ev.Ref.ContentHash != ref.ContentHash || ev.Ref.ProjectID != id {
				t.Fatal(out)
			}
		}
	}
	child := filepath.Join(alias, "admin")
	if e = os.Mkdir(child, 0700); e != nil {
		t.Fatal(e)
	}
	run("memory", "project", "register", "--project", child, "--yes")
	writeSession("foreign", child)
	if _, e = executeStructuredMemory(t, configPath, "", "memory", "pipeline", "import", "--project", alias, "--codex-sessions-dir", sources); e == nil {
		t.Fatal("nested foreign CWD imported into parent")
	}
}

// A registered alias must find the pinned DB even without a canonical provider.
// Looking only for a DB in the selected worktree would lose the old summary.
func TestRoleAliasResolvesPipelineWithoutCanonicalProvider(t *testing.T) {
	configPath, project, id, _ := resolverCLIFixture(t)
	if _, err := executeStructuredMemory(t, configPath, "", "memory", "project", "registry", "upgrade", "--yes"); err != nil {
		t.Fatal(err)
	}
	alias := t.TempDir()
	if _, err := executeStructuredMemory(t, configPath, "", "memory", "project", "alias", "add", id, "--project", alias, "--yes"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("sync_mode: auto\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, selected := range []string{project, alias} {
		out, err := executeStructuredMemory(t, configPath, "", "roles", "context", "pipeline-only", "--project", selected, "--role", "planner", "--agent", "codex")
		if err != nil || !strings.Contains(out, "Legacy pipeline summary") {
			t.Fatalf("%s: %s %v", selected, out, err)
		}
	}
	if _, err := os.Stat(filepath.Join(alias, ".agent-manager", "memory.db")); !os.IsNotExist(err) {
		t.Fatal("alias acquired a second DB", err)
	}
}

type projectConfirmationReader struct {
	before func()
	read   bool
}

func (r *projectConfirmationReader) Read(p []byte) (int, error) {
	if r.read {
		return 0, io.EOF
	}
	r.read = true
	r.before()
	return copy(p, "y\n"), nil
}

func TestPipelineConfirmationRechecksPinnedRootThroughAlias(t *testing.T) {
	configPath, project, id, proposalID := resolverCLIFixture(t)
	for _, args := range [][]string{
		{"memory", "project", "registry", "upgrade", "--yes"},
	} {
		if _, err := executeStructuredMemory(t, configPath, "", args...); err != nil {
			t.Fatal(err)
		}
	}
	alias := t.TempDir()
	if _, err := executeStructuredMemory(t, configPath, "", "memory", "project", "alias", "add", id, "--project", alias, "--yes"); err != nil {
		t.Fatal(err)
	}
	command := cli.NewAgentManagerCommand()
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetIn(&projectConfirmationReader{before: func() {
		if err := os.Rename(project, project+"-original"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(project, 0700); err != nil {
			t.Fatal(err)
		}
	}})
	command.SetArgs([]string{"--config", configPath, "memory", "pipeline", "proposal", "reject", proposalID, "--project", alias})
	_, err := command.ExecuteC()
	if !errors.Is(err, memory.ErrProjectStale) {
		t.Fatalf("confirmation failed to recheck pipeline identity: %v; %s", err, out.String())
	}
	store, err := memorypipeline.OpenProjectStoreReadOnly(project + "-original")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	proposal, err := store.Proposal(t.Context(), id, proposalID)
	if err != nil || proposal.Status != memorypipeline.ProposalPending {
		t.Fatal(proposal, err)
	}
}

func TestPipelineRebindRejectsChangedDatabaseAndPreservesBinding(t *testing.T) {
	configPath, project, id, proposalID := resolverCLIFixture(t)
	run := func(args ...string) {
		t.Helper()
		if out, err := executeStructuredMemory(t, configPath, "", args...); err != nil {
			t.Fatal(out, err)
		}
	}
	run("memory", "project", "registry", "upgrade", "--yes")
	moved := project + "-moved"
	if err := os.Rename(project, moved); err != nil {
		t.Fatal(err)
	}
	run("memory", "project", "relocate", id, "--project", moved, "--yes")
	before, err := os.ReadFile(configPath + ".projects.json")
	if err != nil {
		t.Fatal(err)
	}
	command := cli.NewAgentManagerCommand()
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetIn(&projectConfirmationReader{before: func() {
		store, err := memorypipeline.OpenProjectStore(moved)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		if _, err = store.RejectProposal(t.Context(), id, proposalID, true); err != nil {
			t.Fatal(err)
		}
	}})
	command.SetArgs([]string{"--config", configPath, "memory", "project", "pipeline", "rebind", id, "--project", moved})
	_, err = command.ExecuteC()
	if !errors.Is(err, memory.ErrProjectStale) {
		t.Fatalf("changed DB confirmed: %v %s", err, out.String())
	}
	after, err := os.ReadFile(configPath + ".projects.json")
	if err != nil || string(before) != string(after) {
		t.Fatal("rejected rebind changed registry", err)
	}
	if _, err = executeStructuredMemory(t, configPath, "", "memory", "pipeline", "summary", "--project", moved); !errors.Is(err, memory.ErrProjectStale) {
		t.Fatal("old binding was lost", err)
	}
}

func TestPipelineRebindRejectsDatabaseWithoutOwner(t *testing.T) {
	configPath, project, id, _ := resolverCLIFixture(t)
	if _, err := executeStructuredMemory(t, configPath, "", "memory", "project", "registry", "upgrade", "--yes"); err != nil {
		t.Fatal(err)
	}
	moved := project + "-moved"
	if err := os.Rename(project, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := executeStructuredMemory(t, configPath, "", "memory", "project", "relocate", id, "--project", moved, "--yes"); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(moved, ".agent-manager")
	if err := os.Rename(state, state+"-original"); err != nil {
		t.Fatal(err)
	}
	empty, err := memorypipeline.InitializeProject(moved)
	if err != nil {
		t.Fatal(err)
	}
	if err = empty.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(configPath + ".projects.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = executeStructuredMemory(t, configPath, "", "memory", "project", "pipeline", "rebind", id, "--project", moved, "--yes"); !errors.Is(err, memorypipeline.ErrInvalidRequest) {
		t.Fatal(err)
	}
	after, err := os.ReadFile(configPath + ".projects.json")
	if err != nil || string(before) != string(after) {
		t.Fatal("ownerless DB rebound registry", err)
	}
	original, err := memorypipeline.OpenReadOnlyStore(filepath.Join(state+"-original", "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	proposals, err := original.ListProposals(t.Context(), id)
	if err != nil || len(proposals) != 1 || proposals[0].Status != memorypipeline.ProposalPending {
		t.Fatal(proposals, err)
	}
}
