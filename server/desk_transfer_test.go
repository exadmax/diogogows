package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExplorerTransferAPI(t *testing.T) {
	e := newDK(t, DeskConfig{})
	e.addUser("ana", "test-password", false, false, false)
	cookie := e.login("ana", "test-password")
	put := func(p, data string) {
		t.Helper()
		w := e.req("PUT", "/api/desk/fs/file?space=home&path="+p, []byte(data), cookie)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	req := func(op, src, dst, session string) int {
		return e.req("POST", "/api/desk/fs/"+op, map[string]string{"space": "home", "from": src, "to": dst}, session).Code
	}
	read := func(p string, code int, want string) {
		t.Helper()
		w := e.req("GET", "/api/desk/fs/read?space=home&mode=download&path="+p, nil, cookie)
		if w.Code != code || (code == 200 && w.Body.String() != want) {
			t.Fatalf("read %s: %d", p, w.Code)
		}
	}
	const data = "\x00\xffdemo"
	put("/sample", data)
	put("/taken", "original")
	if req("copy", "/sample", "/copy", "") != 401 {
		t.Fatal("unauthenticated copy")
	}
	if code := req("copy", "/sample", "/copy", cookie); code != 201 {
		t.Fatal("copy", code)
	}
	read("/sample", 200, data)
	read("/copy", 200, data)
	for _, op := range []string{"copy", "move"} {
		if req(op, "/sample", "/taken", cookie) != 409 {
			t.Fatal("collision", op)
		}
		read("/taken", 200, "original")
		read("/sample", 200, data)
	}
	if req("move", "/sample", "/moved", cookie) != 200 {
		t.Fatal("move")
	}
	read("/moved", 200, data)
	read("/sample", 404, "")
}
func TestExplorerConcurrentDestination(t *testing.T) {
	for _, move := range []bool{false, true} {
		l := localFS{root: t.TempDir()}
		results := make(chan error, 2)
		for _, name := range []string{"a", "b"} {
			if err := os.WriteFile(filepath.Join(l.root, name), []byte(name), 0600); err != nil {
				t.Fatal(err)
			}
			go func() {
				if move {
					results <- l.renameExclusive("/"+name, "/target")
				} else {
					results <- l.copyFile(t.Context(), "/"+name, "/target", 10)
				}
			}()
		}
		won := 0
		for range 2 {
			err := <-results
			if err == nil {
				won++
			} else if !errors.Is(err, os.ErrExist) {
				t.Fatal(err)
			}
		}
		if won != 1 {
			t.Fatal("successful transfers", won)
		}
		v, err := os.ReadFile(filepath.Join(l.root, "target"))
		if err != nil || (string(v) != "a" && string(v) != "b") {
			t.Fatal("unexpected bytes", err)
		}
	}
}
func TestExplorerOutsideLink(t *testing.T) {
	l := localFS{root: t.TempDir()}
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(l.root, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(l.root, "src"), []byte("demo"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.copyFile(t.Context(), "/src", "/link/dst", 100); err == nil {
		t.Fatal("outside copy")
	}
	if err := l.renameExclusive("/src", "/link/dst"); err == nil {
		t.Fatal("outside move")
	}
	if _, err := os.Stat(filepath.Join(other, "dst")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
