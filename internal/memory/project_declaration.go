package memory

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const maxProjectDeclarationBytes = 16 << 10

// A declaration is inert input. It can veto resolution, never add authority,
// register a root, or override the owner found in the trusted boundary index.
func projectDeclaration(target, id, registeredRoot string) ([]pathObservation, error) {
	start := target
	if info, e := os.Stat(start); e != nil || !info.IsDir() {
		start = filepath.Dir(start)
	}
	observations := []pathObservation{}
	for base, depth := start, 0; ; base, depth = filepath.Dir(base), depth+1 {
		if depth > 128 {
			return nil, ErrInvalidInput
		}
		atRoot := registeredRoot != "" && base == registeredRoot
		if !atRoot && registeredRoot != "" {
			a, ok := mappedDirectoryInfo(base)
			b, ok2 := mappedDirectoryInfo(registeredRoot)
			atRoot = ok && ok2 && os.SameFile(a, b)
		}
		// A nested independent repository/worktree is an untrusted boundary
		// hint. It needs explicit registration; its remote/basename grants nothing.
		gitPath := filepath.Join(base, ".git")
		gitInfo, gitErr := os.Lstat(gitPath)
		observations = append(observations, pathObservation{gitPath, gitInfo})
		if gitErr == nil && !atRoot {
			return nil, ErrProjectUnresolved
		}
		if gitErr != nil && !os.IsNotExist(gitErr) {
			return nil, ErrInvalidInput
		}
		state := filepath.Join(base, ".agent-manager")
		path := filepath.Join(state, "project.yaml")
		info, err := os.Lstat(path)
		observations = append(observations, pathObservation{path, info})
		if err == nil {
			stateInfo, e := os.Lstat(state)
			if e != nil || !stateInfo.IsDir() || stateInfo.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > maxProjectDeclarationBytes {
				return nil, ErrInvalidInput
			}
			declaration, e := readProjectDeclaration(path, info)
			if e != nil {
				return nil, e
			}
			if id == "" {
				return nil, ErrProjectUnresolved
			}
			if declaration.ProjectID != id {
				return nil, ErrConflict
			}
			if declaration.Module != "" {
				module := declaration.Module
				if !validProjectPathText(module) || foreignProjectPath(module) || filepath.IsAbs(module) {
					return nil, ErrInvalidInput
				}
				for _, part := range strings.Split(module, string(filepath.Separator)) {
					if part == ".." {
						return nil, ErrInvalidInput
					}
				}
				real, e := filepath.EvalSymlinks(filepath.Join(base, module))
				realBase, e2 := filepath.EvalSymlinks(base)
				actual, _, e3 := canonicalTarget(target)
				if e != nil || e2 != nil || e3 != nil || !pathWithin(realBase, real) || !pathWithin(real, actual) {
					return nil, ErrConflict
				}
			}
			return observations, nil
		}
		if !os.IsNotExist(err) {
			return nil, ErrInvalidInput
		}
		if atRoot || filepath.Dir(base) == base {
			break
		}
	}
	return observations, nil
}

// readProjectDeclaration is shared with the Roles-only absence proof so Git
// hints cannot bypass bounded declaration validation.
func readProjectDeclaration(path string, info os.FileInfo) (projectDeclarationData, error) {
	data, err := readProjectDeclarationBytes(path, info)
	if err != nil {
		return projectDeclarationData{}, err
	}
	return decodeProjectDeclaration(data)
}

func readProjectDeclarationBytes(path string, info os.FileInfo) ([]byte, error) {
	file, err := openMemoryFileNoFollow(path)
	if err != nil {
		return nil, ErrInvalidInput
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrProjectStale
	}
	data, err := io.ReadAll(io.LimitReader(file, maxProjectDeclarationBytes+1))
	if err != nil || len(data) > maxProjectDeclarationBytes {
		return nil, ErrInvalidInput
	}
	return data, nil
}

type projectDeclarationData struct {
	SchemaVersion int    `yaml:"schema_version"`
	ProjectID     string `yaml:"project_id"`
	Module        string `yaml:"module,omitempty"`
}

func decodeProjectDeclaration(data []byte) (projectDeclarationData, error) {
	var result projectDeclarationData
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return result, ErrInvalidInput
	}
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if decoder.Decode(&doc) != nil || decoder.Decode(new(any)) != io.EOF || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return result, ErrInvalidInput
	}
	root := doc.Content[0]
	if root.Tag != "!!map" || root.Style&yaml.TaggedStyle != 0 || root.Anchor != "" {
		return result, ErrInvalidInput
	}
	keys := map[string]bool{}
	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || keys[key.Value] || key.Style&yaml.TaggedStyle != 0 || key.Anchor != "" || value.Kind != yaml.ScalarNode || value.Anchor != "" || value.Style&yaml.TaggedStyle != 0 {
			return result, ErrInvalidInput
		}
		keys[key.Value] = true
		switch key.Value {
		case "schema_version":
			if value.Tag != "!!int" || value.Value != "1" {
				return result, ErrInvalidInput
			}
			result.SchemaVersion = 1
		case "project_id":
			if value.Tag != "!!str" || validateStructuredToken("project ID", value.Value) != nil {
				return result, ErrInvalidInput
			}
			result.ProjectID = value.Value
		case "module":
			if value.Tag != "!!str" {
				return result, ErrInvalidInput
			}
			result.Module = value.Value
		default:
			return result, ErrInvalidInput
		}
	}
	if result.Module != "" {
		if !validProjectPathText(result.Module) || foreignProjectPath(result.Module) || filepath.IsAbs(result.Module) {
			return result, ErrInvalidInput
		}
		for _, part := range strings.Split(result.Module, string(filepath.Separator)) {
			if part == ".." {
				return result, ErrInvalidInput
			}
		}
	}
	if result.SchemaVersion != 1 || result.ProjectID == "" {
		return result, ErrInvalidInput
	}
	return result, nil
}
