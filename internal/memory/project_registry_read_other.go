//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package memory

import "os"

func readProjectRegistry(*os.File, string) ([]byte, error) { return nil, ErrUnsupported }
