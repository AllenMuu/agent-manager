package memory

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

var (
	ErrProjectStale      = fmtProjectStale{}
	ErrProjectUnresolved = errors.New("unresolved: explicitly preview memory project alias add for an existing project or register a new project")
	ErrProjectAmbiguous  = errors.New("ambiguous project boundary")
)

type fmtProjectStale struct{}

func (fmtProjectStale) Error() string { return "stale project resolution; preview again" }
func (fmtProjectStale) Unwrap() error { return ErrConflict }

type ProjectIntent string

const (
	ProjectResolve     ProjectIntent = "resolve"
	ProjectRead        ProjectIntent = "read"
	ProjectCapture     ProjectIntent = "capture"
	ProjectConsolidate ProjectIntent = "consolidate"
)

type ProjectResolveRequest struct {
	Intent           ProjectIntent
	Access           Access // trusted delivery authority, never derived from declaration files
	ProjectID        string
	Targets          []string // absolute real targets, not prompt text
	CWD              string   // bounded read fallback only
	ExpectedRevision *uint64
}
type ResolvedProject struct {
	ID           string       `json:"projectId"`
	MatchedRoot  ProjectRoot  `json:"matchedRoot"`
	PipelineRoot ProjectRoot  `json:"pipelineRoot"`
	MemoryRoot   *ProjectRoot `json:"memoryRoot,omitempty"`
	Target       string       `json:"target"`
}
type ProjectResolution struct {
	Revision     uint64            `json:"revision"`
	Projects     []ResolvedProject `json:"projects"`
	resolver     *ProjectResolver
	request      ProjectResolveRequest
	digest       string
	observations []pathObservation
}
type pathObservation struct {
	path string
	info os.FileInfo
}

// ProjectResolver owns the complete registry, including inaccessible/stale roots.
// It has no provider and cannot perform memory IO before batch authorization.
type ProjectResolver struct{ registry *ProjectRegistry }

func NewProjectResolver(registry *ProjectRegistry) *ProjectResolver {
	return &ProjectResolver{registry: registry}
}
func (r *ProjectResolver) Resolve(ctx context.Context, req ProjectResolveRequest) (ProjectResolution, error) {
	if err := operationContext(ctx); err != nil {
		return ProjectResolution{}, err
	}
	if r == nil || r.registry == nil {
		return ProjectResolution{}, ErrUnavailable
	}
	if req.Intent != ProjectResolve && req.Intent != ProjectRead && req.Intent != ProjectCapture && req.Intent != ProjectConsolidate {
		return ProjectResolution{}, ErrInvalidInput
	}
	if req.ProjectID != "" && validateStructuredToken("project ID", req.ProjectID) != nil {
		return ProjectResolution{}, ErrInvalidInput
	}
	s, err := r.registry.snapshot()
	if err != nil {
		return ProjectResolution{}, err
	}
	return r.resolveSnapshot(ctx, req, s)
}

// Roles select exact operator authority and resolve against one complete snapshot.
func (r *ProjectResolver) resolveSnapshot(ctx context.Context, req ProjectResolveRequest, s registrySnapshot) (ProjectResolution, error) {
	if err := operationContext(ctx); err != nil {
		return ProjectResolution{}, err
	}
	write := req.Intent == ProjectCapture || req.Intent == ProjectConsolidate
	// Authorization errors take precedence over diagnostics/revision information.
	targets := append([]string(nil), req.Targets...)
	if len(targets) == 0 {
		if write && req.ProjectID == "" {
			return ProjectResolution{}, ErrInvalidInput
		}
		if req.CWD != "" && !write && req.ProjectID == "" {
			targets = []string{req.CWD}
		} else if req.ProjectID != "" {
			if !projectAuthorized(req.Access, req.ProjectID, write) {
				return ProjectResolution{}, ErrOwnershipDenied
			}
			for _, p := range s.Projects {
				if p.ID == req.ProjectID {
					for _, root := range p.Roots {
						if root.Namespace == LocalProjectNamespace() {
							targets = []string{root.Directory}
							break
						}
					}
				}
			}
		}
	}
	if len(targets) == 0 {
		return ProjectResolution{}, ErrProjectUnresolved
	}
	if len(targets) > 256 {
		return ProjectResolution{}, ErrInvalidInput
	}
	out := ProjectResolution{Revision: s.Revision, resolver: r, digest: s.digest, request: req}
	out.request.Access = cloneAccess(req.Access)
	out.request.Targets = append([]string(nil), req.Targets...)
	if req.ExpectedRevision != nil {
		n := *req.ExpectedRevision
		out.request.ExpectedRevision = &n
	}
	var failure error
	denied := false
	for _, target := range targets {
		project, observations, e := r.resolveTarget(s, target, req, write)
		if errors.Is(e, ErrOwnershipDenied) {
			denied = true
		}
		if e != nil && failure == nil {
			failure = e
		}
		out.Projects = append(out.Projects, project)
		out.observations = append(out.observations, observations...)
	}
	if denied {
		return ProjectResolution{}, ErrOwnershipDenied
	}
	if failure != nil {
		return ProjectResolution{}, failure
	}
	if req.ExpectedRevision != nil && *req.ExpectedRevision != s.Revision {
		return ProjectResolution{}, ErrProjectStale
	}
	return out, nil
}

type rootMatch struct {
	project registryProject
	root    ProjectRoot
	depth   int
}

func pathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// Filesystem identity handles case-insensitive volumes without lowercasing paths.
func rootContains(root, path string) bool {
	if pathWithin(root, path) {
		return true
	}
	rootInfo, valid := mappedDirectoryInfo(root)
	if !valid {
		return false
	}
	for p := path; ; p = filepath.Dir(p) {
		if info, valid := mappedDirectoryInfo(p); valid && os.SameFile(rootInfo, info) {
			return true
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return false
}
func deepestMatches(s registrySnapshot, paths ...string) []rootMatch {
	matches := []rootMatch{}
	depth := -1
	for _, project := range s.Projects {
		for _, root := range project.Roots {
			if root.Namespace != LocalProjectNamespace() {
				continue
			}
			hit := false
			for _, path := range paths {
				if path != "" && rootContains(root.Directory, path) {
					hit = true
				}
			}
			if !hit {
				continue
			}
			d := len(strings.Split(filepath.Clean(root.Directory), string(filepath.Separator)))
			if d > depth {
				depth = d
				matches = nil
			}
			if d == depth {
				matches = append(matches, rootMatch{project, root, d})
			}
		}
	}
	return matches
}
func (r *ProjectResolver) resolveTarget(s registrySnapshot, target string, req ProjectResolveRequest, write bool) (ResolvedProject, []pathObservation, error) {
	if !validProjectPathText(target) {
		return ResolvedProject{}, nil, ErrInvalidInput
	}
	if foreignProjectPath(target) {
		return ResolvedProject{}, nil, ErrUnsupported
	}
	if !filepath.IsAbs(target) {
		return ResolvedProject{}, nil, ErrInvalidInput
	}
	// Do not clean away symlink/.. traversal. Such paths require a fresh explicit target.
	for _, part := range strings.Split(target, string(filepath.Separator)) {
		if part == ".." {
			return ResolvedProject{}, nil, ErrInvalidInput
		}
	}
	target = filepath.Clean(target)
	canonical, obs, pathErr := canonicalTarget(target)
	matches := deepestMatches(s, target)
	realMatches := deepestMatches(s, canonical)
	if len(matches) == 0 {
		matches = realMatches
	} else if len(realMatches) > 0 && matches[0].project.ID != realMatches[0].project.ID {
		matches = append(matches, realMatches...)
	}
	if len(matches) == 0 {
		// Declarations on unregistered worktrees are only hints, never authority.
		if _, e := projectDeclaration(target, "", ""); e != nil {
			return ResolvedProject{}, nil, e
		}
		return ResolvedProject{}, nil, ErrProjectUnresolved
	}
	for _, m := range matches {
		if !projectAuthorized(req.Access, m.project.ID, write) {
			return ResolvedProject{}, nil, ErrOwnershipDenied
		}
	}
	selected := matches[0]
	if !rootCurrent(selected.root) {
		return ResolvedProject{}, nil, ErrProjectStale
	}
	for _, m := range matches {
		if m.project.ID != selected.project.ID {
			return ResolvedProject{}, nil, ErrProjectAmbiguous
		}
	}
	if !rootCurrent(selected.root) {
		return ResolvedProject{}, nil, ErrProjectStale
	}
	if pathErr != nil {
		return ResolvedProject{}, nil, ErrProjectStale
	}
	// Lexical and real ownership must agree; an escaping link cannot borrow a parent.
	real := deepestMatches(s, canonical)
	if len(real) == 0 || real[0].project.ID != selected.project.ID || !rootContains(selected.root.Directory, canonical) {
		return ResolvedProject{}, nil, ErrProjectAmbiguous
	}
	if req.ProjectID != "" && req.ProjectID != selected.project.ID {
		return ResolvedProject{}, nil, ErrConflict
	}
	declarationObs, e := projectDeclaration(target, selected.project.ID, selected.root.Directory)
	if e != nil {
		return ResolvedProject{}, nil, e
	}
	obs = append(obs, declarationObs...)
	return ResolvedProject{selected.project.ID, selected.root, selected.project.PipelineRoot, selected.project.MemoryRoot, canonical}, obs, nil
}

// Existing symlink ancestors/leaf are resolved. Only the final component may be
// absent: a proposed file must have a real verifiable parent directory.
func canonicalTarget(path string) (string, []pathObservation, error) {
	obs := []pathObservation{}
	for p := path; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e != nil && (!os.IsNotExist(e) || p != path) {
			return "", obs, ErrProjectStale
		}
		obs = append(obs, pathObservation{p, info})
		if filepath.Dir(p) == p {
			break
		}
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		if _, e := os.Lstat(path); !os.IsNotExist(e) {
			return "", obs, ErrProjectStale
		}
		parent, e := filepath.EvalSymlinks(filepath.Dir(path))
		if e != nil {
			return "", obs, ErrProjectStale
		}
		info, e := os.Stat(parent)
		if e != nil || !info.IsDir() {
			return "", obs, ErrProjectStale
		}
		real = filepath.Join(parent, filepath.Base(path))
	}
	// Also pin the canonical chain, not just the symlink entry.
	for p := real; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e == nil {
			obs = append(obs, pathObservation{p, info})
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return real, obs, nil
}

// Revalidate checks current authority and every observed path before a confirmed
// action. A resolution is an explanation, not a reusable permission token.
func (p ProjectResolution) Revalidate(ctx context.Context, current Access) error {
	if p.resolver == nil {
		return ErrProjectStale
	}
	req := p.request
	req.Access = current
	req.ExpectedRevision = &p.Revision
	now, err := p.resolver.Resolve(ctx, req)
	if err != nil {
		return err
	}
	if now.digest != p.digest || !reflect.DeepEqual(now.Projects, p.Projects) {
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
	return nil
}

// PipelineDirectory verifies the pinned data root independently of matchedRoot.
// A stale data root never falls back to the current worktree.
func (p ProjectResolution) PipelineDirectory() (string, error) {
	if len(p.Projects) != 1 {
		return "", ErrProjectAmbiguous
	}
	root := p.Projects[0].PipelineRoot
	if !rootCurrent(root) {
		return "", ErrProjectStale
	}
	return root.Directory, nil
}
