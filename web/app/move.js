// Moving a readable household to encryption, and back within 14 days (docs/encryption.md,
// "Moving"). The device does the sealing and the checking; the server keeps the copy apart
// until it is switched (internal/server/move.go). Either way can stop and carry on later.
'use strict';
const Move = (() => {
  // The same JSON, whatever the order of keys.
  const canon = v => v === null || typeof v !== 'object' ? JSON.stringify(v) : Array.isArray(v) ? '[' + v.map(canon).join(',') + ']' : '{' + Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + canon(v[k])).join(',') + '}';
  const same = (a, b) => canon(a) === canon(b);
  const sameBytes = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);
  async function must(p, what) { const r = await p; if (!r.ok) throw new Error((what || 'Vesta') + ' didn’t answer as it should (' + r.status + ').'); return r; }
  const json = async p => (await must(p)).json();
  const bytes = async r => new Uint8Array(await (await must(r)).arrayBuffer());

  // api(method, route, body, type): route is under /api/h/<household>/, or "blob?id=" for a photo.
  async function forward({ api, vault, progress }) {
    let st = await json(api('GET', 'move'));
    if (!st.phase) { await must(api('POST', 'move/start', {}), 'Starting'); st = await json(api('GET', 'move')); }
    if (st.phase !== 'copying') throw new Error('Another move is under way.');
    const readable = (await json(api('GET', 'all'))).docs, want = new Map();
    for (const [p, d] of Object.entries(readable)) want.set(await vault.name(p), [p, d]);
    let staged = (await json(api('GET', 'move/all'))).docs, done = 0;
    const total = want.size + st.photos.length;
    for (const [name, [p, d]] of want) {
      if (!staged['sealed/' + name]) await must(api('PUT', 'move/doc?name=' + name, { text: (await vault.seal(p, 1, d)).text }), 'Copying');
      progress(++done, total, 'copying');
    }
    for (const id of st.photos) {
      if (!st.sealedPhotos.includes(id)) {
        const r = await must(api('GET', 'blob?id=' + id)), type = r.headers.get('Content-Type') || 'application/octet-stream';
        await must(api('POST', 'move/photo?id=' + id, await vault.sealPhoto(id, type, new Uint8Array(await r.arrayBuffer())), 'application/octet-stream'), 'Copying a photo');
      }
      progress(++done, total, 'copying');
    }
    // Every sealed copy must open as exactly what it was copied from, before the switch.
    progress(0, total, 'checking');
    staged = (await json(api('GET', 'move/all'))).docs;
    if (Object.keys(staged).length !== want.size) throw new Error('The sealed copy has ' + Object.keys(staged).length + ' documents, not ' + want.size + '.');
    done = 0;
    for (const [k, s] of Object.entries(staged)) {
      let o;
      try { o = await vault.open({ name: k.slice(7), version: s.v, text: s.text }); } catch (e) { throw new Error('A sealed copy didn’t open.'); }
      const w = want.get(k.slice(7));
      if (!w || w[0] !== o.path || !same(w[1], o.data)) throw new Error('A sealed copy doesn’t match its document.');
      progress(++done, total, 'checking');
    }
    for (const id of st.photos) {
      const original = await bytes(api('GET', 'blob?id=' + id));
      let p;
      try { p = await vault.openPhoto(id, await bytes(api('GET', 'move/photo?id=' + id))); } catch (e) { throw new Error('A sealed photo didn’t open.'); }
      if (!sameBytes(p.bytes, original)) throw new Error('A sealed photo doesn’t match its original.');
      progress(++done, total, 'checking');
    }
    await must(api('POST', 'move/switch', { names: [...want.keys()], photos: st.photos }), 'Switching');
  }

  // Back to readable: a readable copy of everything as it is now, checked, then switched.
  async function back({ api, vault, progress }) {
    let st = await json(api('GET', 'move'));
    if (!st.phase) { await must(api('POST', 'move/back/start', {}), 'Starting'); st = await json(api('GET', 'move')); }
    if (st.phase !== 'back') throw new Error('Another move is under way.');
    const want = new Map();
    for (const [k, s] of Object.entries((await json(api('GET', 'all'))).docs)) {
      let o;
      try { o = await vault.open({ name: k.slice(7), version: s.v, text: s.text }); } catch (e) { throw new Error('A document didn’t open, so going back would lose it.'); }
      if (o.data != null) want.set(o.path, o.data); // null: deleted
    }
    const missing = st.sealedPhotos.filter(id => !st.photos.includes(id)); // added since the move
    let staged = (await json(api('GET', 'move/all'))).docs, done = 0;
    const total = want.size + missing.length;
    for (const [p, d] of want) {
      if (!(p in staged) || !same(staged[p], d)) await must(api('PUT', 'move/doc?path=' + encodeURIComponent(p), d), 'Copying');
      progress(++done, total, 'copying');
    }
    for (const id of missing) {
      const p = await vault.openPhoto(id, await bytes(api('GET', 'blob?id=' + id)));
      await must(api('POST', 'move/photo?id=' + id, p.bytes, p.type), 'Copying a photo');
      progress(++done, total, 'copying');
    }
    progress(0, total, 'checking');
    staged = (await json(api('GET', 'move/all'))).docs;
    if (Object.keys(staged).length !== want.size || Object.entries(staged).some(([p, d]) => !want.has(p) || !same(want.get(p), d))) throw new Error('The readable copy doesn’t match.');
    for (const id of missing) {
      const p = await vault.openPhoto(id, await bytes(api('GET', 'blob?id=' + id)));
      if (!sameBytes(await bytes(api('GET', 'move/photo?id=' + id)), p.bytes)) throw new Error('A readable photo doesn’t match.');
    }
    progress(total, total, 'checking');
    await must(api('POST', 'move/back/switch', { paths: [...want.keys()], photos: st.sealedPhotos }), 'Switching');
  }

  return { forward, back };
})();

/* ---------- in Family & settings, for owners ---------- */

if (typeof window !== 'undefined' && window.VESTA && VESTA.household) (() => {
  const H = VESTA.household, BASE = '/api/h/' + H.id + '/';
  const S = { status: null, busy: '', error: '' };
  const api = (method, route, body, type) => {
    if (route.startsWith('blob?')) return fetch('/_blob/' + new URLSearchParams(route.slice(5)).get('id'), { cache: 'no-store' });
    const o = { method, cache: 'no-store', headers: { 'X-Vesta': '1' } };
    if (body !== undefined) { o.headers['Content-Type'] = type || 'application/json'; o.body = type ? body : JSON.stringify(body); }
    return fetch(BASE + route, o);
  };
  const redraw = () => { try { if (U.view === 'family') render(); } catch (e) { } };
  const read = () => fetch(BASE + 'move', { cache: 'no-store' }).then(r => r.ok ? r.json() : null).then(j => { S.status = j; redraw(); }, () => { });
  async function run(which) {
    if (S.busy) return;
    S.busy = 'Starting…'; S.error = ''; redraw();
    try {
      const vault = await Vault.open(await Keys.openHousehold(VESTA.key, H.key), H.id, 1);
      await Move[which]({ api, vault, progress: (n, of, what) => { S.busy = (what === 'checking' ? 'Checking ' : 'Copying ') + n + ' of ' + of + '…'; redraw(); } });
      location.reload();
    } catch (e) { S.error = e.message || String(e); S.busy = ''; read(); }
  }
  async function cancel() { await api('POST', 'move/cancel', {}); read(); }
  function html() {
    const s = S.status;
    if (!s || !H.owner) return '';
    const date = ms => new Date(ms).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
    const note = t => `<p class="note" style="margin-top:0">${t}</p>`, err = S.error ? note('<span class="late">' + esc(S.error) + '</span>') : '';
    const btn = (act, label, primary) => `<button type="button" class="btn${primary ? ' primary' : ''}" data-act="${act}"${S.busy ? ' disabled' : ''}>${label}</button>`;
    let body = '';
    if (S.busy) body = note(esc(S.busy) + ' Keep Vesta open until it’s done.');
    else if (s.phase === 'copying') body = note('Moving this household to encryption stopped before it was done. Changes wait until it’s finished or cancelled.') + `<div class="btns">${btn('move-forward', 'Carry on', true)}${btn('move-cancel', 'Cancel')}</div>`;
    else if (s.phase === 'back') body = note('Going back to readable stopped before it was done. Changes wait until it’s finished or cancelled.') + `<div class="btns">${btn('move-back', 'Carry on', true)}${btn('move-cancel', 'Cancel')}</div>`;
    else if (!H.encrypted && s.backups) body = note('Encrypt this household, so the server keeps it sealed and can’t read it. A backup is made first. This device copies and checks everything, which takes a minute or two, and changes wait until it’s done. You can go back for 14 days.') + note('Before you start, make sure everyone in the household has their recovery code saved somewhere outside Vesta: without a password or that code, nobody can read an encrypted household.') + `<label class="field"><input type="checkbox" id="move-ok"> <span>Everyone’s recovery code is saved</span></label><div class="btns">${btn('move-forward', 'Encrypt this household', true)}</div>`;
    else if (!H.encrypted) body = note('This household can be encrypted once backups are set up on the server.');
    else if (s.backUntil > Date.now()) body = note(`You can go back to readable until ${date(s.backUntil)}. Everything added since comes along.`) + `<div class="btns">${btn('move-back', 'Go back to readable')}</div>`;
    else return '';
    return `<h2>Encryption</h2>${body}${err}`;
  }
  window.VESTA_MOVE = {
    html, cancel, refresh: read,
    forward: () => { const ok = document.getElementById('move-ok'); if (S.status && !S.status.phase && ok && !ok.checked) { S.error = 'Tick the box first, once everyone’s recovery code is saved.'; redraw(); return; } run('forward'); },
    back: () => { if (S.status && !S.status.phase && !confirm('Go back to readable? The server will be able to read this household again.')) return; run('back'); }
  };
  read();
})();
