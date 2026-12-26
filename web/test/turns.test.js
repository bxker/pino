// Run with: node --test web/test/*.test.js
// House jobs that take turns: whose turn it is, who's next, skipping and giving a turn away.
'use strict';
const test = require('node:test'), assert = require('node:assert/strict');
const app = require('./load')(['core.js'], ['turnOrder', 'turnHolder', 'turnAfter', 'turnDone', 'turnSkip', 'turnGive', 'turnsSaved', 'moveIn']);
const plain = x => JSON.parse(JSON.stringify(x));

const people = ids => ({ name: 'Home', people: ids.map((id, i) => ({ id, name: id[0].toUpperCase() + id.slice(1), c: i })) });
const job = o => ({ id: 'rt_1', type: 'routine', title: 'Bins', every: 1, unit: 'weeks', next: '2027-01-04', ...o });

test('the order keeps only people still in the household, once each', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  assert.deepEqual(plain(app.turnOrder(job({ turns: ['cy', 'ana', 'gone', 'cy', 'ben'] }))), ['cy', 'ana', 'ben']);
  assert.deepEqual(plain(app.turnOrder(job({}))), []);
  assert.deepEqual(plain(app.turnOrder(job({ turns: 'ana' }))), []);
  app.setHome(people(['ana', 'cy']));
  assert.deepEqual(plain(app.turnOrder(job({ turns: ['cy', 'ana', 'ben'] }))), ['cy', 'ana']);
});

test('whose turn it is: the one person in who, if they take part, else the first in the order', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const turns = ['ana', 'ben', 'cy'];
  assert.equal(app.turnHolder(job({ turns, who: ['ben'] })), 'ben');
  assert.equal(app.turnHolder(job({ turns, who: [] })), 'ana');
  assert.equal(app.turnHolder(job({ turns, who: ['ana', 'ben'] })), 'ana');
  assert.equal(app.turnHolder(job({ turns: ['ben', 'cy'], who: ['ana'] })), 'ben');
  // someone covering: the turn is still the one they took it from
  assert.equal(app.turnHolder(job({ turns, who: ['cy'], turnOf: 'ana' })), 'ana');
  assert.equal(app.turnHolder(job({ turns, who: ['cy'], turnOf: 'gone' })), 'cy');
  assert.equal(app.turnHolder(job({ who: ['ben'] })), '');
});

test('the next person goes round the order', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const r = job({ turns: ['ana', 'ben', 'cy'] });
  assert.equal(app.turnAfter(r, 'ana'), 'ben');
  assert.equal(app.turnAfter(r, 'cy'), 'ana');
  assert.equal(app.turnAfter(r, 'gone'), 'ana');
  assert.equal(app.turnAfter(job({ turns: ['ana'] }), 'ana'), 'ana');
  assert.equal(app.turnAfter(job({}), 'ana'), '');
});

test('doing a turn passes it on, from whoever held it', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const turns = ['ana', 'ben', 'cy'];
  assert.deepEqual(plain(app.turnDone(job({ turns, who: ['ana'] }))), { who: ['ben'], turnOf: '' });
  assert.deepEqual(plain(app.turnDone(job({ turns, who: ['cy'] }))), { who: ['ana'], turnOf: '' });
  // Cy covered Ana's turn: Ben is still next, not Ana
  assert.deepEqual(plain(app.turnDone(job({ turns, who: ['cy'], turnOf: 'ana' }))), { who: ['ben'], turnOf: '' });
  // not taking turns: nothing changes
  assert.deepEqual(plain(app.turnDone(job({ who: ['ana'] }))), {});
  assert.deepEqual(plain(app.turnDone(job({ turns: ['ana'], who: ['ana'] }))), {});
});

test('skipping a turn passes it on without doing it', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const turns = ['ana', 'ben', 'cy'];
  assert.deepEqual(plain(app.turnSkip(job({ turns, who: ['ben'] }))), { who: ['cy'], turnOf: '' });
  assert.deepEqual(plain(app.turnSkip(job({ turns, who: ['cy'], turnOf: 'ana' }))), { who: ['ben'], turnOf: '' });
  assert.deepEqual(plain(app.turnSkip(job({ who: ['ben'] }))), {});
});

test('giving a turn to someone else keeps the order going after it', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const turns = ['ana', 'ben', 'cy'];
  assert.deepEqual(plain(app.turnGive(job({ turns, who: ['ana'] }), 'cy')), { who: ['cy'], turnOf: 'ana' });
  // given on again: it stays the first holder's turn
  assert.deepEqual(plain(app.turnGive(job({ turns, who: ['cy'], turnOf: 'ana' }), 'ben')), { who: ['ben'], turnOf: 'ana' });
  // given back to the holder
  assert.deepEqual(plain(app.turnGive(job({ turns, who: ['cy'], turnOf: 'ana' }), 'ana')), { who: ['ana'], turnOf: '' });
  // to someone outside the household: nothing
  assert.deepEqual(plain(app.turnGive(job({ turns, who: ['ana'] }), 'gone')), {});
});

test('moving a person up or down the order', () => {
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'b', -1)), ['b', 'a', 'c']);
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'b', 1)), ['a', 'c', 'b']);
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'a', -1)), ['a', 'b', 'c']);
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'c', 1)), ['a', 'b', 'c']);
  assert.deepEqual(plain(app.moveIn(['a', 'b'], 'x', 1)), ['a', 'b']);
});

test('saving the sheet keeps the turn where it is, unless that person left the order', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const ex = job({ turns: ['ana', 'ben'], who: ['ben'] });
  assert.deepEqual(plain(app.turnsSaved(ex, ['ana', 'ben', 'cy'], ['ben'])), { who: ['ben'], turns: ['ana', 'ben', 'cy'], turnOf: '' });
  assert.deepEqual(plain(app.turnsSaved(ex, ['cy', 'ana'], ['ben'])), { who: ['cy'], turns: ['cy', 'ana'], turnOf: '' });
  // a cover is kept while the person covered is still in the order
  const cover = job({ turns: ['ana', 'ben'], who: ['cy'], turnOf: 'ana' });
  assert.deepEqual(plain(app.turnsSaved(cover, ['ana', 'ben'], ['cy'])), { who: ['cy'], turns: ['ana', 'ben'], turnOf: 'ana' });
  assert.deepEqual(plain(app.turnsSaved(cover, ['ben', 'cy'], ['cy'])), { who: ['cy'], turns: ['ben', 'cy'], turnOf: '' });
  // a new job starts with the first person
  assert.deepEqual(plain(app.turnsSaved({ id: 'n', who: [] }, ['ben', 'ana'], [])), { who: ['ben'], turns: ['ben', 'ana'], turnOf: '' });
  // not taking turns, or one person: who is as chosen
  assert.deepEqual(plain(app.turnsSaved(ex, [], ['ana', 'cy'])), { who: ['ana', 'cy'], turns: [], turnOf: '' });
  assert.deepEqual(plain(app.turnsSaved(ex, ['cy', 'gone'], ['ben'])), { who: ['cy'], turns: [], turnOf: '' });
});

test('the card and the sheet say whose turn it is and who is next, and nothing more', () => {
  const ui = require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js'], ['card', 'turnNow', 'turnsBox']);
  ui.setHome(people(['ana', 'ben', 'cy']));
  const text = html => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
  const r = job({ next: '2099-01-04', turns: ['ana', 'ben'], who: ['ben'] });
  assert.match(text(ui.card({ k: 'routine', r })), /Ben’s turn · then Ana · every 1 weeks/);
  assert.match(text(ui.card({ k: 'routine', r: { ...r, who: ['cy'], turnOf: 'ben' } })), /Ben’s turn, Cy is covering · then Ana/);
  assert.doesNotMatch(text(ui.card({ k: 'routine', r: job({ next: '2099-01-04', who: ['ben'] }) })), /turn/);
  assert.equal(text(ui.turnNow(r)), 'This turn Ben’s turn · then Ana Skip this turn Swap to Ana Swap to Cy');
  assert.equal(text(ui.turnsBox(true, ['ben', 'ana'], ['ben'])), 'How it’s shared The same each time Take turns Ben 1 in the order ‹ › Taking part Ana 2 in the order ‹ › Taking part Cy Not taking part Add');
  assert.match(text(ui.turnsBox(true, ['ben'], ['ben'])), /Choose at least two people/);
});

test('ticking a job off passes the turn, and undo puts it back', () => {
  const ui = require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'], ['routineDone', 'routineTurn'], 'function render() {}');
  ui.setHome(people(['ana', 'ben', 'cy'])); ui.setMe('cy');
  const r = job({ turns: ['ana', 'ben'], who: ['cy'], turnOf: 'ana' });
  ui.R.set(r.id, r);
  ui.routineDone(r.id);
  const done = ui.R.get(r.id);
  assert.deepEqual(plain([done.who, done.turnOf, done.history]), [['ben'], '', [{ d: done.lastDone, by: 'cy' }]]);
  ui.undo();
  assert.deepEqual(plain([ui.R.get(r.id).who, ui.R.get(r.id).turnOf]), [['cy'], 'ana']);
  ui.routineTurn(r.id);
  assert.deepEqual(plain(ui.R.get(r.id).who), ['ben']);
  ui.routineTurn(r.id, 'cy');
  assert.deepEqual(plain([ui.R.get(r.id).who, ui.R.get(r.id).turnOf]), [['cy'], 'ben']);
});

const actions = () => require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'], ['routineTurn', 'repairTurns', 'drawTurns', 'turnNow'], 'function render() {}');

test('undo after skipping or swapping puts the turn back', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy'])); ui.setMe('ana');
  const r = job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] });
  ui.R.set(r.id, r);
  ui.routineTurn(r.id);
  assert.deepEqual(plain(ui.R.get(r.id).who), ['ben']);
  ui.undo();
  assert.deepEqual(plain([ui.R.get(r.id).who, ui.R.get(r.id).turnOf]), [['ana'], '']);
  ui.routineTurn(r.id, 'cy');
  assert.deepEqual(plain([ui.R.get(r.id).who, ui.R.get(r.id).turnOf]), [['cy'], 'ana']);
  ui.undo();
  assert.deepEqual(plain([ui.R.get(r.id).who, ui.R.get(r.id).turnOf]), [['ana'], '']);
});

test('who is set to whose turn it is when it no longer says so', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy'])); ui.setLoaded();
  const jobs = {
    gone: job({ id: 'rt_gone', turns: ['dee', 'ben', 'ana'], who: ['dee'] }), // Dee left the household
    old: job({ id: 'rt_old', turns: ['ana', 'ben'], who: [] }), // turns from before who was kept
    cover: job({ id: 'rt_cover', turns: ['ana', 'ben'], who: ['cy'], turnOf: 'ana' }),
    coverGone: job({ id: 'rt_cg', turns: ['ana', 'ben'], who: ['dee'], turnOf: 'ben' }),
    fine: job({ id: 'rt_fine', turns: ['ana', 'ben'], who: ['ben'] }),
    plain: job({ id: 'rt_plain', who: [] }),
  };
  for (const r of Object.values(jobs)) ui.R.set(r.id, r);
  const before = Object.fromEntries(Object.values(jobs).map(r => [r.id, ui.R.get(r.id).updatedAt]));
  ui.repairTurns();
  const who = id => plain([ui.R.get(id).who, ui.R.get(id).turnOf || '']);
  assert.deepEqual(who('rt_gone'), [['ben'], '']);
  assert.deepEqual(who('rt_old'), [['ana'], '']);
  assert.deepEqual(who('rt_cover'), [['cy'], 'ana']);
  assert.deepEqual(who('rt_cg'), [['ben'], '']);
  for (const id of ['rt_cover', 'rt_fine', 'rt_plain']) assert.equal(ui.R.get(id).updatedAt, before[id], id + ' left alone');
});

test('the swap buttons leave out whoever has the turn', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy']));
  const text = html => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
  assert.match(text(ui.turnNow(job({ turns: ['ana', 'ben'], who: [] }))), /Skip this turn Swap to Ben Swap to Cy$/);
  assert.match(text(ui.turnNow(job({ turns: ['ana', 'ben'], who: ['cy'], turnOf: 'ana' }))), /Skip this turn Back to Ana Swap to Ben$/);
});

test('the sheet saves the order it shows', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy']));
  const field = value => ({ value });
  const form = { dataset: { form: 'routine' }, title: field('Bins'), every: field('1'), unit: field('weeks'), next: field('2099-01-04'), area: field(''), who: field('ben'), turnson: field(''), turns: field(''), links: field('') };
  const box = { closest: () => form, querySelector: () => null, set innerHTML(h) { this.html = h; const v = n => (h.match(new RegExp(`name="${n}" value="([^"]*)"`)) || [])[1]; form.turnson.value = v('turnson'); form.turns.value = v('turns'); if (v('who') != null) form.who.value = v('who'); } };
  ui.els['turns-box'] = box;
  ui.drawTurns('turns-on', { dataset: { id: '1' } });
  assert.deepEqual([form.turnson.value, form.turns.value], ['1', 'ana,ben,cy']);
  ui.drawTurns('turn-in', { dataset: { id: 'ana' } });
  ui.drawTurns('turn-move', { dataset: { id: 'cy', q: '-1' } });
  assert.equal(form.turns.value, 'cy,ben');
  ui.U.sheet = { kind: 'routine', id: null };
  ui.fire('submit', { target: form, preventDefault() {} });
  const saved = [...ui.R.values()].find(r => r.type === 'routine');
  assert.deepEqual(plain([saved.title, saved.turns, saved.who, saved.turnOf]), ['Bins', ['cy', 'ben'], ['cy'], '']);
});
