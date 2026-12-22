// Keys, made and used only in this browser. The server stores them sealed (encrypted) and
// never sees a password, a recovery code or an invite's secret.
//
//   password      -> Argon2id -> HKDF -> proof (sent) + key that opens the account key
//   recovery code ->             HKDF -> the same pair
//   account key   -> opens each household's key
//   invite link   ->             HKDF -> proof (sent) + key that opens one household's key
//   key pair      -> lets another member hand over a household key
'use strict';
const Keys = (() => {
  const enc = new TextEncoder(), dec = new TextDecoder();
  const random = n => crypto.getRandomValues(new Uint8Array(n));
  const binary = b => { let s = ''; for (let i = 0; i < b.length; i += 8192) s += String.fromCharCode(...b.subarray(i, i + 8192)); return s; };
  const b64 = b => btoa(binary(new Uint8Array(b))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  const unb64 = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));

  const aes = raw => crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);
  async function derive(raw, what) {
    const k = await crypto.subtle.importKey('raw', raw, 'HKDF', false, ['deriveBits']);
    return new Uint8Array(await crypto.subtle.deriveBits({ name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(32), info: enc.encode('pino/v1/' + what) }, k, 256));
  }
  // Every sealed value is tied to what it is for, so one can't be passed off as another.
  async function sealBytes(key, bytes, what) {
    const iv = random(12), ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData: enc.encode('pino/v1/' + what) }, key, bytes));
    const out = new Uint8Array(12 + ct.length); out.set(iv); out.set(ct, 12);
    return out;
  }
  const unsealBytes = async (key, b, what) => new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: b.subarray(0, 12), additionalData: enc.encode('pino/v1/' + what) }, key, b.subarray(12)));
  const seal = async (key, bytes, what) => b64(await sealBytes(key, bytes, what));
  const unseal = (key, text, what) => unsealBytes(key, unb64(text), what);

  const pair = async (raw, what) => ({ auth: b64(await derive(raw, what + '/proof')), key: await aes(await derive(raw, what + '/key')) });
  async function fromPassword(password, kdf) {
    // The settings come from the server: refuse ones that would make the password easy to guess.
    if (!(kdf.m >= 19456 && kdf.m <= 262144 && kdf.t >= 2 && kdf.t <= 10 && kdf.p === 1)) throw new Error('The server asked for unsafe password settings.');
    const raw = await hashwasm.argon2id({ password: password.normalize('NFKC'), salt: unb64(kdf.salt), memorySize: kdf.m, iterations: kdf.t, parallelism: 1, hashLength: 32, outputType: 'binary' });
    return pair(raw, 'password');
  }
  async function newPassword(password, accountRaw) {
    const kdf = { salt: b64(random(16)), m: 65536, t: 3, p: 1 }, k = await fromPassword(password, kdf);
    return { kdf, auth: k.auth, key: await seal(k.key, accountRaw, 'account-key/password') };
  }

  /* Recovery codes: 130 random bits as letters that can't be mistaken for each other, plus
     two more that catch typing mistakes. */
  const LETTERS = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';
  async function check(body) { const h = new Uint8Array(await crypto.subtle.digest('SHA-256', enc.encode('pino/v1/recovery-check/' + body))); return LETTERS[h[0] & 31] + LETTERS[h[1] & 31]; }
  async function readCode(text) {
    const s = text.toUpperCase().replace(/[^0-9A-Z]/g, '').replace(/O/g, '0').replace(/[IL]/g, '1');
    const body = s.slice(0, 26);
    if (s.length !== 28 || await check(body) !== s.slice(26)) return null;
    return pair(enc.encode(body), 'recovery');
  }
  async function newRecovery(accountRaw) {
    const body = Array.from(random(26), b => LETTERS[b & 31]).join(''), all = body + await check(body), code = all.match(/.{4}/g).join('-');
    const k = await readCode(code);
    return { code, body: { auth: k.auth, key: await seal(k.key, accountRaw, 'account-key/recovery') } };
  }

  async function newAccount(email, password) {
    const raw = random(32), pw = await newPassword(password, raw), rec = await newRecovery(raw);
    return { body: { email, ...pw, recovery: rec.body }, key: await aes(raw), code: rec.code };
  }
  const accountRaw = (k, sealed, how) => unseal(k.key, sealed, 'account-key/' + how);

  const labelKey = async raw => aes(await derive(raw, 'household/label'));
  const sealLabel = async (raw, name) => seal(await labelKey(raw), enc.encode(String(name).slice(0, 60)), 'household-label');
  const openLabel = async (raw, label) => dec.decode(await unseal(await labelKey(raw), label, 'household-label'));
  const sealHousehold = (accountKey, raw) => seal(accountKey, raw, 'household-key');
  const openHousehold = (accountKey, sealed) => unseal(accountKey, sealed, 'household-key');
  async function newHousehold(accountKey, name) { const raw = random(32); return { key: await sealHousehold(accountKey, raw), label: await sealLabel(raw, name) }; }

  async function newInvite(householdRaw) { const s = random(32), k = await pair(s, 'invite'); return { secret: b64(s), auth: k.auth, key: await seal(k.key, householdRaw, 'household-key/invite') }; }
  const inviteProof = async secret => pair(unb64(secret), 'invite');
  const openInvite = (k, sealed) => unseal(k.key, sealed, 'household-key/invite');

  /* Each account has a key pair, so a member can hand someone a new household key without an
     invite. The public half is part of what the sealed private half is tied to, so the
     server can't pair it with another. */
  const EC = { name: 'ECDH', namedCurve: 'P-256' };
  const publicKey = text => crypto.subtle.importKey('raw', unb64(text), EC, false, []);
  async function newKeyPair(accountKey) {
    const k = await crypto.subtle.generateKey(EC, true, ['deriveBits']);
    const pub = b64(await crypto.subtle.exportKey('raw', k.publicKey));
    return { public: pub, private: await seal(accountKey, await crypto.subtle.exportKey('pkcs8', k.privateKey), 'key-pair/' + pub) };
  }
  async function openKeyPair(accountKey, p) {
    const raw = await unseal(accountKey, p.private, 'key-pair/' + p.public);
    return { public: p.public, key: await crypto.subtle.importKey('pkcs8', raw, EC, false, ['deriveBits']) };
  }
  // Handing over: a one-time pair hides the household key from everyone but the receiver, and
  // the sender's own pair shows who sent it. The receiver must already trust `from`.
  const agree = async (key, pub) => new Uint8Array(await crypto.subtle.deriveBits({ name: 'ECDH', public: await publicKey(pub) }, key, 256));
  async function handoverKey(once, own, parts) {
    const both = new Uint8Array(64); both.set(once); both.set(own, 32);
    return aes(await derive(both, 'handover/' + JSON.stringify(parts)));
  }
  async function handOver(me, to, household, version, householdRaw) {
    const e = await crypto.subtle.generateKey(EC, false, ['deriveBits']), once = b64(await crypto.subtle.exportKey('raw', e.publicKey));
    const parts = [household, version, once, me.public, to];
    return { once, key: await seal(await handoverKey(await agree(e.privateKey, to), await agree(me.key, to), parts), householdRaw, 'household-key/handover') };
  }
  async function takeOver(me, from, household, version, h) {
    const parts = [household, version, h.once, from, me.public];
    return unseal(await handoverKey(await agree(me.key, h.once), await agree(me.key, from), parts), h.key, 'household-key/handover');
  }

  /* This device keeps the account key between visits, in a form scripts can use but not read out. */
  const db = () => new Promise((ok, no) => { const r = indexedDB.open('vesta', 1); r.onupgradeneeded = () => r.result.createObjectStore('keys'); r.onsuccess = () => ok(r.result); r.onerror = () => no(r.error); });
  const run = async (mode, f) => { const d = await db(); try { return await new Promise((ok, no) => { const t = d.transaction('keys', mode), q = f(t.objectStore('keys')); t.oncomplete = () => ok(q.result); t.onerror = t.onabort = () => no(t.error); }); } finally { d.close(); } };
  const keep = (account, key) => run('readwrite', s => s.put({ account, key }, 'account')).catch(e => console.warn('key not kept', e));
  const kept = account => run('readonly', s => s.get('account')).then(v => v && v.account === account ? v.key : null, () => null);
  const forget = () => run('readwrite', s => s.delete('account')).catch(() => {});

  return { aes, b64, derive, seal, unseal, sealBytes, unsealBytes, newKeyPair, openKeyPair, handOver, takeOver, fromPassword, newPassword, readCode, newRecovery, newAccount, accountRaw, sealLabel, openLabel, sealHousehold, openHousehold, newHousehold, newInvite, inviteProof, openInvite, keep, kept, forget };
})();
