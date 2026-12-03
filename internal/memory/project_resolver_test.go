//go:build darwin || linux

package memory

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectTestDir(t *testing.T) string {
	t.Helper()
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return dir
}
func projectTestRegistry(t *testing.T) (*ProjectRegistry, string, map[string]string) {
	t.Helper()
	base := projectTestDir(t)
	root := filepath.Join(base, "repo")
	ids := map[string]string{}
	for _, name := range []string{"", "admin", "gateway"} {
		if e := os.MkdirAll(filepath.Join(root, name), 0700); e != nil {
			t.Fatal(e)
		}
	}
	r, e := OpenProjectRegistry(filepath.Join(base, "registry.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"", "admin", "gateway"} {
		p, e := r.Register(t.Context(), filepath.Join(root, name), true)
		if e != nil {
			t.Fatal(e)
		}
		ids[name] = p.ID
	}
	return r, root, ids
}
func projectTestAccess(ids ...string) Access {
	a := Access{}
	for _, id := range ids {
		owner := Owner{Kind: OwnerProject, ProjectID: id}
		a.ReadOwners = append(a.ReadOwners, owner)
		a.WriteOwners = append(a.WriteOwners, owner)
	}
	return a
}
func TestProjectResolverDeepestComponentsAndIntentConsistency(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	resolver := NewProjectResolver(r)
	access := projectTestAccess(ids[""], ids["admin"], ids["gateway"])
	for _, tc := range []struct{ name, path, id string }{
		{"root", root, ids[""]}, {"admin", root + "/admin", ids["admin"]}, {"new-file", root + "/admin/new.go", ids["admin"]},
		{"component-prefix", root + "/administrator", ids[""]}, {"gateway", root + "/gateway/new.go", ids["gateway"]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, intent := range []ProjectIntent{ProjectRead, ProjectCapture, ProjectConsolidate, ProjectResolve} {
				result, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: intent, Targets: []string{tc.path}, Access: access, CWD: filepath.Dir(root)})
				if e != nil || len(result.Projects) != 1 || result.Projects[0].ID != tc.id {
					t.Fatalf("%s: %#v %v", intent, result, e)
				}
			}
		})
	}
	for _, tc := range []struct {
		cwd  string
		want string
		err  error
	}{{root, ids[""], nil}, {root + "/admin", ids["admin"], nil}, {filepath.Dir(root), "", ErrProjectUnresolved}} {
		result, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, CWD: tc.cwd, Access: access})
		if !errors.Is(e, tc.err) {
			t.Fatal(e)
		}
		if tc.err == nil && result.Projects[0].ID != tc.want {
			t.Fatal(result)
		}
	}
	if _, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectCapture, CWD: root, Access: access}); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	result, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Targets: []string{root + "/admin/a", root + "/gateway/b"}, Access: access})
	if e != nil || len(result.Projects) != 2 || result.Projects[0].ID == result.Projects[1].ID {
		t.Fatal(result, e)
	}
}
func TestProjectResolverNeverFallsBackAcrossUnauthorizedOrStaleChildren(t *testing.T) {
	for _, state := range []string{"healthy", "missing", "replaced", "redirect-parent", "redirect-deep-foreign"} {
		t.Run(state, func(t *testing.T) {
			r, root, ids := projectTestRegistry(t)
			child := root + "/admin"
			if state != "healthy" {
				if e := os.Rename(child, child+"-original"); e != nil {
					t.Fatal(e)
				}
			}
			switch state {
			case "replaced":
				if e := os.Mkdir(child, 0700); e != nil {
					t.Fatal(e)
				}
			case "redirect-parent":
				if e := os.Symlink(root, child); e != nil {
					t.Fatal(e)
				}
			case "redirect-deep-foreign":
				deep := root + "/gateway/deeper/foreign"
				if e := os.MkdirAll(deep, 0700); e != nil {
					t.Fatal(e)
				}
				p, e := r.Register(t.Context(), deep, true)
				if e != nil {
					t.Fatal(e)
				}
				ids["deep"] = p.ID
				if e = os.Symlink(deep, child); e != nil {
					t.Fatal(e)
				}
			}
			for _, intent := range []ProjectIntent{ProjectRead, ProjectResolve, ProjectCapture, ProjectConsolidate} {
				for _, explicit := range []string{"", ids[""]} {
					for _, batch := range []bool{false, true} {
						targets := []string{child + "/file.go"}
						if batch {
							targets = append([]string{root + "/allowed.go"}, targets...)
						}
						req := ProjectResolveRequest{Intent: intent, Access: projectTestAccess(ids[""]), ProjectID: explicit, Targets: targets}
						result, e := NewProjectResolver(r).Resolve(t.Context(), req)
						if e != ErrOwnershipDenied {
							t.Fatalf("%s %s %v: %v", intent, explicit, batch, e)
						}
						data, _ := json.Marshal(result)
						if strings.Contains(string(data), ids["admin"]) || len(result.Projects) != 0 || strings.Contains(e.Error(), child) || strings.Contains(e.Error(), "stale") {
							t.Fatalf("metadata leaked: %s %v", data, e)
						}
					}
				}
			}
			if state != "healthy" {
				access := projectTestAccess(ids[""], ids["admin"], ids["gateway"], ids["deep"])
				_, e := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{child + "/file.go"}})
				if !errors.Is(e, ErrProjectStale) {
					t.Fatalf("authorized stale root: %v", e)
				}
			}
		})
	}
}
func TestProjectResolverExplicitSelectionLinksAndRevalidation(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	resolver := NewProjectResolver(r)
	access := projectTestAccess(ids[""], ids["admin"], ids["gateway"])
	_, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, ProjectID: ids[""], Targets: []string{root + "/admin/new"}})
	if !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	outside := projectTestDir(t)
	if e := os.Symlink(outside, root+"/admin/escape"); e != nil {
		t.Fatal(e)
	}
	if _, e = resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{root + "/admin/escape/new"}}); !errors.Is(e, ErrProjectAmbiguous) {
		t.Fatal(e)
	}
	file := outside + "/existing"
	if e = os.WriteFile(file, []byte("inert"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(file, root+"/admin/leaf"); e != nil {
		t.Fatal(e)
	}
	if _, e = resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{root + "/admin/leaf"}}); !errors.Is(e, ErrProjectAmbiguous) {
		t.Fatal(e)
	}
	for _, target := range []string{"relative.go", root + "/\x00", root + "/\xff", root + "/admin/../gateway/a", root + "/missing/parent/new"} {
		if _, e = resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{target}}); e == nil {
			t.Fatalf("accepted %q", target)
		}
	}
	parent := root + "/admin/src"
	if e = os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	res, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectCapture, Access: access, Targets: []string{parent + "/new"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = res.Revalidate(t.Context(), Access{}); e != ErrOwnershipDenied {
		t.Fatal(e)
	}
	if e = os.Rename(parent, parent+"-old"); e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	if e = res.Revalidate(t.Context(), access); !errors.Is(e, ErrProjectStale) {
		t.Fatal(e)
	}
	fresh, e := resolver.Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{root}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Register(t.Context(), outside, true); e != nil {
		t.Fatal(e)
	}
	if e = fresh.Revalidate(t.Context(), access); !errors.Is(e, ErrProjectStale) {
		t.Fatal(e)
	}
}
func TestProjectDeclarationIsBoundedInertAndCannotGrantAccess(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"valid", "schema_version: 1\nproject_id: ID\n", nil},
		{"unknown", "schema_version: 1\nproject_id: ID\naccess: all\n", ErrInvalidInput},
		{"duplicate", "schema_version: 1\nproject_id: ID\nproject_id: ID\n", ErrInvalidInput},
		{"tag", "schema_version: 1\nproject_id: !evil ID\n", ErrInvalidInput},
		{"explicit-tag", "schema_version: 1\nproject_id: !!str ID\n", ErrInvalidInput},
		{"document-tag", "!evil\nschema_version: 1\nproject_id: ID\n", ErrInvalidInput},
		{"module-absolute", "schema_version: 1\nproject_id: ID\nmodule: /tmp\n", ErrInvalidInput},
		{"module-escape", "schema_version: 1\nproject_id: ID\nmodule: ../admin\n", ErrInvalidInput},
		{"conflict", "schema_version: 1\nproject_id: project-forged\n", ErrConflict},
		{"too-large", strings.Repeat("x", maxProjectDeclarationBytes+1), ErrInvalidInput},
		{"invalid-encoding", "schema_version: 1\nproject_id: ID\n#\xff", ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, root, ids := projectTestRegistry(t)
			state := root + "/admin/.agent-manager"
			if e := os.Mkdir(state, 0700); e != nil {
				t.Fatal(e)
			}
			body := strings.ReplaceAll(tc.body, "ID", ids["admin"])
			if e := os.WriteFile(state+"/project.yaml", []byte(body), 0600); e != nil {
				t.Fatal(e)
			}
			req := ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess(ids["admin"]), Targets: []string{root + "/admin/new"}}
			_, e := NewProjectResolver(r).Resolve(t.Context(), req)
			if !errors.Is(e, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, e)
			}
			req.Access = projectTestAccess(ids[""])
			res, e := NewProjectResolver(r).Resolve(t.Context(), req)
			if e != ErrOwnershipDenied || len(res.Projects) != 0 {
				t.Fatal(res, e)
			}
		})
	}
	r, root, ids := projectTestRegistry(t)
	state := root + "/admin/.agent-manager"
	if e := os.Mkdir(state, 0700); e != nil {
		t.Fatal(e)
	}
	outside := projectTestDir(t) + "/project.yaml"
	if e := os.WriteFile(outside, []byte("schema_version: 1\nproject_id: "+ids["admin"]+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, state+"/project.yaml"); e != nil {
		t.Fatal(e)
	}
	_, e := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess(ids["admin"]), Targets: []string{root + "/admin/a"}})
	if !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
}
func TestRegistryV1UpgradeBackupAndStablePipelineAlias(t *testing.T) {
	base := projectTestDir(t)
	project := projectTestDir(t)
	path := base + "/projects.json"
	original := []byte(`[{"id":"project-original","directory":"` + project + `"}]`)
	if e := os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	r, e := OpenProjectRegistry(path)
	if e != nil {
		t.Fatal(e)
	}
	if p, e := r.Lookup(project); e != nil || p.ID != "project-original" {
		t.Fatal(p, e)
	}
	if _, e = r.Register(t.Context(), projectTestDir(t), true); !errors.Is(e, ErrUnsupported) {
		t.Fatal(e)
	}
	preview, e := r.PreviewUpgrade(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(path)
	if string(before) != string(original) {
		t.Fatal("read changed v1")
	}
	if _, e = r.CommitMapping(t.Context(), preview, false); !errors.Is(e, ErrNotConfirmed) {
		t.Fatal(e)
	}
	if _, e = r.CommitMapping(t.Context(), preview, true); e != nil {
		t.Fatal(e)
	}
	backup, e := os.ReadFile(preview.Plan().Backup)
	if e != nil || string(backup) != string(original) {
		t.Fatal(string(backup), e)
	}
	alias := projectTestDir(t)
	access := projectTestAccess("project-original")
	plan, e := r.PreviewAlias(t.Context(), "project-original", alias, false, access)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.CommitMappingWithAccess(t.Context(), plan, true, Access{}); e != ErrOwnershipDenied {
		t.Fatal(e)
	}
	if _, e = r.CommitMappingWithAccess(t.Context(), plan, true, access); e != nil {
		t.Fatal(e)
	}
	s, e := r.snapshot()
	if e != nil || s.SchemaVersion != 2 || s.Revision != 2 || s.Projects[0].PipelineRoot.Directory != project || len(s.Projects[0].Roots) != 2 {
		t.Fatal(s, e)
	}
	res, e := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{alias}})
	if e != nil || res.Projects[0].ID != "project-original" || res.Projects[0].PipelineRoot.Directory != project {
		t.Fatal(res, e)
	}
	if _, e = r.CommitMapping(t.Context(), plan, true); !errors.Is(e, ErrProjectStale) {
		t.Fatal(e)
	}
	remove, e := r.PreviewAlias(t.Context(), "project-original", alias, true, access)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.CommitMapping(t.Context(), remove, true); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Lookup(alias); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
}

func TestRegistryEmptyV1UpgradeAndRegister(t *testing.T) {
	base := projectTestDir(t)
	path := filepath.Join(base, "projects.json")
	original := []byte("[]\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenProjectRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := r.PreviewUpgrade(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil || string(before) != string(original) {
		t.Fatalf("preview changed registry: %q: %v", before, err)
	}
	if _, err = os.Stat(preview.Plan().Backup); !os.IsNotExist(err) {
		t.Fatalf("preview created backup: %v", err)
	}
	if _, err = r.CommitMapping(t.Context(), preview, true); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(preview.Plan().Backup)
	if err != nil || string(backup) != string(original) {
		t.Fatalf("backup = %q: %v", backup, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		SchemaVersion int             `json:"schemaVersion"`
		Projects      json.RawMessage `json:"projects"`
	}
	if err = json.Unmarshal(data, &envelope); err != nil || envelope.SchemaVersion != 2 || string(envelope.Projects) != "[]" {
		t.Fatalf("invalid upgraded registry %s: %v", data, err)
	}
	r, err = OpenProjectRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	project := projectTestDir(t)
	registered, err := r.Register(t.Context(), project, true)
	if err != nil || registered.ID == "" {
		t.Fatalf("register: %+v: %v", registered, err)
	}
	r, err = OpenProjectRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Lookup(project)
	if err != nil || got.ID != registered.ID {
		t.Fatalf("lookup: %+v: %v", got, err)
	}
}

func TestRegistryEmptyV1UpgradeStaleAndInvalidV2(t *testing.T) {
	base := projectTestDir(t)
	path := filepath.Join(base, "projects.json")
	if err := os.WriteFile(path, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenProjectRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := r.PreviewUpgrade(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = r.CommitMapping(t.Context(), preview, true); !errors.Is(err, ErrProjectStale) {
		t.Fatalf("stale upgrade: %v", err)
	}
	if _, err = os.Stat(preview.Plan().Backup); !os.IsNotExist(err) {
		t.Fatalf("stale upgrade created backup: %v", err)
	}
	for _, data := range []string{`{"schemaVersion":2,"revision":1,"projects":null}`, `{"schemaVersion":2,"revision":1}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenProjectRegistry(path); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("accepted %s: %v", data, err)
		}
	}
}
func TestRegistryRejectsMalformedSchemaAndCrossNamespaceDoesNotAlias(t *testing.T) {
	r, root, _ := projectTestRegistry(t)
	s, e := r.snapshot()
	if e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(s)
	cases := [][]byte{[]byte(`null`), []byte(`{}`), []byte(`{"schemaVersion":3,"revision":1,"projects":[]}`), []byte(`{"schemaVersion":2,"schemaVersion":2,"revision":1,"projects":[]}`), []byte(`[{"id":"one","directory":"relative"}]`)}
	for _, mutate := range []func(*registrySnapshot){
		func(s *registrySnapshot) { s.Projects = append(s.Projects, s.Projects[0]) },
		func(s *registrySnapshot) { s.Projects[1].Roots[0] = s.Projects[0].Roots[0] },
		func(s *registrySnapshot) { s.Projects[0].Roots[0].Directory = "/a/../b" },
		func(s *registrySnapshot) { s.Projects[0].PipelineRoot.Identity = "" },
	} {
		var bad registrySnapshot
		if e = json.Unmarshal(data, &bad); e != nil {
			t.Fatal(e)
		}
		mutate(&bad)
		b, _ := json.Marshal(bad)
		cases = append(cases, b)
	}
	for _, bad := range cases {
		path := projectTestDir(t) + "/registry"
		if e = os.WriteFile(path, bad, 0600); e != nil {
			t.Fatal(e)
		}
		if _, e = OpenProjectRegistry(path); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	for _, target := range []string{`C:\repo\admin`, `\\wsl.localhost\Ubuntu\repo`, `\\server\share\repo`} {
		if _, e = NewProjectResolver(r).Resolve(context.Background(), ProjectResolveRequest{Intent: ProjectRead, Access: Access{}, Targets: []string{target}}); !errors.Is(e, ErrUnsupported) {
			t.Fatal(e)
		}
	}
	foreign := ProjectRoot{Namespace: "host-offline:wsl-distro-b", Directory: root + "/foreign", Identity: "offline"}
	s.Projects = append(s.Projects, registryProject{ID: "foreign-project", Roots: []ProjectRoot{foreign}, PipelineRoot: foreign})
	data, _ = json.Marshal(s)
	if e = os.WriteFile(filepath.Join(r.root, r.name), data, 0600); e != nil {
		t.Fatal(e)
	}
	_, e = NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess("foreign-project"), Targets: []string{foreign.Directory}})
	// Foreign namespace entries do not become local roots or authorize Windows/WSL.
	if !errors.Is(e, ErrProjectUnresolved) && !errors.Is(e, ErrOwnershipDenied) {
		t.Fatal(e)
	}
}

type projectSpyProvider struct{ calls int }

func (p *projectSpyProvider) Capabilities() StructuredCapabilities {
	p.calls++
	return StructuredCapabilities{Recall: true}
}
func (p *projectSpyProvider) Health(context.Context) (HealthStatus, error) {
	p.calls++
	return HealthStatus{Available: true}, nil
}
func (p *projectSpyProvider) Recall(context.Context, Query) ([]Record, error) {
	p.calls++
	return []Record{}, nil
}
func TestGatewayRevalidatesProjectBeforeAnyProviderCall(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	access := projectTestAccess(ids["admin"])
	res, e := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{root + "/admin/new"}})
	if e != nil {
		t.Fatal(e)
	}
	spy := &projectSpyProvider{}
	access.ProjectCheck = func(bool) error { return res.Revalidate(t.Context(), projectTestAccess(ids["admin"])) }
	g, e := NewGateway(spy, access, RetrievalPolicy{})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(root+"/admin", root+"/admin-old"); e != nil {
		t.Fatal(e)
	}
	if _, e = g.Search(t.Context(), SearchRequest{Owner: Owner{Kind: OwnerProject, ProjectID: ids["admin"]}}); !errors.Is(e, ErrProjectStale) {
		t.Fatal(e)
	}
	if spy.calls != 0 {
		t.Fatalf("stale resolution reached provider %d times", spy.calls)
	}
}

func TestRegistryAliasPreviewRejectsChangedRevisionAndIdentity(t *testing.T) {
	for _, change := range []string{"revision", "directory"} {
		t.Run(change, func(t *testing.T) {
			r, root, ids := projectTestRegistry(t)
			alias := projectTestDir(t)
			access := projectTestAccess(ids["admin"])
			preview, err := r.PreviewAlias(t.Context(), ids["admin"], alias, false, access)
			if err != nil {
				t.Fatal(err)
			}
			if change == "revision" {
				if _, err = r.Register(t.Context(), projectTestDir(t), true); err != nil {
					t.Fatal(err)
				}
			} else {
				if err = os.Rename(alias, alias+"-old"); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(alias, 0700); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(r.root, r.name)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = r.CommitMappingWithAccess(t.Context(), preview, true, access); !errors.Is(err, ErrProjectStale) {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != string(before) {
				t.Fatal("stale alias changed registry", err)
			}
			if _, err = r.Lookup(alias); !errors.Is(err, ErrNotFound) {
				t.Fatal(err)
			}
			res, err := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: access, Targets: []string{root + "/admin"}})
			if err != nil || res.Projects[0].PipelineRoot.Directory != root+"/admin" {
				t.Fatal(res, err)
			}
		})
	}
}

func TestSameNameAndRemoteDoNotMergeProjects(t *testing.T) {
	base := projectTestDir(t)
	r, err := OpenProjectRegistry(base + "/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, parent := range []string{"original", "fork"} {
		root := filepath.Join(base, parent, "admin")
		if err = os.MkdirAll(root+"/.git", 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(root+"/.git/config", []byte("[remote \"origin\"]\nurl = https://example.invalid/same/repo.git\n"), 0600); err != nil {
			t.Fatal(err)
		}
		identity, err := r.Register(t.Context(), root, true)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, identity.ID)
	}
	if ids[0] == ids[1] {
		t.Fatal("same basename/remote merged identities")
	}
	_, err = NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectCapture, Access: projectTestAccess(ids[0]), Targets: []string{base + "/fork/admin/new.go"}})
	if err != ErrOwnershipDenied {
		t.Fatal(err)
	}
}

func TestRegistryForeignDistroBoundaryCannotReplaceLocalOwner(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	s, err := r.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, distro := range []string{"Ubuntu", "Debian"} {
		foreign := ProjectRoot{Namespace: "host-offline:wsl-" + distro, Directory: root + "/admin", Identity: "offline"}
		s.Projects = append(s.Projects, registryProject{ID: "foreign-" + distro, Roots: []ProjectRoot{foreign}, PipelineRoot: foreign})
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(r.root, r.name), data, 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess(ids["admin"]), Targets: []string{root + "/admin/new.go"}})
	if err != nil || res.Projects[0].ID != ids["admin"] {
		t.Fatal(res, err)
	}
	_, err = NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess("foreign-Ubuntu"), Targets: []string{root + "/admin/new.go"}})
	if err != ErrOwnershipDenied {
		t.Fatal(err)
	}
}

func TestExplicitProjectWithoutTargetsPrecedesReadCWDFallback(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	for _, cwd := range []string{filepath.Dir(root), root + "/gateway"} {
		result, err := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess(ids["admin"]), ProjectID: ids["admin"], CWD: cwd})
		if err != nil || len(result.Projects) != 1 || result.Projects[0].ID != ids["admin"] || result.Projects[0].Target != root+"/admin" {
			t.Fatal(result, err)
		}
	}
	// A real target still overrides CWD and cannot be hidden by the explicit ID.
	_, err := NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess(ids["admin"]), ProjectID: ids["admin"], CWD: root + "/admin", Targets: []string{root + "/gateway/new"}})
	if err != ErrOwnershipDenied {
		t.Fatal(err)
	}
}

func TestConflictingLexicalAndCanonicalOwnersRefuseAmbiguity(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	if err := os.Symlink(root+"/gateway", root+"/admin/link"); err != nil {
		t.Fatal(err)
	}
	request := ProjectResolveRequest{Intent: ProjectRead, Access: projectTestAccess(ids["admin"], ids["gateway"]), Targets: []string{root + "/admin/link/new"}}
	_, err := NewProjectResolver(r).Resolve(t.Context(), request)
	if !errors.Is(err, ErrProjectAmbiguous) {
		t.Fatal(err)
	}
	request.Access = projectTestAccess(ids["admin"])
	result, err := NewProjectResolver(r).Resolve(t.Context(), request)
	if err != ErrOwnershipDenied || len(result.Projects) != 0 {
		t.Fatal(result, err)
	}
}
