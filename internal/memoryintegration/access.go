package memoryintegration

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/AllenMuu/skill-manager/internal/memory"
	"github.com/AllenMuu/skill-manager/internal/memoryprovider"
	"io"
	"os"
	"strings"
)

// AccessConfig is trusted operator configuration. ClientInfo and tool arguments
// cannot broaden its exact owner, writer authority or provider selection.
type AccessConfig struct {
	SessionConfig
	Registry         string                `json:"registry,omitempty"`
	ProjectDirectory string                `json:"projectDirectory,omitempty"`
	Provider         memory.ProviderConfig `json:"provider"`
}

func LoadAccess(path string) (AccessConfig, error) {
	data, err := readRegular(path, 64*1024)
	if err != nil {
		return AccessConfig{}, err
	}
	var c AccessConfig
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if memory.ValidateCanonicalJSON(data) != nil || d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return c, memory.ErrInvalidInput
	}
	if c.Agent != "codex" && c.Agent != "pi" || c.Owner.Kind != memory.OwnerProject || memory.ValidateOwner(c.Owner) != nil || c.Provider.Validate() != nil {
		return c, memory.ErrInvalidInput
	}
	hasProject := false
	for _, scope := range c.Provider.Scopes {
		if scope == memory.ScopeProject {
			hasProject = true
		}
	}
	if !hasProject {
		return c, memory.ErrUnsupported
	}
	if c.Registry != "" {
		registry, err := memory.OpenProjectRegistry(c.Registry)
		if err != nil {
			return c, memory.SafeError(err)
		}
		resolver := memory.NewProjectResolver(registry)
		access := memory.Access{ReadOwners: []memory.Owner{c.Owner}}
		if c.AllowWeakWrites {
			access.WriteOwners = []memory.Owner{c.Owner}
		}
		initialTargets := []string(nil)
		if c.ProjectDirectory != "" {
			initialTargets = []string{c.ProjectDirectory}
		}
		initial, err := resolver.Resolve(context.Background(), memory.ProjectResolveRequest{Intent: memory.ProjectRead, Access: access, ProjectID: c.Owner.ProjectID, Targets: initialTargets})
		if err != nil {
			return c, memory.SafeError(err)
		}
		c.ResolveTargets = func(ctx context.Context, targets []string, write bool) (memory.ProjectResolution, error) {
			if len(targets) == 0 {
				targets = initialTargets
			}
			intent := memory.ProjectRead
			if write {
				intent = memory.ProjectCapture
			}
			return resolver.Resolve(ctx, memory.ProjectResolveRequest{Intent: intent, Access: access, ProjectID: c.Owner.ProjectID, Targets: targets, ExpectedRevision: &initial.Revision})
		}
		c.CheckTargets = func(ctx context.Context, targets []string, write bool) error {
			_, err := c.ResolveTargets(ctx, targets, write)
			return err
		}

	} else if c.ProjectDirectory != "" {
		return c, memory.ErrInvalidInput
	}
	return c, nil
}
func (c AccessConfig) Gateway() (*memory.Gateway, error) {
	if c.CheckTargets != nil {
		if err := c.CheckTargets(context.Background(), nil, false); err != nil {
			return nil, err
		}
	}
	provider, err := memoryprovider.OpenWithSecrets(c.Provider, fileSecrets{})
	if err != nil {
		return nil, memory.SafeError(err)
	}
	access := memory.Access{ReadOwners: []memory.Owner{c.Owner}, AllowWeakWrites: c.AllowWeakWrites}
	if c.AllowWeakWrites {
		access.WriteOwners = []memory.Owner{c.Owner}
	}
	if c.CheckTargets != nil {
		access.ProjectCheck = func(write bool) error { return c.CheckTargets(context.Background(), nil, write) }
	}
	return memory.NewGateway(provider, access, c.Provider.Retrieval)
}

// File credentials are read inside the transport process, never inserted in
// native agent environments or access snippets. No raw resolver errors escape.
type fileSecrets struct{}

func (fileSecrets) Resolve(ctx context.Context, ref memory.ConfigReference) (string, error) {
	if ctx == nil || ctx.Err() != nil {
		return "", memory.ErrCanceled
	}
	if ref.Kind != "file" {
		return "", memory.ErrUnsupported
	}
	data, err := readRegular(ref.Name, 8192)
	if err != nil {
		return "", memory.ErrAuthentication
	}
	if ctx.Err() != nil {
		return "", memory.ErrCanceled
	}
	value := strings.TrimSuffix(string(data), "\n")
	if value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return "", memory.ErrAuthentication
	}
	return value, nil
}
func readRegular(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, memory.ErrInvalidInput
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, memory.ErrInvalidInput
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) {
		return nil, memory.ErrInvalidInput
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, memory.ErrInvalidInput
	}
	return data, nil
}
