package adapter

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// HermesContext is a resolved, read-only profile context. Mutation code must
// still bind the context and directory identities to its plan before use.
type HermesContext struct {
	Root    string `json:"root"`
	Profile string `json:"profile,omitempty"`
}

type HermesProjectDiagnostics struct {
	Discovery       string `json:"projectDiscovery"`
	Trust           string `json:"projectTrust"`
	NativeDiscovery string `json:"nativeDiscovery"`
}

var hermesProfileID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
var foreignDrive = regexp.MustCompile(`^[A-Za-z]:`)

// ResolveHermesContext derives a profile root from trusted server-side inputs.
// A nonempty HERMES_HOME is already an effective profile root; combining it
// with a profile name is ambiguous and requires an explicit choice.
func ResolveHermesContext(home, hermesHome, profile string) (HermesContext, error) {
	if !filepath.IsAbs(home) {
		return HermesContext{}, fmt.Errorf("Hermes home must be absolute")
	}
	if hermesHome != "" && profile != "" {
		return HermesContext{}, fmt.Errorf("Hermes profile is ambiguous: select an effective root or a profile")
	}
	root := hermesHome
	if root == "" {
		root = filepath.Join(home, ".hermes")
		if profile == "" {
			if _, err := os.Lstat(filepath.Join(root, "active_profile")); err == nil {
				return HermesContext{}, fmt.Errorf("Hermes active profile is ambiguous; specify an effective root or profile")
			} else if !os.IsNotExist(err) {
				return HermesContext{}, err
			}
		} else if profile != "default" {
			if !hermesProfileID.MatchString(profile) {
				return HermesContext{}, fmt.Errorf("invalid Hermes profile")
			}
			root = filepath.Join(root, "profiles", profile)
		}
	}
	if !filepath.IsAbs(root) || strings.HasPrefix(root, "//") || foreignDrive.MatchString(root) || strings.ContainsAny(root, "\\\x00") {
		return HermesContext{}, fmt.Errorf("Hermes root must be an absolute local path")
	}
	root = filepath.Clean(root)
	if err := validateHermesDirectoryChain(root); err != nil {
		return HermesContext{}, err
	}
	return HermesContext{Root: root, Profile: profile}, nil
}

// Every component must already be a real directory. This is intentionally
// stricter than creating a missing profile or following a redirected parent.
func validateHermesDirectoryChain(root string) error {
	for current := root; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return fmt.Errorf("inspect Hermes root component %s: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("unsafe Hermes root component %s", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return nil
}

// ProjectDiagnostics reads only the two native settings. It cannot prove that
// Hermes actually discovered or accepted a Skill, even for a trusted root.
func (c HermesContext) ProjectDiagnostics(project string) (HermesProjectDiagnostics, error) {
	d := HermesProjectDiagnostics{Discovery: "enabled", Trust: "untrusted", NativeDiscovery: "unverified"}
	if err := validateHermesDirectoryChain(c.Root); err != nil {
		return d, err
	}
	if !filepath.IsAbs(project) {
		return d, fmt.Errorf("project must be absolute")
	}
	project, err := filepath.EvalSymlinks(project)
	if err != nil {
		return d, fmt.Errorf("resolve project: %w", err)
	}
	project, err = hermesProjectRoot(project)
	if err != nil {
		return d, err
	}
	if project == "" {
		d.Trust = "unknown"
	}
	path := filepath.Join(c.Root, "config.yaml")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return d, fmt.Errorf("unsafe Hermes config")
	}
	f, err := os.Open(path)
	if err != nil {
		return d, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return d, fmt.Errorf("Hermes config changed")
	}
	const maxConfig = 1 << 20
	content, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil {
		return d, err
	}
	if len(content) > maxConfig {
		return d, fmt.Errorf("Hermes config too large")
	}
	var config struct {
		Skills struct {
			ProjectDiscovery   *bool    `yaml:"project_discovery"`
			TrustedProjectDirs []string `yaml:"trusted_project_dirs"`
		} `yaml:"skills"`
	}
	if err := yaml.Unmarshal(content, &config); err != nil {
		return d, fmt.Errorf("read Hermes config: %w", err)
	}
	if config.Skills.ProjectDiscovery != nil && !*config.Skills.ProjectDiscovery {
		d.Discovery = "disabled"
	}
	for _, candidate := range config.Skills.TrustedProjectDirs {
		if project == "" {
			break
		}
		// Only exact, absolute literal paths can be asserted from this local
		// configuration; environment interpolation is deliberately unverified.
		if !filepath.IsAbs(candidate) || strings.ContainsAny(candidate, "$~") {
			d.Trust = "unknown"
			continue
		}
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			d.Trust = "unknown"
			continue
		}
		if resolved == project {
			d.Trust = "trusted"
			break
		}
	}
	return d, nil
}

// Hermes identifies a project by its nearest Git ancestor, not by the
// arbitrary subdirectory from which a session was opened.
func hermesProjectRoot(start string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return "", err
	}
	for path, depth := start, 0; depth < 64; path, depth = filepath.Dir(path), depth+1 {
		_, err := os.Stat(filepath.Join(path, ".git"))
		if err == nil {
			if path == home {
				return "", nil
			}
			return path, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(path) == path {
			return "", nil
		}
	}
	return "", nil
}

// HermesProjectPlacement derives one of Hermes' two native project locations.
// The explicit selection chooses one location; it never writes or migrates.
func HermesProjectPlacement(project, selection, identifier string) (string, error) {
	if !filepath.IsAbs(project) || strings.HasPrefix(project, "//") || foreignDrive.MatchString(project) || strings.ContainsAny(project, "\\\x00") {
		return "", fmt.Errorf("project must be an absolute local path")
	}
	project = filepath.Clean(project)
	if err := validateHermesDirectoryChain(project); err != nil {
		return "", err
	}
	if err := ValidateIdentifier(identifier); err != nil {
		return "", err
	}
	var dir string
	switch selection {
	case "", "hermes":
		dir = ".hermes"
	case "agents":
		dir = ".agents"
	default:
		return "", fmt.Errorf("unsupported Hermes project location %q", selection)
	}
	destination := filepath.Join(project, dir, "skills", identifier)
	a := directoryAdapter{target: Hermes, dir: dir}
	if err := a.validateProjectParents(project, filepath.Dir(destination)); err != nil {
		return "", err
	}
	return destination, nil
}

// ResolveHermesProjectTarget computes a project destination from the selected
// server-side project and a fixed native entry. Recorded target paths must be
// compared with this result, never used as an input to authorize a write.
// The selected project must itself be the native Git root: resolving to an
// ancestor would otherwise expand the server's selected project boundary.
func ResolveHermesProjectTarget(project, entry, identifier string) (string, error) {
	var selection string
	switch entry {
	case ".hermes/skills":
		selection = "hermes"
	case ".agents/skills":
		selection = "agents"
	default:
		return "", fmt.Errorf("%w: unsupported Hermes project entry %q", ErrUnsafePath, entry)
	}
	destination, err := HermesProjectPlacement(project, selection, identifier)
	if err != nil {
		return "", err
	}
	project = filepath.Clean(project)
	nativeRoot, err := hermesProjectRoot(project)
	if err != nil {
		return "", err
	}
	if nativeRoot == "" || nativeRoot != project {
		return "", fmt.Errorf("%w: selected project is not the Hermes project root", ErrUnsafePath)
	}
	return destination, nil
}

// HermesProjectOccupancy inspects both native locations. Its results are exact
// paths derived from the selected native project root; callers must still bind
// their identities and revalidate on mutation.
func HermesProjectOccupancy(project, identifier string) ([]string, error) {
	var occupied []string
	for _, entry := range []string{".hermes/skills", ".agents/skills"} {
		path, err := ResolveHermesProjectTarget(project, entry, identifier)
		if err != nil {
			return nil, err
		}
		if _, err := os.Lstat(path); err == nil {
			occupied = append(occupied, path)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return occupied, nil
}
