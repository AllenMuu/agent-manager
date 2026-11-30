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

func (s *Server) resolveDirectory(value string) (string, *os.File, error) {
	if s.homeRoot == nil || !directoryPlatformSupported() {
		return "", nil, errDirectory
	}
	input, err := s.relativeInput(value)
	if err != nil {
		return "", nil, err
	}
	pending := strings.Split(filepath.ToSlash(input), "/")
	var parts []string
	links := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(parts) == 0 {
				return "", nil, errDirectory
			}
			parts = parts[:len(parts)-1]
			continue
		}
		if len(part) > 255 {
			return "", nil, errDirectory
		}
		parent := filepath.Join(parts...)
		if parent == "" {
			parent = "."
		}
		candidate := filepath.Join(parent, part)
		info, e := s.homeRoot.Lstat(candidate)
		if e != nil {
			return "", nil, errDirectory
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if !info.IsDir() {
				return "", nil, errDirectory
			}
			parts = append(parts, part)
			continue
		}
		links++
		if links > 40 {
			return "", nil, errDirectory
		}
		dir, e := s.homeRoot.Open(parent)
		if e != nil {
			return "", nil, errDirectory
		}
		parentInfo, e := s.homeRoot.Stat(parent)
		openedInfo, statErr := dir.Stat()
		if e != nil || statErr != nil || !os.SameFile(parentInfo, openedInfo) {
			dir.Close()
			return "", nil, errDirectory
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
			return "", nil, errDirectory
		}
		closeErr := dir.Close()
		if e != nil || closeErr != nil {
			return "", nil, errDirectory
		}
		if len(target) > 32768 {
			return "", nil, errDirectory
		}
		if filepath.IsAbs(target) {
			target, e = s.relativeInput(target)
			if e != nil {
				return "", nil, errDirectory
			}
			parts = nil
		}
		pending = append(strings.Split(filepath.ToSlash(target), "/"), pending...)
		if len(pending) > 4096 {
			return "", nil, errDirectory
		}
	}
	rel := filepath.Join(parts...)
	if rel == "" {
		rel = "."
	}
	checked, err := s.homeRoot.Stat(rel)
	if err != nil {
		return "", nil, errDirectory
	}
	if s.beforeDirectoryOpen != nil {
		s.beforeDirectoryOpen()
	}
	f, err := s.homeRoot.Open(rel)
	if err != nil {
		return "", nil, errDirectory
	}
	info, err := f.Stat()
	if err != nil || !info.IsDir() || !os.SameFile(checked, info) {
		f.Close()
		return "", nil, errDirectory
	}
	return rel, f, nil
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
	rel, dir, err := s.resolveDirectory(value)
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
		child, f, e := s.resolveDirectory(filepath.Join(rel, entry.Name()))
		if e != nil {
			result.Skipped = true
			continue
		}
		f.Close()
		result.Entries = append(result.Entries, directoryEntry{Name: entry.Name(), Path: filepath.Join(s.homeDir, child)})
	}
	sort.Slice(result.Entries, func(i, j int) bool { return result.Entries[i].Name < result.Entries[j].Name })
	writeJSON(w, http.StatusOK, result)
}
