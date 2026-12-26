package memory

import (
	"os"
	"path/filepath"
)

func (r *ProjectRegistry) rejectStateAliases(dir *os.File, strict bool) error {
	info, err := inspectStoreFile(dir, r.name)
	if os.IsNotExist(err) {
		if !strict {
			return nil
		}
		info = nil
	} else if err != nil {
		return ErrUnavailable
	}
	for index, root := range r.canonicalRoots {
		storage := dir
		closeStorage := false
		if index > 0 {
			rootInfo, rootErr := os.Lstat(root)
			if rootErr != nil {
				if os.IsNotExist(rootErr) {
					continue
				}
				if strict {
					return ErrUnavailable
				}
				continue
			}
			if info != nil && os.SameFile(info, rootInfo) {
				return ErrInvalidInput
			}
			if strict && (!rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0) {
				return ErrUnavailable
			}
			canonical, err := filepath.EvalSymlinks(root)
			if err != nil {
				if strict {
					return ErrUnavailable
				}
				continue
			}
			storage, err = openStoreDirectory(canonical)
			if err != nil {
				if strict {
					return ErrUnavailable
				}
				continue
			}
			closeStorage = true
		}
		for _, name := range []string{"memory.json", "memory.lock"} {
			reserved, err := inspectStoreFile(storage, name)
			if err == nil && info != nil && os.SameFile(info, reserved) {
				if closeStorage {
					storage.Close()
				}
				return ErrInvalidInput
			}
			if err != nil && !os.IsNotExist(err) && strict {
				if closeStorage {
					storage.Close()
				}
				return ErrUnavailable
			}
		}
		if closeStorage {
			storage.Close()
		}
	}
	return nil
}
