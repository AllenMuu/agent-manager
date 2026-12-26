package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/AllenMuu/skill-manager/internal/cli"
)

func TestHermesStatusReadsDiscoveryWithoutChangingTrust(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "profile")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config.yaml")
	original := []byte("skills:\n  project_discovery: false\n  trusted_project_dirs: []\n")
	if err := os.WriteFile(config, original, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERMES_HOME", root)
	command := cli.NewRootCommand()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"skill", "hermes-status", "--project", project, "--json"})
	if err := command.Execute(); err != nil {
		t.Fatalf("execute: %v; %s", err, output.String())
	}
	var result struct {
		Root             string `json:"root"`
		ProjectDiscovery string `json:"projectDiscovery"`
		ProjectTrust     string `json:"projectTrust"`
		NativeDiscovery  string `json:"nativeDiscovery"`
	}
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Root != root || result.ProjectDiscovery != "disabled" || result.ProjectTrust != "untrusted" || result.NativeDiscovery != "unverified" {
		t.Fatalf("unexpected output: %#v", result)
	}
	after, err := os.ReadFile(config)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatal("config was changed")
	}
}
