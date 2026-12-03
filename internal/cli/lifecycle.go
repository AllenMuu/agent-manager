package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/catalog"
	"github.com/AllenMuu/skill-manager/internal/config"
	"github.com/AllenMuu/skill-manager/internal/diagnostic"
	"github.com/AllenMuu/skill-manager/internal/initcmd"
	"github.com/AllenMuu/skill-manager/internal/installation"
	"github.com/AllenMuu/skill-manager/internal/lifecycle"
	"github.com/AllenMuu/skill-manager/internal/operation"
	"github.com/AllenMuu/skill-manager/internal/search"
	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{Use: "init", Short: "Install the minimal global Operator skill", RunE: func(cmd *cobra.Command, _ []string) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		journal := operation.GlobalJournal(home).Path
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		var previewErr error
		svc := initcmd.New(home, journal, confirmer(cmd, &yes, &previewErr), initcmd.VerifyCLI(exe))
		_, err = svc.Initialize()
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	return cmd
}

func newProjectCommands(options *rootOptions) []*cobra.Command {
	return []*cobra.Command{newSelectCommand(options), newInstallCommand(options), newAddCommand(options), newListCommand(options), newRemoveCommand(options), newAdoptCommand(options), newForkCommand(options), newDoctorCommand(options), newReconcileCommand(options), newUndoCommand(options), newDeleteCommand(options)}
}
func newSelectCommand(options *rootOptions) *cobra.Command {
	var project string
	cmd := &cobra.Command{Use: "select", Short: "Interactively select skills to activate", RunE: func(cmd *cobra.Command, _ []string) error {
		settings, err := config.Load(options.configPath)
		if err != nil {
			return err
		}
		lib := settings.LibraryPath
		skills, _, err := catalog.Discover(lib)
		if err != nil {
			return err
		}
		in := bufio.NewScanner(cmd.InOrStdin())
		if _, err := fmt.Fprint(cmd.OutOrStdout(), "Search query: "); err != nil {
			return err
		}
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return err
			}
			return fmt.Errorf("selection cancelled")
		}
		matches := search.Match(in.Text(), skills)
		for _, skill := range matches {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", skill.Identifier, skill.Description); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprint(cmd.OutOrStdout(), "Skills (comma-separated): "); err != nil {
			return err
		}
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return err
			}
			return fmt.Errorf("selection cancelled")
		}
		ids := strings.Split(in.Text(), ",")
		if _, err := fmt.Fprint(cmd.OutOrStdout(), "Targets (comma-separated): "); err != nil {
			return err
		}
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return err
			}
			return fmt.Errorf("selection cancelled")
		}
		targets, err := parseTargets(strings.Split(in.Text(), ","))
		if err != nil {
			return err
		}
		selectedIDs := make([]string, 0, len(ids))
		for _, id := range ids {
			found := false
			for _, candidate := range matches {
				if candidate.Identifier == strings.TrimSpace(id) {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("selected skill %q was not found", id)
			}
			selectedIDs = append(selectedIDs, strings.TrimSpace(id))
		}
		service := newInstallationService(lib, adapter.MaterializationMode(settings.SyncMode))
		preview, err := service.Preview("cli", installation.Request{Project: project, SkillIDs: selectedIDs, Targets: targets})
		if _, writeErr := fmt.Fprint(cmd.OutOrStdout(), preview.Plan.String()); writeErr != nil {
			return writeErr
		}
		if err != nil {
			return err
		}
		if _, err := fmt.Fprint(cmd.OutOrStdout(), "Confirm [y/N]: "); err != nil {
			return err
		}
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return err
			}
			return fmt.Errorf("selection cancelled")
		}
		if strings.ToLower(strings.TrimSpace(in.Text())) != "y" {
			return lifecycle.ErrNotConfirmed
		}
		result, err := service.Apply("cli", preview.ID)
		if err != nil {
			return err
		}
		if result.Stale {
			return lifecycle.ErrPlanChanged
		}
		return nil
	}}
	projectFlag(cmd, &project)
	return cmd
}
func projectFlag(cmd *cobra.Command, project *string) {
	cmd.Flags().StringVarP(project, "project", "p", ".", "project root")
}
func library(options *rootOptions) (string, error) {
	c, err := config.Load(options.configPath)
	if err != nil {
		return "", err
	}
	return c.LibraryPath, nil
}
func journal(project string) *operation.Journal {
	return operation.ProjectJournal(project)
}
func confirmer(cmd *cobra.Command, yes *bool, outputErr *error) func(operation.Plan) bool {
	return func(p operation.Plan) bool {
		_, err := fmt.Fprint(cmd.OutOrStdout(), p.String())
		if err != nil {
			*outputErr = err
			return false
		}
		return *yes
	}
}
func parseTargets(values []string) ([]adapter.Target, error) {
	out := make([]adapter.Target, len(values))
	for i, v := range values {
		target := adapter.Target(v)
		if _, ok := adapter.For(target); !ok {
			return nil, fmt.Errorf("unsupported target %q", v)
		}
		out[i] = target
	}
	return out, nil
}
func newAddCommand(options *rootOptions) *cobra.Command {
	var project string
	var targets []string
	var versions []string
	var allDetected bool
	var yes bool
	var conflict string
	var force bool
	cmd := &cobra.Command{Use: "add <skill>", Short: "Activate a library skill for selected target agents", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if len(targets) == 0 && !allDetected {
			return fmt.Errorf("at least one --target is required (or use --all-detected)")
		}
		if allDetected {
			targets = detectedTargets(project)
		}
		if len(targets) == 0 {
			return fmt.Errorf("no target agents detected")
		}
		if conflict != "" && conflict != string(lifecycle.ConflictReplace) {
			return fmt.Errorf("unknown conflict strategy %q (available: replace)", conflict)
		}
		if conflict != "" && !force {
			return fmt.Errorf("conflict strategy %q requires --force confirmation", conflict)
		}
		selectedVersions, err := parseSkillVersionOverrides(versions)
		if err != nil {
			return err
		}
		opts := lifecycle.Options{Conflict: lifecycle.ConflictStrategy(conflict), Force: force}
		settings, err := config.Load(options.configPath)
		if err != nil {
			return err
		}
		lib := settings.LibraryPath
		ts, err := parseTargets(targets)
		if err != nil {
			return err
		}
		service := newInstallationService(lib, adapter.MaterializationMode(settings.SyncMode))
		preview, err := service.Preview("cli", installation.Request{Project: project, SkillIDs: args, Versions: selectedVersions, Targets: ts, Options: opts})
		if _, writeErr := fmt.Fprint(cmd.OutOrStdout(), preview.Plan.String()); writeErr != nil {
			return writeErr
		}
		if err != nil {
			return err
		}
		if !yes {
			return lifecycle.ErrNotConfirmed
		}
		result, err := service.Apply("cli", preview.ID)
		if err != nil {
			return err
		}
		if result.Stale {
			return lifecycle.ErrPlanChanged
		}
		return nil
	}}
	projectFlag(cmd, &project)
	cmd.Flags().StringSliceVar(&targets, "target", nil, "target agent (claude-code, codex, or pi)")
	cmd.Flags().StringArrayVar(&versions, "version", nil, "select a Skill version as <skill-id>=<version-or-key>; repeat as needed")
	cmd.Flags().BoolVar(&allDetected, "all-detected", false, "activate for every detected supported target agent")
	cmd.Flags().StringVar(&conflict, "conflict", "", "conflict strategy for existing destination paths (replace)")
	cmd.Flags().BoolVar(&force, "force", false, "supply force confirmation for the selected conflict strategy")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	return cmd
}
func detectedTargets(project string) []string {
	var targets []string
	for _, a := range adapter.Supported() {
		root := filepath.Dir(a.ProjectSkillPath(project, "placeholder"))
		if _, err := os.Stat(root); err == nil {
			targets = append(targets, string(a.Target()))
		}
	}
	return targets
}

func detectedGlobalTargets(home string) []string {
	var targets []string
	for _, a := range adapter.Supported() {
		agent, ok := adapter.ForAgent(a.Target())
		if !ok {
			continue
		}
		root := filepath.Dir(agent.GlobalSkillPath(home, "placeholder"))
		if _, err := os.Stat(root); err == nil {
			targets = append(targets, string(a.Target()))
		}
	}
	return targets
}
func newListCommand(options *rootOptions) *cobra.Command {
	var project string
	var asJSON, global bool
	cmd := &cobra.Command{Use: "list", Short: "List project skills", RunE: func(cmd *cobra.Command, _ []string) error {
		if global && cmd.Flags().Changed("project") {
			return fmt.Errorf("--global cannot be combined with --project")
		}
		if global {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			project = home
		}
		lib, err := library(options)
		if err != nil {
			return err
		}
		opJournal := journal(project)
		if global {
			opJournal = operation.GlobalJournal(project)
		}
		service := newLifecycleService(lib, opJournal, nil)
		var items []lifecycle.Item
		if global {
			items, err = service.ListGlobal(project)
		} else {
			items, err = service.List(project)
		}
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(items)
		}
		for _, i := range items {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", i.Target, i.Identifier, i.Status); err != nil {
				return err
			}
		}
		return nil
	}}
	projectFlag(cmd, &project)
	cmd.Flags().BoolVar(&global, "global", false, "list global agent Skill directories")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write machine-readable JSON")
	return cmd
}
func newRemoveCommand(options *rootOptions) *cobra.Command {
	var project, target string
	var yes, global bool
	cmd := &cobra.Command{Use: "remove <skill>", Short: "Remove a managed Skill link", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if global && cmd.Flags().Changed("project") {
			return fmt.Errorf("--global cannot be combined with --project")
		}
		if global {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			project = home
		}
		lib, err := library(options)
		if err != nil {
			return err
		}
		var previewErr error
		opJournal := journal(project)
		if global {
			opJournal = operation.GlobalJournal(project)
		}
		service := newLifecycleService(lib, opJournal, confirmer(cmd, &yes, &previewErr))
		if global {
			_, err = service.RemoveGlobal(project, adapter.Target(target), args[0])
		} else {
			_, err = service.Remove(project, adapter.Target(target), args[0])
		}
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	projectFlag(cmd, &project)
	cmd.Flags().BoolVar(&global, "global", false, "remove a global agent Skill link")
	cmd.Flags().StringVar(&target, "target", "", "target agent")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	_ = cmd.MarkFlagRequired("target")
	return cmd
}
func newAdoptCommand(options *rootOptions) *cobra.Command {
	var project, target string
	var yes bool
	cmd := &cobra.Command{Use: "adopt <skill>", Short: "Adopt an eligible project skill into the library", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		lib, err := library(options)
		if err != nil {
			return err
		}
		var previewErr error
		_, err = newLifecycleService(lib, journal(project), confirmer(cmd, &yes, &previewErr)).Adopt(project, adapter.Target(target), args[0])
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	projectFlag(cmd, &project)
	cmd.Flags().StringVar(&target, "target", "", "target agent")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	_ = cmd.MarkFlagRequired("target")
	return cmd
}
func newForkCommand(options *rootOptions) *cobra.Command {
	var project, target string
	var yes bool
	cmd := &cobra.Command{Use: "fork <skill>", Short: "Fork a managed link into an independent project skill", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		lib, err := library(options)
		if err != nil {
			return err
		}
		var previewErr error
		_, err = newLifecycleService(lib, journal(project), confirmer(cmd, &yes, &previewErr)).Fork(project, adapter.Target(target), args[0])
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	projectFlag(cmd, &project)
	cmd.Flags().StringVar(&target, "target", "", "target agent")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	_ = cmd.MarkFlagRequired("target")
	return cmd
}
func newDoctorCommand(options *rootOptions) *cobra.Command {
	var project, cleanup string
	var updateGitignore, yes, global, asJSON bool
	cmd := &cobra.Command{Use: "doctor", Short: "Diagnose catalog and scoped Skill activation", RunE: func(cmd *cobra.Command, _ []string) error {
		if global && cmd.Flags().Changed("project") {
			return fmt.Errorf("--global cannot be combined with --project")
		}
		if global && updateGitignore {
			return fmt.Errorf("--update-gitignore requires project scope")
		}
		if cleanup != "" && (asJSON || updateGitignore) {
			return fmt.Errorf("--cleanup cannot be combined with --json or --update-gitignore")
		}
		scope := diagnostic.ProjectScope
		if global {
			var err error
			project, err = os.UserHomeDir()
			if err != nil {
				return err
			}
			scope = diagnostic.GlobalScope
		}
		lib, err := library(options)
		if err != nil {
			return err
		}
		j := journal(project)
		if global {
			j = operation.GlobalJournal(project)
		}
		if cleanup != "" {
			preview, err := diagnostic.PreviewCleanup(lib, project, scope, j, cleanup)
			if err != nil {
				return err
			}
			var outputErr error
			confirmed := confirmer(cmd, &yes, &outputErr)(preview.Plan)
			if outputErr != nil {
				return outputErr
			}
			service := newLifecycleService(lib, j, nil)
			_, err = diagnostic.ApplyCleanup(lib, project, scope, j, preview, confirmed, service.BatchStore)
			return err
		}
		findings, err := diagnostic.ScanScope(lib, project, scope, j)
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(findings)
		}
		for _, f := range findings {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s [%s %s]: %s\n", f.Path, scope, f.Management, f.Message); err != nil {
				return err
			}
		}
		if updateGitignore {
			var paths []string
			for _, f := range findings {
				if f.Code == "doctor.git_managed_link_status" && f.Args["status"] == "would be tracked" {
					paths = append(paths, f.Path)
				}
			}
			if len(paths) > 0 {
				var previewErr error
				_, err = diagnostic.AddGitignore(project, paths, confirmer(cmd, &yes, &previewErr), j)
				if previewErr != nil {
					return previewErr
				}
				return err
			}
		}
		return nil
	}}
	projectFlag(cmd, &project)
	cmd.Flags().BoolVar(&global, "global", false, "diagnose Global Skill activations")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write diagnostic evidence as JSON")
	cmd.Flags().StringVar(&cleanup, "cleanup", "", "preview one exact managed target for guarded removal")
	cmd.Flags().BoolVar(&updateGitignore, "update-gitignore", false, "add exact managed links to .gitignore after confirmation")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	return cmd
}
func newReconcileCommand(options *rootOptions) *cobra.Command {
	var project string
	var yes bool
	cmd := &cobra.Command{Use: "reconcile", Short: "Repair orphaned managed links", RunE: func(cmd *cobra.Command, _ []string) error {
		lib, err := library(options)
		if err != nil {
			return err
		}
		var previewErr error
		_, err = diagnostic.Reconcile(lib, project, journal(project), confirmer(cmd, &yes, &previewErr))
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	projectFlag(cmd, &project)
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	return cmd
}
func newUndoCommand(options *rootOptions) *cobra.Command {
	var project string
	var global bool
	var yes bool
	cmd := &cobra.Command{Use: "undo", Short: "Undo the latest operation", RunE: func(cmd *cobra.Command, _ []string) error {
		if global && cmd.Flags().Changed("project") {
			return fmt.Errorf("--global cannot be combined with --project")
		}
		if global {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			project = home
		}
		var previewErr error
		opJournal := journal(project)
		if global {
			opJournal = operation.GlobalJournal(project)
		}
		err := newLifecycleService("", opJournal, confirmer(cmd, &yes, &previewErr)).Undo()
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	projectFlag(cmd, &project)
	cmd.Flags().BoolVar(&global, "global", false, "undo the latest global Skill operation")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	return cmd
}

func newLifecycleService(libraryPath string, journal *operation.Journal, confirm lifecycle.ConfirmFunc) *lifecycle.Service {
	service := lifecycle.New(libraryPath, journal, confirm)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		service.BatchStore = operation.NewBatchStore(filepath.Join(home, ".agent-manager", "skill-sync", "batches"))
	}
	return service
}
func newDeleteCommand(options *rootOptions) *cobra.Command {
	var force, yes bool
	cmd := &cobra.Command{Use: "delete <skill>", Short: "Delete an eligible library skill", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		lib, err := library(options)
		if err != nil {
			return err
		}
		var previewErr error
		_, err = diagnostic.DeleteLibrarySkill(lib, args[0], force, confirmer(cmd, &yes, &previewErr), journal("."))
		if previewErr != nil {
			return previewErr
		}
		return err
	}}
	cmd.Flags().BoolVar(&force, "force", false, "allow library deletion")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the displayed plan")
	return cmd
}
