//go:build darwin || linux

package webconsole

import (
	"golang.org/x/sys/unix"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirectoryBrowseRejectsFIFOReplacementWithoutBlocking(t *testing.T) {
	s := newTestServer(t)
	h := s.homeDir
	path := filepath.Join(h, "dir")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	s.beforeDirectoryOpen = func() {
		s.beforeDirectoryOpen = nil
		if err := os.Rename(path, path+"-old"); err != nil {
			panic(err)
		}
		if err := unix.Mkfifo(path, 0600); err != nil {
			panic(err)
		}
	}
	done := make(chan int, 1)
	go func() {
		r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(path), "")
		done <- r.Code
	}()
	select {
	case code := <-done:
		if code == 200 {
			t.Fatal("FIFO accepted")
		}
	case <-time.After(time.Second):
		t.Fatal("FIFO open blocked")
	}
}

func TestDirectoryBrowseLinkNameWithBackslash(t *testing.T) {
	s := newTestServer(t)
	h := s.homeDir
	if err := os.Mkdir(filepath.Join(h, "target"), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(h, `alias\part`)
	if err := os.Symlink("target", link); err != nil {
		t.Fatal(err)
	}
	r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(link), "")
	if r.Code != 200 {
		t.Fatalf("backslash link rejected: %d %s", r.Code, r.Body.String())
	}
}

func TestDirectoryBrowseRejectsFIFOParentBeforeLinkRead(t *testing.T) {
	s := newTestServer(t)
	h := s.homeDir
	parent := filepath.Join(h, "dir")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", filepath.Join(parent, "link")); err != nil {
		t.Fatal(err)
	}
	s.beforeDirectoryParentOpen = func() {
		s.beforeDirectoryParentOpen = nil
		if err := os.Rename(parent, parent+"-old"); err != nil {
			panic(err)
		}
		if err := unix.Mkfifo(parent, 0600); err != nil {
			panic(err)
		}
	}
	done := make(chan int, 1)
	go func() {
		r := request(t, s, http.MethodGet, "/api/v1/directories?path="+url.QueryEscape(filepath.Join(parent, "link")), "")
		done <- r.Code
	}()
	select {
	case code := <-done:
		if code == 200 {
			t.Fatal("FIFO parent accepted")
		}
	case <-time.After(time.Second):
		t.Fatal("FIFO parent blocked")
	}
}
