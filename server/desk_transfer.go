package main

import (
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Pin the requested directory before publishing anything in it.
func (l localFS) transferDir(p string) (*os.Root, error) {
	if l.root == "" {
		dir, err := l.real(p)
		if err != nil {
			return nil, err
		}
		return os.OpenRoot(dir)
	}
	root, err := os.OpenRoot(l.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	rel := strings.TrimPrefix(cleanAPIPath(p), "/")
	if rel == "" {
		rel = "."
	}
	return root.OpenRoot(filepath.FromSlash(rel))
}

func (l localFS) copyFile(ctx context.Context, from, to string, limit int64) error {
	src, err := l.transferDir(path.Dir(from))
	if err != nil {
		return err
	}
	defer src.Close()
	name := path.Base(from)
	info, err := src.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fsErr(400, "selecione um arquivo regular")
	}
	f, err := src.OpenFile(name, os.O_RDONLY|transferNonblock, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return fsErr(409, "a origem mudou")
	}
	dst, err := l.transferDir(path.Dir(to))
	if err != nil {
		return err
	}
	defer dst.Close()
	tmp := ".desk-" + rand.Text() + ".part"
	out, err := dst.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dst.Remove(tmp)
	n, err := io.Copy(out, io.LimitReader(f, limit+1))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n > limit {
		return fsErr(413, "arquivo maior que o limite")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// Link publishes the complete file only when the destination is free.
	return dst.Link(tmp, path.Base(to))
}

func (d *deskAPI) fsCopy(w http.ResponseWriter, r *http.Request, u *DeskUser) {
	var in struct {
		Space, From, To string
		Sudo            bool
	}
	if !deskDecode(w, r, &in) {
		return
	}
	from, to := cleanAPIPath(in.From), cleanAPIPath(in.To)
	if from == "/" || to == "/" || !validName(path.Base(from)) || !validName(path.Base(to)) {
		deskErr(w, 400, "caminho inválido")
		return
	}
	be, ok := d.backend(w, r, u, in.Space, in.Sudo, "copy", from+" -> "+to)
	if !ok {
		return
	}
	local, ok := be.(localFS)
	if !ok {
		deskErr(w, 403, "saia do sudo para copiar arquivos")
		return
	}
	if err := local.copyFile(r.Context(), from, to, d.maxUp); err != nil {
		fsFail(w, osErr(err))
		return
	}
	writeStatus(w, 201, map[string]bool{"ok": true})
}

func (l localFS) renameExclusive(from, to string) error {
	src, err := l.transferDir(path.Dir(from))
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := l.transferDir(path.Dir(to))
	if err != nil {
		return err
	}
	defer dst.Close()
	a, err := src.Open(".")
	if err != nil {
		return err
	}
	defer a.Close()
	b, err := dst.Open(".")
	if err != nil {
		return err
	}
	defer b.Close()
	return renameNoReplace(a, path.Base(from), b, path.Base(to))
}
