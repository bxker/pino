'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const load = require('./load');
// Arrays made inside the app's context aren't this one's, so compare them as JSON.
const same = (x, y, m) => assert.deepEqual(JSON.parse(JSON.stringify(x)), y, m);

function app() {
 const a = load(['core.js', 'editor.js', 'views1.js', 'views2.js', 'notes.js', 'sheets.js', 'actions.js'],
  ['viewPages', 'act', 'folders', 'folderOf', 'folderPath', 'parentOf', 'canNest', 'nestFolder', 'moveNote', 'deleteFolder',
   'migrateFolders', 'notesIn', 'sortNotes', 'notesAt', 'NOTES_FORM', 'NOTES_UI', 'HOME_', 'pages'],
  'function viewSearch() { return ""; } window.scrollTo = () => {}; const HOME_ = () => HOME;');
 a.setHome({ name: 'Our home', people: [{ id: 'ana', name: 'Ana', c: 1 }] });
 a.setMe('ana');
 a.setLoaded();
 a.add = (type, id, title, fields) => a.R.set(id, { type, id, title, ...fields });
 a.folder = (id, title, parent = '') => a.add('folder', id, title, { parent });
 a.note = (id, title, fields) => a.add('page', id, title, { body: '', ...fields });
 a.click = (action, id, q) => a.act(action, { dataset: { id, q } });
 return a;
}

test('Folders kept in the household settings become folder items once, with the same ids', () => {
 const a = app();
 a.setHome({ ...a.HOME_(), folders: [{ id: 'fd_house', name: 'House' }, { id: 'fd_kids', name: 'Kids' }] });
 a.note('n1', 'Paint colours', { folder: 'fd_house' });
 // Until they move, they still count, so nothing looks lost.
 same(a.folders().map(f => f.title), ['House', 'Kids']);
 assert.equal(a.folderOf(a.R.get('n1')), 'fd_house');
 assert.equal(a.migrateFolders(), true);
 assert.equal(a.R.get('fd_house').type, 'folder');
 assert.equal(a.R.get('fd_house').title, 'House');
 assert.equal(a.R.get('fd_house').parent, '');
 assert.equal(a.HOME_().folders, undefined);
 assert.equal(a.folderOf(a.R.get('n1')), 'fd_house');
 assert.equal(a.migrateFolders(), false);
 assert.equal(a.folders().length, 2);
});

test('Folders nest three deep, never inside themselves', () => {
 const a = app();
 a.folder('h', 'Household'); a.folder('ap', 'Appliances', 'h'); a.folder('m', 'Manuals', 'ap'); a.folder('k', 'Kids');
 same(a.folderPath('m').map(f => f.title), ['Household', 'Appliances', 'Manuals']);
 assert.equal(a.canNest('k', 'ap'), true);
 assert.equal(a.canNest('k', 'm'), false, 'a fourth level');
 assert.equal(a.canNest('h', 'm'), false, 'inside its own subfolder');
 assert.equal(a.canNest('ap', 'k'), true, 'Appliances and Manuals fit under Kids');
 assert.equal(a.nestFolder('h', 'ap'), false);
 assert.equal(a.R.get('h').parent, '');
 assert.equal(a.nestFolder('ap', 'k'), true);
 same(a.folderPath('m').map(f => f.title), ['Kids', 'Appliances', 'Manuals']);
 // A parent that was deleted, or a loop written by two devices at once, counts as the top.
 a.folder('lost', 'Lost', 'gone');
 a.folder('x', 'X', 'y'); a.folder('y', 'Y', 'x');
 assert.equal(a.parentOf(a.R.get('lost')), '');
 assert.equal(a.parentOf(a.R.get('x')), '');
});

test('Deleting a folder moves what was in it up one level, and undo puts it back', () => {
 const a = app();
 a.folder('h', 'Household'); a.folder('ap', 'Appliances', 'h'); a.folder('m', 'Manuals', 'ap');
 a.note('n1', 'Dishwasher', { folder: 'ap' }); a.note('n2', 'Oven manual', { folder: 'm' });
 a.deleteFolder('ap');
 assert.equal(a.R.has('ap'), false);
 assert.equal(a.R.get('n1').folder, 'h');
 assert.equal(a.R.get('m').parent, 'h');
 assert.equal(a.R.get('n2').folder, 'm');
 a.undo();
 assert.equal(a.R.get('ap').parent, 'h');
 assert.equal(a.R.get('n1').folder, 'ap');
 assert.equal(a.R.get('m').parent, 'ap');
});

test('A folder counts its subfolders’ notes; All notes leaves out notes on tasks and events', () => {
 const a = app();
 a.folder('h', 'Household'); a.folder('ap', 'Appliances', 'h');
 a.note('n1', 'Dishwasher', { folder: 'ap', body: 'Filter #warranty' }); a.note('n2', 'Loose', {});
 a.add('task', 't1', 'Call plumber', { notes: 'Ask about the #warranty' });
 assert.equal(a.notesIn('h').length, 0);
 assert.equal(a.notesIn('h', { deep: true }).length, 1);
 same(a.notesIn('all').map(p => p.id).sort(), ['n1', 'n2']);
 same(a.notesIn('none').map(p => p.id), ['n2']);
 same(a.notesIn('attached').map(p => p.id), ['t1']);
 same(a.notesIn('all', { tag: 'warranty' }).map(p => p.id).sort(), ['n1', 't1']);
});

test('Pinned notes come first, then by the chosen order', () => {
 const a = app();
 a.note('b', 'Banana', { updatedAt: 3, createdAt: 1 }); a.note('a', 'Apple', { updatedAt: 1, createdAt: 3 }); a.note('p', 'Zebra', { pinned: true, updatedAt: 0, createdAt: 0 });
 const ids = sort => a.sortNotes(a.pages(), sort).map(p => p.id);
 same(ids('edited'), ['p', 'b', 'a']);
 same(ids('created'), ['p', 'a', 'b']);
 same(ids('title'), ['p', 'a', 'b']);
});

test('The address says where you are: Notes, a folder, or a note', () => {
 const a = app();
 a.folder('h', 'Household'); a.folder('ap', 'Appliances', 'h');
 a.note('n1', 'Dishwasher', { folder: 'ap', body: 'Bosch 500' }); a.note('n2', 'Gift ideas', {});
 a.U.view = 'pages'; a.U.detail = null;
 let html = a.viewPages();
 assert.match(html, /data-at="home"/);
 assert.match(html, /<h1 id="screen-title"[^>]*>Notes<\/h1>/);
 assert.match(html, /data-act="nplace" data-id="h"/);
 assert.doesNotMatch(html, /data-act="nplace" data-id="ap"/, 'Appliances waits until Household is opened');
 a.click('nfold', 'h');
 assert.match(a.viewPages(), /data-act="nplace" data-id="ap"/);
 a.U.detail = 'ap';
 html = a.viewPages();
 assert.match(html, /data-at="list"/);
 assert.match(html, />Appliances<\/h1>/);
 assert.match(html, /‹ Household/);
 assert.match(html, /Household \/ Appliances/);
 assert.match(html, /Dishwasher/);
 assert.doesNotMatch(html, /data-act="open-rec" data-id="n2"/);
 a.U.detail = 'n1';
 html = a.viewPages();
 assert.match(html, /data-at="note"/);
 assert.match(html, /id="ed-page-n1"/);
 assert.match(html, /‹ Appliances/);
 assert.match(html, /data-act="note-move" data-id="n1"/);
 a.U.detail = 'gone';
 assert.match(a.viewPages(), /This note was deleted/);
});

test('Moving a note, making a folder inside a folder, and undo', () => {
 const a = app();
 a.folder('h', 'Household'); a.note('n1', 'Dishwasher', {});
 assert.equal(a.moveNote('n1', 'h'), true);
 assert.equal(a.R.get('n1').folder, 'h');
 a.undo();
 assert.equal(a.R.get('n1').folder, '');
 const form = (id, name, parent) => ({ dataset: { id }, name: { value: name }, parent: { value: parent } });
 const v = f => n => String(f[n].value).trim();
 let f = form('', 'Appliances', 'h'); a.NOTES_FORM.folder(f, v(f));
 const ap = a.folders().find(x => x.title === 'Appliances');
 assert.equal(ap.parent, 'h');
 f = form('', 'Manuals', ap.id); a.NOTES_FORM.folder(f, v(f));
 f = form('', 'Too deep', a.folders().find(x => x.title === 'Manuals').id); a.NOTES_FORM.folder(f, v(f));
 assert.equal(a.folders().find(x => x.title === 'Too deep').parent, '', 'a fourth level goes to the top instead');
 f = form(ap.id, 'Kitchen appliances', 'h'); a.NOTES_FORM.folder(f, v(f));
 assert.equal(a.R.get(ap.id).title, 'Kitchen appliances');
});
