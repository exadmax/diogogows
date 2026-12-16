package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTransferWithEdge(t *testing.T) {
	edge := os.Getenv("DIOGOWS_TEST_EDGE")
	if edge == "" {
		t.Skip("set DIOGOWS_TEST_EDGE to run browser test")
	}
	e := newDK(t, DeskConfig{})
	e.addUser("demo", "demo-password", false, false, false)
	c := e.login("demo", "demo-password")
	sample := "\x00demo\xff"
	if w := e.req("PUT", "/api/desk/fs/file?space=home&path=/sample.bin", []byte(sample), c); w.Code != 200 {
		t.Fatal(w.Code)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", e.h)
	mux.Handle("/", http.FileServer(http.Dir("../www")))
	page, err := os.ReadFile("../www/desktop.html")
	if err != nil {
		t.Fatal(err)
	}
	mux.HandleFunc("/fixture", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: deskCookie, Value: c, Path: "/", HttpOnly: true})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(strings.Replace(string(page), `<script src="js/desktop/boot.js"></script>`, testTransferScript, 1)))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, edge, "--headless", "--disable-gpu", "--no-first-run", "--disable-background-networking", "--window-size=480,700", "--virtual-time-budget=15000", "--user-data-dir="+filepath.Join(t.TempDir(), "profile"), "--dump-dom", srv.URL+"/fixture").Output()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	i := strings.Index(s, "<output id=\"result\">")
	if i < 0 {
		t.Fatal("missing result")
	}
	s = s[i:]
	s = s[:strings.Index(s, "</output>")]
	if !strings.HasSuffix(s, "PASS") {
		t.Fatal(s)
	}
	for _, p := range []string{"/dest/sample.bin", "/dest/renamed.bin"} {
		w := e.req("GET", "/api/desk/fs/read?space=home&mode=download&path="+p, nil, c)
		if w.Code != 200 || w.Body.String() != sample {
			t.Fatal("bytes", p, w.Code)
		}
	}
	if w := e.req("GET", "/api/desk/fs/read?space=home&mode=download&path=/renamed.bin", nil, c); w.Code != 404 {
		t.Fatal("move kept source", w.Code)
	}
}

const testTransferScript = `<output id="result">running</output><script>
(async()=>{
 window.prompt=()=>{throw Error('native prompt')};
 const q=s=>document.querySelector(s), btn=(s,root=document)=>[...root.querySelectorAll('button')].find(b=>b.textContent===s);
 const until=async(fn,label)=>{for(let i=0;i<150;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}throw Error(label)};
 const dialog=()=>q('dialog[open]'), row=name=>[...document.querySelectorAll('tr.f')].find(r=>r.querySelector('td.n').textContent.endsWith(' '+name));
 DK.apps.find(a=>a.id==='explorer').open();await until(()=>row('sample.bin'),'explorer');
 const mkdir=[...document.querySelectorAll('button')].find(b=>b.textContent.includes('Nova pasta'));mkdir.click();
 let i=dialog().querySelector('input');i.value='dest';i.form.requestSubmit();await until(()=>row('dest'),'mkdir');
 async function choose(action,name){
  btn(action,row(name)).click();await until(()=>dialog()?.querySelector('option[value="/dest"]'),'list');
  dialog().querySelector('select').value='/dest';btn('Abrir pasta',dialog()).click();await until(()=>dialog().querySelector('p').textContent==='Destino: /dest','open');
 }
 await choose('Copiar','sample.bin');btn('Cancelar',dialog()).click();
 const list=()=>DK.api('GET','/fs/list?space=home&path=/dest');if((await list()).entries.length)throw Error('cancel wrote');
 await choose('Copiar','sample.bin');let ok=btn('Copiar aqui',dialog());ok.click();ok.click();await until(()=>!dialog(),'copy');
 await choose('Mover','sample.bin');btn('Mover aqui',dialog()).click();await until(()=>dialog()?.querySelector('.err').textContent,'collision');
 btn('Cancelar',dialog()).click();btn('Renomear',row('sample.bin')).click();i=dialog().querySelector('input');if(i.value!=='sample.bin')throw Error('prefill');i.value='renamed.bin';i.form.requestSubmit();await until(()=>row('renamed.bin'),'rename');
 await choose('Mover','renamed.bin');btn('Mover aqui',dialog()).click();await until(()=>!dialog()&&!row('renamed.bin'),'move');
 document.getElementById('result').textContent='PASS';
})().catch(e=>document.getElementById('result').textContent=e.message)
</script>`
