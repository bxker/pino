'use strict';
// The phone layout: one Add, a light header mark, a picture with no box, iPhone sizes, and a page
// from an older release reloading itself.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path');
const load = require('./load');

const file = f => fs.readFileSync(path.join(__dirname, '..', f));
const css = file('app/app.css').toString();

function app() {
 const a = load(['core.js', 'editor.js', 'views1.js', 'sheets.js', 'actions.js'],
  ['viewToday', 'renderShell', 'shouldReload', 'serverBuild'], 'function render() {}');
 a.setHome({ name: 'Our home', people: [{ id: 'ana', name: 'Ana', c: 1 }, { id: 'sam', name: 'Sam', c: 2 }] });
 a.setMe('ana');
 return a;
}

test('the phone header has one Add, and Today adds nothing that floats over it', () => {
 const a = app();
 a.U.view = 'today';
 const top = a.renderShell();
 assert.equal(top.match(/data-act="quick-add"/g).length, 1);
 const today = a.viewToday();
 assert.doesNotMatch(today, /quick-add|class="fab/);
 assert.doesNotMatch(file('app/index.html').toString(), /fab/);
 // only the tab bar, the sheets and the toast are fixed: no button floats over the page
 const fixed = [...css.matchAll(/([^{}]+)\{[^}]*position:fixed/g)].map(m => m[1].trim());
 assert.deepEqual(fixed, ['nav.dock', '#sheet', '#toast', '#picker']);
});

test('the header mark has no dark square, so it reads in light and dark', () => {
 const top = app().renderShell();
 assert.match(top, /class="ws"[^>]*><svg class="mark"/);
 assert.doesNotMatch(top, /icon-180/);
 assert.match(css, /\.ws \.mark\{[^}]*color:var\(--brand\)/);
});

test('the picture has a clear background, and nothing blends or inverts it', () => {
 const png = file('app/cottage.png');
 const type = png[25]; // the colour type in IHDR: 3 is a palette, 6 is RGBA
 assert.ok(type === 6 || (type === 3 && png.includes(Buffer.from('tRNS'))), 'cottage.png has no transparency');
 assert.doesNotMatch(css, /mix-blend-mode/);
 assert.doesNotMatch(css, /invert\(/);
 assert.match(css, /img\{max-width:100%\}/);
 // on a phone it's a small strip in the one column, not a second column off the screen
 assert.match(css, /@media\(max-width:660px\)\{[^@]*\.landscape\{grid-column:1;[^}]*max-height:56px/);
});

test('iPhone sizes: 17pt text, a 49pt tab bar over the home indicator, fields that don\'t zoom', () => {
 assert.match(css, /--dock:calc\(49px \+ max\(env\(safe-area-inset-bottom\),6px\)\)/);
 assert.match(css, /@media\(max-width:600px\)\{\n body\{font-size:17px/);
 assert.match(css, /inset:min\(0px,calc\(50% - 22px\)\)/);
 // iPhone zooms in on a field under 16px and stays zoomed in
 for (const m of css.matchAll(/([^{}]*(?:input|select|textarea)[^{}]*)\{([^}]*)\}/g)) {
  const size = /font-size:(\d+)px/.exec(m[2]);
  if (size && +size[1] < 16) assert.match(css, new RegExp(`@media\\(pointer:coarse\\)\\{[^@]*${m[1].trim().split(',').pop().replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}[^{]*\\{font-size:16px`), m[1]);
 }
});

test('a page from an older release reloads once, and never over an open sheet', () => {
 const a = app();
 assert.equal(a.serverBuild('<meta name="vesta-build" content="2.8.0">'), '2.8.0');
 assert.equal(a.serverBuild('<title>Vesta</title>'), '');
 assert.equal(a.shouldReload('2.7.0', '2.8.0', false, null), true);
 assert.equal(a.shouldReload(null, '2.8.0', false, null), true); // a page from before the stamp
 assert.equal(a.shouldReload('2.8.0', '2.8.0', false, null), false);
 assert.equal(a.shouldReload('', '', false, null), false); // not a release build
 assert.equal(a.shouldReload('2.7.0', '2.8.0', true, null), false);
 assert.equal(a.shouldReload('2.7.0', '2.8.0', false, '2.8.0'), false); // tried already
});

test('the image build stamps the release into the page and its stylesheet', () => {
 const page = file('app/index.html').toString(), docker = file('../Dockerfile').toString();
 assert.ok(page.includes('<meta name="vesta-build" content="">'));
 assert.ok(page.includes('<link rel="stylesheet" href="app.css">'));
 assert.ok(docker.includes('name=\\"vesta-build\\" content=\\"\\"'));
 assert.ok(docker.includes('s/href=\\"app.css\\"/href=\\"app.css?v=$VERSION\\"/'));
});
