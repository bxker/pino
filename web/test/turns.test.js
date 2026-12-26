// Run with: node --test web/test/*.test.js
// House jobs that take turns: whose turn it is, who's next, skipping and giving a turn away.
'use strict';
const test = require('node:test'), assert = require('node:assert/strict');
const app = require('./load')(['core.js'], ['turnOrder', 'turnHolder', 'turnAfter', 'turnDone', 'turnSkip', 'turnGive', 'turnsSaved', 'turnRepair', 'turnText', 'moveIn']);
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
  // whoever left is passed over to the next one after their place
  assert.equal(app.turnHolder(job({ turns: ['ana', 'dee', 'ben', 'cy'], who: ['dee'] })), 'ben');
  assert.equal(app.turnHolder(job({ turns: ['ana', 'ben', 'dee'], who: ['cy'], turnOf: 'dee' })), 'ana');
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

// Plays out a job: each step is 'done', 'skip' or a swap ('swap:ben'), and gives who did the turn.
const play = (r, steps) => steps.map(s => {
  const did = r.who[0];
  const ch = s === 'done' ? app.turnDone(r) : s === 'skip' ? app.turnSkip(r) : app.turnGive(r, s.slice(5));
  r = { ...r, ...plain(ch) };
  return s === 'done' ? did : s === 'skip' ? '-' : '';
}).filter(Boolean);

test('doing a turn passes it to the next person', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const turns = ['ana', 'ben', 'cy'];
  assert.deepEqual(plain(app.turnDone(job({ turns, who: ['ana'] }))), { who: ['ben'], turnOf: '', trades: [] });
  assert.deepEqual(plain(app.turnDone(job({ turns, who: ['cy'] }))), { who: ['ana'], turnOf: '', trades: [] });
  assert.deepEqual(play(job({ turns, who: ['ana'] }), ['done', 'done', 'done', 'done']), ['ana', 'ben', 'cy', 'ana']);
  // not taking turns: nothing changes
  assert.deepEqual(plain(app.turnDone(job({ who: ['ana'] }))), {});
  assert.deepEqual(plain(app.turnDone(job({ turns: ['ana'], who: ['ana'] }))), {});
});

test('a swap is a trade: each person keeps the same number of turns', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  // Ana swaps with Ben: Ben does this one, Ana does Ben's next
  assert.deepEqual(plain(app.turnGive(job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] }), 'ben')), { who: ['ben'], turnOf: 'ana', trades: [{ a: 'ana', b: 'ben', open: true }] });
  assert.deepEqual(play(job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] }), ['swap:ben', 'done', 'done', 'done', 'done']), ['ben', 'ana', 'cy', 'ana']);
  assert.deepEqual(play(job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] }), ['swap:cy', 'done', 'done', 'done', 'done']), ['cy', 'ben', 'ana', 'ana']);
  // two people: the turns trade places and then go on as before
  assert.deepEqual(play(job({ turns: ['ana', 'ben'], who: ['ana'] }), ['swap:ben', 'done', 'done', 'done', 'done']), ['ben', 'ana', 'ana', 'ben']);
  // swapping back, or with someone else instead, leaves no trade behind
  assert.deepEqual(play(job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] }), ['swap:ben', 'swap:ana', 'done', 'done', 'done']), ['ana', 'ben', 'cy']);
  assert.deepEqual(play(job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] }), ['swap:ben', 'swap:cy', 'done', 'done', 'done', 'done']), ['cy', 'ben', 'ana', 'ana']);
  // the one paying back a turn can swap it on too
  assert.deepEqual(play(job({ turns: ['ana', 'ben'], who: ['ana'] }), ['swap:ben', 'done', 'swap:ben', 'done', 'done', 'done']), ['ben', 'ben', 'ana', 'ana']);
  // only with people in the order, since others have no turn to give back
  assert.deepEqual(plain(app.turnGive(job({ turns: ['ana', 'ben'], who: ['ana'] }), 'cy')), {});
  assert.deepEqual(plain(app.turnGive(job({ turns: ['ana', 'ben'], who: ['ana'] }), 'gone')), {});
});

test('skipping a turn passes it on without doing it, and calls off a swap made for it', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const turns = ['ana', 'ben', 'cy'];
  assert.deepEqual(plain(app.turnSkip(job({ turns, who: ['ben'] }))), { who: ['cy'], turnOf: '', trades: [] });
  assert.deepEqual(play(job({ turns, who: ['ana'] }), ['swap:ben', 'skip', 'done', 'done', 'done']), ['-', 'ben', 'cy', 'ana']);
  // a swap already done stays owed when a later turn is skipped
  assert.deepEqual(play(job({ turns, who: ['ana'] }), ['swap:cy', 'done', 'skip', 'done', 'done']), ['cy', '-', 'ana', 'ana']);
  assert.deepEqual(plain(app.turnSkip(job({ who: ['ben'] }))), {});
});

test('skipping a turn that pays back a swap moves the payback on, it does not forgive it', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  // Ana swapped with Ben, so Ana does Ben's next turn; that week is skipped, so she does Ben's one after
  assert.deepEqual(play(job({ turns: ['ana', 'ben'], who: ['ana'] }), ['swap:ben', 'done', 'skip', 'done', 'done', 'done', 'done']), ['ben', '-', 'ana', 'ana', 'ana', 'ben']);
  assert.deepEqual(plain(app.turnSkip(job({ turns: ['ana', 'ben'], who: ['ana'], turnOf: 'ben' }))), { who: ['ana'], turnOf: '', trades: [{ a: 'ana', b: 'ben' }] });
  // the payback swapped back to Ben, then skipped: Ana still owes him one
  assert.deepEqual(play(job({ turns: ['ana', 'ben'], who: ['ana'] }), ['swap:ben', 'done', 'swap:ben', 'skip', 'done', 'done', 'done', 'done']), ['ben', '-', 'ana', 'ana', 'ana', 'ben']);
  // the payback swapped on to Cy, then skipped: the swap with Cy is off, and Ana still owes Ben
  assert.deepEqual(play(job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] }), ['swap:ben', 'done', 'swap:cy', 'skip', 'done', 'done', 'done', 'done']), ['ben', '-', 'cy', 'ana', 'ana', 'cy']);
  // swapped back and done by Ben: Ana owes Ben once, not twice
  assert.deepEqual(play(job({ turns: ['ana', 'ben'], who: ['ana'] }), ['swap:ben', 'done', 'swap:ben', 'done', 'done', 'done', 'done']), ['ben', 'ben', 'ana', 'ana', 'ana']);
  // someone covering from old data, outside the order, owes nothing
  assert.deepEqual(plain(app.turnSkip(job({ turns: ['ana', 'ben'], who: ['cy'], turnOf: 'ana' }))), { who: ['ben'], turnOf: '', trades: [] });
});

test('a swap with someone who left the household is dropped', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const owed = job({ turns: ['ana', 'ben', 'cy'], who: ['ben'], trades: [{ a: 'dee', b: 'cy' }, { a: 'ana', b: 'cy' }] });
  assert.deepEqual(plain(app.turnDone(owed)), { who: ['ana'], turnOf: 'cy', trades: [] });
  assert.deepEqual(plain(app.turnRepair(owed)), { trades: [{ a: 'ana', b: 'cy' }] });
});

test('moving a person up or down the order', () => {
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'b', -1)), ['b', 'a', 'c']);
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'b', 1)), ['a', 'c', 'b']);
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'a', -1)), ['a', 'b', 'c']);
  assert.deepEqual(plain(app.moveIn(['a', 'b', 'c'], 'c', 1)), ['a', 'b', 'c']);
  assert.deepEqual(plain(app.moveIn(['a', 'b'], 'x', 1)), ['a', 'b']);
});

test('saving the sheet keeps the turn and its swaps, unless their people left the order', () => {
  app.setHome(people(['ana', 'ben', 'cy']));
  const ex = job({ turns: ['ana', 'ben'], who: ['ben'] });
  assert.deepEqual(plain(app.turnsSaved(ex, ['ana', 'ben', 'cy'], ['ben'])), { who: ['ben'], turns: ['ana', 'ben', 'cy'], turnOf: '', trades: [] });
  assert.deepEqual(plain(app.turnsSaved(ex, ['cy', 'ana'], ['ben'])), { who: ['cy'], turns: ['cy', 'ana'], turnOf: '', trades: [] });
  const swapped = job({ turns: ['ana', 'ben', 'cy'], who: ['ben'], turnOf: 'ana', trades: [{ a: 'ana', b: 'ben', open: true }] });
  assert.deepEqual(plain(app.turnsSaved(swapped, ['cy', 'ana', 'ben'], ['ben'])), { who: ['ben'], turns: ['cy', 'ana', 'ben'], turnOf: 'ana', trades: [{ a: 'ana', b: 'ben', open: true }] });
  assert.deepEqual(plain(app.turnsSaved(swapped, ['ana', 'cy'], ['ben'])), { who: ['ana'], turns: ['ana', 'cy'], turnOf: '', trades: [] });
  // a new job starts with the first person
  assert.deepEqual(plain(app.turnsSaved({ id: 'n', who: [] }, ['ben', 'ana'], [])), { who: ['ben'], turns: ['ben', 'ana'], turnOf: '', trades: [] });
  // not taking turns, or one person: who is as chosen
  assert.deepEqual(plain(app.turnsSaved(ex, [], ['ana', 'cy'])), { who: ['ana', 'cy'], turns: [], turnOf: '', trades: [] });
  assert.deepEqual(plain(app.turnsSaved(ex, ['cy', 'gone'], ['ben'])), { who: ['cy'], turns: [], turnOf: '', trades: [] });
});

test('the card says whose turn it is, who is doing it and who is next, and nothing more', () => {
  const ui = require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js'], ['card', 'turnNow', 'turnsBox']);
  ui.setHome(people(['ana', 'ben', 'cy']));
  const text = html => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
  const r = job({ next: '2099-01-04', turns: ['ana', 'ben'], who: ['ben'] });
  assert.match(text(ui.card({ k: 'routine', r })), /Ben’s turn · then Ana · every 1 weeks/);
  const swapped = job({ next: '2099-01-04', turns: ['ana', 'ben'], who: ['ben'], turnOf: 'ana', trades: [{ a: 'ana', b: 'ben', open: true }] });
  assert.match(text(ui.card({ k: 'routine', r: swapped })), /Ben is doing Ana’s turn, swapped · then Ana in place of Ben · every/);
  const payback = job({ next: '2099-01-04', turns: ['ana', 'ben', 'cy'], who: ['ana'], turnOf: 'ben' });
  assert.match(text(ui.card({ k: 'routine', r: payback })), /Ana is doing Ben’s turn · then Cy · every/);
  assert.doesNotMatch(text(ui.card({ k: 'routine', r: job({ next: '2099-01-04', who: ['ben'] }) })), /turn/);
  ui.setMe('ana');
  assert.match(text(ui.card({ k: 'routine', r: swapped })), /Ben is doing your turn, swapped · then you in place of Ben/);
  assert.equal(text(ui.turnNow(r)), 'This turn Ben’s turn · then you Skip this turn Swap with Ana');
  assert.equal(text(ui.turnNow(swapped)), 'This turn Ben is doing your turn, swapped · then you in place of Ben Skip this turn Swap back to Ana');
  assert.equal(text(ui.turnsBox(true, ['ben', 'ana'], ['ben'])), 'How it’s shared The same each time Take turns Ben 1 in the order ‹ › Taking part Ana 2 in the order ‹ › Taking part Cy Not taking part Add');
  assert.match(text(ui.turnsBox(true, ['ben'], ['ben'])), /Choose at least two people/);
});

const actions = () => require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'], ['routineDone', 'routineTurn', 'repairTurns', 'drawTurns', 'turnNow'], 'function render() {}');
const state = r => plain([r.who, r.turnOf || '', r.trades || []]);

test('ticking a job off passes the turn, and undo puts it back with its swap', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy'])); ui.setMe('ben');
  const r = job({ turns: ['ana', 'ben'], who: ['ben'], turnOf: 'ana', trades: [{ a: 'ana', b: 'ben', open: true }] });
  ui.R.set(r.id, r);
  ui.routineDone(r.id);
  const done = ui.R.get(r.id);
  assert.deepEqual(state(done), [['ana'], 'ben', []]);
  assert.deepEqual(plain(done.history), [{ d: done.lastDone, by: 'ben' }]);
  ui.undo();
  assert.deepEqual(state(ui.R.get(r.id)), [['ben'], 'ana', [{ a: 'ana', b: 'ben', open: true }]]);
});

test('undo after skipping or swapping puts the turn and the swaps back', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy'])); ui.setMe('ana');
  const r = job({ turns: ['ana', 'ben', 'cy'], who: ['ana'] });
  ui.R.set(r.id, r);
  ui.routineTurn(r.id, 'cy');
  assert.deepEqual(state(ui.R.get(r.id)), [['cy'], 'ana', [{ a: 'ana', b: 'cy', open: true }]]);
  ui.routineTurn(r.id);
  assert.deepEqual(state(ui.R.get(r.id)), [['ben'], '', []]);
  ui.undo();
  assert.deepEqual(state(ui.R.get(r.id)), [['cy'], 'ana', [{ a: 'ana', b: 'cy', open: true }]]);
  ui.undo(); // only the newest change has an undo
  ui.routineTurn(r.id, 'ana');
  assert.deepEqual(state(ui.R.get(r.id)), [['ana'], '', []]);
  ui.undo();
  assert.deepEqual(state(ui.R.get(r.id)), [['cy'], 'ana', [{ a: 'ana', b: 'cy', open: true }]]);
  // skipping a payback, and undo
  const p = job({ id: 'rt_2', turns: ['ana', 'ben'], who: ['ana'], turnOf: 'ben' });
  ui.R.set(p.id, p);
  ui.routineTurn(p.id);
  assert.deepEqual(state(ui.R.get(p.id)), [['ana'], '', [{ a: 'ana', b: 'ben' }]]);
  ui.undo();
  assert.deepEqual(state(ui.R.get(p.id)), [['ana'], 'ben', []]);
});

test('who is set to whoever does the turn when it no longer says so', () => {
  const ui = actions();
  ui.setHome(people(['ana', 'ben', 'cy'])); ui.setLoaded();
  const jobs = [
    job({ id: 'rt_gone', turns: ['ana', 'dee', 'ben', 'cy'], who: ['dee'] }), // Dee left: Ben was next
    job({ id: 'rt_old', turns: ['ana', 'ben'], who: [] }), // turns from before who was kept
    job({ id: 'rt_swap', turns: ['ana', 'ben'], who: ['ben'], turnOf: 'ana', trades: [{ a: 'ana', b: 'ben', open: true }] }),
    job({ id: 'rt_swapgone', turns: ['ana', 'dee', 'cy'], who: ['dee'], turnOf: 'ana', trades: [{ a: 'ana', b: 'dee', open: true }] }),
    job({ id: 'rt_owed', turns: ['ana', 'ben', 'cy'], who: ['ben'], trades: [{ a: 'dee', b: 'cy' }] }),
    job({ id: 'rt_fine', turns: ['ana', 'ben'], who: ['ben'] }),
    job({ id: 'rt_plain', who: [] }),
  ];
  for (const r of jobs) ui.R.set(r.id, r);
  const before = Object.fromEntries(jobs.map(r => [r.id, ui.R.get(r.id).updatedAt]));
  ui.repairTurns();
  assert.deepEqual(state(ui.R.get('rt_gone')), [['ben'], '', []]);
  assert.deepEqual(state(ui.R.get('rt_old')), [['ana'], '', []]);
  assert.deepEqual(state(ui.R.get('rt_swapgone')), [['ana'], '', []]);
  assert.deepEqual(state(ui.R.get('rt_owed')), [['ben'], '', []]);
  for (const id of ['rt_swap', 'rt_fine', 'rt_plain']) assert.equal(ui.R.get(id).updatedAt, before[id], id + ' left alone');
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
  assert.deepEqual(plain([saved.title, saved.turns, saved.who, saved.turnOf, saved.trades]), ['Bins', ['cy', 'ben'], ['cy'], '', []]);
});
