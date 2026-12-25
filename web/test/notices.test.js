// Run with: node --test web/test/*.test.js
// Reminders prepared on a device: the same as the server's (internal/reminder/testdata/due.json),
// for the right people, and sealed so only the household can read them.
'use strict';
const test = require('node:test'), assert = require('node:assert/strict'), vm = require('node:vm'), fs = require('node:fs'), path = require('node:path'), nc = require('node:crypto');
const app = f => fs.readFileSync(path.join(__dirname, '../app', f), 'utf8');
const { Keys, Vault, Notices } = vm.runInThisContext(['keys.js', 'vault.js', 'notices.js'].map(app).join('\n') + '\n({ Keys, Vault, Notices })');
const shared = JSON.parse(fs.readFileSync(path.join(__dirname, '../../internal/reminder/testdata/due.json'), 'utf8'));
const NY = shared.zone, bytes = n => new Uint8Array(nc.randomBytes(n));
const ms = (day, clock) => Notices.zoned(NY).at(day, clock);

test('what falls due is what the server finds', () => {
  for (const c of shared.cases) {
    const [fd, fc] = c.from.split(' '), [td, tc] = c.to.split(' ');
    const got = Notices.due(shared.items, NY, ms(fd, fc), ms(td, tc));
    const want = c.want.map(w => ({ ...w, at: Date.parse(w.at) }));
    assert.deepEqual(got.map(n => ({ ...n, lines: n.lines || undefined, title: n.title || undefined, body: n.body || undefined })), want.map(w => ({ ...w, lines: w.lines || undefined, title: w.title || undefined, body: w.body || undefined })), c.from + ' to ' + c.to);
  }
});

test('local times, the way the server reads them', () => {
  const z = Notices.zoned(NY);
  assert.equal(z.at('2027-01-04', '08:00'), Date.parse('2027-01-04T13:00:00Z'));
  assert.equal(z.at('2027-01-04', '7:05'), Date.parse('2027-01-04T12:05:00Z'));
  assert.equal(z.at('2027-03-14', '02:30'), Date.parse('2027-03-14T06:30:00Z')); // no such time: as Go picks
  assert.equal(z.at('2027-11-07', '01:30'), Date.parse('2027-11-07T05:30:00Z')); // twice: the first
  for (const [d, c] of [['2027-02-30', '08:00'], ['2027-1-4', '08:00'], ['2027-01-04', '24:00'], ['2027-01-04', '8:0'], ['2027-01-04', 'soon']]) assert.equal(z.at(d, c), null, d + ' ' + c);
  assert.equal(z.day(Date.parse('2027-01-05T04:59:00Z')), '2027-01-04');
  assert.throws(() => Notices.zoned('Not/AZone'));
});

test('each person gets their own morning summary, and unassigned devices get everything', () => {
  const items = shared.items, from = ms('2027-01-04', '00:00'), until = ms('2027-01-05', '00:30');
  const plan = Notices.plan(items, ['ana', 'ben', 'cy'], NY, from, until);
  const am = plan.filter(n => n.key.startsWith('am:'));
  assert.deepEqual(am.map(n => [n.key, n.to, n.msg.title, n.msg.body, n.urgency]), [
    ['am:2027-01-04:ana', ['ana'], 'Today: 6 things', 'Bin day\nPay Refund $-2.51\nOld one (late)\nPay Water $42.50\nChange filter\nPay Phone $1,234.57', 'normal'],
    ['am:2027-01-04:ben', ['ben'], 'Today: 6 things', 'Bin day\nCall plumber\nPay Refund $-2.51\nOld one (late)\nChange filter\nPay Phone $1,234.57', 'normal'],
    ['am:2027-01-04:cy', ['cy'], 'Today: 5 things', 'Bin day\nPay Refund $-2.51\nOld one (late)\nChange filter\nPay Phone $1,234.57', 'normal'],
    ['am:2027-01-04:', [''], 'Today: 7 things', 'Bin day\nCall plumber\nPay Refund $-2.51\nOld one (late)\nPay Water $42.50\nChange filter\n+1 more', 'normal'],
  ]);
  const dentist = plan.find(n => n.key === 'ev:a:2027-01-04'), bins = plan.find(n => n.key === 'tk:f:2027-01-04T19:00');
  assert.deepEqual([dentist.to, dentist.urgency, dentist.msg], [['ana', ''], 'high', { title: 'Dentist', body: 'At 3pm · Main St', tag: 'ev-a', url: '/#calendar' }]);
  assert.equal(bins.to, null);
  const one = Notices.plan([{ id: 'x', type: 'task', title: 'Only one', due: '2027-01-04' }], ['ana'], NY, from, until);
  assert.equal(one.find(n => n.key === 'am:2027-01-04:ana').msg.title, 'Today');
});

test('a reminder to open Vesta comes a week before they run out', () => {
  const from = ms('2027-01-04', '00:00'), until = ms('2027-03-05', '00:00');
  const nudge = Notices.plan([], ['ana'], NY, from, until).filter(n => n.nudge);
  assert.equal(nudge.length, 1);
  assert.equal(nudge[0].at, ms('2027-02-26', '18:00'));
  assert.equal(nudge[0].to, null);
  assert.match(nudge[0].msg.body, /Open Vesta/);
});

test('sealed for the household, and only for that place in the list', async () => {
  const raw = bytes(32), v = await Vault.open(raw, 'home1', 1);
  const plan = Notices.plan(shared.items, ['ana'], NY, ms('2027-01-04', '00:00'), ms('2027-01-05', '00:30'));
  const sealed = await Notices.seal(v, plan);
  assert.equal(sealed.length, plan.length);
  const s = sealed.find(x => x.at === plan[0].at && x.urgency === plan[0].urgency);
  assert.deepEqual(Object.keys(s).sort(), ['at', 'id', 'nudge', 'text', 'to', 'urgency']);
  assert.match(s.id, /^[\w-]{22}$/);
  assert.ok(!s.text.includes('Dentist') && !JSON.stringify(sealed).includes('Dentist'));
  const i = sealed.indexOf(s);
  assert.deepEqual(await v.openNotice(s.id, s.text), plan[i].msg);
  await assert.rejects(v.openNotice(sealed[(i + 1) % sealed.length].id, s.text));
  await assert.rejects((await Vault.open(raw, 'home2', 1)).openNotice(s.id, s.text));
  assert.notEqual((await Notices.seal(v, plan))[i].text, s.text); // fresh each time
  assert.equal((await Notices.seal(v, plan))[i].id, s.id); // but the same name
});
