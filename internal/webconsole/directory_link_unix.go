//go:build darwin || linux

package webconsole

import (
	"errors"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func directoryPlatformSupported() bool { return true }
func readDirectoryLink(parent *os.File, name string, expected os.FileInfo) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return "", errDirectory
	}
	var before, after unix.Stat_t
	if err := unix.Fstatat(int(parent.Fd()), name, &before, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return "", err
	}
	if before.Mode&unix.S_IFMT != unix.S_IFLNK {
		return "", errDirectory
	}
	stat, ok := expected.Sys().(*syscall.Stat_t)
	if !ok || uint64(stat.Dev) != uint64(before.Dev) || stat.Ino != before.Ino {
		return "", errDirectory
	}

	for size := 256; size <= 65536; size *= 2 {
		b := make([]byte, size)
		var n int
		var err error
		for {
			n, err = unix.Readlinkat(int(parent.Fd()), name, b)
			if !errors.Is(err, unix.EINTR) {
				break
			}
		}
		if err != nil {
			return "", err
		}
		if n == len(b) {
			continue
		}
		if err = unix.Fstatat(int(parent.Fd()), name, &after, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return "", err
		}
		if before.Dev != after.Dev || before.Ino != after.Ino || before.Mode != after.Mode {
			return "", errDirectory
		}
		return string(b[:n]), nil
	}
	return "", errDirectory
}

func openBrowseDirectory(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
}
