package webconsole

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/catalog"
	"github.com/AllenMuu/skill-manager/internal/lifecycle"
	"github.com/AllenMuu/skill-manager/internal/operation"
)

func TestDoctorGlobalCopyCleanupAndScopeUndo(t *testing.T) {
	server, _, lib, id := operationFixture(t)
	j := operation.GlobalJournal(server.homeDir)
	svc := lifecycle.New(lib, j, func(operation.Plan) bool { return true })
	svc.Materialization = adapter.MaterializeCopyOnly
	skills, _, err := catalog.Discover(lib)
	if err != nil {
		t.Fatal(err)
	}
	var selected catalog.Skill
	for _, skill := range skills {
		if skill.Identifier == id {
			selected = skill
		}
	}
	if _, err := svc.AddGlobalMany(server.homeDir, []catalog.Skill{selected}, []adapter.Target{adapter.Codex}); err != nil {
		t.Fatal(err)
	}
	a, _ := adapter.For(adapter.Codex)
	path := a.GlobalSkillPath(server.homeDir, id)
	base := "/api/v1/projects/" + server.project.ID
	response := request(t, server, http.MethodGet, base+"/diagnostics", "")
	if response.Code != http.StatusOK {
		t.Fatal(response.Body.String())
	}
	var envelope struct {
		Findings []struct {
			Path, Scope, Management string
			CleanupAvailable        bool `json:"cleanupAvailable"`
		}
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range envelope.Findings {
		if f.Path == path {
			found = f.Scope == "global" && f.Management == "managed" && f.CleanupAvailable
		}
	}
	if !found {
		t.Fatalf("global copy missing evidence/action: %s", response.Body.String())
	}
	body, _ := json.Marshal(map[string]string{"path": path, "scope": "global"})
	preview := request(t, server, http.MethodPost, base+"/plans/doctor-cleanup", string(body))
	if preview.Code != http.StatusCreated {
		t.Fatalf("preview %d: %s", preview.Code, preview.Body.String())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("preview removed copy", err)
	}
	var plan operationPlanEnvelope
	if err := json.Unmarshal(preview.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	result := request(t, server, http.MethodPost, "/api/v1/plans/"+plan.Plan.ID+"/execute", "{}")
	if result.Code != http.StatusOK {
		t.Fatalf("execute %d: %s", result.Code, result.Body.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("copy remains: %v", err)
	}
	if entry, _, err := j.Latest(); err != nil || entry.Operation != "remove" {
		t.Fatalf("global journal: %#v %v", entry, err)
	}
	projectJournal, err := server.journalForProject(server.project)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists, err := projectJournal.Latest(); err != nil || exists {
		t.Fatalf("project journal changed: %v %v", exists, err)
	}
	if err := svc.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorGlobalRoutesRequireSessionAndOrigin(t *testing.T) {
	server, _, _, _ := operationFixture(t)
	for _, route := range []struct{ method, path string }{{http.MethodGet, "/api/v1/diagnostics"}, {http.MethodPost, "/api/v1/plans/doctor-cleanup"}} {
		req := authenticatedRequest(t, server, route.method, route.path)
		req.Header.Del("Authorization")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s: %d", route.path, response.Code)
		}
		req = authenticatedRequest(t, server, route.method, route.path)
		req.Header.Set("Origin", "https://external.invalid")
		response = httptest.NewRecorder()
		server.ServeHTTP(response, req)
		if response.Code != http.StatusForbidden {
			t.Fatalf("external origin %s: %d", route.path, response.Code)
		}
	}
}

func TestDoctorCleanupRejectsStaleAndCrossScopeRequests(t *testing.T) {
	for _, change := range []string{"modified", "identical-replacement", "expired", "cross-scope", "unmanaged-force"} {
		t.Run(change, func(t *testing.T) {
			server, _, lib, id := operationFixture(t)
			j := operation.GlobalJournal(server.homeDir)
			svc := lifecycle.New(lib, j, func(operation.Plan) bool { return true })
			svc.Materialization = adapter.MaterializeCopyOnly
			skills, _, err := catalog.Discover(lib)
			if err != nil {
				t.Fatal(err)
			}
			var skill catalog.Skill
			for _, candidate := range skills {
				if candidate.Identifier == id {
					skill = candidate
				}
			}
			if _, err := svc.AddGlobalMany(server.homeDir, []catalog.Skill{skill}, []adapter.Target{adapter.Codex}); err != nil {
				t.Fatal(err)
			}
			a, _ := adapter.For(adapter.Codex)
			path := a.GlobalSkillPath(server.homeDir, id)
			scope := "global"
			if change == "cross-scope" {
				scope = "project"
			}
			body, _ := json.Marshal(map[string]any{"path": path, "scope": scope})
			if change == "unmanaged-force" {
				body, _ = json.Marshal(map[string]any{"path": path, "scope": scope, "force": true})
			}
			preview := request(t, server, http.MethodPost, "/api/v1/projects/"+server.project.ID+"/plans/doctor-cleanup", string(body))
			if change == "cross-scope" || change == "unmanaged-force" {
				if preview.Code < 400 {
					t.Fatal("forged request accepted")
				}
				if _, err := os.Stat(path); err != nil {
					t.Fatal(err)
				}
				return
			}
			if preview.Code != http.StatusCreated {
				t.Fatalf("preview %d: %s", preview.Code, preview.Body.String())
			}
			var plan operationPlanEnvelope
			if err := json.Unmarshal(preview.Body.Bytes(), &plan); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "modified":
				if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("user change"), 0644); err != nil {
					t.Fatal(err)
				}
			case "identical-replacement":
				if err := os.Rename(path, path+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0755); err != nil {
					t.Fatal(err)
				}
				content, err := os.ReadFile(filepath.Join(path+"-old", "SKILL.md"))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(path, "SKILL.md"), content, 0644); err != nil {
					t.Fatal(err)
				}
			case "expired":
				server.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
			}
			execute := request(t, server, http.MethodPost, "/api/v1/plans/"+plan.Plan.ID+"/execute", "{}")
			if execute.Code != http.StatusConflict && execute.Code != http.StatusGone {
				t.Fatalf("stale execute %d: %s", execute.Code, execute.Body.String())
			}
			if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
				t.Fatal("stale request removed target", err)
			}
		})
	}
}

func TestDoctorGlobalWithoutRegisteredProject(t *testing.T) {
	server, _, lib, id := operationFixture(t)
	a, _ := adapter.For(adapter.Codex)
	path := a.GlobalSkillPath(server.homeDir, id)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(lib, id), path); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(lib, id)); err != nil {
		t.Fatal(err)
	}
	server.project = nil
	response := request(t, server, http.MethodGet, "/api/v1/diagnostics", "")
	if response.Code != http.StatusOK {
		t.Fatalf("global scan without project: %d %s", response.Code, response.Body.String())
	}
	body, _ := json.Marshal(map[string]string{"path": path, "scope": "global"})
	preview := request(t, server, http.MethodPost, "/api/v1/plans/doctor-cleanup", string(body))
	if preview.Code != http.StatusCreated {
		t.Fatalf("global preview without project: %d %s", preview.Code, preview.Body.String())
	}
	var envelope operationPlanEnvelope
	if err := json.Unmarshal(preview.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	execute := request(t, server, http.MethodPost, "/api/v1/plans/"+envelope.Plan.ID+"/execute", "{}")
	if execute.Code != http.StatusOK {
		t.Fatalf("global execute without project: %d %s", execute.Code, execute.Body.String())
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("global link remains: %v", err)
	}
}
