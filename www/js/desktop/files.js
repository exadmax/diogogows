(function (DK) {
  // Explorer: "Meus arquivos" (pasta própria de cada usuário) e "Computador" (arquivos do servidor, com sudo opcional, para quem tem permissão).
  // Também serve de seletor de arquivo para os visualizadores (opção pick).
  const el = DK.el;

  const TEXT_EXT = ['.txt', '.log', '.md', '.json', '.csv', '.tsv', '.ini', '.env', '.conf', '.cfg', '.properties', '.yaml', '.yml', '.toml',
    '.xml', '.html', '.htm', '.config', '.csproj', '.xaml', '.css', '.js', '.ts', '.cs', '.java', '.go', '.py', '.sh', '.ps1', '.bat', '.sql', '.c', '.cpp', '.php', '.service', '.list', '.rules'];
  const IMG_EXT = ['.png', '.jpg', '.jpeg', '.gif', '.webp', '.bmp'];
  const OFFICE_ONLY = ['.doc', '.dot', '.rtf', '.xls', '.xlt', '.ppt', '.pot', '.odg'];
  const VIDEO_EXT = ['.mp4', '.m4v', '.webm', '.mkv', '.mov', '.ogv', '.avi', '.wmv', '.ts', '.mp3', '.m4a', '.ogg', '.wav', '.flac'];

  DK.TEXT_EXT = TEXT_EXT;
  // it = { type: 'dir'|'file'|'other', name }
  DK.kindOf = function (it) {
    if (it.type === 'dir') return 'folder';
    const e = DK.extOf(it.name);
    if (TEXT_EXT.indexOf(e) >= 0) return 'text';
    if (IMG_EXT.indexOf(e) >= 0) return 'image';
    if (e === '.pdf') return 'pdf';
    if (e === '.docx' || e === '.odt') return 'doc';
    if (e === '.xlsx' || e === '.ods') return 'sheet';
    if (e === '.pptx' || e === '.odp') return 'slide';
    if (OFFICE_ONLY.indexOf(e) >= 0) return 'office';      // formatos que só o LibreOffice completo abre (LiteOffice Completo)
    if (e === '.zip') return 'zip';
    if (e === '.jsdos') return 'program';
    if (VIDEO_EXT.indexOf(e) >= 0) return 'video';
    return 'other';
  };
  DK.iconOf = it => ({ folder: '📁', text: '📝', image: '🖼️', pdf: '📕', doc: '📘', sheet: '📗', slide: '📙', office: '🏢', program: '🕹️', zip: '🗜️', video: '🎬', other: '📄' })[DK.kindOf(it)];

  // Abre um arquivo no aplicativo certo. siblings = itens da mesma pasta (anterior/próxima nas imagens e no vídeo).
  DK.openFile = function (it, siblings) {
    switch (DK.kindOf(it)) {
      case 'folder': DK.explorerApp({ space: it.space, sudo: it.sudo, path: it.path }); break;
      case 'text': DK.notepadApp({ item: it }); break;
      case 'image': DK.imageApp({ item: it, siblings: siblings }); break;
      case 'pdf': DK.pdfApp({ item: it }); break;
      case 'doc': DK.docApp({ item: it }); break;
      case 'sheet': DK.sheetApp({ item: it }); break;
      case 'slide': DK.slideApp({ item: it }); break;
      case 'office': DK.officeApp({ item: it }); break;
      case 'zip': DK.zipApp({ item: it }); break;
      case 'program': DK.installProgramApp(it); break;
      case 'video': DK.videoApp({ item: it, siblings: siblings }); break;
      default: location.href = DK.fileUrl(it, 'download');
    }
  };

  const canMachine = () => !!(DK.me && DK.me.shell && (DK.me.is_admin || DK.me.can_explorer));
  DK.canMachine = canMachine;

  // o: { space, sudo, path, pick: 'image'|'pdf'|'text'|'video'|'any', title, onPick(item), key }
  DK.explorerApp = function (o) {
    o = o || {};
    const key = o.key || (o.pick ? 'pick:' + DK.nextDocId() : 'explorer' + (o.path ? ':' + (o.space || 'home') + ':' + (o.sudo ? 's:' : '') + o.path : ''));
    return DK.openWindow(key, o.title || 'Explorer', (body, win) => {
      body.className = 'body flush';
      const st = { space: o.space || 'home', sudo: !!o.sudo, path: o.path || '/', parent: '', entries: [] };
      const crumbs = el('div', { className: 'crumbs' });
      const flist = el('div', { className: 'flist' });
      const status = el('div', { className: 'status' });
      const up = el('button', { textContent: '⬆ Subir' });
      const nf = el('button', { textContent: '📁 Nova pasta' });
      const nt = el('button', { textContent: '📝 Novo texto' });
      const nd = el('button', { textContent: '📘 Novo documento', title: 'Documento do LiteOffice: Word (.docx) ou LibreOffice (.odt)' });
      const ns = el('button', { textContent: '📗 Nova planilha', title: 'Planilha do LiteOffice: Excel (.xlsx) ou LibreOffice (.ods)' });
      const np = el('button', { textContent: '📙 Nova apresentação', title: 'Apresentação do LiteOffice: PowerPoint (.pptx) ou LibreOffice (.odp)' });
      const upl = el('button', { textContent: '⬆ Enviar arquivos' });
      const file = el('input', { type: 'file', multiple: true }); file.style.display = 'none';
      const rf = el('button', { textContent: '⟳', title: 'Atualizar' });
      const sp = el('button', { textContent: '💻 Computador', title: 'Arquivos do servidor' });
      const sudo = el('button', { textContent: '🔓 sudo', title: 'Navegar e alterar como root (pede a senha de um administrador)' });
      if (!canMachine()) { sp.classList.add('hidden'); sudo.classList.add('hidden'); }
      const choose = el('button', { className: 'pri', textContent: '✔ Escolher esta pasta' });
      if (!o.pickDir) choose.classList.add('hidden');
      const tb = el('div', { className: 'tb' }, up, choose, nf, nt, nd, ns, np, upl, el('span', { className: 'sp' }), sudo, sp, rf);
      body.append(tb, crumbs, flist, status, file);

      const machine = () => st.space === 'machine';
      const ref = it => ({ space: st.space, sudo: st.sudo, path: it.path, name: it.name, size: it.size, type: it.type });
      const q = extra => '?space=' + st.space + (st.sudo ? '&sudo=1' : '') + extra;
      const guard = fn => (machine() ? DK.withUnlock('explorer', st.sudo, fn) : fn());
      const fail = e => { status.textContent = e.message; };

      function syncUi() {
        sp.textContent = machine() ? '📂 Meus arquivos' : '💻 Computador';
        sudo.classList.toggle('hidden', !machine());
        sudo.classList.toggle('sudo-on', st.sudo);
        sudo.textContent = st.sudo ? '🔒 sair do sudo' : '🔓 sudo';
        tb.classList.toggle('sudo-on', st.sudo);
        [nf, nt, nd, ns, np, upl].forEach(b => b.classList.toggle('hidden', !!o.pick));
        win.setTitle((o.title || 'Explorer') + (machine() ? ' — Computador' + (st.sudo ? ' (sudo)' : '') : ''));
      }

      function drawCrumbs() {
        crumbs.replaceChildren();
        const root = el('a', { textContent: machine() ? '💻 Computador' : '📂 Meus arquivos', onclick: () => go('/') });
        dropTarget(root, '/');
        crumbs.append(root);
        const segs = st.path.split('/').filter(Boolean);
        segs.forEach((sg, i) => {
          const p = '/' + segs.slice(0, i + 1).join('/');
          const a = el('a', { textContent: sg, onclick: () => go(p) });
          dropTarget(a, p);
          crumbs.append('›', a);
        });
      }

      function dropTarget(node, dest) {
        node.ondragover = e => { if (e.dataTransfer.types.indexOf('text/x-desk') >= 0) { e.preventDefault(); node.classList.add('dt'); } };
        node.ondragleave = () => node.classList.remove('dt');
        node.ondrop = e => {
          node.classList.remove('dt');
          const raw = e.dataTransfer.getData('text/x-desk');
          if (!raw) return;
          e.preventDefault(); e.stopPropagation();
          const src = JSON.parse(raw);
          if (src.space !== st.space || !!src.sudo !== st.sudo) { status.textContent = 'Só é possível mover dentro do mesmo espaço.'; return; }
          move(src.path, DK.joinPath(dest, DK.baseName(src.path)));
        };
      }

      async function move(from, to) {
        try { await guard(() => DK.api('POST', '/fs/move', { space: st.space, sudo: st.sudo, from: from, to: to })); load(); } catch (e) { fail(e); }
      }

      function nameDialog(item) {
        const space = item ? item.space : st.space;
        const sudoMode = item ? item.sudo : st.sudo;
        const dir = item ? item.path.slice(0, item.path.lastIndexOf('/')) || '/' : st.path;
        const title = item ? 'Renomear' : 'Nova pasta';
        const dialog = el('dialog');
        dialog.setAttribute('aria-label', title);
        const input = el('input', { value: item ? item.name : 'Nova pasta', required: true });
        const cancel = el('button', { type: 'button', textContent: 'Cancelar', onclick: () => dialog.close() });
        const ok = el('button', { type: 'submit', className: 'pri', textContent: item ? 'Renomear' : 'Criar' });
        const form = el('form', { className: 'card' }, el('h1', { textContent: title }),
          el('label', { textContent: 'Nome' }, input), el('div', { className: 'row' }, ok, cancel));
        input.oninput = () => input.setCustomValidity('');
        form.onsubmit = async event => {
          event.preventDefault();
          if (!dialog.open) return;
          const name = input.value;
          if (!name.trim() || name === '.' || name === '..' || /[\\/\x00-\x1f]/.test(name) || new TextEncoder().encode(name).length > 255) {
            input.setCustomValidity('Informe um nome válido de até 255 bytes, sem barras nem caracteres de controle.');
            input.reportValidity();
            return;
          }
          dialog.close();
          if (item && name === item.name) return;
          const dest = DK.joinPath(dir, name);
          const data = { space, sudo: sudoMode };
          const send = () => item
            ? DK.api('POST', '/fs/move', { ...data, from: item.path, to: dest })
            : DK.api('POST', '/fs/mkdir', { ...data, path: dest });
          try {
            if (space === 'machine') await DK.withUnlock('explorer', sudoMode, send);
            else await send();
            if (body.isConnected && st.space === space && st.sudo === sudoMode && st.path === dir) await load();
          } catch (e) { fail(e); }
        };
        dialog.onclose = () => dialog.remove();
        dialog.append(form);
        body.append(dialog);
        dialog.showModal();
        input.select();
        input.focus();
      }

      function transfer(item, action) {
        if (item.sudo && action === 'Copiar') { status.textContent = 'Saia do modo sudo para copiar arquivos.'; return; }
        const dialog = el('dialog', { className: 'transfer-dialog' });
        dialog.setAttribute('aria-label', action);
        const title = el('h1', { textContent: action + ' ' + item.name });
        const dest = el('p');
        const folders = el('select', { size: 6 });
        folders.setAttribute('aria-label', 'Pastas de destino');
        const error = el('div', { className: 'err' });
        error.setAttribute('role', 'alert');
        const up = el('button', { textContent: 'Subir' });
        const open = el('button', { textContent: 'Abrir pasta' });
        const ok = el('button', { className: 'pri', textContent: action + ' aqui' });
        const cancel = el('button', { textContent: 'Cancelar', onclick: () => dialog.close() });
        const run = fn => item.space === 'machine' ? DK.withUnlock('explorer', item.sudo, fn) : fn();
        const scope = { space: item.space, sudo: item.sudo };
        let current, parent, busy = false;
        function controls(locked) {
          busy = locked;
          folders.disabled = locked;
          up.disabled = locked || !parent;
          open.disabled = locked || !folders.value;
          ok.disabled = locked || !current || DK.joinPath(current, item.name) === item.path;
        }
        async function browse(path) {
          if (busy) return;
          controls(true);
          error.textContent = '';
          try {
            const query = new URLSearchParams({ space: item.space, path });
            if (item.sudo) query.set('sudo', '1');
            const data = await run(async () => {
              if (!dialog.open) throw new Error('Cancelado.');
              try { return await DK.api('GET', '/fs/list?' + query); }
              catch (e) { if (!dialog.open) throw new Error('Cancelado.'); throw e; }
            });
            current = data.path;
            parent = data.parent;
            dest.textContent = 'Destino: ' + current;
            folders.replaceChildren(...data.entries.filter(e => e.type === 'dir')
              .map(e => el('option', { value: e.path, textContent: e.name })));
            folders.selectedIndex = folders.length ? 0 : -1;
          } catch (e) { error.textContent = e.message; }
          finally { controls(false); }
        }
        up.onclick = () => browse(parent);
        open.onclick = folders.ondblclick = () => { if (folders.value) browse(folders.value); };
        ok.onclick = async () => {
          if (busy || ok.disabled) return;
          controls(true);
          cancel.disabled = true;
          dialog.oncancel = e => e.preventDefault();
          try {
            const to = DK.joinPath(current, item.name);
            await run(() => DK.api('POST', action === 'Copiar' ? '/fs/copy' : '/fs/move', { ...scope, from: item.path, to }));
            dialog.close();
            await load();
            status.textContent = (action === 'Copiar' ? 'Arquivo copiado para ' : 'Arquivo movido para ') + to;
          } catch (e) { error.textContent = e.message; }
          finally { controls(false); cancel.disabled = false; dialog.oncancel = null; }
        };
        dialog.onclose = () => dialog.remove();
        dialog.append(title, dest, folders, el('div', { className: 'row' }, up, open),
          error, el('div', { className: 'row' }, ok, cancel));
        body.append(dialog);
        dialog.showModal();
        browse(item.path.slice(0, item.path.lastIndexOf('/')) || '/');
      }

      function draw() {
        flist.replaceChildren();
        const t = el('table'), tbody = el('tbody'); t.append(tbody); flist.append(t);
        const shown = st.entries.filter(it => !o.pick || it.type === 'dir' || o.pick === 'any' || DK.kindOf(it) === o.pick || (o.pick === 'sheet' && /\.(csv|tsv)$/i.test(it.name)) || (o.pick === 'office' && DK.isOfficeFile(it)) || (o.pick === 'program' && DK.extOf(it.name) === '.zip'));
        if (!shown.length) tbody.append(el('tr', {}, el('td', { className: 'meta', textContent: o.pick ? 'Nenhum arquivo deste tipo aqui.' : 'Pasta vazia. Arraste arquivos para cá.' })));
        shown.forEach(e => {
          const it = ref(e), k = DK.kindOf(it);
          const tr = el('tr', { className: 'f', draggable: true });
          tr.ondragstart = ev => ev.dataTransfer.setData('text/x-desk', JSON.stringify({ space: st.space, sudo: st.sudo, path: e.path, name: e.name, type: e.type }));
          if (k === 'folder') dropTarget(tr, e.path);
          const open = () => {
            if (k === 'folder') go(e.path);
            else if (o.pick) { DK.closeWin(win, true); o.onPick(it); }
            else DK.openFile(it, shown.filter(x => DK.kindOf(ref(x)) === k).map(ref));
          };
          tr.append(el('td', { className: 'n', textContent: DK.iconOf(it) + ' ' + e.name, onclick: open, title: 'Clique para abrir' }),
            el('td', { className: 'meta', textContent: k === 'folder' ? '' : DK.fmtSize(e.size) }),
            el('td', { className: 'meta', textContent: DK.fmtDate(e.mtime) }));
          const rename = () => nameDialog(it);
          const del = async () => {
            if (!confirm('Apagar “' + e.name + '”' + (k === 'folder' ? ' e tudo que há dentro' : '') + '?' + (st.sudo ? '\n\nVocê está em modo sudo (root).' : ''))) return;
            try { await guard(() => DK.api('DELETE', '/fs' + q('&path=' + encodeURIComponent(e.path)))); load(); } catch (x) { fail(x); }
          };
          tr._ctx = () => o.pick ? [{ icon: '▶️', label: k === 'folder' ? 'Abrir pasta' : 'Escolher', fn: open }] : [
            { icon: '▶️', label: 'Abrir', fn: open },
            DK.kindOf(it) === 'zip' ? { icon: '📤', label: 'Extrair aqui', fn: () => DK.zipExtractHere(it) } : null,
            k !== 'folder' && DK.kindOf(it) === 'zip' ? null : { icon: '🗜️', label: 'Compactar em ZIP', fn: () => DK.zipCompress(it) },
            DK.kindOf(it) === 'image' ? { icon: '🎨', label: 'Editar no Paint', fn: () => DK.paintApp({ item: it }) } : null,
            DK.isOfficeFile(it) ? { icon: '🏢', label: 'Abrir no Office completo', fn: () => DK.officeApp({ item: it }) } : null,
            { icon: '📌', label: 'Adicionar à Área de Trabalho', fn: () => DK.deskAddFile(it) },
            '-',
            { icon: '✏️', label: 'Renomear', fn: rename },
            e.type === 'file' ? { icon: '⬇️', label: 'Baixar', fn: () => { location.href = DK.fileUrl(it, 'download'); } } : null,
            { icon: '📋', label: 'Copiar caminho', fn: () => DK.copyText(e.path) },
            '-',
            { icon: '🗑️', label: 'Apagar', fn: del, danger: true },
          ];
          const a = el('td', { className: 'a' });
          if (!o.pick) {
            a.append(el('button', { textContent: 'Renomear', onclick: rename }));
            if (it.type === 'file') {
              a.classList.add('file-actions');
              for (const action of ['Copiar', 'Mover']) {
                a.append(' ', el('button', { textContent: action, onclick: () => transfer(it, action) }));
              }
            }
            if (e.type === 'file') a.append(' ', el('a', { href: DK.fileUrl(it, 'download'), textContent: 'Baixar', download: e.name, style: 'font-size:12px' }));
            a.append(' ', el('button', { className: 'del', textContent: 'Apagar', onclick: del }));
          }
          tr.append(a); tbody.append(tr);
        });
        status.textContent = st.entries.length + ' item(ns) em ' + st.path +
          (o.pick ? ' — clique em um arquivo para abrir' : ' — arraste itens para uma pasta ou para o caminho acima para mover') + (st.sudo ? ' — modo sudo (root)' : '');
      }

      async function load() {
        syncUi(); drawCrumbs();
        try {
          const r = await guard(() => DK.api('GET', '/fs/list' + q('&path=' + encodeURIComponent(st.path))));
          st.path = r.path; st.parent = r.parent; st.entries = r.entries;
          drawCrumbs(); draw();
        } catch (e) {
          fail(e);
          if (machine() && /desligado|permissão|rede local|Cancelado/.test(e.message)) { st.space = 'home'; st.sudo = false; st.path = '/'; setTimeout(load, 0); }
        }
      }
      function go(p) { st.path = p; load(); }

      async function upload(files) {
        for (const f of files) {
          const dest = DK.joinPath(st.path, f.name);
          for (let overwrite = false; ;) {
            try {
              status.textContent = 'Enviando ' + f.name + '…';
              await guard(() => DK.api('PUT', '/fs/file' + q('&path=' + encodeURIComponent(dest) + (overwrite ? '&overwrite=1' : '')), f, true));
              break;
            } catch (e) {
              if (e.status === 409 && !overwrite && confirm('“' + f.name + '” já existe aqui. Substituir?')) { overwrite = true; continue; }
              status.textContent = f.name + ': ' + e.message; return;
            }
          }
        }
        const onFs = () => load();
      document.addEventListener('dkfs', onFs);
      win._onClose = () => document.removeEventListener('dkfs', onFs);
      load();
      }

      sp.onclick = async () => {
        if (machine()) { st.space = 'home'; st.sudo = false; st.path = '/'; load(); return; }
        try { await DK.ensureMachine('explorer'); } catch (e) { if (e.message !== 'Cancelado.') fail(e); return; }
        st.space = 'machine'; st.path = '/'; load();
      };
      sudo.onclick = async () => {
        if (st.sudo) { st.sudo = false; load(); return; }
        try { await DK.ensureSudo('explorer'); } catch (e) { if (e.message !== 'Cancelado.') fail(e); return; }
        st.sudo = true; load();
      };
      up.onclick = () => { if (st.parent) go(st.parent); };
      rf.onclick = load;
      nf.onclick = () => nameDialog();
      nt.onclick = () => DK.notepadApp({ dir: { space: st.space, sudo: st.sudo, path: st.path }, onSaved: load });
      nd.onclick = () => DK.docApp({ dir: { space: st.space, sudo: st.sudo, path: st.path }, onSaved: load });
      ns.onclick = () => DK.sheetApp({ dir: { space: st.space, sudo: st.sudo, path: st.path }, onSaved: load });
      np.onclick = () => DK.slideApp({ dir: { space: st.space, sudo: st.sudo, path: st.path }, onSaved: load });
      upl.onclick = () => file.click();
      file.onchange = () => { upload([].slice.call(file.files)); file.value = ''; };
      flist.ondragover = e => { if (e.dataTransfer.types.indexOf('Files') >= 0) { e.preventDefault(); flist.classList.add('on'); } };
      flist.ondragleave = () => flist.classList.remove('dragover'), flist.ondragleave = () => flist.classList.remove('on');
      flist.ondrop = e => { flist.classList.remove('on'); if (!o.pick && e.dataTransfer.files.length) { e.preventDefault(); upload([].slice.call(e.dataTransfer.files)); } };
      choose.onclick = () => { DK.closeWin(win, true); o.onPick({ space: st.space, sudo: false, path: st.path, name: st.path === '/' ? (machine() ? 'Computador' : 'Meus arquivos') : DK.baseName(st.path), type: 'dir' }); };
      flist._ctx = () => o.pick ? [{ icon: '⬆️', label: 'Subir', fn: up.onclick }, { icon: '🔄', label: 'Atualizar', fn: load }] : [
        { icon: '📁', label: 'Nova pasta', fn: nf.onclick },
        { icon: '📝', label: 'Novo texto', fn: nt.onclick },
        { icon: '📘', label: 'Novo documento', fn: nd.onclick },
        { icon: '⬆️', label: 'Enviar arquivos…', fn: upl.onclick },
        '-',
        { icon: '⬆', label: 'Subir uma pasta', fn: up.onclick },
        { icon: '🔄', label: 'Atualizar', fn: load },
      ];
      win._refresh = load;
      load();
    }, 680, 470, { flush: true });
  };

  // Seletor para os visualizadores: abre o Explorer em modo "escolher arquivo" (aceita os do Computador também).
  DK.pickFile = (kind, title, onPick) => DK.explorerApp({ pick: kind, title: title, onPick: onPick });

  DK.register({ id: 'explorer', icon: '🗂️', label: 'Explorer', desktop: true, open: () => DK.explorerApp({}) });
})(window.DK = window.DK || {});
