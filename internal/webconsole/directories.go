package webconsole

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type directoryEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}
type directoryListing struct {
	Current string           `json:"current"`
	Parent  string           `json:"parent"`
	Entries []directoryEntry `json:"entries"`
	Skipped bool             `json:"skipped"`
}

var errDirectory = errors.New("directory is unavailable or outside Home")

// relativeInput preserves dot components so that a link followed by .. is
// interpreted after resolving the link rather than being cleaned prematurely.
func (s *Server) relativeInput(value string) (string, error) {
	if value == "" {
		return ".", nil
	}
	if len(value) > 32768 || strings.IndexByte(value, 0) >= 0 {
		return "", errDirectory
	}
	if filepath.IsAbs(value) {
		if value == s.homeDir {
			return ".", nil
		}
		prefix := s.homeDir + string(os.PathSeparator)
		if !strings.HasPrefix(value, prefix) {
			return "", errDirectory
		}
		return strings.TrimPrefix(value, prefix), nil
	}
	return value, nil
}

type observedDirectoryPath struct {
	path string
	info os.FileInfo
}

func (s *Server) verifyDirectoryPaths(paths []observedDirectoryPath) bool {
	for _, observed := range paths {
		current, err := s.homeRoot.Lstat(observed.path)
		if err != nil || !os.SameFile(observed.info, current) {
			return false
		}
	}
	return true
}

func (s *Server) resolveDirectory(value string) (string, *os.File, []observedDirectoryPath, error) {
	if s.homeRoot == nil || !directoryPlatformSupported() {
		return "", nil, nil, errDirectory
	}
	input, err := s.relativeInput(value)
	if err != nil {
		return "", nil, nil, err
	}
	pending := strings.Split(filepath.ToSlash(input), "/")
	var parts []string
	var observed []observedDirectoryPath
	links := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(parts) == 0 {
				return "", nil, nil, errDirectory
			}
			parts = parts[:len(parts)-1]
			continue
		}
		if len(part) > 255 {
			return "", nil, nil, errDirectory
		}
		parent := filepath.Join(parts...)
		if parent == "" {
			parent = "."
		}
		candidate := filepath.Join(parent, part)
		info, e := s.homeRoot.Lstat(candidate)
		if e != nil {
			return "", nil, nil, errDirectory
		}
		observed = append(observed, observedDirectoryPath{path: candidate, info: info})
		if info.Mode()&os.ModeSymlink == 0 {
			if !info.IsDir() {
				return "", nil, nil, errDirectory
			}
			parts = append(parts, part)
			continue
		}
		links++
		if links > 40 {
			return "", nil, nil, errDirectory
		}
		if s.beforeDirectoryParentOpen != nil {
			s.beforeDirectoryParentOpen()
		}
		dir, e := openBrowseDirectory(s.homeRoot, parent)
		if e != nil {
			return "", nil, nil, errDirectory
		}
		parentInfo, e := s.homeRoot.Stat(parent)
		openedInfo, statErr := dir.Stat()
		if e != nil || statErr != nil || !os.SameFile(parentInfo, openedInfo) {
			dir.Close()
			return "", nil, nil, errDirectory
		}
		if s.beforeDirectoryReadlink != nil {
			s.beforeDirectoryReadlink()
		}
		target, e := readDirectoryLink(dir, part, info)
		if s.afterDirectoryReadlink != nil {
			s.afterDirectoryReadlink()
		}
		after, statErr := s.homeRoot.Lstat(candidate)
		if statErr != nil || !os.SameFile(info, after) {
			dir.Close()
			return "", nil, nil, errDirectory
		}
		closeErr := dir.Close()
		if e != nil || closeErr != nil {
			return "", nil, nil, errDirectory
		}
		if len(target) > 32768 {
			return "", nil, nil, errDirectory
		}
		if filepath.IsAbs(target) {
			target, e = s.relativeInput(target)
			if e != nil {
				return "", nil, nil, errDirectory
			}
			parts = nil
		}
		pending = append(strings.Split(filepath.ToSlash(target), "/"), pending...)
		if len(pending) > 4096 {
			return "", nil, nil, errDirectory
		}
	}
	rel := filepath.Join(parts...)
	if rel == "" {
		rel = "."
	}
	checked, err := s.homeRoot.Stat(rel)
	if err != nil {
		return "", nil, nil, errDirectory
	}
	if s.beforeDirectoryOpen != nil {
		s.beforeDirectoryOpen()
	}
	f, err := openBrowseDirectory(s.homeRoot, rel)
	if err != nil {
		return "", nil, nil, errDirectory
	}
	info, err := f.Stat()
	if err != nil || !info.IsDir() || !os.SameFile(checked, info) {
		f.Close()
		return "", nil, nil, errDirectory
	}
	if !s.verifyDirectoryPaths(observed) {
		f.Close()
		return "", nil, nil, errDirectory
	}
	return rel, f, observed, nil
}

func (s *Server) browseDirectories(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET to browse directories.")
		return
	}
	value := r.URL.Query().Get("path")
	if value == "" {
		s.mu.RLock()
		if s.project != nil {
			value = s.project.Path
		}
		s.mu.RUnlock()
		if _, err := s.relativeInput(value); err != nil {
			value = ""
		}
	}
	rel, dir, observed, err := s.resolveDirectory(value)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "directory_unavailable", "Directory is unavailable, outside Home, or uses an unsupported link.")
		return
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "directory_unavailable", "Directory is unavailable or unreadable.")
		return
	}
	result := directoryListing{Current: filepath.Join(s.homeDir, rel), Entries: []directoryEntry{}}
	if rel != "." {
		result.Parent = filepath.Join(s.homeDir, filepath.Dir(rel))
	}
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		child, f, childObserved, e := s.resolveDirectory(filepath.Join(rel, entry.Name()))
		if e != nil {
			result.Skipped = true
			continue
		}
		f.Close()
		observed = append(observed, childObserved...)
		result.Entries = append(result.Entries, directoryEntry{Name: entry.Name(), Path: filepath.Join(s.homeDir, child)})
	}
	if s.beforeDirectoryResponse != nil {
		s.beforeDirectoryResponse()
	}
	if !s.verifyDirectoryPaths(observed) {
		writeAPIError(w, http.StatusBadRequest, "directory_unavailable", "Directory changed while browsing. Try again.")
		return
	}
	sort.Slice(result.Entries, func(i, j int) bool { return result.Entries[i].Name < result.Entries[j].Name })
	writeJSON(w, http.StatusOK, result)
}
