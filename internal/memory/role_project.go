package memory

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// RoleProjectRequest is an internal delivery contract, not a general resolver
// relaxation. Only the local operator's exact registered directory grants access.
type RoleProjectRequest struct {
	Directory, RegistryPath string
	ExplicitRegistry        bool
	RequireMemory           bool
	CanonicalRoots          []string
}

// RoleProjectResolution pins both positive and negative observations. A zero
// value cannot authorize even a memoryless handoff.
type RoleProjectResolution struct {
	project           ProjectResolution
	request           RoleProjectRequest
	registry          *ProjectRegistry
	observations      []pathObservation
	directory         string
	dataRoot          string
	owner             Owner
	digest            string
	declarationDigest [sha256.Size]byte
}

func ResolveRoleProject(ctx context.Context, req RoleProjectRequest) (RoleProjectResolution, error) {
	return resolveRoleProject(ctx, req, nil)
}

func resolveRoleProject(ctx context.Context, req RoleProjectRequest, registry *ProjectRegistry) (RoleProjectResolution, error) {
	if err := operationContext(ctx); err != nil {
		return RoleProjectResolution{}, err
	}
	if !structuredLocalSupported {
		return RoleProjectResolution{}, ErrUnsupported
	}
	req.CanonicalRoots = append([]string(nil), req.CanonicalRoots...)
	out := RoleProjectResolution{request: req, registry: registry}
	paths := []string{}
	directory, info, err := observeRolePath(req.Directory, true, false, &out.observations, &paths, 0)
	if err != nil || info == nil {
		return RoleProjectResolution{}, ErrProjectStale
	}
	out.directory = directory
	_, registryInfo, err := observeRolePath(req.RegistryPath, false, true, &out.observations, nil, 0)
	if err != nil || req.ExplicitRegistry && registryInfo == nil || registry != nil && registryInfo == nil {
		return RoleProjectResolution{}, ErrUnavailable
	}
	var snapshot registrySnapshot
	if registryInfo != nil {
		if registry == nil {
			registry, err = OpenProjectRegistry(req.RegistryPath, req.CanonicalRoots...)
			if err != nil {
				return RoleProjectResolution{}, err
			}
		}
		out.registry = registry
		snapshot, err = registry.snapshot()
		if err != nil || snapshot.digest == "absent" {
			return RoleProjectResolution{}, ErrUnavailable
		}
		out.digest = snapshot.digest
		// Select operator authority from this very snapshot, with Lookup's exact
		// directory semantics. Never grant access to a nearest parent project.
		for _, p := range snapshot.Projects {
			for _, root := range p.Roots {
				if root.Namespace == LocalProjectNamespace() && sameProjectDirectory(root.Directory, directory, info) && rootCurrent(root) {
					if out.owner.ProjectID != "" && out.owner.ProjectID != p.ID {
						return RoleProjectResolution{}, ErrProjectAmbiguous
					}
					out.owner = Owner{Kind: OwnerProject, ProjectID: p.ID}
				}
			}
		}
		access := Access{}
		if out.owner.ProjectID != "" {
			access.ReadOwners = []Owner{out.owner}
		}
		target, e := filepath.Abs(req.Directory)
		if e != nil {
			return RoleProjectResolution{}, ErrInvalidInput
		}
		resolved, e := NewProjectResolver(registry).resolveSnapshot(ctx, ProjectResolveRequest{Intent: ProjectRead, ProjectID: out.owner.ProjectID, Access: access, Targets: []string{target}}, snapshot)
		if out.owner.ProjectID != "" {
			if e != nil {
				return RoleProjectResolution{}, e
			}
			out.project = resolved
			out.observations = append(out.observations, resolved.observations...)
			out.dataRoot, err = resolved.PipelineDirectory()
			if err != nil {
				return RoleProjectResolution{}, err
			}
		} else if e != nil && e != ErrProjectUnresolved {
			return RoleProjectResolution{}, e
		}
		// Empty matches and unresolved are NOT evidence. Check all boundaries,
		// including stale entries, against every directory traversed through links.
		for _, p := range snapshot.Projects {
			for _, root := range p.Roots {
				if root.Namespace != LocalProjectNamespace() {
					continue
				}
				// An exact child selection may legitimately traverse its registered
				// parent. The deepest selected root still owns that directory.
				if out.owner.ProjectID != "" && root.Directory != resolved.Projects[0].MatchedRoot.Directory {
					ancestor, e := roleBoundaryContains(root.Directory, resolved.Projects[0].MatchedRoot.Directory, &out.observations)
					if e != nil {
						return RoleProjectResolution{}, e
					}
					if ancestor {
						continue
					}
				}
				for _, path := range paths {
					hit, e := roleBoundaryContains(root.Directory, path, &out.observations)
					if e != nil {
						return RoleProjectResolution{}, e
					}
					if hit && p.ID != out.owner.ProjectID {
						return RoleProjectResolution{}, ErrOwnershipDenied
					}
					if hit && !rootCurrent(root) {
						return RoleProjectResolution{}, ErrProjectStale
					}
				}
			}
		}
	}
	if out.owner.ProjectID == "" {
		if req.RequireMemory {
			return RoleProjectResolution{}, ErrProjectUnresolved
		}
		// Inspect declarations even in Git directories. Unlike the general
		// resolver, an absent registry permits an otherwise ordinary Git tree.
		for _, path := range paths {
			if err := roleUnregisteredHints(path, registryInfo != nil, &out.observations); err != nil {
				return RoleProjectResolution{}, err
			}
		}
		_, db, e := observeRolePath(filepath.Join(directory, ".agent-manager", "memory.db"), false, true, &out.observations, nil, 0)
		if e != nil {
			return RoleProjectResolution{}, e
		}
		if db != nil {
			return RoleProjectResolution{}, ErrProjectUnresolved
		}
	} else {
		// Pin the selected worktree's declaration parent and the fixed data root,
		// including absent state/DB entries. A broken state link is never absence.
		declarationPath := filepath.Join(directory, ".agent-manager", "project.yaml")
		_, declaration, e := observeRolePath(declarationPath, false, true, &out.observations, nil, 0)
		if e != nil {
			return RoleProjectResolution{}, e
		}
		if declaration != nil {
			data, e := readProjectDeclarationBytes(declarationPath, declaration)
			if e != nil {
				return RoleProjectResolution{}, e
			}
			out.declarationDigest = sha256.Sum256(data)
		}
		if _, _, err = observeRolePath(filepath.Join(out.dataRoot, ".agent-manager", "memory.db"), false, true, &out.observations, nil, 0); err != nil {
			return RoleProjectResolution{}, err
		}
	}
	return out, nil
}

func (p RoleProjectResolution) Owner() (Owner, bool)      { return p.owner, p.owner.ProjectID != "" }
func (p RoleProjectResolution) PipelineDirectory() string { return p.dataRoot }

func (p RoleProjectResolution) Revalidate(ctx context.Context) error {
	if p.directory == "" {
		return ErrProjectStale
	}
	for _, o := range p.observations {
		info, e := os.Lstat(o.path)
		if o.info == nil {
			if !os.IsNotExist(e) {
				return ErrProjectStale
			}
		} else if e != nil || !os.SameFile(o.info, info) || o.info.Mode() != info.Mode() || o.info.Mode().IsRegular() && (o.info.Size() != info.Size() || o.info.ModTime() != info.ModTime()) {
			return ErrProjectStale
		}
	}
	now, err := resolveRoleProject(ctx, p.request, p.registry)
	if err != nil || now.directory != p.directory || now.dataRoot != p.dataRoot || now.owner != p.owner || now.digest != p.digest || now.declarationDigest != p.declarationDigest || !reflect.DeepEqual(now.project.Projects, p.project.Projects) {
		return ErrProjectStale
	}
	return nil
}

// observeRolePath walks from a directory handle, recording every symlink hop
// and missing component. It only follows links on directory paths; state and
// registry leaves must be regular files. All returned directories are real.
func observeRolePath(path string, directory, missingOK bool, obs *[]pathObservation, paths *[]string, links int) (string, os.FileInfo, error) {
	if !validProjectPathText(path) || foreignProjectPath(path) || links > 40 {
		return "", nil, ErrInvalidInput
	}
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if part == ".." {
			return "", nil, ErrInvalidInput
		}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", nil, ErrInvalidInput
	}
	parent, err := os.OpenRoot(string(filepath.Separator))
	if err != nil {
		return "", nil, ErrProjectStale
	}
	defer func() { _ = parent.Close() }()
	current := string(filepath.Separator)
	info, err := parent.Stat(".")
	if err != nil {
		return "", nil, ErrProjectStale
	}
	*obs = append(*obs, pathObservation{current, info})
	if paths != nil {
		*paths = append(*paths, current)
	}
	parts := strings.Split(strings.TrimPrefix(filepath.Clean(absolute), current), current)
	for i, part := range parts {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err = parent.Lstat(part)
		if err != nil {
			if missingOK && os.IsNotExist(err) {
				*obs = append(*obs, pathObservation{current, nil})
				return "", nil, nil
			}
			return "", nil, ErrProjectStale
		}
		*obs = append(*obs, pathObservation{current, info})
		if paths != nil {
			*paths = append(*paths, current)
		}
		last := i == len(parts)-1
		if info.Mode()&os.ModeSymlink != 0 {
			// State directories are not aliases, even when their leaf is absent.
			if part == ".agent-manager" || last && !directory {
				return "", nil, ErrInvalidInput
			}
			// A dangling directory link is an error, even when the final file
			// may be absent. Do not turn a broken registry parent into absence.
			linked, e := os.Stat(current)
			if e != nil || !linked.IsDir() {
				return "", nil, ErrProjectStale
			}
			destination, e := os.Readlink(current)
			if e != nil {
				return "", nil, ErrProjectStale
			}
			// Do not clean away a second symlink followed by '..'. Such link
			// targets cannot be proved by this bounded walk and remain rejected.
			for _, component := range strings.Split(destination, string(filepath.Separator)) {
				if component == ".." {
					return "", nil, ErrProjectStale
				}
			}
			if !filepath.IsAbs(destination) {
				destination = filepath.Join(filepath.Dir(current), destination)
			}
			if !last {
				destination = filepath.Join(destination, filepath.Join(parts[i+1:]...))
			}
			return observeRolePath(destination, directory, missingOK, obs, paths, links+1)
		}
		if last && !directory {
			if !info.Mode().IsRegular() {
				return "", nil, ErrInvalidInput
			}
			return current, info, nil
		}
		if !info.IsDir() {
			return "", nil, ErrInvalidInput
		}
		next, e := parent.OpenRoot(part)
		if e != nil {
			return "", nil, ErrProjectStale
		}
		opened, e := next.Stat(".")
		if e != nil || !os.SameFile(info, opened) {
			next.Close()
			return "", nil, ErrProjectStale
		}
		parent.Close()
		parent = next
	}
	return current, info, nil
}

// Compare components through the SAME parent handle. File lookup supplies the
// volume's case/normalization semantics even if a registered root is now a
// missing entry or a dangling link. Text folding cannot prove disjointness.
func roleBoundaryContains(boundary, path string, obs *[]pathObservation) (bool, error) {
	left := strings.Split(strings.TrimPrefix(boundary, "/"), "/")
	right := strings.Split(strings.TrimPrefix(path, "/"), "/")
	parent, err := os.OpenRoot("/")
	if err != nil {
		return false, ErrProjectStale
	}
	defer func() { _ = parent.Close() }()
	base := "/"
	for i, a := range left {
		if a == "" {
			return true, nil
		}
		if i >= len(right) || right[i] == "" {
			return false, nil
		}
		b := right[i]
		x, ex := parent.Lstat(a)
		y, ey := parent.Lstat(b)
		if ex != nil && !os.IsNotExist(ex) || ey != nil && !os.IsNotExist(ey) {
			return false, ErrProjectStale
		}
		*obs = append(*obs, pathObservation{filepath.Join(base, a), x}, pathObservation{filepath.Join(base, b), y})
		if x == nil || y == nil {
			if x == nil && y == nil {
				return false, ErrProjectStale
			}
			return false, nil // one lookup exists: these names cannot be equivalent
		}
		if !os.SameFile(x, y) {
			return false, nil
		}
		if i == len(left)-1 {
			return true, nil
		}
		if i == len(right)-1 {
			return false, nil
		}
		if !y.IsDir() || y.Mode()&os.ModeSymlink != 0 {
			return false, ErrProjectStale
		}
		next, e := parent.OpenRoot(b)
		if e != nil {
			return false, ErrProjectStale
		}
		opened, e := next.Stat(".")
		if e != nil || !os.SameFile(y, opened) {
			next.Close()
			return false, ErrProjectStale
		}
		parent.Close()
		parent = next
		base = filepath.Join(base, b)
	}
	return false, nil
}

func roleUnregisteredHints(directory string, hasRegistry bool, obs *[]pathObservation) error {
	// Paths recorded for link entries are not directories. Their destinations
	// are walked and checked separately; boundary checks still see the entries.
	info, err := os.Lstat(directory)
	if err != nil {
		return ErrProjectStale
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if !info.IsDir() {
		return ErrInvalidInput
	}
	_, declaration, err := observeRolePath(filepath.Join(directory, ".agent-manager", "project.yaml"), false, true, obs, nil, 0)
	if err != nil {
		return err
	}
	if declaration != nil {
		if _, err := readProjectDeclaration(filepath.Join(directory, ".agent-manager", "project.yaml"), declaration); err != nil {
			return err
		}
		return ErrProjectUnresolved
	}
	git := filepath.Join(directory, ".git")
	gitInfo, err := os.Lstat(git)
	if err != nil && !os.IsNotExist(err) {
		return ErrInvalidInput
	}
	*obs = append(*obs, pathObservation{git, gitInfo})
	if gitInfo != nil && (gitInfo.Mode()&os.ModeSymlink != 0 || !gitInfo.IsDir() && !gitInfo.Mode().IsRegular()) {
		return ErrInvalidInput
	}
	if gitInfo != nil && hasRegistry {
		return ErrProjectUnresolved
	}
	return nil
}
