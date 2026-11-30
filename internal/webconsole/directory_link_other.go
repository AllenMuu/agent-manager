//go:build !darwin && !linux && !windows

package webconsole

import "os"

func directoryPlatformSupported() bool                                      { return false }
func readDirectoryLink(_ *os.File, _ string, _ os.FileInfo) (string, error) { return "", errDirectory }

func openBrowseDirectory(_ *os.Root, _ string) (*os.File, error) { return nil, errDirectory }
