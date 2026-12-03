//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package memory

import (
	"golang.org/x/sys/unix"
	"io"
	"os"
)

func readProjectRegistry(dir *os.File, name string) ([]byte, error) {
	f, err := openStoreFile(dir, name, unix.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return nil, ErrUnavailable
	}
	return data, nil
}
