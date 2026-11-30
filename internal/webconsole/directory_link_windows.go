//go:build windows

package webconsole

import "os"

func directoryPlatformSupported() bool                                      { return true }
func readDirectoryLink(_ *os.File, _ string, _ os.FileInfo) (string, error) { return "", errDirectory }
