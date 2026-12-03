package diagnostic

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/operation"
	"github.com/AllenMuu/skill-manager/internal/resource"
)

type Scope string

const (
	ProjectScope Scope = "project"
	GlobalScope  Scope = "global"
)

// ScanScope is the common CLI/Web diagnostic entry point. Global scans never
// inspect project Git or memory state.
func ScanScope(library, root string, scope Scope, journal *operation.Journal) ([]Finding, error) {
	if scope == ProjectScope {
		return Scan(library, root, journal)
	}
	if scope != GlobalScope {
		return nil, fmt.Errorf("unsupported diagnostic scope %q", scope)
	}
	if journal == nil {
		journal = operation.GlobalJournal(root)
	}
	findings, _, err := scanActivations(library, root, scope, journal)
	return findings, err
}

func scopePlacement(root, path string, scope Scope) (adapter.Target, string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", "", operation.ErrUnsafePath
	}
	for _, a := range adapter.Supported() {
		agent, ok := adapter.ForAgent(a.Target())
		if !ok {
			continue
		}
		id := filepath.Base(path)
		expected := agent.ProjectSkillPath(root, id)
		if scope == GlobalScope {
			expected = agent.GlobalSkillPath(root, id)
		}
		if path != expected {
			continue
		}
		var err error
		if scope == GlobalScope {
			err = adapter.ValidateGlobalResourcePlacement(a.Target(), root, path, resource.Skill, id)
		} else {
			err = adapter.ValidateProjectPlacement(a.Target(), root, path, id)
		}
		return a.Target(), id, err
	}
	return "", "", operation.ErrUnsafePath
}

func scanActivations(library, root string, scope Scope, journal *operation.Journal) ([]Finding, []string, error) {
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}
	library, err = filepath.Abs(library)
	if err != nil {
		return nil, nil, err
	}
	records, err := journal.LatestTargets()
	if err != nil {
		return nil, nil, err
	}
	evidence := map[string]operation.TargetEvidence{}
	for _, record := range records {
		// Non-activation journal paths (e.g. .gitignore) are not scan targets.
		if _, _, err := scopePlacement(root, record.Snapshot.Path, scope); err != nil {
			continue
		}
		evidence[record.Snapshot.Path] = record
	}
	paths := map[string]bool{}
	for _, a := range adapter.Supported() {
		agent, ok := adapter.ForAgent(a.Target())
		if !ok {
			continue
		}
		path := agent.ProjectSkillPath(root, "placeholder")
		if scope == GlobalScope {
			path = agent.GlobalSkillPath(root, "placeholder")
		}
		if _, _, err := scopePlacement(root, path, scope); err != nil {
			return nil, nil, err
		}
		entries, err := os.ReadDir(filepath.Dir(path))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range entries {
			paths[filepath.Join(filepath.Dir(path), entry.Name())] = true
		}
	}
	for path := range evidence {
		paths[path] = true
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	var findings []Finding
	var managedPaths []string
	handler := resource.NewSkillHandler()
	for _, path := range ordered {
		target, id, err := scopePlacement(root, path, scope)
		if err != nil {
			return nil, nil, err
		}
		record, recorded := evidence[path]
		f := Finding{Path: path, Scope: scope, Target: string(target), Management: "unknown"}
		if m := record.Materialization; m != nil {
			f.Source = m.Source
			f.Baseline = m.DestinationFingerprint
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			if record.Materialization != nil {
				f.Code = "doctor.missing_managed_target"
				f.Message = "recorded managed target is missing; historical evidence does not authorize recreation or cleanup"
				findings = append(findings, f)
			}
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if m := record.Materialization; m != nil && m.Method == "copy" {
			f.Code = "doctor.replaced_managed_copy"
			f.Message = "recorded copy was replaced by another filesystem type; preserve it for manual review"
			if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
				digest, err := operation.FingerprintPath(path)
				if err != nil {
					return nil, nil, err
				}
				f.Code = "doctor.changed_managed_copy"
				f.Message = "recorded copy content or mode changed; preserve it for manual review"
				if digest == m.DestinationFingerprint {
					current, ok, err := journal.RecordedMaterialization(path)
					if err != nil {
						return nil, nil, err
					}
					if ok && current.Method == "copy" {
						f.Management = "managed"
						f.Code = "doctor.managed_copy"
						f.Message = "managed copy matches its recorded baseline"
					}
				}
			}
			findings = append(findings, f)
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 {
			f.Code = "doctor.unmanaged_resource"
			f.Management = "unmanaged"
			f.Message = "unmanaged resource"
			if info.IsDir() {
				f.Code = "doctor.unmanaged_resource"
				f.Management = "unknown"
				f.Message = "unmanaged resource: directory has no trusted copy baseline; ownership is unknown"
			}
			findings = append(findings, f)
			continue
		}
		link, err := os.Readlink(path)
		if err != nil {
			return nil, nil, err
		}
		f.Source = link
		owned := false
		if filepath.IsAbs(link) {
			owned, err = handler.ManagesSource(library, id, link)
		}
		if err != nil {
			return nil, nil, err
		}
		// Resolve relative link existence from its parent, never process CWD.
		resolved := link
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(filepath.Dir(path), resolved)
		}
		_, statErr := os.Stat(resolved)
		if os.IsNotExist(statErr) {
			recordedLink := ""
			if recorded {
				recordedLink, _, err = journal.RecordedLinkTarget(path)
				if err != nil {
					return nil, nil, err
				}
			}
			if owned || (filepath.IsAbs(link) && recordedLink != "" && recordedLink == link) {
				f.Management = "managed"
				f.Code = "doctor.orphaned_managed_link"
				f.Message = "orphaned managed link: " + link
				f.Args = map[string]string{"target": link}
			} else {
				f.Code = "doctor.ambiguous_dangling_link"
				f.Message = "ambiguous dangling link: refusing automatic reconciliation"
			}
			findings = append(findings, f)
		} else if statErr != nil {
			return nil, nil, statErr
		} else if !owned {
			f.Management = "unmanaged"
			f.Code = "doctor.unmanaged_resource"
			f.Message = "unmanaged resource"
			findings = append(findings, f)
		}
		if owned {
			managedPaths = append(managedPaths, path)
		}
	}
	return findings, managedPaths, nil
}

// ValidateCleanupFinding deliberately excludes changed, absent and unknown
// targets even when the journal contains historical evidence for their paths.
func cleanupEligible(f Finding) bool {
	return f.Management == "managed" && (f.Code == "doctor.orphaned_managed_link" || f.Code == "doctor.managed_copy")
}
