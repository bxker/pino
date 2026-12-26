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
  assert.match(waiting, /Waiting on Bob · follow up /);
  assert.match(waiting, /Stop waiting/);
  const back = text(app.card({ k: 'task', r: task({ waitOn: 'Bob', due: '2000-01-12' }) }, { late: true }));
  assert.match(back, /Follow up with Bob · Late since /);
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
