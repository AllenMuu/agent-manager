package cli

import (
	"context"
	"encoding/json"
	"github.com/AllenMuu/skill-manager/internal/memorypipeline"
	"os"
	"path/filepath"
	"reflect"

	"github.com/AllenMuu/skill-manager/internal/memory"
	"github.com/spf13/cobra"
)

// The local shell's explicit --project selects trusted operator authority. The
// untrusted target/declaration can only narrow it through the shared resolver.
func (o memoryOwnerOptions) resolveProject(rootOptions *rootOptions, write bool) (memory.ProjectResolution, error) {
	registry, err := projectRegistry(rootOptions, o.registry)
	if err != nil {
		return memory.ProjectResolution{}, err
	}
	var access memory.Access
	var id string
	targets := append([]string(nil), o.targets...)
	if o.project != "" {
		identity, e := registry.Lookup(o.project)
		if e != nil {
			return memory.ProjectResolution{}, memory.SafeError(e)
		}
		id = identity.ID
		owner := memory.Owner{Kind: memory.OwnerProject, ProjectID: id}
		access.ReadOwners = []memory.Owner{owner}
		if write {
			access.WriteOwners = []memory.Owner{owner}
		}
		if len(targets) == 0 {
			path, e := filepath.Abs(o.project)
			if e != nil {
				return memory.ProjectResolution{}, memory.ErrInvalidInput
			}
			targets = []string{path}
		}
	} else {
		if write {
			return memory.ProjectResolution{}, memory.ErrInvalidInput
		}
		access, err = registry.LocalOperatorAccess(false)
		if err != nil {
			return memory.ProjectResolution{}, err
		}
	}
	intent := memory.ProjectRead
	if write {
		intent = memory.ProjectCapture
	}
	cwd, _ := os.Getwd()
	return memory.NewProjectResolver(registry).Resolve(context.Background(), memory.ProjectResolveRequest{Intent: intent, Access: access, ProjectID: id, Targets: targets, CWD: cwd})
}
func newMemoryProjectResolveCommand(rootOptions *rootOptions) *cobra.Command {
	var options memoryOwnerOptions
	var id string
	var revision uint64
	cmd := &cobra.Command{Use: "resolve", Short: "Resolve real targets without creating project or memory state", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		registry, err := projectRegistry(rootOptions, options.registry)
		if err != nil {
			return err
		}
		access, err := registry.LocalOperatorAccess(false)
		if err != nil {
			return err
		}
		var expected *uint64
		if cmd.Flags().Changed("expected-revision") {
			expected = &revision
		}
		cwd, _ := os.Getwd()
		result, err := memory.NewProjectResolver(registry).Resolve(cmd.Context(), memory.ProjectResolveRequest{Intent: memory.ProjectResolve, Access: access, ProjectID: id, Targets: options.targets, CWD: cwd, ExpectedRevision: expected})
		if err != nil {
			return memory.SafeError(err)
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}}
	cmd.Flags().StringArrayVar(&options.targets, "target", nil, "absolute target path (repeatable)")
	cmd.Flags().StringVar(&options.registry, "registry", "", "project registry file")
	cmd.Flags().StringVar(&id, "project-id", "", "explicit identity; cannot override target ownership")
	cmd.Flags().Uint64Var(&revision, "expected-revision", 0, "exact registry revision")
	return cmd
}
func newMemoryProjectAliasCommand(rootOptions *rootOptions) *cobra.Command {
	parent := &cobra.Command{Use: "alias", Short: "Preview and confirm worktree aliases without changing the pipeline root"}
	for _, op := range []string{"add", "remove"} {
		var path, registryPath string
		var yes bool
		cmd := &cobra.Command{Use: op + " <project-id>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			registry, err := projectRegistry(rootOptions, registryPath)
			if err != nil {
				return err
			}
			owner := memory.Owner{Kind: memory.OwnerProject, ProjectID: args[0]}
			access := memory.Access{ReadOwners: []memory.Owner{owner}, WriteOwners: []memory.Owner{owner}}
			absolute, err := filepath.Abs(path)
			if err != nil {
				return memory.ErrInvalidInput
			}
			preview, err := registry.PreviewAlias(cmd.Context(), args[0], absolute, op == "remove", access)
			if err != nil {
				return memory.SafeError(err)
			}
			if err = json.NewEncoder(cmd.OutOrStdout()).Encode(preview.Plan()); err != nil {
				return err
			}
			confirmed, err := confirmMemoryPlan(cmd, yes)
			if err != nil || !confirmed {
				return err
			}
			result, err := registry.CommitMappingWithAccess(cmd.Context(), preview, true, access)
			if err != nil {
				return memory.SafeError(err)
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}}
		cmd.Flags().StringVar(&path, "project", "", "alias directory")
		cmd.Flags().StringVar(&registryPath, "registry", "", "project registry file")
		cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed revision and alias")
		_ = cmd.MarkFlagRequired("project")
		parent.AddCommand(cmd)
	}
	return parent
}
func newMemoryProjectUpgradeCommand(rootOptions *rootOptions) *cobra.Command {
	parent := &cobra.Command{Use: "registry", Short: "Explicit registry schema management"}
	var path string
	var yes bool
	cmd := &cobra.Command{Use: "upgrade", Args: cobra.NoArgs, Short: "Preview, back up and confirm v1 to v2 without changing IDs or data roots", RunE: func(cmd *cobra.Command, _ []string) error {
		registry, err := projectRegistry(rootOptions, path)
		if err != nil {
			return err
		}
		preview, err := registry.PreviewUpgrade(cmd.Context())
		if err != nil {
			return memory.SafeError(err)
		}
		if err = json.NewEncoder(cmd.OutOrStdout()).Encode(preview.Plan()); err != nil {
			return err
		}
		confirmed, err := confirmMemoryPlan(cmd, yes)
		if err != nil || !confirmed {
			return err
		}
		_, err = registry.CommitMapping(cmd.Context(), preview, true)
		return memory.SafeError(err)
	}}
	cmd.Flags().StringVar(&path, "registry", "", "project registry file")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed upgrade and backup")
	parent.AddCommand(cmd)
	return parent
}

func newMemoryProjectPipelineCommand(rootOptions *rootOptions) *cobra.Command {
	parent := &cobra.Command{Use: "pipeline", Short: "Explicit repair of the pinned data root after a physical move"}
	var path, registryPath string
	var yes bool
	cmd := &cobra.Command{Use: "rebind <project-id>", Args: cobra.ExactArgs(1), Short: "Preview existing DB and pending proposals; bind only the physically moved original directory", RunE: func(cmd *cobra.Command, args []string) error {
		registry, err := projectRegistry(rootOptions, registryPath)
		if err != nil {
			return err
		}
		access := memory.Access{ReadOwners: []memory.Owner{{Kind: memory.OwnerProject, ProjectID: args[0]}}, WriteOwners: []memory.Owner{{Kind: memory.OwnerProject, ProjectID: args[0]}}}
		preview, err := registry.PreviewPipelineRebind(cmd.Context(), args[0], path, access)
		if err != nil {
			return memory.SafeError(err)
		}
		evidence, err := memorypipeline.InspectPipelineRelocation(cmd.Context(), preview.Plan().Directory, args[0])
		if err != nil {
			return err
		}
		if err = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"mapping": preview.Plan(), "existingPipeline": evidence}); err != nil {
			return err
		}
		confirmed, err := confirmMemoryPlan(cmd, yes)
		if err != nil || !confirmed {
			return err
		}
		current, err := memorypipeline.InspectPipelineRelocation(cmd.Context(), preview.Plan().Directory, args[0])
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(evidence, current) {
			return memory.ErrProjectStale
		}
		_, err = registry.CommitMappingWithAccess(cmd.Context(), preview, true, access)
		return memory.SafeError(err)
	}}
	cmd.Flags().StringVar(&path, "project", "", "registered relocated root containing the original database")
	cmd.Flags().StringVar(&registryPath, "registry", "", "project registry file")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm displayed data root, database digest and pending proposal IDs")
	_ = cmd.MarkFlagRequired("project")
	parent.AddCommand(cmd)
	return parent
}
