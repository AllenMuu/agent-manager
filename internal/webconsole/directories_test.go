package webconsole

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestDirectoryBrowseConfinedAndReadOnly(t *testing.T) {
	s := newTestServer(t)
	home := s.homeDir
	outside := t.TempDir()
	for _, dir := range []string{"inside", "inside/child"} {
		if err := os.Mkdir(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "secret.txt"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"rel": "inside", "abs": filepath.Join(home, "inside"), "escape": outside, "broken": "missing", "loop": "loop"} {
		if err := os.Symlink(target, filepath.Join(home, name)); err != nil {
			t.Skip(err)
		}
	}
	get := func(path string) *directoryListing {
		t.Helper()
		r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(path), "")
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body.String())
		}
		var v directoryListing
		if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return &v
	}
	root := get(home)
	if root.Parent != "" || strings.Contains(mustJSON(t, root), "secret.txt") || strings.Contains(mustJSON(t, root), outside) {
		t.Fatalf("unexpected root listing: %+v", root)
	}
	if runtime.GOOS == "windows" {
		if !root.Skipped {
			t.Fatal("Windows should report skipped links")
		}
		for _, entry := range root.Entries {
			if entry.Name == "rel" || entry.Name == "abs" {
				t.Fatalf("unsupported link listed: %s", entry.Name)
			}
		}
	}
	for _, name := range []string{"rel", "abs"} {
		if runtime.GOOS == "windows" {
			r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(filepath.Join(home, name)), "")
			if r.Code == http.StatusOK {
				t.Fatalf("Windows custom link unexpectedly accepted: %s", name)
			}
			continue
		}
		v := get(filepath.Join(home, name))
		if v.Current != filepath.Join(home, "inside") {
			t.Fatalf("%s resolved to %s", name, v.Current)
		}
	}
	for _, path := range []string{outside, filepath.Join(home, "escape"), filepath.Join(home, "broken"), filepath.Join(home, "loop"), home + "-sibling"} {
		r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(path), "")
		if r.Code == 200 || strings.Contains(r.Body.String(), outside) {
			t.Fatalf("unsafe result %s: %d %s", path, r.Code, r.Body.String())
		}
	}
	if s.project != nil {
		t.Fatal("browsing registered a project")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDirectoryBrowseReplacementBeforeOpen(t *testing.T) {
	s := newTestServer(t)
	home := s.homeDir
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "safe"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "outside-secret"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	s.beforeDirectoryOpen = func() {
		s.beforeDirectoryOpen = nil
		if err := os.Rename(filepath.Join(home, "safe"), filepath.Join(home, "old")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(home, "safe")); err != nil {
			if errors.Is(err, os.ErrPermission) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1314))) {
				t.Skipf("symlink privilege unavailable: %v", err)
			}
			t.Fatal(err)
		}
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(filepath.Join(home, "safe")), "")
	if r.Code == http.StatusOK || strings.Contains(r.Body.String(), "outside-secret") || strings.Contains(r.Body.String(), outside) {
		t.Fatalf("replacement leaked data: %d %s", r.Code, r.Body.String())
	}
}

func TestDirectoryBrowseAuthenticationPrecedesEnumeration(t *testing.T) {
	s := newTestServer(t)
	called := false
	s.beforeDirectoryOpen = func() { called = true }
	r := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/directories", nil)
	req.Host = "127.0.0.1:8787"
	s.ServeHTTP(r, req)
	if r.Code != http.StatusUnauthorized || called {
		t.Fatalf("unauthorized: %d, opened %t", r.Code, called)
	}
	req = authenticatedRequest(t, s, http.MethodGet, "/api/v1/directories")
	req.Header.Set("Origin", "https://evil.example")
	r = httptest.NewRecorder()
	s.ServeHTTP(r, req)
	if r.Code != http.StatusForbidden || called {
		t.Fatalf("origin: %d, opened %t", r.Code, called)
	}
}

func TestDirectoryBrowsePreservesLinkDotDot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows custom link resolution is unsupported")
	}
	s := newTestServer(t)
	h := s.homeDir
	for _, p := range []string{"a", "a/b", "c"} {
		if err := os.Mkdir(filepath.Join(h, p), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("a/b", filepath.Join(h, "link")); err != nil {
		t.Skip(err)
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(h+"/link/.."), "")
	var got directoryListing
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if r.Code != 200 || got.Current != filepath.Join(h, "a") {
		t.Fatalf("link/.. = %d %+v", r.Code, got)
	}
}

func TestDirectoryBrowsePinsHome(t *testing.T) {
	s := newTestServer(t)
	h := s.homeDir
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(h, "real-child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(outside, "outside-child"), 0700); err != nil {
		t.Fatal(err)
	}
	moved := h + "-moved"
	if runtime.GOOS == "windows" {
		if err := os.Rename(h, moved); err == nil {
			t.Fatal("renaming an open Home unexpectedly succeeded")
		}
	} else {
		if err := os.Rename(h, moved); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(h); _ = os.Rename(moved, h) })
		if err := os.Symlink(outside, h); err != nil {
			t.Skip(err)
		}
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories", "")
	if r.Code != 200 || strings.Contains(r.Body.String(), "outside-child") || !strings.Contains(r.Body.String(), "real-child") {
		t.Fatalf("home replacement: %d %s", r.Code, r.Body.String())
	}
}

func TestDirectoryBrowseLinkReplacementAroundReadlink(t *testing.T) {
	for _, stage := range []string{"before", "after"} {
		t.Run(stage, func(t *testing.T) {
			s := newTestServer(t)
			h := s.homeDir
			outside := t.TempDir()
			link := filepath.Join(h, "link")
			if err := os.Mkdir(filepath.Join(h, "safe"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(outside, "outside-secret"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("safe", link); err != nil {
				t.Skip(err)
			}
			replace := func() {
				s.beforeDirectoryReadlink = nil
				s.afterDirectoryReadlink = nil
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, link); err != nil {
					t.Fatal(err)
				}
			}
			if stage == "before" {
				s.beforeDirectoryReadlink = replace
			} else {
				s.afterDirectoryReadlink = replace
			}
			r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(link), "")
			if r.Code == 200 || strings.Contains(r.Body.String(), "outside-secret") || strings.Contains(r.Body.String(), outside) {
				t.Fatalf("replacement leaked data: %d %s", r.Code, r.Body.String())
			}
		})
	}
}

func TestDirectoryBrowseParentReplacementBeforeReadlink(t *testing.T) {
	s := newTestServer(t)
	h := s.homeDir
	outside := t.TempDir()
	parent := filepath.Join(h, "parent")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(h, "safe"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(outside, "outside-secret"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../safe", filepath.Join(parent, "link")); err != nil {
		t.Skip(err)
	}
	s.beforeDirectoryReadlink = func() {
		s.beforeDirectoryReadlink = nil
		if err := os.Rename(parent, filepath.Join(h, "old-parent")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, parent); err != nil {
			t.Fatal(err)
		}
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(filepath.Join(parent, "link")), "")
	if r.Code == 200 || strings.Contains(r.Body.String(), "outside-secret") || strings.Contains(r.Body.String(), outside) {
		t.Fatalf("parent replacement leaked data: %d %s", r.Code, r.Body.String())
	}
}

func TestDirectoryRootCloses(t *testing.T) {
	s := newTestServer(t)
	root := s.homeRoot
	if root == nil {
		t.Skip("root unavailable")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if f, err := root.Open("."); err == nil {
		f.Close()
		t.Fatal("closed root remains usable")
	}
}

func TestDirectoryBrowseChainsAndUnreadable(t *testing.T) {
	s := newTestServer(t)
	h := s.homeDir
	if err := os.Mkdir(filepath.Join(h, "inside"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(h, "locked"), 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(h, "locked"), 0700) })
	if err := os.Symlink("inside", filepath.Join(h, "one")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(filepath.Join(h, "one"), filepath.Join(h, "two")); err != nil {
		t.Fatal(err)
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(filepath.Join(h, "two")), "")
	var got directoryListing
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if r.Code == http.StatusOK {
			t.Fatal("Windows custom link chain unexpectedly accepted")
		}
	} else if r.Code != 200 || got.Current != filepath.Join(h, "inside") {
		t.Fatalf("chain: %d %+v", r.Code, got)
	}
	if f, err := os.Open(filepath.Join(h, "locked")); err == nil {
		f.Close()
		t.Skip("process can read mode-000 directory")
	}
	r = request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(filepath.Join(h, "locked")), "")
	if r.Code == 200 {
		t.Fatal("unreadable directory accepted")
	}
}

func TestDirectoryInitialLocationAndNoMutation(t *testing.T) {
	for _, which := range []string{"home", "inside", "outside"} {
		t.Run(which, func(t *testing.T) {
			s := newTestServer(t)
			h := s.homeDir
			project := h
			if which == "inside" {
				project = filepath.Join(h, "project")
				if err := os.Mkdir(project, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if which == "outside" {
				project = t.TempDir()
			}
			if _, err := s.registerProject(project); err != nil {
				t.Fatal(err)
			}
			before := s.project
			s.plans["keep"] = nil
			s.syncPlans["keep"] = nil
			r := request(t, s, http.MethodGet, "/api/v1/directories", "")
			var got directoryListing
			if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := project
			if which == "outside" {
				want = h
			}
			if r.Code != 200 || got.Current != want {
				t.Fatalf("initial: %d %q, want %q", r.Code, got.Current, want)
			}
			if s.project != before || len(s.plans) != 1 || len(s.syncPlans) != 1 {
				t.Fatal("browse mutated session state")
			}
		})
	}
}

func TestDirectoryBrowseRejectsOriginalLinkReplacedBeforeFinalOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows rejects links before final open")
	}
	s := newTestServer(t)
	h := s.homeDir
	link := filepath.Join(h, "alias")
	if err := os.Mkdir(filepath.Join(h, "target"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", link); err != nil {
		t.Skip(err)
	}
	s.beforeDirectoryOpen = func() {
		s.beforeDirectoryOpen = nil
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("missing", link); err != nil {
			t.Fatal(err)
		}
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(link), "")
	if r.Code == http.StatusOK {
		t.Fatalf("replaced link accepted: %s", r.Body.String())
	}
}

func TestDirectoryBrowseOrdinaryDirectories(t *testing.T) {
	s := newTestServer(t)
	child := filepath.Join(s.homeDir, "ordinary")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(child), "")
	if r.Code != 200 {
		t.Fatalf("ordinary directory rejected: %d %s", r.Code, r.Body.String())
	}
}

func TestDirectoryBrowseRejectsLinkReplacedBeforeResponse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows rejects custom links")
	}
	s := newTestServer(t)
	h := s.homeDir
	link := filepath.Join(h, "alias")
	if err := os.Mkdir(filepath.Join(h, "target"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", link); err != nil {
		t.Fatal(err)
	}
	s.beforeDirectoryResponse = func() {
		s.beforeDirectoryResponse = nil
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("missing", link); err != nil {
			t.Fatal(err)
		}
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(link), "")
	if r.Code == 200 {
		t.Fatalf("replaced link accepted: %s", r.Body.String())
	}
}
