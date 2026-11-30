//go:build !darwin && !linux && !windows

package webconsole

import "os"

func directoryPlatformSupported() bool                                      { return false }
func readDirectoryLink(_ *os.File, _ string, _ os.FileInfo) (string, error) { return "", errDirectory }
