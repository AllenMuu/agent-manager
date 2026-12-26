//go:build !darwin && !linux

package memory

func directoryToken(string) (string, error) { return "", ErrUnsupported }
