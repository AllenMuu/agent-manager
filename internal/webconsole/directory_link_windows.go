//go:build windows

package webconsole

import "os"

func directoryPlatformSupported() bool                                      { return true }
func readDirectoryLink(_ *os.File, _ string, _ os.FileInfo) (string, error) { return "", errDirectory }

// Windows Root.OpenRoot uses a directory-only NT open; Open(".") then opens
// the already-pinned directory rather than an untrusted path.
func openBrowseDirectory(root *os.Root, name string) (*os.File, error) {
	dir, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.Open(".")
}
