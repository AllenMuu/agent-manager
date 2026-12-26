//go:build darwin || linux

package memory

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func roleWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func roleLink(t *testing.T, destination, path string) {
	t.Helper()
	if err := os.Symlink(destination, path); err != nil {
		t.Fatal(err)
	}
}

func roleFixture(t *testing.T) RoleProjectRequest {
	t.Helper()
	base := projectTestDir(t)
	project := filepath.Join(base, "ordinary")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	return RoleProjectRequest{Directory: project, RegistryPath: filepath.Join(base, "settings", "registry.json")}
}

func TestRoleProjectProvesMemorylessDirectory(t *testing.T) {
	for _, state := range []string{"absent", "absent-git", "unrelated", "empty-v1", "empty-v2"} {
		t.Run(state, func(t *testing.T) {
			req := roleFixture(t)
			switch state {
			case "absent-git":
				roleWrite(t, filepath.Join(req.Directory, ".git", "HEAD"), "ref: refs/heads/main\n")
			case "empty-v1":
				roleWrite(t, req.RegistryPath, "[]")
			case "empty-v2":
				roleWrite(t, req.RegistryPath, `{"schemaVersion":2,"revision":1,"projects":[]}`)
			case "unrelated":
				if err := os.MkdirAll(filepath.Dir(req.RegistryPath), 0700); err != nil {
					t.Fatal(err)
				}
				r, err := OpenProjectRegistry(req.RegistryPath)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = r.Register(t.Context(), projectTestDir(t), true); err != nil {
					t.Fatal(err)
				}
			}
			resolved, err := ResolveRoleProject(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			if owner, ok := resolved.Owner(); ok || owner != (Owner{}) || resolved.PipelineDirectory() != "" {
				t.Fatalf("absence proof granted Memory: %#v", resolved)
			}
			if err := resolved.Revalidate(t.Context()); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(filepath.Join(req.Directory, ".agent-manager")); !os.IsNotExist(err) {
				t.Fatalf("read created state: %v", err)
			}
			if state == "absent" || state == "absent-git" {
				if _, err := os.Lstat(filepath.Dir(req.RegistryPath)); !os.IsNotExist(err) {
					t.Fatalf("read created registry parent: %v", err)
				}
			} else {
				// The Roles-only result must not relax any general resolver caller.
				r, err := OpenProjectRegistry(req.RegistryPath)
				if err != nil {
					t.Fatal(err)
				}
				_, err = NewProjectResolver(r).Resolve(t.Context(), ProjectResolveRequest{Intent: ProjectRead, Targets: []string{req.Directory}})
				if !errors.Is(err, ErrProjectUnresolved) {
					t.Fatalf("general resolver relaxed: %v", err)
				}
			}
		})
	}
}

func TestRoleProjectRejectsUnprovedAbsence(t *testing.T) {
	for _, state := range []string{
		"explicit-missing", "explicit-empty", "require-memory", "registry-invalid", "registry-directory", "registry-link", "registry-parent-link", "registry-parent-file", "registry-unreadable",
		"directory-missing", "directory-file", "traversal", "nul", "db", "db-link", "db-directory", "state-link", "state-file", "state-unreadable", "db-unreadable",
		"declaration", "invalid-declaration", "large-declaration", "declaration-link", "parent-declaration", "git-invalid-declaration", "git-with-registry", "git-link",
	} {
		t.Run(state, func(t *testing.T) {
			req := roleFixture(t)
			local := filepath.Join(req.Directory, ".agent-manager")
			switch state {
			case "explicit-missing":
				req.ExplicitRegistry = true
			case "explicit-empty":
				req.ExplicitRegistry, req.RegistryPath = true, ""
			case "require-memory":
				req.RequireMemory = true
			case "registry-invalid":
				roleWrite(t, req.RegistryPath, "not json")
			case "registry-directory":
				if err := os.MkdirAll(req.RegistryPath, 0700); err != nil {
					t.Fatal(err)
				}
			case "registry-link":
				roleWrite(t, req.RegistryPath+"-target", "[]")
				roleLink(t, req.RegistryPath+"-target", req.RegistryPath)
			case "registry-parent-link":
				roleLink(t, filepath.Join(projectTestDir(t), "missing"), filepath.Dir(req.RegistryPath))
			case "registry-parent-file":
				roleWrite(t, filepath.Dir(req.RegistryPath), "not a directory")
			case "registry-unreadable":
				roleWrite(t, req.RegistryPath, "[]")
				if err := os.Chmod(req.RegistryPath, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(req.RegistryPath, 0600) })
				if _, err := os.ReadFile(req.RegistryPath); err == nil {
					t.Skip("host bypasses file permissions")
				}
			case "directory-missing":
				req.Directory += "-missing"
			case "directory-file":
				req.Directory += "-file"
				roleWrite(t, req.Directory, "file")
			case "traversal":
				req.Directory += "/../ordinary"
			case "nul":
				req.Directory += "\x00"
			case "db":
				roleWrite(t, filepath.Join(local, "memory.db"), "unowned DB")
			case "db-link", "declaration-link":
				if err := os.Mkdir(local, 0700); err != nil {
					t.Fatal(err)
				}
				leaf := "memory.db"
				if state == "declaration-link" {
					leaf = "project.yaml"
				}
				roleLink(t, filepath.Join(local, "missing"), filepath.Join(local, leaf))
			case "db-directory":
				if err := os.MkdirAll(filepath.Join(local, "memory.db"), 0700); err != nil {
					t.Fatal(err)
				}
			case "state-link":
				roleLink(t, filepath.Join(req.Directory, "missing"), local)
			case "state-file":
				roleWrite(t, local, "file")
			case "state-unreadable":
				if err := os.Mkdir(local, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(local, 0700) })
				if _, err := os.ReadDir(local); err == nil {
					t.Skip("host bypasses directory permissions")
				}
			case "db-unreadable":
				// An unregistered DB must be rejected even when its contents cannot be read.
				roleWrite(t, filepath.Join(local, "memory.db"), "DB")
				if err := os.Chmod(filepath.Join(local, "memory.db"), 0); err != nil {
					t.Fatal(err)
				}
			case "declaration":
				roleWrite(t, filepath.Join(local, "project.yaml"), "schema_version: 1\nproject_id: untrusted\n")
			case "invalid-declaration":
				roleWrite(t, filepath.Join(local, "project.yaml"), "schema_version: 1\nunknown: field\n")
			case "large-declaration":
				roleWrite(t, filepath.Join(local, "project.yaml"), strings.Repeat("x", maxProjectDeclarationBytes+1))
			case "parent-declaration":
				roleWrite(t, filepath.Join(filepath.Dir(req.Directory), ".agent-manager", "project.yaml"), "schema_version: 1\nproject_id: parent\n")
			case "git-invalid-declaration":
				roleWrite(t, filepath.Join(req.Directory, ".git"), "gitdir: elsewhere")
				roleWrite(t, filepath.Join(local, "project.yaml"), "bad YAML: [")
			case "git-with-registry":
				roleWrite(t, filepath.Join(req.Directory, ".git"), "gitdir: elsewhere")
				roleWrite(t, req.RegistryPath, "[]")
			case "git-link":
				roleLink(t, projectTestDir(t), filepath.Join(req.Directory, ".git"))
			}
			resolved, err := ResolveRoleProject(t.Context(), req)
			if err == nil {
				t.Fatal("unproved absence accepted")
			}
			if _, ok := resolved.Owner(); ok || resolved.PipelineDirectory() != "" {
				t.Fatal("error granted a project")
			}
		})
	}
}

func TestRoleProjectRevalidatesNegativeObservations(t *testing.T) {
	for _, change := range []string{"registry-appears", "registry-parent-replaced", "directory-replaced", "db-appears", "state-link-appears", "declaration-appears", "git-appears"} {
		t.Run(change, func(t *testing.T) {
			req := roleFixture(t)
			if change == "registry-parent-replaced" {
				if err := os.MkdirAll(filepath.Dir(req.RegistryPath), 0700); err != nil {
					t.Fatal(err)
				}
			}
			resolved, err := ResolveRoleProject(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "registry-appears":
				roleWrite(t, req.RegistryPath, "[]")
			case "registry-parent-replaced", "directory-replaced":
				path := req.Directory
				if change == "registry-parent-replaced" {
					path = filepath.Dir(req.RegistryPath)
				}
				if err := os.Rename(path, path+"-original"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			case "db-appears":
				roleWrite(t, filepath.Join(req.Directory, ".agent-manager", "memory.db"), "DB")
			case "state-link-appears":
				roleLink(t, projectTestDir(t), filepath.Join(req.Directory, ".agent-manager"))
			case "declaration-appears":
				roleWrite(t, filepath.Join(req.Directory, ".agent-manager", "project.yaml"), "schema_version: 1\nproject_id: new\n")
			case "git-appears":
				roleWrite(t, filepath.Join(req.Directory, ".git", "HEAD"), "ref: main")
			}
			if err := resolved.Revalidate(t.Context()); !errors.Is(err, ErrProjectStale) {
				t.Fatalf("changed observation accepted: %v", err)
			}
		})
	}
}

func TestRoleProjectRevalidatesRegistryContentAndIdentity(t *testing.T) {
	for _, change := range []string{"removed", "same-revision", "same-bytes-replaced"} {
		t.Run(change, func(t *testing.T) {
			req := roleFixture(t)
			roleWrite(t, req.RegistryPath, `{"schemaVersion":2,"revision":1,"projects":[]}`)
			resolved, err := ResolveRoleProject(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(req.RegistryPath)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "removed":
				if err := os.Remove(req.RegistryPath); err != nil {
					t.Fatal(err)
				}
			case "same-revision":
				// Keep revision, inode, size and mtime: the content digest must detect this.
				roleWrite(t, req.RegistryPath, `{"revision":1,"schemaVersion":2,"projects":[]}`)
				if err := os.Chtimes(req.RegistryPath, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "same-bytes-replaced":
				if err := os.Rename(req.RegistryPath, req.RegistryPath+"-old"); err != nil {
					t.Fatal(err)
				}
				roleWrite(t, req.RegistryPath, `{"schemaVersion":2,"revision":1,"projects":[]}`)
			}
			if err := resolved.Revalidate(t.Context()); !errors.Is(err, ErrProjectStale) {
				t.Fatalf("registry change accepted: %v", err)
			}
		})
	}
}

func TestRoleProjectExactAuthorityAndStaleBoundaries(t *testing.T) {
	r, root, ids := projectTestRegistry(t)
	path := filepath.Join(r.root, r.name)
	for _, dir := range []string{root, root + "/admin"} {
		resolved, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: dir, RegistryPath: path})
		owner, ok := resolved.Owner()
		want := ids[""]
		if dir != root {
			want = ids["admin"]
		}
		if err != nil || !ok || owner.ProjectID != want {
			t.Fatalf("%s: %v %v", dir, owner, err)
		}
		if err := resolved.Revalidate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	inner := filepath.Join(root, "inner")
	if err := os.Mkdir(inner, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: inner, RegistryPath: path}); !errors.Is(err, ErrOwnershipDenied) {
		t.Fatalf("borrowed parent authority: %v", err)
	}
	child := root + "/admin"
	if err := os.Rename(child, child+"-original"); err != nil {
		t.Fatal(err)
	}
	roleLink(t, root, child)
	for _, target := range []string{child, child + "/inner"} {
		resolved, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: target, RegistryPath: path})
		if err != ErrOwnershipDenied {
			t.Fatalf("redirected child: %v", err)
		}
		data, _ := json.Marshal(resolved)
		if strings.Contains(string(data), ids["admin"]) || strings.Contains(err.Error(), child) {
			t.Fatal("denied leaked child metadata")
		}
	}
}

func TestRoleProjectCaseVariantStaleLinkCannotBorrowParent(t *testing.T) {
	r, root, _ := projectTestRegistry(t)
	child := root + "/admin"
	variant := root + "/ADMIN"
	x, err := os.Stat(child)
	if err != nil {
		t.Fatal(err)
	}
	y, err := os.Stat(variant)
	if err != nil || !os.SameFile(x, y) {
		t.Skip("requires a case-insensitive volume")
	}
	resolved, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: variant, RegistryPath: filepath.Join(r.root, r.name)})
	if err != nil {
		t.Fatalf("valid case variant rejected: %v", err)
	}
	if err := resolved.Revalidate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(child, child+"-original"); err != nil {
		t.Fatal(err)
	}
	roleLink(t, root, child)
	for _, target := range []string{variant, variant + "/gateway"} {
		if _, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: target, RegistryPath: filepath.Join(r.root, r.name)}); err == nil {
			t.Fatal("case variant bypassed stale boundary")
		}
	}
}

func TestRoleProjectAliasPinsFixedRootAndDeclaration(t *testing.T) {
	for _, change := range []string{"fixed-root", "declaration", "same-metadata-declaration", "db-appears", "state-replaced"} {
		t.Run(change, func(t *testing.T) {
			r, root, ids := projectTestRegistry(t)
			alias := projectTestDir(t)
			preview, err := r.PreviewAlias(t.Context(), ids[""], alias, false, projectTestAccess(ids[""]))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = r.CommitMapping(t.Context(), preview, true); err != nil {
				t.Fatal(err)
			}
			declaration := filepath.Join(alias, ".agent-manager", "project.yaml")
			roleWrite(t, declaration, "schema_version: 1\nproject_id: "+ids[""]+"\n# A\n")
			resolved, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: alias, RegistryPath: filepath.Join(r.root, r.name)})
			if err != nil || resolved.PipelineDirectory() != root {
				t.Fatalf("alias: %v %v", resolved, err)
			}
			if err := resolved.Revalidate(t.Context()); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "fixed-root":
				if err := os.Rename(root, root+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(root, 0700); err != nil {
					t.Fatal(err)
				}
			case "declaration":
				roleWrite(t, declaration, "schema_version: 1\nproject_id: changed\n")
			case "same-metadata-declaration":
				info, err := os.Stat(declaration)
				if err != nil {
					t.Fatal(err)
				}
				roleWrite(t, declaration, "schema_version: 1\nproject_id: "+ids[""]+"\n# B\n")
				if err := os.Chtimes(declaration, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "db-appears":
				roleWrite(t, filepath.Join(root, ".agent-manager", "memory.db"), "new DB")
			case "state-replaced":
				state := filepath.Dir(declaration)
				if err := os.Rename(state, state+"-old"); err != nil {
					t.Fatal(err)
				}
				roleWrite(t, declaration, "schema_version: 1\nproject_id: "+ids[""]+"\n# A\n")
			}
			if err := resolved.Revalidate(t.Context()); !errors.Is(err, ErrProjectStale) {
				t.Fatalf("stale alias accepted: %v", err)
			}
		})
	}
}

func TestRoleProjectTraversedBoundaryCannotEscapeToOrdinaryDirectory(t *testing.T) {
	r, root, _ := projectTestRegistry(t)
	ordinary := projectTestDir(t)
	link := filepath.Join(root, "admin", "escape")
	roleLink(t, ordinary, link)
	// Both the final directory and the supplied alias look unrelated, but the
	// actual walk crosses the registered child before following its escape.
	outer := filepath.Join(projectTestDir(t), "alias")
	roleLink(t, link, outer)
	if _, err := ResolveRoleProject(t.Context(), RoleProjectRequest{Directory: outer, RegistryPath: filepath.Join(r.root, r.name)}); err == nil {
		t.Fatal("traversed registered boundary was discarded")
	}
	if _, err := os.Lstat(filepath.Join(ordinary, ".agent-manager")); !os.IsNotExist(err) {
		t.Fatalf("rejection created state: %v", err)
	}
}

func TestRoleProjectZeroValueCannotAuthorizeHandoff(t *testing.T) {
	if err := (RoleProjectResolution{}).Revalidate(t.Context()); !errors.Is(err, ErrProjectStale) {
		t.Fatalf("zero value authorized: %v", err)
	}
}
