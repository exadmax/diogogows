package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var updStable = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var updSnapshot = regexp.MustCompile(`^release-[0-9]+$`)

var updZetaFiles = map[string]string{"zeta.js": "package/source/zeta.js"}
var updDosFiles = map[string]string{"js-dos.js": "package/dist/js-dos.js", "js-dos.css": "package/dist/js-dos.css"}
var updEngineFiles = map[string]string{
	"emulators/emulators.js":   "package/dist/emulators.js",
	"emulators/wdosbox.js":     "package/dist/wdosbox.js",
	"emulators/wdosbox.wasm":   "package/dist/wdosbox.wasm",
	"emulators/wdosbox-x.js":   "package/dist/wdosbox-x.js",
	"emulators/wdosbox-x.wasm": "package/dist/wdosbox-x.wasm",
	"emulators/wlibzip.js":     "package/dist/wlibzip.js",
	"emulators/wlibzip.wasm":   "package/dist/wlibzip.wasm",
}

type updAssetsState struct {
	Dir      string            `json:"dir"`
	Versions map[string]string `json:"versions"`
}

func updGroup(id string) string {
	switch id {
	case "zetajs":
		return "zetajs"
	case "js-dos", "emulators":
		return "js-dos"
	}
	return ""
}

func (d *deskAPI) assetsRoot(group string) string { return filepath.Join(d.overlayDir(), group) }

func (d *deskAPI) activeAssets(group string, built map[string]string) updAssetsState {
	b, err := os.ReadFile(filepath.Join(d.assetsRoot(group), "active.json"))
	var s updAssetsState
	if err != nil || json.Unmarshal(b, &s) != nil || !updSnapshot.MatchString(s.Dir) {
		return updAssetsState{}
	}
	ids := []string{group}
	if group == "js-dos" {
		ids = append(ids, "emulators")
	}
	for _, id := range ids {
		v := s.Versions[id]
		if !updStable.MatchString(v) || (built[id] != "" && semCmp(v, built[id]) < 0) {
			return updAssetsState{}
		}
	}
	return s
}

// Gather only known regular files, in a bounded archive. Never write a path supplied by npm.
func updReadAssets(raw []byte, files map[string]string) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	lim := &io.LimitedReader{R: gz, N: 96 << 20}
	tr := tar.NewReader(lim)
	want := make(map[string]string, len(files))
	for out, in := range files {
		want[in] = out
	}
	got := make(map[string][]byte, len(files))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		out, ok := want[h.Name]
		if !ok {
			continue
		}
		if got[out] != nil || h.Typeflag != tar.TypeReg || h.Size < 1 || h.Size > 20<<20 {
			return nil, fmt.Errorf("arquivo inesperado: %s", out)
		}
		b, e := io.ReadAll(tr)
		if e != nil || int64(len(b)) != h.Size {
			return nil, fmt.Errorf("arquivo incompleto: %s", out)
		}
		if strings.HasSuffix(out, ".wasm") && (len(b) < 8 || !bytes.Equal(b[:8], []byte{0, 'a', 's', 'm', 1, 0, 0, 0})) {
			return nil, fmt.Errorf("WebAssembly inválido: %s", out)
		}
		got[out] = b
	}
	if _, err = io.Copy(io.Discard, lim); err != nil || lim.N == 0 || len(got) != len(files) {
		return nil, errors.New("o pacote não contém todos os arquivos esperados ou é grande demais")
	}
	return got, nil
}

func (d *deskAPI) updPackage(ctx context.Context, name, version string, files map[string]string) (npmDist, map[string][]byte, error) {
	var m npmDist
	if version != "latest" && !updStable.MatchString(version) {
		return m, nil, errors.New("versão incompatível")
	}
	client := *d.upd.cli
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	u := deskUpdates{cli: &client}
	if err := u.getJSON(ctx, updNPMBase+"/"+name+"/"+version, &m); err != nil {
		return m, nil, err
	}
	url := updNPMBase + "/" + name + "/-/" + name + "-" + m.Version + ".tgz"
	if !updStable.MatchString(m.Version) || (version != "latest" && version != m.Version) || m.Dist.Tarball != url || !strings.HasPrefix(m.Dist.Integrity, "sha512-") {
		return m, nil, errors.New("o registro não trouxe um pacote verificável")
	}
	sum, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(m.Dist.Integrity, "sha512-"))
	if err != nil || len(sum) != sha512.Size {
		return m, nil, errors.New("hash inválido")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return m, nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return m, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return m, nil, fmt.Errorf("o download respondeu %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (40<<20)+1))
	if err != nil || len(raw) > 40<<20 {
		return m, nil, errors.New("pacote incompleto ou grande demais")
	}
	actual := sha512.Sum512(raw)
	if !bytes.Equal(actual[:], sum) {
		return m, nil, errors.New("o hash do pacote não confere")
	}
	f, err := updReadAssets(raw, files)
	return m, f, err
}

func (d *deskAPI) updApplyAssets(ctx context.Context, group string) (map[string]string, error) {
	return d.updApplyAssetsVersion(ctx, group, "latest")
}

func (d *deskAPI) updApplyAssetsVersion(ctx context.Context, group, version string) (map[string]string, error) {
	spec := updZetaFiles
	if group == "js-dos" {
		spec = updDosFiles
	}
	m, files, err := d.updPackage(ctx, group, version, spec)
	if err != nil {
		return nil, err
	}
	versions := map[string]string{group: m.Version}
	if group == "js-dos" {
		v := m.DevDependencies["emulators"]
		if v == "" {
			v = m.Dependencies["emulators"]
		}
		if !updStable.MatchString(v) {
			return nil, errors.New("o js-dos não declara uma versão exata do motor; nada foi instalado")
		}
		engine, assets, err := d.updPackage(ctx, "emulators", v, updEngineFiles)
		if err != nil {
			return nil, err
		}
		versions["emulators"] = engine.Version
		for k, b := range assets {
			files[k] = b
		}
	}
	changed := false
	for id, v := range versions {
		installed, _ := d.updInstalled(updComp{ID: id, Manifest: id})
		if installed == "" {
			changed = true
			continue
		}
		if semCmp(v, installed) < 0 {
			return nil, errors.New("o pacote contém uma versão anterior à instalada")
		}
		if semCmp(v, installed) > 0 {
			changed = true
		}
	}
	if !changed {
		return versions, nil
	}
	root := d.assetsRoot(group)
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(root, "release-")
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(dir)
		}
	}()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		if err = os.WriteFile(path, body, 0600); err != nil {
			return nil, err
		}
	}
	b, err := json.Marshal(updAssetsState{Dir: filepath.Base(dir), Versions: versions})
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(root, "active-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	closeErr := tmp.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = os.Rename(tmp.Name(), filepath.Join(root, "active.json")); err != nil {
		return nil, err
	}
	committed = true
	return versions, nil
}

func updServeAsset(w http.ResponseWriter, r *http.Request, path, name string) {
	kind := mime.TypeByExtension(filepath.Ext(name))
	if strings.HasSuffix(name, ".wasm") {
		kind = "application/wasm"
	}
	if kind != "" {
		w.Header().Set("Content-Type", kind)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, path)
}

func (d *deskAPI) registerUpdateAssets(mux *http.ServeMux) {
	mux.HandleFunc("GET /vendor/js-dos/current.json", func(w http.ResponseWriter, r *http.Request) {
		release := d.activeAssets("js-dos", d.vendorManifest()).Dir
		if release == "" {
			release = "factory"
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"release": release})
	})
	for group, maps := range map[string][]map[string]string{"zetajs": {updZetaFiles}, "js-dos": {updDosFiles, updEngineFiles}} {
		for _, files := range maps {
			for name := range files {
				mux.HandleFunc("GET /vendor/"+group+"/"+name, func(w http.ResponseWriter, r *http.Request) {
					rel := filepath.FromSlash(name)
					path := filepath.Join(d.staticDir, "vendor", group, rel)
					if s := d.activeAssets(group, d.vendorManifest()); s.Dir != "" {
						path = filepath.Join(d.assetsRoot(group), s.Dir, rel)
					}
					updServeAsset(w, r, path, name)
				})
				if group != "js-dos" {
					continue
				}
				mux.HandleFunc("GET /vendor/js-dos/build/{release}/"+name, func(w http.ResponseWriter, r *http.Request) {
					release := r.PathValue("release")
					rel := filepath.FromSlash(name)
					if release == "factory" {
						updServeAsset(w, r, filepath.Join(d.staticDir, "vendor", "js-dos", rel), name)
						return
					}
					if !updSnapshot.MatchString(release) {
						http.NotFound(w, r)
						return
					}
					updServeAsset(w, r, filepath.Join(d.assetsRoot("js-dos"), release, rel), name)
				})
			}
		}
	}
}
