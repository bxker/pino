// Run with: node --test web/test/*.test.js
// Tasks waiting on someone: while waiting, due is the follow-up date, so reminders on the server and
// on devices follow it with no change to their code; the task's own deadline waits in waitDue.
'use strict';
const test = require('node:test'), assert = require('node:assert/strict');
const app = require('./load')(['core.js', 'editor.js', 'views1.js'], ['waitState', 'waitSaved', 'waitStop', 'card']);
const plain = x => JSON.parse(JSON.stringify(x));
const task = o => ({ id: 'tk_1', type: 'task', title: 'Fix the gutter', due: '2027-01-20', time: '', who: [], done: false, ...o });

test('what counts as waiting, and when it is back', () => {
  const day = '2027-01-10';
  assert.equal(app.waitState(task({}), day), '');
  assert.equal(app.waitState(task({ waitOn: 'Bob', due: '2027-01-15' }), day), 'waiting');
  assert.equal(app.waitState(task({ waitOn: 'Bob', due: '2027-01-10' }), day), 'back');
  assert.equal(app.waitState(task({ waitOn: 'Bob', due: '2027-01-02' }), day), 'back');
  assert.equal(app.waitState(task({ waitOn: 'Bob', due: '' }), day), 'back');
  assert.equal(app.waitState(task({ waitOn: 'Bob', due: '2027-01-15', done: true }), day), '');
});

test('starting to wait keeps the deadline and time aside and makes the follow-up date due', () => {
  assert.deepEqual(plain(app.waitSaved({ due: '2027-01-20', time: '15:00', waitOn: ' Bob’s Roofing ', until: '2027-01-12' })),
    { waitOn: 'Bob’s Roofing', waitDue: '2027-01-20', waitTime: '15:00', due: '2027-01-12', time: '' });
  // no follow-up date: a week from today
  const t = new Date(); t.setDate(t.getDate() + 7);
  const week = `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, '0')}-${String(t.getDate()).padStart(2, '0')}`;
  assert.equal(app.waitSaved({ due: '', time: '', waitOn: 'Bob', until: '' }).due, week);
  // not waiting: the task as typed
  assert.deepEqual(plain(app.waitSaved({ due: '2027-01-20', time: '15:00', waitOn: '  ', until: '2027-01-12' })),
    { waitOn: '', waitDue: '', waitTime: '', due: '2027-01-20', time: '15:00' });
});

test('stopping puts the deadline and time back', () => {
  assert.deepEqual(plain(app.waitStop(task({ waitOn: 'Bob', waitDue: '2027-01-20', waitTime: '15:00', due: '2027-01-12' }))),
    { waitOn: '', waitDue: '', waitTime: '', due: '2027-01-20', time: '15:00' });
  assert.deepEqual(plain(app.waitStop(task({ waitOn: 'Bob', due: '2027-01-12' }))), { waitOn: '', waitDue: '', waitTime: '', due: '', time: '' });
  assert.deepEqual(plain(app.waitStop(task({}))), {});
});

test('the card says who it waits on, and "Follow up with" once it is back', () => {
  app.setHome({ name: 'H', people: [{ id: 'ana', name: 'Ana', c: 0 }] });
  const text = html => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
  const waiting = text(app.card({ k: 'task', r: task({ waitOn: 'Bob', waitDue: '2099-02-01', due: '2099-01-12' }) }));
  assert.match(waiting, /Waiting on Bob · due .* · follow up /);
  assert.match(waiting, /Stop waiting/);
  const back = text(app.card({ k: 'task', r: task({ waitOn: 'Bob', due: '2000-01-12' }) }, { late: true }));
  assert.match(back, /Follow up with Bob since Wed Jan 12, 2000 ·/);
  assert.doesNotMatch(text(app.card({ k: 'task', r: task({}) })), /Follow up|Waiting/);
});

test('finishing a waiting task ends the wait, and undo brings the wait back', () => {
  const ui = require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'], ['finishTask', 'stopWaiting'], 'function render() {}');
  ui.setHome({ name: 'H', people: [{ id: 'ana', name: 'Ana', c: 0 }] }); ui.setMe('ana');
  const k = task({ waitOn: 'Bob', waitDue: '2099-02-01', waitTime: '15:00', due: '2099-01-12' });
  ui.R.set(k.id, k);
  ui.finishTask(k.id);
  const done = ui.R.get(k.id);
  assert.deepEqual([done.done, done.waitOn, done.due, done.time], [true, '', '2099-02-01', '15:00']);
  ui.undo();
  const back = ui.R.get(k.id);
  assert.deepEqual([back.done, back.waitOn, back.waitDue, back.waitTime, back.due, back.time], [false, 'Bob', '2099-02-01', '15:00', '2099-01-12', '']);
  ui.stopWaiting(k.id);
  const stopped = ui.R.get(k.id);
  assert.deepEqual([stopped.waitOn, stopped.due, stopped.time], ['', '2099-02-01', '15:00']);
  ui.undo();
  assert.equal(ui.R.get(k.id).waitOn, 'Bob');
  // a repeating task counts its next date from its own deadline, not the follow-up date
  const r = task({ id: 'tk_2', every: 1, unit: 'months', from: '2099-02-01', waitOn: 'Bob', waitDue: '2099-02-01', due: '2099-01-12' });
  ui.R.set(r.id, r);
  ui.finishTask(r.id);
  assert.deepEqual([ui.R.get(r.id).due, ui.R.get(r.id).waitOn], ['2099-03-01', '']);
  ui.undo();
  assert.deepEqual([ui.R.get(r.id).due, ui.R.get(r.id).waitOn], ['2099-01-12', 'Bob']);
});

const pageApp = () => {
  const ui = require('./load')(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'], ['viewTasks', 'viewToday', 'waitField', 'waitLate', 'waitWarn', 'counts', 'card'], 'function render() {}');
  ui.setHome({ name: 'H', people: [{ id: 'ana', name: 'Ana', c: 0 }] }); ui.setMe('ana');
  return ui;
};
const text = html => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
const ymdIn = n => { const d = new Date(); d.setDate(d.getDate() + n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
const field = value => ({ value });
const taskForm = o => ({ dataset: { form: 'task' }, title: field('Fix the gutter'), due: field(''), time: field(''), repeat: field(''), every: field('2'), unit: field('weeks'), who: field('ana'), project: field(''), links: field(''), waitOn: field(''), waitUntil: field(''), ...Object.fromEntries(Object.entries(o).map(([k, v]) => [k, field(v)])) });

test('a deadline that passes during the wait shows, and counts as late', () => {
  const ui = pageApp();
  assert.equal(ui.waitLate(task({ waitOn: 'Bob', waitDue: ymdIn(-1), due: ymdIn(5) })), true);
  assert.equal(ui.waitLate(task({ waitOn: 'Bob', waitDue: ymdIn(1), due: ymdIn(5) })), false);
  assert.equal(ui.waitLate(task({ waitOn: 'Bob', waitDue: '', due: ymdIn(5) })), false);
  assert.match(text(ui.card({ k: 'task', r: task({ waitOn: 'Bob', waitDue: '2099-01-20', due: '2099-01-12' }) })), /Waiting on Bob · due .* · follow up /);
  ui.R.set('tk_late', task({ id: 'tk_late', title: 'Gutter', waitOn: 'Bob', waitDue: ymdIn(-1), due: ymdIn(5) }));
  ui.R.set('tk_wait', task({ id: 'tk_wait', title: 'Roof', waitOn: 'Cy', waitDue: ymdIn(9), due: ymdIn(5) }));
  ui.R.set('tk_open', task({ id: 'tk_open', title: 'Paint', due: ymdIn(2) }));
  const page = text(ui.viewTasks());
  assert.match(page, /2 open · 1 waiting · 1 late/);
  assert.match(page, /Late 1 Gutter Waiting on Bob · late since Yesterday · follow up .*Paint.*Waiting 1 Roof Waiting on Cy · due .* · follow up /);
  assert.deepEqual([...ui.counts().tasks], [1, 0]);
  const today = text(ui.viewToday());
  assert.match(today, /Late 1 Gutter/);
  assert.match(today, /Waiting 1 Roof/);
  assert.doesNotMatch(today, /Next up Roof/);
});

test('the sheet warns when the follow-up comes after the due date', () => {
  const ui = pageApp();
  assert.match(ui.waitWarn('2099-01-10', '2099-01-12'), /after it’s due/);
  assert.equal(ui.waitWarn('2099-01-12', '2099-01-12'), '');
  assert.equal(ui.waitWarn('', '2099-01-12'), '');
  const on = text(ui.waitField(task({ waitOn: 'Bob', waitDue: '2099-01-10', due: '2099-01-12' })));
  assert.match(on, /^Waiting on Bob Waiting on Follow up on .*after it’s due.*Stop waiting$/);
  const off = ui.waitField(task({}));
  assert.match(text(off), /^Waiting on someone\?/);
  assert.doesNotMatch(off, /<details[^>]* open/);
});

test('the sheet starts and stops a wait, and a repeating task keeps its own dates', () => {
  const ui = pageApp();
  ui.U.sheet = { kind: 'task', id: null };
  ui.fire('submit', { target: taskForm({ due: '2099-01-20', time: '09:00', waitOn: 'Bob', waitUntil: '2099-01-12' }), preventDefault() {} });
  const k = [...ui.R.values()].find(r => r.type === 'task');
  assert.deepEqual([k.waitOn, k.waitDue, k.waitTime, k.due, k.time], ['Bob', '2099-01-20', '09:00', '2099-01-12', '']);
  // saved again with the same fields: still waiting, the deadline kept
  ui.U.sheet = { kind: 'task', id: k.id };
  ui.fire('submit', { target: taskForm({ due: '2099-01-20', time: '09:00', waitOn: 'Bob', waitUntil: '2099-01-14' }), preventDefault() {} });
  assert.deepEqual([ui.R.get(k.id).waitDue, ui.R.get(k.id).due], ['2099-01-20', '2099-01-14']);
  // cleared: not waiting, due as typed
  ui.U.sheet = { kind: 'task', id: k.id };
  ui.fire('submit', { target: taskForm({ due: '2099-01-20', time: '09:00', waitOn: '', waitUntil: '2099-01-14' }), preventDefault() {} });
  assert.deepEqual([ui.R.get(k.id).waitOn, ui.R.get(k.id).due, ui.R.get(k.id).time], ['', '2099-01-20', '09:00']);
  // a repeating task keeps counting from its own date while it waits
  ui.U.sheet = { kind: 'task', id: null };
  ui.fire('submit', { target: taskForm({ title: 'Filter', due: '2099-02-01', repeat: '1 months' }), preventDefault() {} });
  const rep = [...ui.R.values()].find(r => r.title === 'Filter');
  assert.equal(rep.from, '2099-02-01');
  ui.U.sheet = { kind: 'task', id: rep.id };
  ui.fire('submit', { target: taskForm({ title: 'Filter', due: '2099-02-01', repeat: '1 months', waitOn: 'Bob', waitUntil: '2099-01-25' }), preventDefault() {} });
  assert.deepEqual([ui.R.get(rep.id).from, ui.R.get(rep.id).waitDue, ui.R.get(rep.id).due], ['2099-02-01', '2099-02-01', '2099-01-25']);
});

const press = (ui, act, id, data = {}) => { const el = { tagName: 'BUTTON', dataset: { act, id, ...data }, closest: () => null }; ui.fire('click', { target: { closest: sel => sel === '[data-act]' ? el : null }, preventDefault() {}, stopPropagation() {} }); };

test('on a late waiting task, Tomorrow and Next week move its due date, not the follow-up', () => {
  const ui = pageApp();
  const k = task({ waitOn: 'Bob', waitDue: ymdIn(-2), due: ymdIn(5) });
  ui.R.set(k.id, k); ui.els['toast-text'] = { textContent: '' };
  press(ui, 'task-snooze', k.id, { n: '1' });
  assert.deepEqual([ui.R.get(k.id).waitDue, ui.R.get(k.id).due], [ymdIn(1), ymdIn(5)]);
  assert.match(ui.els['toast-text'].textContent, /^Due date moved to Tomorrow/);
  ui.undo();
  assert.deepEqual([ui.R.get(k.id).waitDue, ui.R.get(k.id).due], [ymdIn(-2), ymdIn(5)]);
  // both dates passed: both move, so the task leaves Late at once
  const both = task({ id: 'tk_8', waitOn: 'Bob', waitDue: ymdIn(-3), due: ymdIn(-1) });
  ui.R.set(both.id, both);
  press(ui, 'task-snooze', both.id, { n: '1' });
  assert.deepEqual([ui.R.get(both.id).waitDue, ui.R.get(both.id).due], [ymdIn(1), ymdIn(1)]);
  assert.match(ui.els['toast-text'].textContent, /^Moved to Tomorrow/);
  ui.undo();
  assert.deepEqual([ui.R.get(both.id).waitDue, ui.R.get(both.id).due], [ymdIn(-3), ymdIn(-1)]);
  // not waiting: as before
  const plainTask = task({ id: 'tk_9', due: ymdIn(-2) });
  ui.R.set(plainTask.id, plainTask);
  press(ui, 'task-snooze', plainTask.id, { n: '7' });
  assert.equal(ui.R.get(plainTask.id).due, ymdIn(7));
});

test('on the follow-up day, a due date that already passed still shows, and counts as late', () => {
  const ui = pageApp();
  const k = task({ waitOn: 'Bob', waitDue: ymdIn(-1), due: ymdIn(0) });
  assert.equal(ui.waitLate(k), true);
  assert.match(text(ui.card({ k: 'task', r: k }, { late: true })), /Follow up with Bob today · was due Yesterday ·/);
  assert.match(text(ui.card({ k: 'task', r: task({ waitOn: 'Bob', waitDue: ymdIn(-3), due: ymdIn(-1) }) }, { late: true })), /Follow up with Bob since Yesterday · was due [A-Z][a-z]{2} [A-Z][a-z]{2} \d+ ·/);
  ui.R.set(k.id, k);
  assert.match(text(ui.viewTasks()), /Late 1 Fix the gutter Follow up with Bob/);
});

test('the warning also follows typing who it waits on', () => {
  const ui = pageApp();
  const warn = { textContent: '', hidden: true };
  ui.els['wait-warn'] = warn;
  const form = { due: field('2099-01-10'), waitUntil: field('2099-01-12'), waitOn: field('') };
  ui.fire('input', { target: { name: 'waitOn', dataset: {}, form } });
  assert.equal(warn.hidden, true);
  form.waitOn.value = 'Bob';
  ui.fire('input', { target: { name: 'waitOn', dataset: {}, form } });
  assert.deepEqual([warn.hidden, /after it’s due/.test(warn.textContent)], [false, true]);
});

test('Stop waiting in the sheet keeps the sheet open', () => {
  const ui = pageApp();
  const k = task({ waitOn: 'Bob', waitDue: '2099-02-01', due: '2099-01-12' });
  ui.R.set(k.id, k);
  ui.U.sheet = { kind: 'task', id: k.id };
  const box = { querySelector: () => null };
  ui.els['wait-box'] = box;
  press(ui, 'wait-stop', k.id);
  assert.deepEqual([ui.R.get(k.id).waitOn, ui.R.get(k.id).due], ['', '2099-02-01']);
  assert.equal(ui.U.sheet && ui.U.sheet.id, k.id);
  assert.match(box.outerHTML, /Waiting on someone\?/);
});
