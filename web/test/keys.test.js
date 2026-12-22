// Run with: node --test web/test/*.test.js
// Loads the browser's own files, and checks the format again with Node's separate crypto API.
'use strict';
const test = require('node:test'), assert = require('node:assert/strict'), vm = require('node:vm'), fs = require('node:fs'), path = require('node:path'), nc = require('node:crypto');
const app = f => fs.readFileSync(path.join(__dirname, '../app', f), 'utf8');
const { Keys, Vault } = vm.runInThisContext(app('keys.js') + '\n' + app('vault.js') + '\n({ Keys, Vault })');
const bytes = n => new Uint8Array(nc.randomBytes(n));
const un64 = s => new Uint8Array(Buffer.from(s, 'base64url'));
const FIXED = {"name":"b9KEMP43YEE-ionRjlGrhQ","version":1,"text":"Rm3FE3WDREZPrfZlkfNvoGAbyj3t-4qJMcXmRHbrDtzzXNBQszQtQ9i4eOFawOivU70QQt4dnkrlLGIInWLE7bSm6db6p8S8bxlAlZ_rxYaNPDo1v4vL11yX1xUnZLtWdCSfb4WQkcTZqxa-Htb4lEWadZmUhh8JitnzJ6KghHlfedpCUnlwq1lNKYSHUwiPh9RcSzdUpJBctoMH6HR3AgwZNj-2diPxwrhHkPKpERyxHOBJzFmsqmmeInR5p0LmU99MtkTrtPhiGGXI0D2ruApDPC3ij1gW4a_-MJZlZj8lvBGr3DOxl4NFjiDfnrUUCOHX-uGXQWdEQ6EyAP3MvJ7VRg2ZVHq_FbHWDxEk2QsqXUJJ9C3H_tmjBVg"};
const fails = p => assert.rejects(p);
const flip = s => { const b = Buffer.from(s, 'base64url'); b[b.length - 1] ^= 1; return b.toString('base64url'); };

test('an item comes back as it was', async () => {
  const v = await Vault.open(bytes(32), 'home1', 1);
  for (const data of [{ title: 'Leche, pan y café ☕️', done: false }, {}, { body: 'x'.repeat(300000) }]) {
    const s = await v.seal('items/a', 1, data);
    assert.deepEqual(await v.open(s), { path: 'items/a', data });
  }
});

test('a changed, swapped or replayed item is refused', async () => {
  const raw = bytes(32), v = await Vault.open(raw, 'home1', 1);
  const a = await v.seal('items/a', 3, { t: 1 }), b = await v.seal('items/b', 3, { t: 2 });
  await fails(v.open({ ...a, text: flip(a.text) }));
  await fails(v.open({ ...a, text: b.text }));
  await fails(v.open({ ...a, version: 4 }));
  await fails((await Vault.open(raw, 'home2', 1)).open(a));
  await fails((await Vault.open(raw, 'home1', 2)).open(a));
  await fails((await Vault.open(bytes(32), 'home1', 1)).open(a));
});

test('names are steady and say nothing', async () => {
  const raw = bytes(32), v = await Vault.open(raw, 'home1', 1), n = await v.name('log/2026-01-02_p1');
  assert.equal(n, await v.name('log/2026-01-02_p1'));
  assert.match(n, /^[\w-]{22}$/);
  assert.notEqual(n, await (await Vault.open(bytes(32), 'home1', 1)).name('log/2026-01-02_p1'));
});

test('sizes are rounded up', async () => {
  const v = await Vault.open(bytes(32), 'home1', 1), size = async t => un64((await v.seal('items/a', 1, { t })).text).length;
  assert.equal(await size('no'), await size('a rather longer title than that'));
  for (let n = 1; n < 3e6; n = Math.ceil(n * 1.07)) { const p = Vault.padded(n); assert.ok(p >= n && (n <= 256 ? p === 256 : p <= n * 1.13), n + ' ' + p); }
});

test('photos', async () => {
  const v = await Vault.open(bytes(32), 'home1', 1), photo = bytes(200001), s = await v.sealPhoto('ph1', 'image/jpeg', photo), o = await v.openPhoto('ph1', s);
  assert.equal(o.type, 'image/jpeg'); assert.deepEqual(Buffer.from(o.bytes), Buffer.from(photo));
  await fails(v.openPhoto('ph2', s));
});

test('the format, read with another crypto API', async () => {
  const raw = bytes(32), v = await Vault.open(raw, 'home1', 1), s = await v.seal('items/a', 7, { title: 'Milk' });
  const sub = what => Buffer.from(nc.hkdfSync('sha256', raw, Buffer.alloc(32), 'pino/v1/household/' + what, 32));
  assert.equal(s.name, nc.createHmac('sha256', sub('names')).update('items/a').digest().subarray(0, 16).toString('base64url'));
  const b = Buffer.from(s.text, 'base64url'), d = nc.createDecipheriv('aes-256-gcm', sub('items'), b.subarray(0, 12));
  d.setAAD(Buffer.from(`pino/v1/item/["home1",1,"${s.name}",7]`)); d.setAuthTag(b.subarray(-16));
  const p = Buffer.concat([d.update(b.subarray(12, -16)), d.final()]);
  assert.equal(p.subarray(4, 4 + p.readUInt32BE(0)).toString(), '{"path":"items/a","data":{"title":"Milk"}}');
});

test('what was sealed once must always open', async () => {
  const v = await Vault.open(new Uint8Array(32).fill(7), 'home1', 1);
  assert.deepEqual(await v.open(FIXED), { path: 'items/a', data: { title: 'Milk' } });
});

test('key pairs hand over a household key', async () => {
  const mk = async () => { const k = await Keys.aes(bytes(32)), p = await Keys.newKeyPair(k); return { k, p, me: await Keys.openKeyPair(k, p) }; };
  const a = await mk(), b = await mk(), c = await mk(), raw = bytes(32);
  const h = await Keys.handOver(a.me, b.p.public, 'home1', 2, raw);
  assert.deepEqual(Buffer.from(await Keys.takeOver(b.me, a.p.public, 'home1', 2, h)), Buffer.from(raw));
  await fails(Keys.takeOver(c.me, a.p.public, 'home1', 2, h));                      // not for them
  await fails(Keys.takeOver(b.me, c.p.public, 'home1', 2, h));                      // not from who it says
  await fails(Keys.takeOver(b.me, a.p.public, 'home2', 2, h));
  await fails(Keys.takeOver(b.me, a.p.public, 'home1', 3, h));
  await fails(Keys.openKeyPair(a.k, { public: b.p.public, private: a.p.private }));  // halves that don't belong together
  await fails(Keys.openKeyPair(b.k, a.p));
});
