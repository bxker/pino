// Run with: node --test web/test/*.test.js
// Moving a household to encryption and back (move.js), against a stand-in for the server's
// side (internal/server/move.go): everything is copied, checked, and only then switched.
'use strict';
const test = require('node:test'), assert = require('node:assert/strict'), vm = require('node:vm'), fs = require('node:fs'), path = require('node:path'), nc = require('node:crypto');
const app = f => fs.readFileSync(path.join(__dirname, '../app', f), 'utf8');
const { Keys, Vault, Move } = vm.runInThisContext(['keys.js', 'vault.js', 'move.js'].map(app).join('\n') + '\n({ Keys, Vault, Move })');

function server(docs, photos) {
  const S = { encrypted: false, phase: '', docs: new Map(Object.entries(docs)), staging: new Map(), photos: new Map(Object.entries(photos)), sealedPhotos: new Map(), switched: 0, calls: [] };
  const res = (status, j, type) => ({ ok: status < 300, status, json: async () => j, arrayBuffer: async () => j, headers: { get: () => type } });
  S.api = async (method, route, body, type) => {
    S.calls.push(method + ' ' + route);
    const [r, q] = route.split('?'), arg = new URLSearchParams(q || '');
    const id = arg.get('id');
    if (method === 'GET' && r === 'all') return res(200, { docs: Object.fromEntries(S.docs) });
    if (method === 'GET' && r === 'move') return res(200, { phase: S.phase, docs: S.docs.size, staged: S.staging.size, photos: [...S.photos.keys()], sealedPhotos: [...S.sealedPhotos.keys()], backUntil: S.switched && S.switched + 14 * 864e5 });
    if (method === 'GET' && r === 'blob') return S.encrypted ? res(200, S.sealedPhotos.get(id), 'application/octet-stream') : res(200, S.photos.get(id).bytes, S.photos.get(id).type);
    if (method === 'POST' && r === 'move/start') { if (S.phase || S.encrypted) return res(409, {}); S.phase = 'copying'; S.staging.clear(); return res(200, {}); }
    if (method === 'POST' && r === 'move/back/start') { if (S.phase || !S.encrypted) return res(409, {}); S.phase = 'back'; S.staging.clear(); return res(200, {}); }
    if (method === 'GET' && r === 'move/all') return res(200, { docs: Object.fromEntries(S.staging) });
    if (method === 'PUT' && r === 'move/doc') { if (S.phase === 'copying') S.staging.set('sealed/' + arg.get('name'), { v: 1, text: body.text }); else S.staging.set(arg.get('path'), body); return res(200, {}); }
    if (method === 'POST' && r === 'move/photo') { if (S.phase === 'copying') S.sealedPhotos.set(id, body); else S.photos.set(id, { type, bytes: body }); return res(200, {}); }
    if (method === 'GET' && r === 'move/photo') return S.phase === 'copying' ? res(200, S.sealedPhotos.get(id), 'application/octet-stream') : res(200, S.photos.get(id).bytes, S.photos.get(id).type);
    if (method === 'POST' && r === 'move/switch') {
      const names = [...S.staging.keys()].map(k => k.slice(7)).sort();
      if (S.phase !== 'copying' || JSON.stringify(names) !== JSON.stringify([...body.names].sort()) || names.length !== S.docs.size) return res(409, {});
      S.docs = new Map(S.staging); S.staging.clear(); S.encrypted = true; S.phase = ''; S.switched = Date.now(); return res(200, {});
    }
    if (method === 'POST' && r === 'move/back/switch') {
      if (S.phase !== 'back' || JSON.stringify([...S.staging.keys()].sort()) !== JSON.stringify([...body.paths].sort())) return res(409, {});
      S.docs = new Map(S.staging); S.staging.clear(); S.encrypted = false; S.phase = ''; S.switched = 0; return res(200, {});
    }
    return res(404, {});
  };
  return S;
}

const docs = { 'items/a': { type: 'event', title: 'Dentist', who: ['p1'] }, 'home/settings': { name: 'Home', people: [{ id: 'p1', name: 'Ana' }] }, 'log/2027-01-04_p1': { who: 'p1', entries: [] } };
const photo = { type: 'image/jpeg', bytes: new Uint8Array(nc.randomBytes(500)) };

test('moves to encryption: every document and photo copied, checked, then switched', async () => {
  const S = server(docs, { ['ab'.repeat(16)]: photo }), vault = await Vault.open(new Uint8Array(nc.randomBytes(32)), 'home1', 1), steps = [];
  await Move.forward({ api: S.api, vault, progress: (n, of) => steps.push(n + '/' + of) });
  assert.equal(S.encrypted, true);
  assert.equal(S.docs.size, 3);
  for (const [k, s] of S.docs) { assert.match(k, /^sealed\//); assert.ok(!s.text.includes('Dentist')); }
  const opened = await Promise.all([...S.docs].map(([k, s]) => vault.open({ name: k.slice(7), version: s.v, text: s.text })));
  assert.deepEqual(opened.map(o => o.path).sort(), Object.keys(docs).sort());
  assert.deepEqual((await vault.openPhoto('ab'.repeat(16), S.sealedPhotos.get('ab'.repeat(16)))).bytes, photo.bytes);
  assert.equal(steps.at(-1), '4/4');
});

test('continues where it stopped, and copies nothing twice', async () => {
  const S = server(docs, {}), vault = await Vault.open(new Uint8Array(nc.randomBytes(32)), 'home1', 1);
  let puts = 0;
  const api = S.api;
  S.api = async (m, r, b, t) => { if (m === 'PUT' && ++puts === 2) throw new Error('lost the connection'); return api(m, r, b, t); };
  await assert.rejects(Move.forward({ api: S.api, vault, progress() { } }));
  assert.equal(S.phase, 'copying'); assert.equal(S.encrypted, false);
  S.api = api;
  const before = S.calls.length;
  await Move.forward({ api: S.api, vault, progress() { } });
  assert.equal(S.calls.slice(before).filter(c => c.startsWith('PUT')).length, 2);
  assert.equal(S.encrypted, true);
});

test('a copy that doesn’t match stops the move before the switch', async () => {
  const S = server(docs, {}), vault = await Vault.open(new Uint8Array(nc.randomBytes(32)), 'home1', 1);
  const api = S.api;
  S.api = async (m, r, b, t) => { const out = await api(m, r, b, t); if (m === 'PUT' && r.startsWith('move/doc')) { const [k, v] = [...S.staging].at(-1); S.staging.set(k, { ...v, text: v.text.slice(0, -4) + 'AAAA' }); } return out; };
  await assert.rejects(Move.forward({ api: S.api, vault, progress() { } }), /doesn’t match|didn’t open/);
  assert.equal(S.encrypted, false);
  assert.ok(!S.calls.includes('POST move/switch'));
});

test('goes back, with what was added since', async () => {
  const S = server(docs, { ['ab'.repeat(16)]: photo }), vault = await Vault.open(new Uint8Array(nc.randomBytes(32)), 'home1', 1);
  await Move.forward({ api: S.api, vault, progress() { } });
  const added = await vault.seal('items/b', 1, { title: 'Added since' }), gone = await vault.seal('items/a', 2, null);
  S.docs.set('sealed/' + added.name, { v: 1, text: added.text });
  S.docs.set('sealed/' + gone.name, { v: 2, text: gone.text }); // deleted since
  const newPhoto = { type: 'image/png', bytes: new Uint8Array(nc.randomBytes(300)) };
  S.sealedPhotos.set('cd'.repeat(16), await vault.sealPhoto('cd'.repeat(16), newPhoto.type, newPhoto.bytes));
  await Move.back({ api: S.api, vault, progress() { } });
  assert.equal(S.encrypted, false);
  assert.deepEqual(JSON.parse(JSON.stringify(Object.fromEntries(S.docs))), { 'home/settings': docs['home/settings'], 'log/2027-01-04_p1': docs['log/2027-01-04_p1'], 'items/b': { title: 'Added since' } });
  assert.equal(S.photos.get('cd'.repeat(16)).type, 'image/png');
  assert.deepEqual(new Uint8Array(S.photos.get('cd'.repeat(16)).bytes), newPhoto.bytes);
});
