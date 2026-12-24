// Run with: node --test web/test/*.test.js
// The check the test notification runs: can this device open what encrypted notifications need?
'use strict';
const test = require('node:test'), assert = require('node:assert/strict'), vm = require('node:vm'), fs = require('node:fs'), path = require('node:path'), nc = require('node:crypto');
const app = f => fs.readFileSync(path.join(__dirname, '../app', f), 'utf8');
const { Keys, KeyCheck } = vm.runInThisContext(app('keys.js') + '\n' + app('keycheck.js') + '\n({ Keys, KeyCheck })');
const bytes = n => new Uint8Array(nc.randomBytes(n));

async function device() {
  const key = await Keys.aes(bytes(32)), homes = [await Keys.newHousehold(key, 'Home'), await Keys.newHousehold(key, 'Cabin')];
  const me = { signedIn: true, account: 'acc1', households: homes.map((h, i) => ({ id: 'h' + i, key: h.key })) };
  return { me: async () => me, kept: async a => a === 'acc1' ? key : null, user: me };
}

test('ready when the kept key opens every household key', async () => {
  assert.deepEqual(await KeyCheck.run(await device()), { ok: true, text: 'Ready for encrypted notifications.' });
});

test('says which step failed', async () => {
  const cases = [
    [{ me: async () => { throw new TypeError('Load failed'); } }, 'couldn’t reach Vesta'],
    [{ me: async () => ({ signedIn: false }) }, 'not signed in'],
    [{ kept: async () => null }, 'no key kept on this device'],
    [{ kept: async () => Keys.aes(bytes(32)) }, 'the kept key doesn’t open a household key'],
    [{ me: () => new Promise(() => {}), ms: 50 }, 'took too long'],
  ];
  for (const [change, why] of cases) {
    assert.deepEqual(await KeyCheck.run({ ...await device(), ...change }), { ok: false, text: 'Not ready for encrypted notifications: ' + why + '.' });
  }
});

test('an account with no household says so', async () => {
  const d = await device(); d.user.households = [];
  assert.equal((await KeyCheck.run(d)).text, 'Not ready for encrypted notifications: no household on this account.');
});
