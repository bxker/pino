// The encrypted form of a household's data: what the server will store instead of readable
// documents. Only reminders use it so far. docs/encryption.md describes the format.
'use strict';
const Vault = (() => {
  const enc = new TextEncoder(), dec = new TextDecoder('utf-8', { fatal: true });

  // Rounds sizes up, so they say little about the content: at least 256 bytes, then steps
  // that add at most about 12% (Padmé).
  function padded(n) {
    if (n <= 256) return 256;
    const e = Math.floor(Math.log2(n)), step = 2 ** (e - Math.floor(Math.log2(e)) - 1);
    return Math.ceil(n / step) * step;
  }
  function pad(bytes) {
    const out = new Uint8Array(padded(bytes.length + 4));
    new DataView(out.buffer).setUint32(0, bytes.length); out.set(bytes, 4);
    return out;
  }
  function unpad(b) {
    const n = b.length < 4 ? Infinity : new DataView(b.buffer, b.byteOffset, b.byteLength).getUint32(0);
    if (n > b.length - 4) throw new Error('damaged');
    return b.subarray(4, 4 + n);
  }

  // One household key, at one version of it (it changes when someone leaves).
  async function open(raw, household, keyVersion) {
    const key = async what => Keys.aes(await Keys.derive(raw, 'household/' + what));
    const items = await key('items'), photos = await key('photos'), notices = await key('notices');
    const names = await crypto.subtle.importKey('raw', await Keys.derive(raw, 'household/names'), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
    const bound = (kind, ...parts) => kind + '/' + JSON.stringify([household, keyVersion, ...parts]);
    // The same path always gets the same name, but the name says nothing about the path.
    const name = async path => Keys.b64((await crypto.subtle.sign('HMAC', names, enc.encode(path))).slice(0, 16));
    return Object.freeze({
      name,
      // version goes up by one each time an item changes, so an old copy can't pass for a new one.
      async seal(path, version, data) {
        const n = await name(path);
        return { name: n, version, text: await Keys.seal(items, pad(enc.encode(JSON.stringify({ path, data }))), bound('item', n, version)) };
      },
      async open(s) {
        const v = JSON.parse(dec.decode(unpad(await Keys.unseal(items, s.text, bound('item', s.name, s.version)))));
        if (await name(v.path) !== s.name) throw new Error('damaged');
        return v;
      },
      sealPhoto: async (id, type, bytes) => {
        const t = enc.encode(type), all = new Uint8Array(1 + t.length + bytes.length); all[0] = t.length; all.set(t, 1); all.set(bytes, 1 + t.length);
        return Keys.sealBytes(photos, pad(all), bound('photo', id));
      },
      // A reminder prepared on a device (notices.js), tied to its name, so the server can't swap
      // one for another. When and to whom are the server's to see, and to keep to.
      sealNotice: async (id, msg) => Keys.seal(notices, pad(enc.encode(JSON.stringify(msg))), bound('notice', id)),
      openNotice: async (id, text) => JSON.parse(dec.decode(unpad(await Keys.unseal(notices, text, bound('notice', id))))),
      openPhoto: async (id, sealed) => {
        const b = unpad(await Keys.unsealBytes(photos, sealed, bound('photo', id)));
        return { type: dec.decode(b.subarray(1, 1 + b[0])), bytes: b.subarray(1 + b[0]) };
      }
    });
  }
  return { open, padded };
})();
