package adapter

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/AllenMuu/skill-manager/internal/operation"
)

// anchoredPublicationDirectory owns a live reference to the selected
// destination parent. Implementations either publish relative to that reference
// or prevent the directory and its ancestors from being replaced while path
// based operations run.
type anchoredPublicationDirectory interface {
	Close() error
	Current() bool
	Exists(name string) (bool, error)
	Readlink(name string) (string, error)
	ReadFile(name string) ([]byte, error)
	Symlink(target, name string) error
	WriteFile(name string, content []byte) error
	Remove(name string) error
	RenameFrom(source, name string) error
	NewStage() (anchoredPublicationStage, error)
	Path() string
	CreatedPaths() []string
}

type anchoredPublicationStage interface {
	Close() error
	ClosePreserving() error
	MoveFrom(name string) error
	Matches(backup string) bool
	RestoreAs(name string) error
	Discard() error
	Path() string
}

// cleanupFailure keeps cleanup errors visible and prevents link fallback from
// hiding an incomplete close. It still unwraps the original error.
type cleanupFailure struct{ err error }

func (e *cleanupFailure) Error() string { return e.err.Error() }
func (e *cleanupFailure) Unwrap() error { return e.err }

func reportCleanupError(err error) error {
	if err == nil {
		return nil
	}
	return &cleanupFailure{err: err}
}

// linkCreationFailure marks failures originating at the link creation step.
// Other phases may return the same sentinel but must never trigger copy fallback.
type linkCreationFailure struct{ err error }

func (e *linkCreationFailure) Error() string { return e.err.Error() }
func (e *linkCreationFailure) Unwrap() error { return e.err }

func markLinkCreationFailure(err error) error {
	if errors.Is(err, ErrLinkUnavailable) {
		return &linkCreationFailure{err: err}
	}
	return err
}

func publishLink(project, destination, source string, replace bool, snapshot operation.Snapshot, beforeStageMove func(string) error, beforeRemove, beforeFinalPublish, beforeDiscard func() error) (result error) {
	parent, err := openAnchoredPublicationDirectory(project, filepath.Dir(destination))
	if err != nil {
		return err
	}
	defer func() {
		closeErr := parent.Close()
		if result != nil && len(parent.CreatedPaths()) > 0 {
			result = errors.Join(result, fmt.Errorf("created parent paths may remain (identity or location may have changed): %v", parent.CreatedPaths()))
		}
		if result != nil {
			result = errors.Join(result, reportCleanupError(closeErr))
		}
	}()

	name := filepath.Base(destination)
	if !replace {
		if beforeFinalPublish != nil {
			if err := beforeFinalPublish(); err != nil {
				return err
			}
		}
		if !parent.Current() {
			return errors.Join(ErrUnsafePath, errLateConflict)
		}
		if target, err := parent.Readlink(name); err == nil && target == source {
			return nil
		}
		if err := parent.Symlink(source, name); err != nil {
			if errors.Is(err, os.ErrExist) {
				return errors.Join(ErrUnsafePath, errLateConflict)
			}
			return markLinkCreationFailure(classifySymlinkError(err))
		}
		if !parent.Current() {
			removeErr := parent.Remove(name)
			return errors.Join(ErrUnsafePath, errLateConflict, removeErr)
		}
		return nil
	}

	stage, err := parent.NewStage()
	if err != nil {
		return err
	}
	stageClosed := false
	defer func() {
		if !stageClosed {
			result = errors.Join(result, reportCleanupError(stage.ClosePreserving()), fmt.Errorf("stage may remain or have moved: %s", filepath.Dir(stage.Path())))
		}
	}()
	if beforeStageMove != nil {
		if err := beforeStageMove(stage.Path()); err != nil {
			closeErr := stage.ClosePreserving()
			stageClosed = true
			return errors.Join(err, reportCleanupError(closeErr), fmt.Errorf("stage may remain or have moved: %s", filepath.Dir(stage.Path())))
		}
	}
	if err := stage.MoveFrom(name); err != nil {
		closeErr := stage.ClosePreserving()
		stageClosed = true
		return errors.Join(err, reportCleanupError(closeErr), fmt.Errorf("stage may remain or have moved: %s", filepath.Dir(stage.Path())))
	}

	preserve := func(cause error) error {
		exists, inspectErr := parent.Exists(name)
		if inspectErr != nil {
			return &PreservedPathError{Path: destination, Err: errors.Join(cause, fmt.Errorf("preserve staged destination: %w (original remains at %s)", inspectErr, stage.Path()))}
		}
		if !exists {
			if restoreErr := stage.RestoreAs(name); restoreErr != nil {
				return &PreservedPathError{Path: destination, Err: errors.Join(cause, fmt.Errorf("preserve staged destination: %w (original remains at %s)", restoreErr, stage.Path()))}
			}
			if closeErr := stage.ClosePreserving(); closeErr != nil {
				return &PreservedPathError{Path: destination, Err: errors.Join(cause, reportCleanupError(closeErr))}
			}
			stageClosed = true
			return &PreservedPathError{Path: destination, Err: errors.Join(cause, errStagePreserved, fmt.Errorf("stage may remain or have moved: %s", filepath.Dir(stage.Path())))}
		}

		recoveryBase := fmt.Sprintf("%s.skill-manager-recovery-%d", name, time.Now().UnixNano())
		for i := 0; ; i++ {
			recoveryName := recoveryBase
			if i > 0 {
				recoveryName = fmt.Sprintf("%s-%d", recoveryBase, i)
			}
			recoveryExists, recoveryErr := parent.Exists(recoveryName)
			if recoveryErr != nil {
				return &PreservedPathError{Path: destination, Err: errors.Join(cause, fmt.Errorf("preserve staged destination: inspect recovery path: %w (original remains at %s)", recoveryErr, stage.Path()))}
			}
			if recoveryExists {
				continue
			}
			if restoreErr := stage.RestoreAs(recoveryName); restoreErr != nil {
				return &PreservedPathError{Path: destination, Err: errors.Join(cause, fmt.Errorf("preserve staged destination: %w (original remains at %s)", restoreErr, stage.Path()))}
			}
			if closeErr := stage.ClosePreserving(); closeErr != nil {
				return &PreservedPathError{Path: destination, Err: errors.Join(cause, reportCleanupError(closeErr))}
			}
			stageClosed = true
			return &PreservedPathError{Path: destination, Err: errors.Join(cause, errStagePreserved, fmt.Errorf("preserved staged destination at %s; stage may remain or have moved: %s", filepath.Join(parent.Path(), recoveryName), filepath.Dir(stage.Path())))}
		}
	}

	// Keep the staged original until publication succeeds. If an error occurs
	// while the destination is free, put it back; if a new owner appears, move
	// it to an explicit sibling recovery path.
	if beforeRemove != nil {
		if err := beforeRemove(); err != nil {
			return preserve(err)
		}
	}
	if exists, err := parent.Exists(name); err != nil {
		return preserve(err)
	} else if exists {
		return preserve(errors.Join(ErrUnsafePath, errLateConflict))
	}
	if !stage.Matches(snapshot.Backup) {
		return preserve(errors.Join(ErrUnsafePath, errLateConflict))
	}
	if beforeFinalPublish != nil {
		if err := beforeFinalPublish(); err != nil {
			return preserve(err)
		}
	}
	if !parent.Current() {
		return preserve(errors.Join(ErrUnsafePath, errLateConflict))
	}
	if exists, err := parent.Exists(name); err != nil {
		return preserve(err)
	} else if exists {
		return preserve(errors.Join(ErrUnsafePath, errLateConflict))
	}
	if err := parent.Symlink(source, name); err != nil {
		if errors.Is(err, os.ErrExist) {
			return preserve(errors.Join(ErrUnsafePath, errLateConflict))
		}
		return preserve(markLinkCreationFailure(classifySymlinkError(err)))
	}
	if !parent.Current() {
		removeErr := parent.Remove(name)
		return preserve(errors.Join(ErrUnsafePath, errLateConflict, removeErr))
	}
	var discardErr error
	if beforeDiscard != nil {
		discardErr = beforeDiscard()
	} else {
		discardErr = stage.Discard()
	}
	if discardErr != nil {
		// The replacement is already published, but the staged original could
		// not be discarded. Remove the new link only when it is still anchored
		// here, then restore the staged original or move it to a recovery name.
		// Discard deliberately leaves the stage usable on failure.
		var removeErr error
		if target, readErr := parent.Readlink(name); readErr == nil && target == source {
			removeErr = parent.Remove(name)
		}
		return preserve(errors.Join(discardErr, removeErr))
	}
	stageClosed = true
	return nil
}
