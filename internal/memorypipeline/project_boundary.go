package memorypipeline

import (
	"context"
	"os"

	"github.com/AllenMuu/skill-manager/internal/memory"
)

// BindProjectResolver is a trusted host operation. Evidence CWD is verified by
// the same complete boundary index as recall; it never grants access itself.
func evidenceProjectCheck(resolver *memory.ProjectResolver, access memory.Access, id string) func(string) error {
	owner := memory.Owner{Kind: memory.OwnerProject, ProjectID: id}
	fixed := memory.Access{}
	for _, allowed := range access.ReadOwners {
		if allowed == owner {
			fixed.ReadOwners = append(fixed.ReadOwners, owner)
		}
	}
	initial, initialErr := resolver.Resolve(context.Background(), memory.ProjectResolveRequest{Intent: memory.ProjectRead, Access: fixed, ProjectID: id})
	return func(path string) error {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return ErrEvidenceNotFound
		}
		if initialErr != nil {
			return initialErr
		}
		_, err := resolver.Resolve(context.Background(), memory.ProjectResolveRequest{Intent: memory.ProjectRead, Access: fixed, ProjectID: id, Targets: []string{path}, ExpectedRevision: &initial.Revision})
		return err
	}
}
func (p *NativeSessionProvider) BindProjectResolver(resolver *memory.ProjectResolver, access memory.Access) {
	p.projectCheck = evidenceProjectCheck(resolver, access, p.projectID)
}
func (p *AgentManagerRunProvider) BindProjectResolver(resolver *memory.ProjectResolver, access memory.Access) {
	p.projectCheck = evidenceProjectCheck(resolver, access, p.projectID)
}
