package memory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

// ProjectRegistry is a trusted, complete boundary index, never an access-filtered
// list. Reads do not create state. Legacy arrays require explicit upgrade.
type ProjectRegistry struct {
	root, name     string
	identity       os.FileInfo
	canonicalRoots []string
	mu             sync.Mutex
	legacy         map[string]string
}
type ProjectIdentity struct {
	ID        string `json:"id"`
	Directory string `json:"directory"`
}
type ProjectRoot struct {
	Namespace string `json:"namespace"`
	Directory string `json:"directory"`
	Identity  string `json:"identity"`
}
type registryProject struct {
	ID           string        `json:"id"`
	Roots        []ProjectRoot `json:"roots"`
	MemoryRoot   *ProjectRoot  `json:"memoryRoot,omitempty"`
	PipelineRoot ProjectRoot   `json:"pipelineRoot"`
}
type registrySnapshot struct {
	SchemaVersion int               `json:"schemaVersion"`
	Revision      uint64            `json:"revision"`
	Projects      []registryProject `json:"projects"`
	digest        string
	raw           []byte
}

func OpenProjectRegistry(path string, canonicalRoots ...string) (*ProjectRegistry, error) {
	if !structuredLocalSupported {
		return nil, ErrUnsupported
	}
	if !validProjectPathText(path) {
		return nil, ErrInvalidInput
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, ErrInvalidInput
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, ErrUnavailable
	}
	dir, err := openStoreDirectory(root)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer dir.Close()
	identity, err := dir.Stat()
	if err != nil {
		return nil, ErrUnavailable
	}
	r := &ProjectRegistry{root: root, name: filepath.Base(path), identity: identity, canonicalRoots: append([]string{root}, canonicalRoots...), legacy: map[string]string{}}
	if strings.EqualFold(r.name, "memory.json") || strings.EqualFold(r.name, "memory.lock") {
		return nil, ErrInvalidInput
	}
	_, err = r.load(dir)
	return r, err
}
func (r *ProjectRegistry) directory() (*os.File, error) {
	if r == nil {
		return nil, ErrUnavailable
	}
	dir, err := openStoreDirectory(r.root)
	if err != nil {
		return nil, ErrUnavailable
	}
	info, err := dir.Stat()
	if err != nil || !os.SameFile(info, r.identity) {
		dir.Close()
		return nil, ErrUnavailable
	}
	return dir, nil
}
func validProjectPathText(path string) bool {
	return path != "" && utf8.ValidString(path) && !strings.ContainsAny(path, "\x00\n\r")
}
func foreignProjectPath(path string) bool {
	return strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") || len(path) > 1 && path[1] == ':' || strings.Contains(path, `\`)
}
func validRoot(root ProjectRoot) bool {
	if validateStructuredToken("namespace", root.Namespace) != nil || !validProjectPathText(root.Directory) || root.Identity == "" || len(root.Identity) > 256 {
		return false
	}
	if foreignProjectPath(root.Directory) {
		return root.Namespace != LocalProjectNamespace()
	}
	return filepath.IsAbs(root.Directory) && filepath.Clean(root.Directory) == root.Directory
}
func strictRegistryJSON(data []byte, value any) error {
	if ValidateCanonicalJSON(data) != nil || rejectDuplicateJSON(data) != nil {
		return ErrUnavailable
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(value) != nil || dec.Decode(new(any)) != io.EOF {
		return ErrUnavailable
	}
	return nil
}

// A duplicate key cannot silently replace a security boundary.
func rejectDuplicateJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	var value func(int) error
	value = func(depth int) error {
		if depth > 32 {
			return ErrUnavailable
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		if delim == '{' {
			keys := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				key, ok := k.(string)
				if !ok || keys[key] {
					return ErrUnavailable
				}
				keys[key] = true
				if e = value(depth + 1); e != nil {
					return e
				}
			}
		} else if delim == '[' {
			for d.More() {
				if e := value(depth + 1); e != nil {
					return e
				}
			}
		} else {
			return ErrUnavailable
		}
		_, err = d.Token()
		return err
	}
	return value(0)
}
func (r *ProjectRegistry) load(dir *os.File) (registrySnapshot, error) {
	if err := r.rejectStateAliases(dir, false); err != nil {
		return registrySnapshot{}, err
	}
	info, err := inspectStoreFile(dir, r.name)
	if os.IsNotExist(err) {
		return registrySnapshot{SchemaVersion: 2, Projects: []registryProject{}, digest: "absent"}, nil
	}
	if err != nil || info.Size() > 4<<20 {
		return registrySnapshot{}, ErrUnavailable
	}
	data, err := readProjectRegistry(dir, r.name)
	if err != nil || len(data) > 4<<20 {
		return registrySnapshot{}, ErrUnavailable
	}
	sum := sha256.Sum256(data)
	s := registrySnapshot{raw: data, digest: hex.EncodeToString(sum[:])}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var old []ProjectIdentity
		if strictRegistryJSON(data, &old) != nil {
			return s, ErrUnavailable
		}
		s.SchemaVersion = 1
		s.Projects = make([]registryProject, 0, len(old))
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, p := range old {
			token, known := r.legacy[p.Directory]
			if !known {
				token, _ = directoryToken(p.Directory)
				r.legacy[p.Directory] = token
			}
			root := ProjectRoot{Namespace: LocalProjectNamespace(), Directory: p.Directory, Identity: token}
			s.Projects = append(s.Projects, registryProject{ID: p.ID, Roots: []ProjectRoot{root}, PipelineRoot: root})
		}
	} else {
		if strictRegistryJSON(data, &s) != nil || s.SchemaVersion != 2 || s.Revision == 0 || s.Projects == nil {
			return s, ErrUnavailable
		}
	}
	if err := validateProjectSnapshot(s); err != nil {
		return s, err
	}
	return s, nil
}
func validateProjectSnapshot(s registrySnapshot) error {
	ids, paths := map[string]bool{}, map[string]bool{}
	real := map[string]string{}
	for _, p := range s.Projects {
		if validateStructuredToken("project ID", p.ID) != nil || ids[p.ID] || len(p.Roots) == 0 {
			return ErrUnavailable
		}
		ids[p.ID] = true
		for _, root := range p.Roots {
			// A missing legacy root remains a blocking boundary, but cannot be upgraded.
			valid := validRoot(root)
			if s.SchemaVersion == 1 {
				valid = validProjectPathText(root.Directory) && filepath.IsAbs(root.Directory) && filepath.Clean(root.Directory) == root.Directory && !foreignProjectPath(root.Directory)
			}
			key := root.Namespace + "\x00" + root.Directory
			if !valid || paths[key] {
				return ErrUnavailable
			}
			paths[key] = true
			if root.Namespace == LocalProjectNamespace() {
				if token, e := directoryToken(root.Directory); e == nil {
					if other, ok := real[token]; ok && other != key {
						return ErrUnavailable
					}
					real[token] = key
				}
			}
		}
		if s.SchemaVersion == 2 && (!validRoot(p.PipelineRoot) || p.MemoryRoot != nil && !validRoot(*p.MemoryRoot)) {
			return ErrUnavailable
		}
	}
	for _, p := range s.Projects {
		if rootCurrent(p.PipelineRoot) {
			for _, other := range s.Projects {
				if other.ID != p.ID {
					for _, root := range other.Roots {
						if root.Namespace == p.PipelineRoot.Namespace && (root.Directory == p.PipelineRoot.Directory || rootCurrent(root) && root.Identity == p.PipelineRoot.Identity) {
							return ErrUnavailable
						}
					}
				}
			}
		}
	}
	return nil
}
func (r *ProjectRegistry) snapshot() (registrySnapshot, error) {
	dir, err := r.directory()
	if err != nil {
		return registrySnapshot{}, err
	}
	defer dir.Close()
	return r.load(dir)
}
func projectDirectory(path string) (string, error) {
	if !validProjectPathText(path) || foreignProjectPath(path) {
		return "", ErrInvalidInput
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", ErrInvalidInput
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", ErrInvalidInput
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", ErrInvalidInput
	}
	return canonical, nil
}
func mappedDirectoryInfo(path string) (os.FileInfo, bool) {
	dir, err := openStoreDirectory(path)
	if err != nil {
		return nil, false
	}
	defer dir.Close()
	info, err := dir.Stat()
	return info, err == nil
}
func sameProjectDirectory(existing, path string, info os.FileInfo) bool {
	other, valid := mappedDirectoryInfo(existing)
	return valid && (existing == path || info != nil && os.SameFile(info, other))
}

// Lookup preserves exact-directory semantics, including real filesystem case
// aliases. It never maps a replacement directory to the previous identity.
func (r *ProjectRegistry) Lookup(path string) (ProjectIdentity, error) {
	path, err := projectDirectory(path)
	if err != nil {
		return ProjectIdentity{}, err
	}
	s, err := r.snapshot()
	if err != nil {
		return ProjectIdentity{}, err
	}
	info, _ := os.Stat(path)
	for _, p := range s.Projects {
		for _, root := range p.Roots {
			if root.Namespace == LocalProjectNamespace() && sameProjectDirectory(root.Directory, path, info) {
				token, e := directoryToken(root.Directory)
				if e != nil || token != root.Identity {
					return ProjectIdentity{}, ErrNotFound
				}
				return ProjectIdentity{p.ID, root.Directory}, nil
			}
		}
	}
	return ProjectIdentity{}, ErrNotFound
}

type ProjectMappingPlan struct {
	Operation    string            `json:"operation"`
	ID           string            `json:"id,omitempty"`
	Directory    string            `json:"directory"`
	Revision     uint64            `json:"revision"`
	Backup       string            `json:"backup,omitempty"`
	PipelineRoot string            `json:"pipelineRoot,omitempty"`
	Projects     []ProjectIdentity `json:"projects,omitempty"`
}
type ProjectMappingPreview struct {
	registry *ProjectRegistry
	plan     ProjectMappingPlan
	snapshot registrySnapshot
	root     ProjectRoot
	access   Access
}

func (p ProjectMappingPreview) Plan() ProjectMappingPlan { return p.plan }
func (r *ProjectRegistry) PreviewRegister(ctx context.Context, path string) (ProjectMappingPreview, error) {
	return r.preview(ctx, "register", "", path, Access{})
}
func (r *ProjectRegistry) PreviewRelocate(ctx context.Context, id, path string) (ProjectMappingPreview, error) {
	return r.preview(ctx, "relocate", id, path, Access{})
}
func (r *ProjectRegistry) PreviewAlias(ctx context.Context, id, path string, remove bool, access Access) (ProjectMappingPreview, error) {
	op := "alias-add"
	if remove {
		op = "alias-remove"
	}
	return r.preview(ctx, op, id, path, access)
}
func (r *ProjectRegistry) PreviewPipelineRebind(ctx context.Context, id, path string, access Access) (ProjectMappingPreview, error) {
	return r.preview(ctx, "pipeline-rebind", id, path, access)
}
func (r *ProjectRegistry) PreviewUpgrade(ctx context.Context) (ProjectMappingPreview, error) {
	return r.preview(ctx, "upgrade", "", "", Access{})
}
func (r *ProjectRegistry) preview(ctx context.Context, op, id, path string, access Access) (ProjectMappingPreview, error) {
	if err := operationContext(ctx); err != nil {
		return ProjectMappingPreview{}, err
	}
	s, err := r.snapshot()
	if err != nil {
		return ProjectMappingPreview{}, err
	}
	p := ProjectMappingPreview{registry: r, plan: ProjectMappingPlan{Operation: op, ID: id, Revision: s.Revision}, snapshot: s, access: cloneAccess(access)}
	if op == "upgrade" {
		if s.SchemaVersion != 1 {
			return p, ErrConflict
		}
		for _, project := range s.Projects {
			p.plan.Projects = append(p.plan.Projects, ProjectIdentity{project.ID, project.PipelineRoot.Directory})
			for _, root := range project.Roots {
				if !rootCurrent(root) {
					return p, ErrProjectStale
				}
			}
		}
		p.plan.Backup = filepath.Join(r.root, r.name+".v1-"+s.digest+".bak")
		return p, nil
	}
	if s.SchemaVersion != 2 {
		return p, ErrUnsupported
	}
	if op != "register" && validateStructuredToken("project ID", id) != nil {
		return p, ErrInvalidInput
	}
	if (strings.HasPrefix(op, "alias-") || op == "pipeline-rebind") && !projectAuthorized(access, id, true) {
		return p, ErrOwnershipDenied
	}
	if op == "alias-remove" {
		if !validProjectPathText(path) || !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return p, ErrInvalidInput
		}
	} else {
		path, err = projectDirectory(path)
		if err != nil {
			return p, err
		}
	}
	p.plan.Directory = path
	found := false
	for _, project := range s.Projects {
		if project.ID == id {
			p.plan.PipelineRoot = project.PipelineRoot.Directory
			found = true
		}
		for _, root := range project.Roots {
			if root.Namespace != LocalProjectNamespace() {
				continue
			}
			info, _ := os.Stat(path)
			if root.Directory == path || sameProjectDirectory(root.Directory, path, info) {
				if op == "pipeline-rebind" && project.ID == id {
					if !rootCurrent(root) || root.Identity != project.PipelineRoot.Identity || rootCurrent(project.PipelineRoot) {
						return p, ErrConflict
					}
					p.root = root
					return p, nil
				}
				if op == "alias-remove" && project.ID == id {
					if len(project.Roots) == 1 {
						return p, ErrConflict
					}
					p.root = root
					return p, nil
				}
				return p, ErrConflict
			}
		}
	}
	if op == "pipeline-rebind" || op == "alias-remove" || op != "register" && !found {
		return p, ErrNotFound
	}
	token, err := directoryToken(path)
	if err != nil {
		return p, ErrProjectStale
	}
	p.root = ProjectRoot{LocalProjectNamespace(), path, token}
	return p, nil
}
func (r *ProjectRegistry) Register(ctx context.Context, path string, confirmed bool) (ProjectIdentity, error) {
	if !confirmed {
		return ProjectIdentity{}, ErrNotConfirmed
	}
	p, err := r.PreviewRegister(ctx, path)
	if err != nil {
		return ProjectIdentity{}, err
	}
	return r.CommitMapping(ctx, p, true)
}
func (r *ProjectRegistry) Relocate(ctx context.Context, id, path string, confirmed bool) (ProjectIdentity, error) {
	if !confirmed {
		return ProjectIdentity{}, ErrNotConfirmed
	}
	p, err := r.PreviewRelocate(ctx, id, path)
	if err != nil {
		return ProjectIdentity{}, err
	}
	return r.CommitMapping(ctx, p, true)
}
func (r *ProjectRegistry) CommitMapping(ctx context.Context, p ProjectMappingPreview, confirmed bool) (ProjectIdentity, error) {
	return r.CommitMappingWithAccess(ctx, p, confirmed, p.access)
}

// Current authority is supplied again by the trusted host, never a YAML hint.
func (r *ProjectRegistry) CommitMappingWithAccess(ctx context.Context, p ProjectMappingPreview, confirmed bool, current Access) (ProjectIdentity, error) {
	if !confirmed || p.registry != r {
		return ProjectIdentity{}, ErrNotConfirmed
	}
	if err := operationContext(ctx); err != nil {
		return ProjectIdentity{}, err
	}
	if (strings.HasPrefix(p.plan.Operation, "alias-") || p.plan.Operation == "pipeline-rebind") && !projectAuthorized(current, p.plan.ID, true) {
		return ProjectIdentity{}, ErrOwnershipDenied
	}
	dir, err := r.directory()
	if err != nil {
		return ProjectIdentity{}, err
	}
	defer dir.Close()
	if err = r.rejectStateAliases(dir, true); err != nil {
		return ProjectIdentity{}, err
	}
	unlock, err := lockStore(ctx, dir)
	if err != nil {
		return ProjectIdentity{}, SafeError(err)
	}
	defer unlock()
	s, err := r.load(dir)
	if err != nil {
		return ProjectIdentity{}, err
	}
	if s.digest != p.snapshot.digest || s.Revision != p.plan.Revision {
		return ProjectIdentity{}, ErrProjectStale
	}
	op := p.plan.Operation
	if op == "upgrade" {
		for _, project := range s.Projects {
			for _, root := range project.Roots {
				if !rootCurrent(root) {
					return ProjectIdentity{}, ErrProjectStale
				}
			}
		}
		backup := filepath.Base(p.plan.Backup)
		// Never overwrite a prior backup or an alias to reserved state.
		if _, e := inspectStoreFile(dir, backup); !os.IsNotExist(e) {
			return ProjectIdentity{}, ErrConflict
		}
		if err = replaceStoreFile(ctx, dir, backup, s.raw, nil); err != nil {
			return ProjectIdentity{}, SafeError(err)
		}
		s.SchemaVersion = 2
	} else {
		if op != "alias-remove" && !rootCurrent(p.root) {
			return ProjectIdentity{}, ErrProjectStale
		}
		if op == "register" {
			id, e := neutralID()
			if e != nil {
				return ProjectIdentity{}, ErrNotCommitted
			}
			p.plan.ID = "project-" + string(id)
			s.Projects = append(s.Projects, registryProject{ID: p.plan.ID, Roots: []ProjectRoot{p.root}, PipelineRoot: p.root})
		} else {
			for i := range s.Projects {
				project := &s.Projects[i]
				if project.ID != p.plan.ID {
					continue
				}
				switch op {
				case "pipeline-rebind":
					project.PipelineRoot = p.root
				case "alias-add":
					project.Roots = append(project.Roots, p.root)
				case "alias-remove":
					for j, root := range project.Roots {
						if root == p.root {
							project.Roots = append(project.Roots[:j], project.Roots[j+1:]...)
							break
						}
					}
				case "relocate":
					project.Roots = []ProjectRoot{p.root} // pipelineRoot remains pinned; no implicit data migration.
				default:
					return ProjectIdentity{}, ErrInvalidInput
				}
			}
		}
	}
	s.Revision++
	if err := validateProjectSnapshot(s); err != nil {
		return ProjectIdentity{}, ErrConflict
	}
	data, err := json.Marshal(s)
	if err != nil {
		return ProjectIdentity{}, ErrNotCommitted
	}
	if err = r.rejectStateAliases(dir, true); err != nil {
		return ProjectIdentity{}, err
	}
	if err = replaceStoreFile(ctx, dir, r.name, data, nil); err != nil {
		return ProjectIdentity{}, SafeError(err)
	}
	return ProjectIdentity{p.plan.ID, p.plan.Directory}, nil
}

// LocalOperatorAccess is exclusively for a trusted local operator CLI. Do not
// use it in model tools/MCP: those must pass their fixed startup allowlist.
func (r *ProjectRegistry) LocalOperatorAccess(write bool) (Access, error) {
	s, err := r.snapshot()
	if err != nil {
		return Access{}, err
	}
	a := Access{}
	for _, p := range s.Projects {
		owner := Owner{Kind: OwnerProject, ProjectID: p.ID}
		a.ReadOwners = append(a.ReadOwners, owner)
		if write {
			a.WriteOwners = append(a.WriteOwners, owner)
		}
	}
	return a, nil
}
