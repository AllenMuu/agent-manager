package diagnostic

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/AllenMuu/skill-manager/internal/adapter"
	"github.com/AllenMuu/skill-manager/internal/lifecycle"
	"github.com/AllenMuu/skill-manager/internal/operation"
)

// CleanupPlan binds one exact removal to its scope, journal and observed state.
// It is process-local, like existing Web plans; callers cannot deserialize an
// external plan into mutation authority.
type CleanupPlan struct {
	Plan        operation.Plan
	Root        string
	Scope       Scope
	Path        string
	Fingerprint string
	ExpiresAt   time.Time
	identity    os.FileInfo
	parents     map[string]os.FileInfo
}

func PreviewCleanup(library, root string, scope Scope, journal *operation.Journal, path string) (CleanupPlan, error) {
	result := CleanupPlan{Scope: scope, Path: path}
	if journal == nil {
		return result, errors.New("cleanup requires a scope journal")
	}
	if scope != GlobalScope && scope != ProjectScope {
		return result, operation.ErrUnsafePath
	}
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return result, err
	}
	result.Root = root
	expectedJournal := operation.ProjectJournal(root)
	if scope == GlobalScope {
		expectedJournal = operation.GlobalJournal(root)
	}
	journalPath, pathErr := filepath.Abs(journal.Path)
	if pathErr != nil || journalPath != expectedJournal.Path {
		return result, operation.ErrUnsafePath
	}
	target, id, err := scopePlacement(root, path, scope)
	if err != nil {
		return result, err
	}
	findings, _, err := scanActivations(library, root, scope, journal)
	if err != nil {
		return result, err
	}
	eligible := false
	for _, finding := range findings {
		if finding.Path == path && cleanupEligible(finding) {
			eligible = true
			break
		}
	}
	if !eligible {
		return result, fmt.Errorf("cleanup refuses unmanaged, unknown, changed or missing target %s", path)
	}
	svc := lifecycle.New(library, journal, nil)
	if scope == GlobalScope {
		result.Plan, err = svc.PreviewRemoveGlobal(root, target, id)
	} else {
		result.Plan, err = svc.PreviewRemove(root, target, id)
	}
	if err != nil {
		return result, err
	}
	undoGuidance := "Project cleanup: Undo through Operations or CLI undo --project using this root."
	if scope == GlobalScope {
		undoGuidance = "Global cleanup: recovery is available through CLI undo --global; the Web Resync Undo action only undoes Resync."
	}
	result.Plan.Warnings = append(result.Plan.Warnings, fmt.Sprintf("%s scope: remove only this activation; preserve the library source", scope), undoGuidance)
	result.identity, err = os.Lstat(path)
	if err != nil {
		return result, err
	}
	result.parents = map[string]os.FileInfo{}
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		info, err := os.Stat(parent)
		if err != nil {
			return result, err
		}
		result.parents[parent] = info
		if parent == root {
			break
		}
		if filepath.Dir(parent) == parent {
			return result, operation.ErrUnsafePath
		}
	}
	digest, err := operation.FingerprintPath(path)
	if err != nil {
		return result, err
	}
	latest, _, err := journal.Latest()
	if err != nil {
		return result, err
	}
	data, err := json.Marshal(struct {
		Root    string
		Scope   Scope
		Journal string
		Plan    operation.Plan
		Digest  string
		Latest  operation.Entry
	}{root, scope, journal.Path, result.Plan, digest, latest})
	if err != nil {
		return result, err
	}
	hash := sha256.Sum256(data)
	result.Fingerprint = hex.EncodeToString(hash[:])
	return result, nil
}

func ApplyCleanup(library, root string, scope Scope, journal *operation.Journal, expected CleanupPlan, confirmed bool, batches ...*operation.BatchStore) (operation.Plan, error) {
	if !confirmed {
		return expected.Plan, operation.ErrNotConfirmed
	}
	if journal == nil {
		return expected.Plan, operation.ErrUnsafePath
	}
	unlock, err := journal.LockOperation()
	if err != nil {
		return expected.Plan, err
	}
	defer unlock()
	// A Web plan may expire while waiting on another process's scope lock.
	if !expected.ExpiresAt.IsZero() && !time.Now().Before(expected.ExpiresAt) {
		return expected.Plan, operation.ErrUnexpectedState
	}
	fresh, err := PreviewCleanup(library, root, scope, journal, expected.Path)
	if err != nil {
		return expected.Plan, errors.Join(operation.ErrUnexpectedState, err)
	}
	if expected.identity == nil || fresh.Fingerprint != expected.Fingerprint || fresh.Root != expected.Root || fresh.Scope != expected.Scope || !os.SameFile(expected.identity, fresh.identity) {
		return expected.Plan, operation.ErrUnexpectedState
	}
	for path, info := range expected.parents {
		current, err := os.Stat(path)
		if err != nil || !os.SameFile(info, current) {
			return expected.Plan, operation.ErrUnexpectedState
		}
	}
	target, id, err := scopePlacement(fresh.Root, fresh.Path, scope)
	if err != nil {
		return expected.Plan, err
	}
	svc := lifecycle.New(library, journal, func(candidate operation.Plan) bool {
		current, err := PreviewCleanup(library, root, scope, journal, expected.Path)
		return err == nil && current.Fingerprint == expected.Fingerprint && os.SameFile(expected.identity, current.identity)
	})
	svc.OperationLockHeld = true
	if len(batches) > 0 {
		svc.BatchStore = batches[0]
	}
	if scope == GlobalScope {
		return svc.RemoveGlobal(fresh.Root, adapter.Target(target), id)
	}
	return svc.Remove(fresh.Root, adapter.Target(target), id)
}
