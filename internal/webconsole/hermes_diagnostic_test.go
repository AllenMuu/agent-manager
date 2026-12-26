package webconsole

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHermesDiagnosticsEndpointIsReadOnly(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(base, "project")
	home := filepath.Join(base, "home")
	root := filepath.Join(base, "hermes")
	library := filepath.Join(base, "library")
	for _, path := range []string{project, home, root, library} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	config := []byte("skills:\n  project_discovery: false\n  trusted_project_dirs: []\n")
	if err := os.WriteFile(filepath.Join(root, "config.yaml"), config, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERMES_HOME", root)
	server, err := New(Options{Origin: "http://127.0.0.1:8787", ProjectPath: project, LibraryPath: library, HomeDir: home, DataRoot: filepath.Join(base, "data")})
	if err != nil {
		t.Fatal(err)
	}
	response := request(t, server, http.MethodGet, "/api/v1/projects/"+server.project.ID+"/hermes-diagnostics", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"projectDiscovery":"disabled"`) || !strings.Contains(response.Body.String(), `"nativeDiscovery":"unverified"`) {
		t.Fatalf("response %d: %s", response.Code, response.Body.String())
	}
	after, err := os.ReadFile(filepath.Join(root, "config.yaml"))
	if err != nil || string(after) != string(config) {
		t.Fatal("config changed")
	}
}
