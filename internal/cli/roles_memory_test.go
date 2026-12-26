//go:build darwin || linux

package cli_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/cli"
	"github.com/AllenMuu/skill-manager/internal/memory"
	"github.com/AllenMuu/skill-manager/internal/memory/mem0"
	"github.com/AllenMuu/skill-manager/internal/taskcontext"
)

func roleWriteFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func roleCLICommand(args ...string) (string, error) {
	cmd := cli.NewAgentManagerCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	_, err := cmd.ExecuteC()
	return out.String(), err
}

func roleCLIArgs(project, library string) []string {
	return []string{"roles", "context", "ordinary-task", "--project", project, "--role", "planner", "--agent", "codex", "--library", library, "--skill", "helper"}
}

// A working Mem0 endpoint makes accidental remote reads visible. Roles should
// never open this provider for a task/Skill-only context.
func roleMem0Fixture(t *testing.T) (configuration, project, library string, calls *atomic.Int32) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	configuration = filepath.Join(t.TempDir(), "config.yaml")
	project, library = t.TempDir(), t.TempDir()
	calls = &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	t.Cleanup(server.Close)
	data, err := json.Marshal(map[string]any{"endpoint": server.URL, "contract": mem0.ContractVersion, "allowNetwork": true})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ROLES_MEM0_FIXTURE", string(data))
	roleWriteFile(t, configuration, "memory:\n  version: v1\n  id: remote\n  provider: mem0\n  configuration:\n    kind: env\n    name: ROLES_MEM0_FIXTURE\n  scopes: [project]\n  capabilities: [read, search]\n")
	roleWriteFile(t, filepath.Join(library, "helper", "SKILL.md"), "---\nname: helper\ndescription: local guidance\n---\nUse the task inputs.\n")
	if out, err := roleCLICommand("task", "init", "--project", project, "--id", "ordinary-task", "--summary", "Ordinary role task"); err != nil {
		t.Fatal(out, err)
	}
	return
}

func assertRoleTaskAndSkill(t *testing.T, out string) taskcontext.Bundle {
	t.Helper()
	var handoff struct {
		Context taskcontext.Bundle `json:"context"`
	}
	if err := json.Unmarshal([]byte(out), &handoff); err != nil {
		t.Fatal(out, err)
	}
	if len(handoff.Context.Artifacts) != 1 || len(handoff.Context.Skills) != 1 || !strings.Contains(out, "Ordinary role task") {
		t.Fatalf("task/Skill context lost: %s", out)
	}
	return handoff.Context
}

func TestRolesMem0MemorylessContext(t *testing.T) {
	for _, state := range []string{"no-registry-git", "unrelated-registry", "no-provider-unrelated", "default-config", "explicit-override", "disabled"} {
		t.Run(state, func(t *testing.T) {
			configuration, project, library, calls := roleMem0Fixture(t)
			args := append([]string{"--config", configuration}, roleCLIArgs(project, library)...)
			switch state {
			case "no-registry-git":
				roleWriteFile(t, filepath.Join(project, ".git", "HEAD"), "ref: refs/heads/main\n")
			case "unrelated-registry", "no-provider-unrelated":
				if state == "no-provider-unrelated" {
					roleWriteFile(t, configuration, "sync_mode: auto\n")
				}
				registry, err := memory.OpenProjectRegistry(configuration + ".projects.json")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = registry.Register(t.Context(), t.TempDir(), true); err != nil {
					t.Fatal(err)
				}
			case "default-config":
				data, err := os.ReadFile(configuration)
				if err != nil {
					t.Fatal(err)
				}
				roleWriteFile(t, filepath.Join(os.Getenv("HOME"), ".agent-manager", "config.yaml"), string(data))
				args = roleCLIArgs(project, library)
			case "explicit-override":
				roleWriteFile(t, configuration+".projects.json", "broken default registry")
				registry := filepath.Join(t.TempDir(), "override.json")
				roleWriteFile(t, registry, "[]")
				args = append(args, "--memory-registry", registry)
			case "disabled":
				roleWriteFile(t, configuration+".projects.json", "unused broken registry")
				args = append(args, "--disable-memory-pipeline")
			}
			out, err := roleCLICommand(args...)
			if err != nil {
				t.Fatal(out, err)
			}
			bundle := assertRoleTaskAndSkill(t, out)
			if bundle.MemorySummary != nil || len(bundle.MemoryRecords) != 0 || calls.Load() != 0 {
				t.Fatalf("memoryless context accessed Memory: %s; calls=%d", out, calls.Load())
			}
			if _, err := os.Lstat(filepath.Join(project, ".agent-manager")); !os.IsNotExist(err) {
				t.Fatalf("role context created Memory state: %v", err)
			}
		})
	}
}

func TestRolesMem0RejectsUnsafeMemorylessContext(t *testing.T) {
	for _, state := range []string{"explicit-missing", "explicit-empty", "default-corrupt", "git-with-registry", "declaration", "invalid-declaration", "local-db", "state-link", "db-link", "registry-parent-link", "nested-parent-authority", "stale-child", "redirected-child"} {
		t.Run(state, func(t *testing.T) {
			configuration, project, library, calls := roleMem0Fixture(t)
			args := append([]string{"--config", configuration}, roleCLIArgs(project, library)...)
			stateDir := filepath.Join(project, ".agent-manager")
			switch state {
			case "explicit-missing":
				args = append(args, "--memory-registry", filepath.Join(t.TempDir(), "missing.json"))
			case "explicit-empty":
				args = append(args, "--memory-registry=")
			case "default-corrupt":
				data, err := os.ReadFile(configuration)
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(os.Getenv("HOME"), ".agent-manager", "config.yaml")
				roleWriteFile(t, path, string(data))
				roleWriteFile(t, path+".projects.json", "broken")
				args = roleCLIArgs(project, library)
			case "git-with-registry":
				roleWriteFile(t, configuration+".projects.json", "[]")
				roleWriteFile(t, filepath.Join(project, ".git", "HEAD"), "ref: refs/heads/main\n")
			case "declaration":
				roleWriteFile(t, filepath.Join(stateDir, "project.yaml"), "schema_version: 1\nproject_id: unregistered\n")
			case "invalid-declaration":
				roleWriteFile(t, filepath.Join(project, ".git", "HEAD"), "main")
				roleWriteFile(t, filepath.Join(stateDir, "project.yaml"), "unknown: field\n")
			case "local-db":
				roleWriteFile(t, filepath.Join(stateDir, "memory.db"), "unowned database")
			case "state-link", "db-link", "registry-parent-link":
				link := stateDir
				if state == "db-link" {
					if err := os.Mkdir(stateDir, 0700); err != nil {
						t.Fatal(err)
					}
					link = filepath.Join(stateDir, "memory.db")
				} else if state == "registry-parent-link" {
					link = filepath.Join(t.TempDir(), "linked-parent")
					args = append(args, "--memory-registry", filepath.Join(link, "registry.json"))
				}
				if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), link); err != nil {
					t.Fatal(err)
				}
			case "nested-parent-authority", "stale-child", "redirected-child":
				registry, err := memory.OpenProjectRegistry(configuration + ".projects.json")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = registry.Register(t.Context(), project, true); err != nil {
					t.Fatal(err)
				}
				child := filepath.Join(project, "admin")
				if err := os.Mkdir(child, 0700); err != nil {
					t.Fatal(err)
				}
				if state != "nested-parent-authority" {
					if _, err = registry.Register(t.Context(), child, true); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(child, child+"-original"); err != nil {
						t.Fatal(err)
					}
					if state == "stale-child" {
						if err := os.Mkdir(child, 0700); err != nil {
							t.Fatal(err)
						}
					} else if err := os.Symlink(project, child); err != nil {
						t.Fatal(err)
					}
				}
				args = append([]string{"--config", configuration}, roleCLIArgs(child, library)...)
			}
			database := filepath.Join(stateDir, "memory.db")
			beforeInfo, beforeErr := os.Lstat(database)
			before, _ := os.ReadFile(database)
			out, err := roleCLICommand(args...)
			if err == nil || strings.Contains(out, `"context":`) || calls.Load() != 0 {
				t.Fatalf("unsafe handoff: %s; err=%v; provider calls=%d", out, err, calls.Load())
			}
			afterInfo, afterErr := os.Lstat(database)
			after, _ := os.ReadFile(database)
			if !bytes.Equal(before, after) {
				t.Fatal("rejection changed Memory DB")
			}
			if os.IsNotExist(beforeErr) != os.IsNotExist(afterErr) || beforeInfo != nil && (afterInfo == nil || !os.SameFile(beforeInfo, afterInfo)) {
				t.Fatal("rejection created or replaced Memory DB")
			}
		})
	}
}

func TestRolesDefaultRegistryUsesFixedAliasDatabase(t *testing.T) {
	configuration, project, id, _ := resolverCLIFixture(t)
	t.Setenv("HOME", t.TempDir())
	defaultConfig := filepath.Join(os.Getenv("HOME"), ".agent-manager", "config.yaml")
	roleWriteFile(t, defaultConfig, "sync_mode: auto\n")
	data, err := os.ReadFile(configuration + ".projects.json")
	if err != nil {
		t.Fatal(err)
	}
	roleWriteFile(t, defaultConfig+".projects.json", string(data))
	for _, args := range [][]string{
		{"memory", "project", "registry", "upgrade", "--yes"},
	} {
		if out, err := executeStructuredMemory(t, defaultConfig, "", args...); err != nil {
			t.Fatal(out, err)
		}
	}
	alias := t.TempDir()
	if out, err := executeStructuredMemory(t, defaultConfig, "", "memory", "project", "alias", "add", id, "--project", alias, "--yes"); err != nil {
		t.Fatal(out, err)
	}
	for _, selected := range []string{project, alias} {
		out, err := roleCLICommand("roles", "context", "summary", "--project", selected, "--role", "planner", "--agent", "codex")
		if err != nil || !strings.Contains(out, "Legacy pipeline summary") {
			t.Fatalf("default registry ignored: %s %v", out, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(alias, ".agent-manager", "memory.db")); !os.IsNotExist(err) {
		t.Fatalf("second DB created: %v", err)
	}
}

func TestRolesStructuredMemoryStillRequiresRegisteredOwner(t *testing.T) {
	configuration, _, project := structuredCLIConfig(t)
	for _, disabled := range []bool{false, true} {
		args := []string{"roles", "context", "ordinary", "--project", project, "--role", "planner", "--agent", "codex"}
		if disabled {
			args = append(args, "--disable-memory-pipeline")
		}
		if out, err := executeStructuredMemory(t, configuration, "", args...); err == nil || strings.Contains(out, `"context":`) {
			t.Fatalf("structured-local ownership bypassed: %s %v", out, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(project, ".agent-manager")); !os.IsNotExist(err) {
		t.Fatalf("failed context created DB state: %v", err)
	}
}
