package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/config"
	"github.com/AllenMuu/skill-manager/internal/memory"
	"github.com/AllenMuu/skill-manager/internal/memorypipeline"
	"github.com/AllenMuu/skill-manager/internal/memoryprovider"
	"github.com/AllenMuu/skill-manager/internal/role"
	"github.com/AllenMuu/skill-manager/internal/taskcontext"
	"github.com/spf13/cobra"
)

func newRolesCommand(rootOptions *rootOptions) *cobra.Command {
	var asJSON bool
	command := &cobra.Command{Use: "roles", Short: "Inspect agent-neutral workflow role contracts"}
	command.Flags().BoolVar(&asJSON, "json", false, "write machine-readable JSON")
	command.RunE = func(cmd *cobra.Command, _ []string) error {
		contracts := role.Builtins()
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(contracts)
		}
		for _, contract := range contracts {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\tinputs: %v\toutputs: %v\tfilesystem: %s\tshell: %s\n", contract.ID, contract.Inputs, contract.Outputs, contract.Permissions.Filesystem, contract.Permissions.Shell); err != nil {
				return err
			}
		}
		return nil
	}
	command.AddCommand(newRoleBindCommand())
	command.AddCommand(newRoleContextCommand(rootOptions))
	return command
}

func newRoleContextCommand(rootOptions *rootOptions) *cobra.Command {
	var project, library, target, roleID, registryPath string
	var selectedSkills []string
	var disableMemoryPipeline bool
	command := &cobra.Command{Use: "context <task-id>", Short: "Assemble a role's canonical task inputs for an external agent", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		contract, ok := role.For(role.ID(roleID))
		if !ok {
			return fmt.Errorf("unknown role %q", roleID)
		}
		binding, err := role.Bind(adapter.Target(target), contract)
		if err != nil {
			return err
		}
		options := taskcontext.Options{Project: project, TaskID: args[0], Library: library, Contract: contract, Agent: target, SelectedSkills: selectedSkills}
		loaded, err := config.Load(rootOptions.configPath)
		if err != nil {
			return fmt.Errorf("invalid Memory configuration")
		}
		structured := loaded.Memory != nil && loaded.Memory.Provider == memory.StructuredLocalProviderID
		effective := *rootOptions
		if effective.configPath == "" {
			effective.configPath, err = config.DefaultPath()
			if err != nil {
				return err
			}
		}
		explicitRegistry := cmd.Flags().Changed("memory-registry")
		if explicitRegistry && registryPath == "" {
			return memory.ErrInvalidInput
		}
		selectedRegistry := registryPath
		if !explicitRegistry {
			selectedRegistry = effective.configPath + ".projects.json"
		}
		var gateway *memory.Gateway
		var owner memory.Owner
		var resolution memory.RoleProjectResolution
		if disableMemoryPipeline {
			if structured {
				gateway, owner, err = configuredGateway(&effective, memoryOwnerOptions{project: project, registry: selectedRegistry}, false)
				if err != nil {
					return err
				}
			}
		} else {
			req := memory.RoleProjectRequest{Directory: project, RegistryPath: selectedRegistry, ExplicitRegistry: explicitRegistry, RequireMemory: structured}
			if structured && loaded.Memory.Configuration.Kind == "file" {
				req.CanonicalRoots = []string{loaded.Memory.Configuration.Name}
			}
			resolution, err = memory.ResolveRoleProject(cmd.Context(), req)
			if err != nil {
				return memory.SafeError(err)
			}
			owner, _ = resolution.Owner()
			if err = resolution.Revalidate(cmd.Context()); err != nil {
				return err
			}
			if structured {
				if !containsMemoryScope(loaded.Memory.Scopes, memory.ScopeProject) {
					return memory.ErrUnsupported
				}
				provider, openErr := memoryprovider.Open(*loaded.Memory)
				if openErr != nil && !errors.Is(openErr, memory.ErrUnavailable) {
					return memory.SafeError(openErr)
				}
				if openErr != nil {
					provider = nil
				}
				gateway, err = memory.NewGateway(provider, memory.Access{ReadOwners: []memory.Owner{owner}, ProjectCheck: func(bool) error {
					return resolution.Revalidate(cmd.Context())
				}}, loaded.Memory.Retrieval)
				if err != nil {
					return err
				}
			}
			if dataRoot := resolution.PipelineDirectory(); dataRoot != "" {
				if err = resolution.Revalidate(cmd.Context()); err != nil {
					return err
				}
				pipelineStore, pipelineErr := memorypipeline.OpenProjectStoreReadOnly(dataRoot)
				if pipelineErr == nil {
					defer pipelineStore.Close()
					pipelineStore.SetProjectBoundary(func() error { return resolution.Revalidate(cmd.Context()) })
					resolver, resolverErr := memorypipeline.NewResolver(owner.ProjectID, pipelineStore, gateway, nil)
					if resolverErr != nil {
						return resolverErr
					}
					options.MemoryPipeline = resolver
					options.MemoryPipelineOwner = owner
				} else if !errors.Is(pipelineErr, memorypipeline.ErrPipelineNotInitialized) {
					return pipelineErr
				}
			}
		}
		if options.MemoryPipeline == nil && gateway != nil {
			options.MemoryGateway = gateway
			options.MemoryOwner = owner
		}
		if !disableMemoryPipeline {
			if err = resolution.Revalidate(cmd.Context()); err != nil {
				return err
			}
		}
		bundle, err := taskcontext.ResolveWithOptions(options)

		if err != nil {
			return err
		}
		// A provider diagnostic must not turn a changed project boundary into a
		// successful task-only handoff while the context was being read.
		if !disableMemoryPipeline {
			if err = resolution.Revalidate(cmd.Context()); err != nil {
				return err
			}
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
			Binding role.Binding       `json:"binding"`
			Context taskcontext.Bundle `json:"context"`
		}{Binding: binding, Context: bundle})
	}}
	command.Flags().StringVar(&project, "project", ".", "project root")
	command.Flags().StringVar(&library, "library", "", "local Skill library")
	command.Flags().StringVar(&target, "agent", "", "target agent for the external handoff")
	command.Flags().StringVar(&roleID, "role", "", "canonical role id")
	command.Flags().StringVar(&registryPath, "memory-registry", "", "explicit Memory project registry file")
	command.Flags().StringSliceVar(&selectedSkills, "skill", nil, "explicitly selected Skill identifier (repeatable)")
	command.Flags().BoolVar(&disableMemoryPipeline, "disable-memory-pipeline", false, "omit the local pipeline summary from this handoff")
	_ = command.MarkFlagRequired("agent")
	_ = command.MarkFlagRequired("role")
	return command
}

func newRoleBindCommand() *cobra.Command {
	var target string
	var roleID string
	var asJSON bool
	command := &cobra.Command{Use: "bind", Short: "Check a role contract against an agent adapter", RunE: func(cmd *cobra.Command, _ []string) error {
		contract, ok := role.For(role.ID(roleID))
		if !ok {
			return fmt.Errorf("unknown role %q", roleID)
		}
		binding, err := role.Bind(adapter.Target(target), contract)
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(binding)
		}
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s/%s supported: %t\n", target, roleID, binding.Supported); err != nil {
			return err
		}
		for _, missing := range binding.Missing {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "missing: %s\n", missing); err != nil {
				return err
			}
		}
		for _, warning := range binding.Warnings {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "warning: %s\n", warning); err != nil {
				return err
			}
		}
		return nil
	}}
	command.Flags().StringVar(&target, "agent", "", "target agent")
	command.Flags().StringVar(&roleID, "role", "", "role id")
	command.Flags().BoolVar(&asJSON, "json", false, "write machine-readable JSON")
	_ = command.MarkFlagRequired("agent")
	_ = command.MarkFlagRequired("role")
	return command
}
