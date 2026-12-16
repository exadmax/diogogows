package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testAssetTar(t *testing.T, files map[string]string, prefix string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for name, path := range files {
		body := []byte(prefix + name)
		if strings.HasSuffix(name, ".wasm") {
			body = append([]byte{0, 'a', 's', 'm', 1, 0, 0, 0}, body...)
		}
		if err := tw.WriteHeader(&tar.Header{Name: path, Typeflag: tar.TypeReg, Mode: 0644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDiogowsUpdateAssets(t *testing.T) {
	zeta := testAssetTar(t, updZetaFiles, "new ")
	dos := testAssetTar(t, updDosFiles, "new ")
	engine := testAssetTar(t, updEngineFiles, "new ")
	incomplete := testAssetTar(t, map[string]string{"emulators.js": "package/dist/emulators.js"}, "only ")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := map[string]struct {
			ver string
			b   []byte
		}{
			"zetajs":    {"1.3.0", zeta},
			"js-dos":    {"8.5.4", dos},
			"emulators": {"8.5.3", engine},
		}
		parts := strings.Split(r.URL.Path, "/")
		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}
		name := parts[1]
		p, ok := data[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		path := "/" + name + "/-/" + name + "-" + p.ver + ".tgz"
		if r.URL.Path == path {
			_, _ = w.Write(p.b)
			return
		}
		if (name == "emulators" && parts[2] != "8.5.3") || (name != "emulators" && parts[2] != "latest" && !(name == "js-dos" && parts[2] == "8.5.4")) {
			http.NotFound(w, r)
			return
		}
		h := sha512.Sum512(p.b)
		if name == "zetajs" && bytes.Equal(p.b, incomplete) {
			h = sha512.Sum512(engine)
		}
		m := map[string]any{"version": p.ver, "dist": map[string]string{"tarball": srv.URL + path, "integrity": "sha512-" + base64.StdEncoding.EncodeToString(h[:])}}
		if name == "js-dos" {
			m["devDependencies"] = map[string]string{"emulators": "8.5.3"}
		}
		_ = json.NewEncoder(w).Encode(m)
	}))
	defer srv.Close()
	orig := updNPMBase
	updNPMBase = srv.URL
	defer func() { updNPMBase = orig }()
	e := newDK(t, DeskConfig{})
	e.d.upd.cli = srv.Client()
	e.d.staticDir = filepath.Join(e.tmp, "www")
	write := func(path, body string) {
		t.Helper()
		f := filepath.Join(e.d.staticDir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("vendor/components.json", `{"zetajs":"1.2.0","js-dos":"8.5.3","emulators":"8.5.2"}`)
	write("vendor/zetajs/zeta.js", "factory zeta")
	write("vendor/js-dos/js-dos.js", "factory dos")
	write("vendor/js-dos/emulators/emulators.js", "factory engine")
	e.addUser("adm", "senha-do-adm", true, false, false)
	e.addUser("ana", "senha-da-ana", false, false, false)
	admin, user := e.login("adm", "senha-do-adm"), e.login("ana", "senha-da-ana")
	expect := func(method, path, session string, code int, body string) {
		t.Helper()
		w := e.req(method, path, nil, session)
		if w.Code != code || !strings.Contains(w.Body.String(), body) {
			t.Fatalf("%s %s = %d %s; queria %d com %q", method, path, w.Code, w.Body.String(), code, body)
		}
	}
	zetaPath := "/api/desk/updates/zetajs/apply"
	dosPath := "/api/desk/updates/js-dos/apply"
	expect("POST", zetaPath, user, 403, "")
	zeta = incomplete
	expect("POST", zetaPath, admin, 502, "hash")
	expect("GET", "/vendor/zetajs/zeta.js", "", 200, "factory zeta")
	zeta = testAssetTar(t, updZetaFiles, "new ")
	expect("POST", zetaPath, admin, 200, `"installed":"1.3.0"`)
	expect("GET", "/vendor/zetajs/zeta.js", "", 200, "new zeta.js")
	expect("POST", "/api/desk/updates/zetajs/revert", admin, 200, `"installed":"1.2.0"`)
	expect("GET", "/vendor/zetajs/zeta.js", "", 200, "factory zeta")
	engine = incomplete
	expect("POST", dosPath, admin, 502, "arquivos esperados")
	expect("GET", "/vendor/js-dos/js-dos.js", "", 200, "factory dos")
	expect("GET", "/vendor/js-dos/emulators/emulators.js", "", 200, "factory engine")
	e.d.upd.res["js-dos"] = updResult{Latest: "8.5.4"}
	e.d.autoApplyDOS(context.Background())
	expect("GET", "/vendor/js-dos/current.json", "", 200, "factory")
	engine = testAssetTar(t, updEngineFiles, "new ")
	e.d.autoApplyDOS(context.Background())
	expect("GET", "/api/desk/updates", admin, 200, `"installed":"8.5.4"`)
	expect("GET", "/vendor/js-dos/js-dos.js", "", 200, "new js-dos.js")
	expect("GET", "/vendor/js-dos/emulators/emulators.js", "", 200, "new emulators/emulators.js")
	w := e.req("GET", "/vendor/js-dos/emulators/wdosbox.wasm", nil, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/wasm" {
		t.Fatalf("WASM: %d %v", w.Code, w.Header())
	}
	expect("GET", "/vendor/js-dos/current.json", "", 200, "release-")
	var snap struct{ Release string }
	if err := json.Unmarshal(e.req("GET", "/vendor/js-dos/current.json", nil, "").Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	expect("POST", "/api/desk/updates/js-dos/revert", admin, 200, `"installed":"8.5.2"`)
	e.d.autoApplyDOS(context.Background())
	expect("GET", "/vendor/js-dos/current.json", "", 200, "factory")
	expect("GET", "/vendor/js-dos/build/"+snap.Release+"/emulators/emulators.js", "", 200, "new emulators/emulators.js")
	expect("GET", "/vendor/js-dos/build/factory/emulators/emulators.js", "", 200, "factory engine")
	expect("GET", "/vendor/js-dos/build/"+snap.Release+"/active.json", "", 404, "")

	expect("GET", "/vendor/js-dos/js-dos.js", "", 200, "factory dos")
	expect("GET", "/vendor/js-dos/emulators/emulators.js", "", 200, "factory engine")
}
