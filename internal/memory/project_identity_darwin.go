package memory

import (
	"fmt"
	"syscall"
)

func directoryToken(path string) (string, error) {
	dir, err := openStoreDirectory(path)
	if err != nil {
		return "", ErrProjectStale
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return "", ErrProjectStale
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", ErrUnsupported
	}
	return fmt.Sprintf("%d:%d:%d:%d", stat.Dev, stat.Ino, stat.Birthtimespec.Sec, stat.Birthtimespec.Nsec), nil
}
