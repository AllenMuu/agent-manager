package memory

import (
	"fmt"
	"golang.org/x/sys/unix"
)

func directoryToken(path string) (string, error) {
	dir, err := openStoreDirectory(path)
	if err != nil {
		return "", ErrProjectStale
	}
	defer dir.Close()
	var stat unix.Statx_t
	if unix.Statx(int(dir.Fd()), "", unix.AT_EMPTY_PATH, unix.STATX_INO|unix.STATX_BTIME, &stat) != nil || stat.Mask&unix.STATX_BTIME == 0 {
		return "", ErrUnsupported
	}
	return fmt.Sprintf("%d:%d:%d:%d:%d", stat.Dev_major, stat.Dev_minor, stat.Ino, stat.Btime.Sec, stat.Btime.Nsec), nil
}
