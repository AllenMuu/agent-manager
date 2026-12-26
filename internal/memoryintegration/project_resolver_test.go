//go:build darwin || linux

package memoryintegration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/memory"
	"github.com/AllenMuu/skill-manager/internal/memoryintegration"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type projectCountingProvider struct {
	*memory.InMemoryProvider
	reads  atomic.Int32
	writes atomic.Int32
}

func (p *projectCountingProvider) Recall(ctx context.Context, q memory.Query) ([]memory.Record, error) {
	p.reads.Add(1)
	return p.InMemoryProvider.Recall(ctx, q)
}
func (p *projectCountingProvider) Get(ctx context.Context, o memory.Owner, id memory.RecordID) (memory.Record, error) {
	p.reads.Add(1)
	return p.InMemoryProvider.Get(ctx, o, id)
}
func (p *projectCountingProvider) Remember(ctx context.Context, r memory.NewRecord) (memory.Record, error) {
	p.writes.Add(1)
	return p.InMemoryProvider.Remember(ctx, r)
}
func projectMCPFixture(t *testing.T) (memoryintegration.AccessConfig, *projectCountingProvider, *mcp.ClientSession, string, string) {
	t.Helper()
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	child := root + "/admin"
	if e = os.Mkdir(child, 0700); e != nil {
		t.Fatal(e)
	}
	registryPath := filepath.Join(t.TempDir(), "projects.json")
	registry, e := memory.OpenProjectRegistry(registryPath)
	if e != nil {
		t.Fatal(e)
	}
	parent, e := registry.Register(t.Context(), root, true)
	if e != nil {
		t.Fatal(e)
	}
	foreign, e := registry.Register(t.Context(), child, true)
	if e != nil {
		t.Fatal(e)
	}
	owner := memory.Owner{Kind: memory.OwnerProject, ProjectID: parent.ID}
	payload := map[string]any{"agent": "codex", "owner": owner, "allowWeakWrites": true, "registry": registryPath, "projectDirectory": root, "provider": map[string]any{"version": "v1", "id": "fixture", "provider": "structured-local", "configuration": map[string]string{"kind": "file", "name": t.TempDir()}, "scopes": []string{"project"}}}
	data, _ := json.Marshal(payload)
	path := filepath.Join(t.TempDir(), "access.json")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	config, e := memoryintegration.LoadAccess(path)
	if e != nil {
		t.Fatal(e)
	}
	spy := &projectCountingProvider{InMemoryProvider: memory.NewInMemoryProvider()}
	access := memory.Access{ReadOwners: []memory.Owner{owner}, WriteOwners: []memory.Owner{owner}, AllowWeakWrites: true, ProjectCheck: func(write bool) error { return config.CheckTargets(context.Background(), nil, write) }}
	g, e := memory.NewGateway(spy, access, memory.RetrievalPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	server, e := memoryintegration.NewServer(g, config.SessionConfig)
	if e != nil {
		t.Fatal(e)
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, e := server.Connect(t.Context(), st, nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { ss.Close() })
	cs, e := mcp.NewClient(&mcp.Implementation{Name: "untrusted-model", Version: "fixture"}, nil).Connect(t.Context(), ct, nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { cs.Close() })
	return config, spy, cs, root, foreign.ID
}
func TestMCPTargetsNeverBroadenFixedStartupAccessOrRevealStaleChildren(t *testing.T) {
	for _, state := range []string{"healthy", "missing", "replaced", "redirect"} {
		t.Run(state, func(t *testing.T) {
			config, spy, client, root, childID := projectMCPFixture(t)
			child := root + "/admin"
			if state != "healthy" {
				if e := os.Rename(child, child+"-old"); e != nil {
					t.Fatal(e)
				}
			}
			switch state {
			case "replaced":
				if e := os.Mkdir(child, 0700); e != nil {
					t.Fatal(e)
				}
			case "redirect":
				if e := os.Symlink(root, child); e != nil {
					t.Fatal(e)
				}
			}
			for _, targets := range [][]string{{child + "/file"}, {root + "/allowed", child + "/file"}} {
				for _, name := range []string{"memory_get", "memory_search", "memory_preview_weak"} {
					args := map[string]any{"owner": config.Owner, "targets": targets}
					if name == "memory_get" {
						args["id"] = "record-1"
					}
					if name == "memory_preview_weak" {
						args["operation"] = "add"
						args["record"] = memory.NewRecord{Owner: config.Owner, Type: memory.TypeFact, Content: "untrusted capture", Source: "fixture"}
					}
					result, e := client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
					if e != nil || !result.IsError {
						t.Fatal(name, result, e)
					}
					text := result.Content[0].(*mcp.TextContent).Text
					if text != "ownership-denied" || strings.Contains(text, childID) || strings.Contains(text, child) {
						t.Fatal(text)
					}
					if spy.reads.Load() != 0 || spy.writes.Load() != 0 {
						t.Fatalf("denied batch reached provider: reads=%d writes=%d", spy.reads.Load(), spy.writes.Load())
					}
				}
			}
			// The spy is active: an authorized parent target reaches its provider.
			result, e := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "memory_search", Arguments: map[string]any{"owner": config.Owner, "targets": []string{root + "/allowed"}}})
			if e != nil || result.IsError || spy.reads.Load() == 0 {
				t.Fatal(result, e, spy.reads.Load())
			}
		})
	}
}
func TestMCPConfirmationPinsTargetParentIdentity(t *testing.T) {
	config, spy, client, root, _ := projectMCPFixture(t)
	parent := root + "/src"
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	preview, e := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "memory_preview_weak", Arguments: map[string]any{"owner": config.Owner, "targets": []string{parent + "/new.go"}, "operation": "add", "record": memory.NewRecord{Owner: config.Owner, Type: memory.TypeFact, Content: "inert candidate", Source: "fixture"}}})
	if e != nil || preview.IsError {
		t.Fatal(preview, e)
	}
	var plan struct {
		IntentID string `json:"intentId"`
	}
	if e = json.Unmarshal([]byte(preview.Content[0].(*mcp.TextContent).Text), &plan); e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(parent, parent+"-old"); e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	result, e := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "memory_confirm_weak", Arguments: map[string]any{"owner": config.Owner, "intentId": plan.IntentID, "source": "fixture", "confirmed": true}})
	if e != nil || !result.IsError || result.Content[0].(*mcp.TextContent).Text != "stale" || spy.writes.Load() != 0 {
		t.Fatal(result, e, spy.writes.Load())
	}
}
