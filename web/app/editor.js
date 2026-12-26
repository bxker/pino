'use strict';
/* ================= rich text: stored as simple markdown, edited as formatted text ================= */
// A link to a note or any other item: [[id|label]], like Obsidian's [[target|alias]]. It goes by
// the id, so renaming the item keeps the link; it shows the item's name today, and the label only
// once the item is gone.
const WIKI = /\[\[([A-Za-z0-9_-]{1,64})\|([^\]\n]{0,200})\]\]/g;
const wikiLabel = t => String(t || 'Untitled').replace(/[\[\]|\n]/g, ' ').trim().slice(0, 120) || 'Untitled';
function wikiHtml(id, label) {
 const r = R.get(id);
 if (!r) return `<span class="wl gone" data-wl="${esc(id)}" contenteditable="false" title="This was deleted">${esc(label || 'Deleted')}</span>`;
 return `<a class="wl" data-wl="${esc(id)}" data-act="open-rec" data-id="${esc(id)}" href="#" contenteditable="false">${icon(r.type === 'page' ? 'page' : tIcon(r.type), 14)}${esc(wikiLabel(r.title))}</a>`;
}
function mdInline(s) {
 const links = [], wikis = [], codes = [];
 // The characters that hold places below can't come from the text itself.
 let t = String(s).replace(/[\u0000\u0001\u0002]/g, '').replace(/`([^`\n]{1,300})`/g, (m, c) => { codes.push(c); return '\u0002' + (codes.length - 1) + '\u0002'; }).replace(WIKI, (m, id, label) => { wikis.push([id, label]); return '\u0001' + (wikis.length - 1) + '\u0001'; }).replace(/\[([^\]\n]{1,200})\]\((https?:\/\/[^\s)]{1,500})\)/g, (m, txt, url) => { links.push([txt, url]); return '\u0000' + (links.length - 1) + '\u0000'; });
 t = esc(t)
  .replace(/\*\*(.+?)\*\*/g, '<b>$1</b>')
  .replace(/~~(.+?)~~/g, '<s>$1</s>')
  .replace(/(^|[\s(])_(\S(?:.*?\S)?)_(?=[\s).,!?:;]|$)/g, '$1<i>$2</i>');
 return t.replace(/\u0000(\d+)\u0000/g, (m, i) => { const [txt, url] = links[+i]; return `<a href="${esc(url)}" target="_blank" rel="noopener noreferrer">${esc(txt)}</a>`; })
  .replace(/\u0001(\d+)\u0001/g, (m, i) => wikiHtml(...wikis[+i]))
  .replace(/\u0002(\d+)\u0002/g, (m, i) => `<code>${esc(codes[+i])}</code>`);
}
// Lists nest by two spaces (or a tab) a level, up to five levels. ``` fences hold code as typed.
function mdToHtml(md) {
 const lines = String(md || '').replace(/\r/g, '').split('\n'), out = [], stack = [];
 const closeTo = d => { while (stack.length && stack[stack.length - 1].depth > d) out.push('</' + stack.pop().tag + '>'); };
 const item = (k, depth, html, attr = '') => {
  closeTo(depth);
  const top = stack[stack.length - 1];
  if (top && top.depth === depth && top.k !== k) out.push('</' + stack.pop().tag + '>');
  const now = stack[stack.length - 1];
  if (!now || now.depth < depth) { const tag = k === 'ol' ? 'ol' : 'ul'; out.push(k === 'cl' ? '<ul class="cl">' : '<' + tag + '>'); stack.push({ k, tag, depth }); }
  out.push(`<li${attr}>${html || '<br>'}</li>`);
 };
 let code = null;
 for (const ln of lines) {
  if (code) { if (/^\s*```\s*$/.test(ln)) { out.push(`<pre>${esc(code.join('\n')) || '<br>'}</pre>`); code = null; } else code.push(ln); continue; }
  if (/^\s*```/.test(ln)) { closeTo(-1); code = []; continue; }
  let m;
  const depth = Math.min(4, (/^[ \t]*/.exec(ln)[0].replace(/\t/g, '  ').length) >> 1);
  if ((m = /^\s*[-*] \[( |x|X)\] ?(.*)$/.exec(ln))) { item('cl', depth, mdInline(m[2]), ` data-c="${m[1] === ' ' ? 0 : 1}"`); continue; }
  if ((m = /^\s*[-*] (.*)$/.exec(ln))) { item('ul', depth, mdInline(m[1])); continue; }
  if ((m = /^\s*\d+[.)] (.*)$/.exec(ln))) { item('ol', depth, mdInline(m[1])); continue; }
  closeTo(-1);
  if ((m = /^#{1,6} (.*)$/.exec(ln))) out.push(`<h3>${mdInline(m[1])}</h3>`);
  else if ((m = /^> ?(.*)$/.exec(ln))) out.push(`<blockquote>${mdInline(m[1])}</blockquote>`);
  else if (/^\s*(---|\*\*\*)\s*$/.test(ln)) out.push('<hr>');
  else if (ln.trim()) out.push(`<p>${mdInline(ln)}</p>`);
 }
 if (code) out.push(`<pre>${esc(code.join('\n')) || '<br>'}</pre>`);
 closeTo(-1);
 return out.join('').replace(/<\/blockquote><blockquote>/g, '<br>');
}
const INLINE = new Set(['B', 'STRONG', 'I', 'EM', 'S', 'STRIKE', 'DEL', 'A', 'SPAN', 'FONT', 'U', 'CODE', 'MARK', 'SMALL', 'SUB', 'SUP']);
function edInline(node) {
 let s = '';
 for (const c of node.childNodes) {
  if (c.nodeType === 3) { s += c.data.replace(/\u00a0/g, ' '); continue; }
  if (c.nodeType !== 1) continue;
  const tg = c.tagName, inner = edInline(c);
  if (c.dataset && c.dataset.wl) { s += `[[${c.dataset.wl}|${wikiLabel(c.textContent)}]]`; continue; }
  if (tg === 'BR') s += '\n';
  else if (tg === 'UL' || tg === 'OL') continue;
  else if (!inner.trim()) s += inner;
  else if (tg === 'CODE') s += '`' + c.textContent.replace(/`/g, "'").replace(/\n+/g, ' ') + '`';
  else if (['B', 'STRONG', 'I', 'EM', 'S', 'STRIKE', 'DEL'].includes(tg)) { const mk = tg === 'B' || tg === 'STRONG' ? '**' : tg === 'I' || tg === 'EM' ? '_' : '~~'; const m = /^(\s*)([\s\S]*?)(\s*)$/.exec(inner); s += m[1] + mk + m[2] + mk + m[3]; }
  else if (tg === 'A') { const h = c.getAttribute('href') || ''; s += /^https?:\/\//i.test(h) ? `[${inner}](${h})` : inner; }
  else s += inner;
 }
 return s;
}
function edToMd(root) {
 const out = []; let run = '';
 const flush = () => { if (run.trim()) run.split('\n').forEach(l => out.push(l.trim() ? l : '')); run = ''; };
 // A list inside a list is a level in: browsers put it inside an item, or right after one.
 const walkList = (ul, depth = 0) => {
  const cl = ul.classList.contains('cl'), pad = '  '.repeat(Math.min(4, depth));
  for (const li of ul.children) {
   if (li.tagName === 'UL' || li.tagName === 'OL') { walkList(li, depth + 1); continue; }
   if (li.tagName !== 'LI') continue;
   const pre = cl || li.dataset.c != null ? `- [${li.dataset.c === '1' ? 'x' : ' '}] ` : ul.tagName === 'OL' ? '1. ' : '- ';
   out.push(pad + pre + edInline(li).replace(/\n+/g, ' ').trim());
   for (const sub of li.children) if (sub.tagName === 'UL' || sub.tagName === 'OL') walkList(sub, depth + 1);
  }
 };
 const walk = node => {
  for (const c of node.childNodes) {
   if (c.nodeType === 3) { run += c.data.replace(/\u00a0/g, ' '); continue; }
   if (c.nodeType !== 1) continue;
   const tg = c.tagName;
   if (INLINE.has(tg) || (c.dataset && c.dataset.wl)) { run += edInline({ childNodes: [c] }); continue; }
   if (tg === 'BR') { flush(); continue; }
   flush();
   if (tg === 'PRE') { out.push('```', ...preText(c).replace(/\n$/, '').split('\n'), '```'); continue; }
   if (/^H[1-6]$/.test(tg)) { const t = edInline(c).replace(/\n+/g, ' ').trim(); if (t) out.push('# ' + t); }
   else if (tg === 'UL' || tg === 'OL') walkList(c);
   else if (tg === 'BLOCKQUOTE' && ![...c.children].some(x => !INLINE.has(x.tagName) && x.tagName !== 'BR')) edInline(c).split('\n').forEach(l => { if (l.trim()) out.push('> ' + l.trim()); });
   else if (tg === 'BLOCKQUOTE') walk(c);
   else if (tg === 'HR') out.push('---');
   else if ([...c.children].some(x => !INLINE.has(x.tagName) && x.tagName !== 'BR')) walk(c);
   else { const t = edInline(c); if (t.trim()) t.split('\n').forEach(l => out.push(l)); else out.push(''); }
  }
  flush();
 };
 walk(root);
 return out.join('\n').replace(/\n{3,}/g, '\n\n').trim();
}
// What a code block holds, with its line breaks, as typed.
function preText(node) { let s = ''; for (const c of node.childNodes) s += c.nodeType === 3 ? c.data : c.tagName === 'BR' ? '\n' : (/^(DIV|P)$/.test(c.tagName) && s && !s.endsWith('\n') ? '\n' : '') + preText(c); return s.replace(/\u00a0/g, ' '); }
const RTE_SAVE = new Map();
function rte(key, md, opts = {}) {
 const b = (cmd, label, aria) => `<button type="button" data-cmd="${cmd}" aria-label="${aria}" title="${aria}">${label}</button>`;
 return `<div class="rte${opts.big ? ' big' : ''}" data-rte="${esc(key)}">
<div class="tb" role="toolbar" aria-label="Formatting">${b('bold', 'B', 'Bold')}${b('italic', '<i style="font-family:Georgia,serif">I</i>', 'Italic')}${b('strikeThrough', '<s>S</s>', 'Strikethrough')}<span class="sep"></span>${b('h', 'H', 'Heading')}${b('ul', icon('list'), 'Bullet list')}${b('cl', icon('task'), 'Checklist')}${b('ol', '1.', 'Numbered list')}${b('indent', '⇥', 'Indent')}${b('outdent', '⇤', 'Outdent')}${b('q', '❝', 'Quote')}${b('code', '{ }', 'Code')}${b('link', icon('link'), 'Link')}${b('wiki', '[[', 'Link to a note or anything in Vesta')}${b('hr', '—', 'Divider')}</div>
<div class="lkbar"><label class="vh" for="lk-${esc(key)}">Link address</label><input type="text" id="lk-${esc(key)}" placeholder="https://…" inputmode="url"><button type="button" class="btn sm primary" data-cmd="addlink">Add</button></div>
<div class="ed" id="ed-${esc(key)}" contenteditable="true" role="textbox" aria-multiline="true" aria-label="${esc(opts.label || 'Notes')}" data-ph="${esc(opts.ph || 'Write anything. Type “- ” for a list, “[] ” for a checklist, “# ” for a heading.')}">${mdToHtml(md)}</div></div>`;
}
let rteRange = null;
const edOf = el => el.closest('.rte').querySelector('.ed');
const inEd = (ed, n) => n && (n === ed || ed.contains(n));
function edBlock(ed) { const s = getSelection(); if (!s.rangeCount) return null; let n = s.anchorNode; while (n && n.parentNode !== ed) n = n.parentNode; return n; }
function closestIn(ed, sel) { const s = getSelection(); let n = s.anchorNode; n = n && n.nodeType === 3 ? n.parentNode : n; const el = n && n.closest ? n.closest(sel) : null; return el && ed.contains(el) ? el : null; }
function edCmd(cmd, btn) {
 const ed = edOf(btn); ed.focus();
 const ex = (c, v) => document.execCommand(c, false, v);
 try { ex('defaultParagraphSeparator', 'p'); } catch (e) {}
 if (['bold', 'italic', 'strikeThrough'].includes(cmd)) ex(cmd);
 else if (cmd === 'h') ex('formatBlock', closestIn(ed, 'h3') ? 'p' : 'h3');
 else if (cmd === 'q') ex('formatBlock', closestIn(ed, 'blockquote') ? 'p' : 'blockquote');
 else if (cmd === 'ol') ex('insertOrderedList');
 else if (cmd === 'hr') ex('insertHorizontalRule');
 else if (cmd === 'code') ex('formatBlock', closestIn(ed, 'pre') ? 'p' : 'pre');
 else if (cmd === 'indent' || cmd === 'outdent') { if (closestIn(ed, 'li')) { ex(cmd); listsCl(ed); } }
 else if (cmd === 'ul') { const u = closestIn(ed, 'ul'); if (u && u.classList.contains('cl')) { u.classList.remove('cl'); [...u.children].forEach(li => li.removeAttribute('data-c')); } else ex('insertUnorderedList'); }
 else if (cmd === 'cl') { let u = closestIn(ed, 'ul'); if (u && u.classList.contains('cl')) ex('insertUnorderedList'); else { if (!u) { ex('insertUnorderedList'); u = closestIn(ed, 'ul'); } if (u) { u.classList.add('cl'); [...u.children].forEach(li => { if (!li.dataset.c) li.dataset.c = '0'; }); } } }
 else if (cmd === 'wiki') { const s = getSelection(); wikiPick(ed, s.rangeCount && inEd(ed, s.anchorNode) ? s.getRangeAt(0).cloneRange() : null, 0); return; }
 else if (cmd === 'link') { const s = getSelection(); rteRange = s.rangeCount && inEd(ed, s.anchorNode) ? s.getRangeAt(0).cloneRange() : null; const bar = btn.closest('.rte').querySelector('.lkbar'); bar.classList.add('on'); const inp = bar.querySelector('input'); inp.value = ''; inp.focus(); return; }
 else if (cmd === 'addlink') {
  const bar = btn.closest('.lkbar'), inp = bar.querySelector('input'); let url = inp.value.trim(); bar.classList.remove('on');
  if (!url) { ed.focus(); return; }
  if (!/^https?:\/\//i.test(url)) url = 'https://' + url.replace(/^\/+/, '');
  ed.focus(); const s = getSelection(); if (rteRange) { s.removeAllRanges(); s.addRange(rteRange); }
  if (s.isCollapsed) ex('insertHTML', `<a href="${esc(url)}">${esc(url.replace(/^https?:\/\//, ''))}</a>&nbsp;`); else ex('createLink', url);
 }
 edChanged(ed);
}
function edChanged(ed) {
 const fn = RTE_SAVE.get(ed.id); if (!fn) return;
 clearTimeout(ed._t); ed._t = setTimeout(() => fn(edToMd(ed)), 900);
}
function edFlush(ed) { const fn = RTE_SAVE.get(ed.id); if (fn && ed._t) { clearTimeout(ed._t); ed._t = null; fn(edToMd(ed)); } }
// A list made by indenting inside a checklist is a checklist too.
function listsCl(ed) { for (const ul of ed.querySelectorAll('ul:not(.cl), ol')) { const up = ul.parentElement && ul.parentElement.closest('ul.cl'); if (up && ed.contains(up) && ul.tagName === 'UL') { ul.classList.add('cl'); [...ul.children].forEach(li => { if (li.tagName === 'LI' && !li.dataset.c) li.dataset.c = '0'; }); } } }

/* ---------- the / menu: type / at the start of a line, or after a space ---------- */
const SLASH = [['h', 'Heading', 'H', '#'], ['cl', 'Checklist', 'task', '[]'], ['ul', 'Bulleted list', 'list', '-'], ['ol', 'Numbered list', '1.', '1.'], ['q', 'Quote', '❝', '>'], ['code', 'Code', '{ }', '```'], ['hr', 'Divider', '—', '---'], ['wiki', 'Link to a note', 'link', '[[']];
const slashMatches = q => { const f = String(q || '').toLowerCase().trim(); return SLASH.filter(([k, label]) => !f || label.toLowerCase().split(' ').some(w => w.startsWith(f)) || label.toLowerCase().startsWith(f)); };
let slash = null; // { ed, node, at, q, i }
function slashHtml() {
 const hits = slashMatches(slash.q);
 if (!hits.length) return '';
 return `<div class="sh2">Turn into</div>${hits.map(([k, label, ic, hint], i) => `<button type="button" role="option" id="smenu-${k}" aria-selected="${i === slash.i}" data-slash="${k}"${i === slash.i ? ' class="on"' : ''}><span class="k">${/^[a-z]+$/.test(ic) ? icon(ic, 15) : esc(ic)}</span>${esc(label)}<small>${esc(hint)}</small></button>`).join('')}`;
}
function slashDraw() {
 let m = document.getElementById('smenu');
 const html = slash && slashHtml();
 if (!html) { if (m) m.remove(); if (!html && slash && slash.q) slash = null; return; }
 if (!m) { m = document.createElement('div'); m.id = 'smenu'; m.className = 'smenu'; m.setAttribute('role', 'listbox'); m.setAttribute('aria-label', 'Turn into'); document.body.append(m); }
 m.innerHTML = html;
 // Screen readers follow the picked row while focus stays in the text.
 const on = m.querySelector('.on'); slash.ed.setAttribute('aria-controls', 'smenu'); if (on) slash.ed.setAttribute('aria-activedescendant', on.id); else slash.ed.removeAttribute('aria-activedescendant');
 // Safari often gives an empty line's cursor no box: then use the line's own.
 const sel = getSelection();
 let r = sel.rangeCount ? sel.getRangeAt(0).getBoundingClientRect() : null;
 if (!r || (!r.width && !r.height && !r.top && !r.left)) { let n = slash.node; while (n && n.nodeType !== 1) n = n.parentNode; r = (n && slash.ed.contains(n) ? n : slash.ed).getBoundingClientRect(); }
 const h = m.offsetHeight || 300, below = r.bottom + 6 + h < innerHeight;
 m.style.top = Math.max(8, below ? r.bottom + 6 : r.top - h - 6) + 'px';
 m.style.left = Math.max(8, Math.min(r.left, innerWidth - m.offsetWidth - 8)) + 'px';
}
function slashClose() { if (slash) { slash.ed.removeAttribute('aria-activedescendant'); slash.ed.removeAttribute('aria-controls'); } slash = null; const m = document.getElementById('smenu'); if (m) m.remove(); }
function slashPick(k) {
 const s0 = slash; if (!s0) return; slashClose();
 const ed = s0.ed, sel = getSelection(); ed.focus();
 // Take out the / and what was typed after it, then do what was picked there.
 if (document.contains(s0.node)) { const r = document.createRange(); r.setStart(s0.node, s0.at); r.setEnd(s0.node, Math.min(s0.node.data.length, s0.at + 1 + s0.q.length)); sel.removeAllRanges(); sel.addRange(r); document.execCommand('delete'); }
 edCmd(k, ed);
}
// Pressing a row mustn't take focus from the text first, or the menu would close before the tap lands.
for (const t of ['pointerdown', 'mousedown']) document.addEventListener(t, e => { if (e.target.closest && e.target.closest('#smenu')) e.preventDefault(); else if (slash && !(e.target.closest && e.target.closest('.ed') === slash.ed)) slashClose(); });
document.addEventListener('click', e => { const b = e.target.closest && e.target.closest('#smenu [data-slash]'); if (b) { e.preventDefault(); slashPick(b.dataset.slash); } });
document.addEventListener('mousedown', e => { const b = e.target.closest('.rte .tb button'); if (b) e.preventDefault(); });
document.addEventListener('click', e => {
 const b = e.target.closest('.rte [data-cmd]'); if (b) { e.preventDefault(); e.stopPropagation(); edCmd(b.dataset.cmd, b); return; }
 const li = e.target.closest('ul.cl > li');
 if (li && e.target === li) { const r = li.getBoundingClientRect(); if (e.clientX - r.left < 32) { li.dataset.c = li.dataset.c === '1' ? '0' : '1'; const ed = li.closest('.ed'); if (ed) edChanged(ed); else if (li.closest('[data-md-id]')) toggleMdLine(li); } }
}, true);
document.addEventListener('keydown', e => {
 const ed = e.target.closest && e.target.closest('.ed'); 
 if (e.target.closest && e.target.closest('.lkbar') && e.key === 'Enter') { e.preventDefault(); edCmd('addlink', e.target.closest('.lkbar').querySelector('[data-cmd]')); return; }
 if (!ed) return;
 if (slash && slash.ed === ed) {
  const hits = slashMatches(slash.q);
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); slash.i = (slash.i + (e.key === 'ArrowDown' ? 1 : hits.length - 1)) % hits.length; slashDraw(); return; }
  if (e.key === 'Enter' || (e.key === 'Tab' && hits.length)) { e.preventDefault(); slashPick(hits[slash.i][0]); return; }
  if (e.key === 'Escape') { e.preventDefault(); e.stopImmediatePropagation(); slashClose(); return; }
 }
 // Escape leaves the text, so the keyboard can move on (in a sheet, Escape still closes the sheet).
 if (e.key === 'Escape' && !ed.closest('#sheet')) { e.preventDefault(); ed.blur(); return; }
 // Tab and Shift-Tab move a list item in and out. Elsewhere Tab leaves the editor, as usual.
 if (e.key === 'Tab' && !e.metaKey && !e.ctrlKey && !e.altKey && closestIn(ed, 'li')) { e.preventDefault(); document.execCommand(e.shiftKey ? 'outdent' : 'indent'); listsCl(ed); edChanged(ed); return; }
 if ((e.metaKey || e.ctrlKey) && /^[bik]$/i.test(e.key)) { e.preventDefault(); const k = e.key.toLowerCase(); edCmd(k === 'b' ? 'bold' : k === 'i' ? 'italic' : 'link', ed.closest('.rte').querySelector('.tb button')); return; }
 if (e.key === 'Enter' && !e.shiftKey) setTimeout(() => { const li = closestIn(ed, 'ul.cl > li'); if (li) li.dataset.c = '0'; const h = closestIn(ed, 'h3'); if (h && !h.textContent.trim()) document.execCommand('formatBlock', false, 'p'); }, 0);
});
// Picks what to link to and puts it where the cursor was; back first removes the typed [[.
function wikiPick(ed, range, back) {
 const owner = ed.closest('[data-rte]'), key = owner ? owner.dataset.rte : '', self = key.replace(/^[a-z]+-/, '');
 openPicker([self, U.sheet && U.sheet.id].filter(Boolean), id => {
  const r = R.get(id); if (!r) return;
  // The screen may have been drawn again meanwhile: then the cursor goes to the end.
  const cur = document.getElementById(ed.id) || ed, s = getSelection();
  cur.focus();
  if (cur === ed && range && document.contains(range.startContainer)) { s.removeAllRanges(); s.addRange(range); }
  else { const r2 = document.createRange(); r2.selectNodeContents(cur); r2.collapse(false); s.removeAllRanges(); s.addRange(r2); if (!cur.textContent.endsWith('[['.slice(0, back))) back = 0; ed = cur; }
  for (let i = 0; i < back; i++) document.execCommand('delete');
  document.execCommand('insertHTML', false, wikiHtml(id, r.title) + '&nbsp;');
  edChanged(ed);
 });
}
document.addEventListener('input', e => {
 const ed = e.target.closest && e.target.closest('.ed'); if (!ed) return;
 if (slash && slash.ed === ed) {
  const sel = getSelection(), n = sel.anchorNode;
  if (n !== slash.node || sel.anchorOffset <= slash.at || n.data[slash.at] !== '/') slashClose();
  else { slash.q = n.data.slice(slash.at + 1, sel.anchorOffset); slash.i = 0; if (/\s/.test(slash.q) || slash.q.length > 20) slashClose(); else slashDraw(); }
 }
 if (/^insert(Text|CompositionText)$/.test(e.inputType) && e.data && e.data.slice(-1) === '/' && !closestIn(ed, 'pre')) {
  const sel = getSelection(), n = sel.anchorNode, at = sel.anchorOffset - 1;
  if (n && n.nodeType === 3 && at >= 0 && (at === 0 || /\s/.test(n.data[at - 1].replace(/\u00a0/g, ' ')))) { slash = { ed, node: n, at, q: '', i: 0 }; slashDraw(); }
 }
 if (/^insert(Text|CompositionText)$/.test(e.inputType) && e.data && e.data.slice(-1) === '[') {
  const s = getSelection(), n = s.anchorNode;
  if (n && n.nodeType === 3 && s.anchorOffset >= 2 && n.data.slice(s.anchorOffset - 2, s.anchorOffset) === '[[') { edChanged(ed); wikiPick(ed, s.getRangeAt(0).cloneRange(), 2); return; }
 }
 if (e.inputType === 'insertText' && e.data === ' ') {
  const s = getSelection(); const blk = edBlock(ed);
  if (blk && s.rangeCount) {
   const r = document.createRange(); r.setStart(blk, 0); r.setEnd(s.anchorNode, s.anchorOffset);
   const before = r.toString().replace(/\u00a0/g, ' ');
   const rules = [['- ', 'ul'], ['* ', 'ul'], ['[] ', 'cl'], ['[ ] ', 'cl'], ['# ', 'h'], ['## ', 'h'], ['> ', 'q'], ['1. ', 'ol']];
   const hit = rules.find(([p]) => before === p);
   if (hit && !closestIn(ed, 'li')) { for (let i = 0; i < hit[0].length; i++) document.execCommand('delete'); edCmd(hit[1], ed.closest('.rte').querySelector('.tb button')); return; }
  }
 }
 edChanged(ed);
});
// Dropped text goes in as plain text where it was dropped, as a paste does, never as markup. Text
// dragged within the same note is the browser's to move, since it is that note's own.
let dragFrom = null;
document.addEventListener('dragstart', e => { const t = e.target && e.target.nodeType === 3 ? e.target.parentElement : e.target; dragFrom = t && t.closest ? t.closest('.ed') : null; });
document.addEventListener('dragend', () => { dragFrom = null; });
document.addEventListener('drop', e => {
 const ed = e.target.closest && e.target.closest('.ed'); if (!ed || !e.dataTransfer) return;
 if (dragFrom === ed) { dragFrom = null; setTimeout(() => edChanged(ed), 0); return; }
 e.preventDefault();
 const t = e.dataTransfer.getData('text/plain'); if (!t) return;
 const p = document.caretRangeFromPoint ? document.caretRangeFromPoint(e.clientX, e.clientY) : document.caretPositionFromPoint ? (pos => { if (!pos) return null; const r = document.createRange(); r.setStart(pos.offsetNode, pos.offset); return r; })(document.caretPositionFromPoint(e.clientX, e.clientY)) : null;
 ed.focus();
 if (p && ed.contains(p.startContainer)) { const s = getSelection(); s.removeAllRanges(); s.addRange(p); }
 document.execCommand('insertText', false, t);
 edChanged(ed);
});
document.addEventListener('paste', e => { const ed = e.target.closest && e.target.closest('.ed'); if (!ed) return; e.preventDefault(); const t = (e.clipboardData || window.clipboardData).getData('text/plain'); document.execCommand('insertText', false, t); });
document.addEventListener('focusout', e => { const ed = e.target.closest && e.target.closest('.ed'); if (ed && slash) setTimeout(() => { if (slash && document.activeElement !== slash.ed) slashClose(); }, 150); if (ed) { edFlush(ed); setTimeout(() => { if (pendingRender && !(document.activeElement && document.activeElement.closest && document.activeElement.closest('#app .ed'))) render(); }, 0); } });
function toggleMdLine(li) {
 const host = li.closest('[data-md-id]'); const rec = R.get(host.dataset.mdId); if (!rec) return;
 const f = host.dataset.mdField || 'notes'; const idx = [...host.querySelectorAll('ul.cl > li')].indexOf(li);
 let n = -1; const lines = String(rec[f] || '').split('\n').map(l => /^\s*[-*] \[( |x|X)\]/.test(l) && ++n === idx ? l.replace(/\[( |x|X)\]/, m => m === '[ ]' ? '[x]' : '[ ]') : l);
 patch(rec.id, { [f]: lines.join('\n') }, 'edited');
}
const mdView = (rec, field) => rec[field] ? `<div class="rendered notes-view" data-md-id="${rec.id}" data-md-field="${field}" dir="auto">${mdToHtml(rec[field])}</div>` : '';
