'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const load = require('./load');

function app() {
 const a = load(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'],
  ['viewToday', 'viewCalendar', 'act', 'today', 'addDays', 'renderShell'], 'function render() {}');
 a.setHome({ name: 'Our home', people: [{ id: 'ana', name: 'Ana', c: 1 }, { id: 'sam', name: 'Sam', c: 2 }] });
 a.setMe('ana');
 return a;
}

test('Today shows a record once, even when a follow-up is today and the original due date has passed', () => {
 const a = app(), today = a.today();
 a.R.set('e', { type: 'event', id: 'e', title: 'Book club', date: today, start: '23:59', who: ['ana'] });
 a.R.set('t', { type: 'task', id: 't', title: 'Plumbing', due: today, waitOn: 'Bob', waitDue: a.addDays(today, -1), who: ['sam'] });
 const html = a.viewToday();
 assert.equal(html.match(/Book club/g).length, 1);
 assert.match(html, /Book club .*Up next/);
 assert.equal(html.match(/data-act="open-rec" data-id="t"/g).length, 1);
 assert.match(html, /class="overdue".*Plumbing/);
 a.U.who = 'ana';
 assert.doesNotMatch(a.viewToday(), /Plumbing|class="overdue"/);
});

test('Today keeps checking off the next task and adding dated items one click away', () => {
 const a = app();
 a.R.set('t', { type: 'task', id: 't', title: 'Paint', due: a.addDays(a.today(), 2), who: [] });
 const html = a.viewToday();
 assert.match(html, /Next up.*data-act="task-tick" data-id="t"/);
 for (const kind of ['task', 'event']) {
  assert.ok(html.includes(`data-act="new-${kind}" data-id="${a.today()}"`));
 }
});

test('month and week views keep the agenda and event date together at month boundaries', () => {
 const a = app();
 a.U.view = 'calendar';
 const click = (action, id) => a.act(action, { dataset: { id } });
 click('cal-day', '2028-01-31');
 click('cal-month', '1');
 assert.equal(a.U.calDay, '2028-02-29');
 click('cal-mode', 'week');
 click('cal-week', '7');
 click('cal-mode', 'month');
 const html = a.viewCalendar();
 assert.match(html, /March 2028/);
 assert.match(html, /class="cd sel[^"]*" data-act="cal-day" data-id="2028-03-07"/);
 assert.match(html, /data-act="new-event" data-id="2028-03-07"/);
});

test('quick add clears the redrawn field and keeps the sheet and Today types separate', () => {
 const a = load(['core.js', 'views1.js'], ['doCapture'], 'function render() {}');
 const input = () => ({ id: 'cap-today', dataset: {}, value: 'Buy stamps today', focus() {} });
 const previous = input();
 previous.dataset.kind = 'page';
 a.els['cap-today'] = input();
 a.doCapture(previous);
 assert.equal([...a.R.values()][0].type, 'page');
 assert.equal(a.els['cap-today'].value, '');
});
