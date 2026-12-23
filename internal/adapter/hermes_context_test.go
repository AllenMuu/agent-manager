package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hermesTestRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHermesContextResolvesProfilesAndRejectsUnsafeRoots(t *testing.T) {
	home := hermesTestRoot(t)
	base := filepath.Join(home, ".hermes")
	profile := filepath.Join(base, "profiles", "work")
	if err := os.MkdirAll(profile, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "profiles", "root"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "profiles", "skills"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, env, profile, want string
		bad                      bool
	}{
		{"default", "", "", base, false},
		{"profile", "", "work", profile, false},
		{"custom", profile, "", profile, false},
		{"relative", "relative", "", "", true},
		{"windows", `C:\\Users\\alice`, "", "", true},
		{"unc", "//" + strings.TrimPrefix(profile, "/"), "", "", true},
		{"profile traversal", "", "../bad", "", true},
		{"existing reserved profile", "", "root", filepath.Join(base, "profiles", "root"), false},
		{"subcommand profile", "", "skills", filepath.Join(base, "profiles", "skills"), false},
		{"ambiguous", profile, "work", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveHermesContext(home, tc.env, tc.profile)
			if tc.bad {
				if err == nil {
					t.Fatalf("expected rejection: %#v", got)
				}
				return
			}
			if err != nil || got.Root != tc.want {
				t.Fatalf("got %#v, %v; want %s", got, err, tc.want)
			}
		})
	}
	if err := os.Symlink(profile, filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveHermesContext(home, filepath.Join(home, "link"), ""); err == nil {
		t.Fatal("symlink root accepted")
	}
	if err := os.WriteFile(filepath.Join(base, "active_profile"), []byte("work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveHermesContext(home, "", ""); err == nil {
		t.Fatal("ambiguous active profile accepted")
	}
}

func TestHermesProjectDiagnosticsAreReadOnly(t *testing.T) {
	home := hermesTestRoot(t)
	project := hermesTestRoot(t)
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".hermes")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	context, err := ResolveHermesContext(home, root, "")
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config.yaml")
	for _, tc := range []struct{ content, discovery, trust string }{
		{"skills:\n  project_discovery: false\n", "disabled", "untrusted"},
		{"skills:\n  trusted_project_dirs: []\n", "enabled", "untrusted"},
		{"skills:\n  trusted_project_dirs:\n    - " + project + "\n", "enabled", "trusted"},
		{"skills:\n  trusted_project_dirs:\n    - $WORKSPACE\n", "enabled", "unknown"},
	} {
		if err := os.WriteFile(config, []byte(tc.content), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := context.ProjectDiagnostics(project)
		if err != nil || got.Discovery != tc.discovery || got.Trust != tc.trust || got.NativeDiscovery != "unverified" {
			t.Fatalf("got %#v, %v", got, err)
		}
		data, err := os.ReadFile(config)
		if err != nil || string(data) != tc.content {
			t.Fatal("config changed")
		}
	}
	if err := os.WriteFile(config, []byte("skills:\n  trusted_project_dirs:\n    - "+project+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(project, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := context.ProjectDiagnostics(nested); err != nil || got.Trust != "trusted" {
		t.Fatalf("nested project trust = %#v, %v", got, err)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(project, "x"), config); err != nil {
		t.Fatal(err)
	}
	if _, err := context.ProjectDiagnostics(project); err == nil {
		t.Fatal("symlink config accepted")
	}
}

func TestHermesProjectPlacementAndOccupancy(t *testing.T) {
	project := hermesTestRoot(t)
	for _, tc := range []struct{ selection, dir string }{{"", ".hermes"}, {"hermes", ".hermes"}, {"agents", ".agents"}} {
		path, err := HermesProjectPlacement(project, tc.selection, "demo")
		if err != nil || path != filepath.Join(project, tc.dir, "skills", "demo") {
			t.Fatalf("placement %q = %s, %v", tc.selection, path, err)
		}
	}
	if _, err := HermesProjectPlacement(project, "other", "demo"); err == nil {
		t.Fatal("unknown location accepted")
	}
	if _, err := HermesProjectPlacement(project, "agents", "../escape"); err == nil {
		t.Fatal("unsafe identifier accepted")
	}
	if _, err := HermesProjectPlacement("//"+strings.TrimPrefix(project, "/"), "agents", "demo"); err == nil {
		t.Fatal("UNC namespace accepted")
	}
	if _, err := HermesProjectOccupancy(project, "demo"); err == nil {
		t.Fatal("project without native Git root accepted")
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	paths, err := HermesProjectOccupancy(project, "demo")
	if err != nil || len(paths) != 0 {
		t.Fatalf("empty occupancy = %v, %v", paths, err)
	}
	subdir := filepath.Join(project, "nested")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := HermesProjectOccupancy(subdir, "demo"); err == nil {
		t.Fatal("nested project expanded to Git root")
	}
	first := filepath.Join(project, ".hermes", "skills", "demo")
	second := filepath.Join(project, ".agents", "skills", "demo")
	for _, path := range []string{first, second} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	paths, err = HermesProjectOccupancy(project, "demo")
	if err != nil || len(paths) != 2 || paths[0] != first || paths[1] != second {
		t.Fatalf("occupancy = %v, %v", paths, err)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	paths, err = HermesProjectOccupancy(project, "demo")
	if err != nil || len(paths) != 1 || paths[0] != second {
		t.Fatalf("single-entry occupancy = %v, %v", paths, err)
	}
	if err := os.RemoveAll(filepath.Join(project, ".agents")); err != nil {
		t.Fatal(err)
	}
	elsewhere := hermesTestRoot(t)
	if err := os.Symlink(elsewhere, filepath.Join(project, ".agents")); err != nil {
		t.Fatal(err)
	}
	if _, err := HermesProjectOccupancy(project, "demo"); err == nil {
		t.Fatal("symlink parent accepted")
	}
}
