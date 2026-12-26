'use strict';
/* ================= shell ================= */
const NAV = [
 ['', [['today', 'Today', 'today'], ['calendar', 'Calendar', 'cal'], ['tasks', 'Tasks', 'task'], ['lists', 'Lists', 'list'], ['pages', 'Pages', 'page']]],
 ['Household', [['house', 'House', 'home'], ['chores', 'Chores', 'broom'], ['meals', 'Meals', 'meal'], ['money', 'Bills', 'bill']]],
 ['Planning', [['projects', 'Projects', 'folder'], ['goals', 'Goals', 'goal'], ['trips', 'Trips', 'plane'], ['reset', 'Sunday reset', 'reset']]]
];
function counts() {
 const t = today(), mine = r => U.who === 'all' || whoList(r.who).includes(U.who);
 const lt = openTasks().filter(k => taskLate(k) && mine(k)).length, td = openTasks().filter(k => k.due === t && mine(k)).length;
 return { tasks: [lt, td], house: [routines().filter(r => routineLate(r) && mine(r)).length, routines().filter(r => r.next === t && mine(r)).length], money: [bills().filter(b => billLate(b)).length, bills().filter(b => !b.paidFor && b.due === t).length] };
}
function cntHtml(c) { if (!c) return ''; const [late, due] = c; return late ? `<span class="cnt" aria-label="${late} late">${late}</span>` : due ? `<span class="cnt soft" aria-label="${due} due today">${due}</span>` : ''; }
// Chores is the House view's second tab, with its own place in the menu.
const navOn = k => k === 'chores' ? U.view === 'house' && U.houseTab === 'chores' : k === 'house' ? U.view === 'house' && U.houseTab !== 'chores' : U.view === k;
function navShortcuts(k) {
 const isList = k === 'lists', name = isList ? 'list' : 'page';
 const items = isList ? lists() : pages().slice(0, 8);
 const links = items.map(r => {
  const ic = isList ? (isGroceryList(r) ? 'cart' : 'list') : (r.icon || 'page');
  return `<button type="button" class="sl" data-act="${isList ? 'open-list' : 'open-rec'}" data-id="${esc(r.id)}">${icon(ic)}<span>${esc(r.title || 'Untitled')}</span>${isList ? `<small>${countOf(r) || ''}</small>` : ''}</button>`;
 }).join('');
 return `<button type="button" class="expand" data-act="shortcuts" data-id="${k}" aria-label="${isList ? 'Lists' : 'Pages'} shortcuts" aria-expanded="${!!U[k + 'Open']}" aria-controls="links-${k}">${icon('chevron', 16)}</button>
 <div class="shortcuts" id="links-${k}"${U[k + 'Open'] ? '' : ' hidden'}>${links}<button type="button" class="sl" data-act="new-${name}">${icon('plus')}New ${name}</button></div>`;
}
function renderShell() {
 const v = U.view, C = counts();
 const sectionsTop = $('sections')?.scrollTop || 0;
 const sync = mode === 'shared' ? (stale ? '<span class="dot wait"></span>Can’t reach shared space' : readOnly ? '<span class="dot off"></span>View only' : '<span class="dot"></span>Shared' + (ME ? ' · ' + esc(pName(ME)) : '')) : mode === 'local' ? '<span class="dot wait"></span>This device only' : mode === 'gone' ? '<span class="dot off"></span>Disconnected' : 'Connecting…';
 const brand = `<button type="button" class="ws" data-act="nav" data-v="today"><img alt="" src="icon-180.png" width="34" height="34">Vesta</button>`;
 const add = v === 'family' || v === 'reset' || (v === 'pages' && U.detail) ? '' : `<button type="button" class="btn primary create" data-act="quick-add" aria-label="Add something">${icon('plus', 20)}Add</button>`;
 const nav = ([k, label, ic]) => {
  const shortcuts = k === 'lists' || k === 'pages';
  const link = `<button type="button" class="sl" data-act="nav" data-v="${k}"${navOn(k) ? ' aria-current="page"' : ''}>${icon(ic)}${label}${cntHtml(C[k])}</button>`;
  return shortcuts ? `<div class="branch">${link}${navShortcuts(k)}</div>` : link;
 };
 $('side').innerHTML = `<div class="mast">${brand}${themeBtn()}</div>
<button type="button" class="sl find" data-act="search" aria-keyshortcuts="Control+k Meta+k"${v === 'search' ? ' aria-current="page"' : ''}>${icon('search')}Search<kbd>${/Mac|iPhone|iPad/.test(window.navigator?.platform) ? '⌘' : 'Ctrl '}K</kbd></button>
${add}
<nav id="sections" class="sections" aria-label="Main">${NAV.map(([heading, links]) => (heading ? `<div class="sh">${heading}</div>` : '') + links.map(nav).join('')).join('')}</nav>
<div class="sfoot">${nav(['activity', 'Activity', 'activity'])}${nav(['family', 'Family & settings', 'people'])}
<button class="household" type="button" data-act="nav" data-v="family">${icon('home', 19)}<span><b>${esc(HOME.name || 'Our home')}</b><small>${sync}</small></span>${icon('chevron', 16)}</button></div>`;
 $('sections').scrollTop = sectionsTop;
 const dockNav = [['today', 'Today', 'today'], ['calendar', 'Calendar', 'cal'], ['tasks', 'Tasks', 'task'], ['lists', 'Lists', 'list'], ['more', 'More', 'more']];
 const inMore = !['today', 'calendar', 'tasks', 'lists'].includes(v);
 const moreLate = C.house[0] + C.money[0];
 $('dock').innerHTML = dockNav.map(([k, l, ic]) => { const b = k === 'tasks' ? C.tasks[0] : k === 'more' ? moreLate : 0; return `<button type="button" data-act="nav" data-v="${k}"${v === k || (k === 'more' && inMore) ? ' aria-current="page"' : ''}><span class="pill">${icon(ic)}${b ? `<i class="bub" aria-label="${b} late">${b}</i>` : ''}</span>${l}</button>`; }).join('');
 return `<div class="top">${brand}<div class="r"><button type="button" class="tsearch" data-act="search" aria-label="Search">${icon('search', 21)}</button>${themeBtn()}${add}</div></div>
<div class="mobile-status"><button type="button" data-act="nav" data-v="family">${esc(HOME.name || 'Our home')}</button><span>${sync}</span></div>`;
}
function whoFilter() {
 return `<div class="seg people-filter" role="group" aria-label="Show things for"><button type="button" data-act="who" data-id="all" aria-pressed="${U.who === 'all'}">${icon('people',17)}Everyone</button>${HOME.people.map(p => `<button type="button" data-act="who" data-id="${esc(p.id)}" aria-pressed="${U.who === p.id}">${shape(p.id, 16)}${esc(p.id === ME ? 'Me' : p.name)}</button>`).join('')}</div>`;
}
const section = (t, body, n, extra) => `<h2><span>${esc(t)}</span>${extra || (n != null ? `<small>${n}</small>` : '')}</h2>${body}`;

/* ================= cards ================= */
function projChip(pid) { const p = pid && R.get(pid); return p ? `<span class="badge">${icon('project', 12)} ${esc(p.title)}</span>` : ''; }
function card(x, o = {}) {
 const r = x.r, t = today();
 const late = o.late;
 const upNext = x === o.nextEv || r === o.nextTask ? ' <span class="up-next">Up next</span>' : '';
 if (x.k === 'event') return `<li class="card appointment ${whoCls(r.who)}">
 <span class="time">${r.start ? esc(hm(r.start)) : 'All day'}${r.end && r.start ? `<small>${esc(hm(r.end))}</small>` : ''}</span>
 <button type="button" class="body" data-act="open-rec" data-id="${r.id}">
 <span class="ttl" dir="auto">${esc(r.title)}${upNext}</span>
 <span class="sub">${r.where ? `<span>${icon('pin', 14)}${esc(r.where)}</span>` : ''}${r.repeat ? `<span>${icon('repeat', 14)}${esc(r.repeat)}</span>` : ''} ${linkBadge(r)}</span></button>
 <span class="assignee">${shapes(r.who, 15)}<span>${esc(whoText(r.who))}</span></span></li>`;
 if (x.k === 'task') return `<li class="card ${whoCls(r.who)}${r.done ? ' done' : ''}"><button type="button" class="tick" data-act="task-tick" data-id="${r.id}" aria-label="${r.done ? 'Undo' : 'Done'}: ${esc(r.title)}">${TICK}</button><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}${upNext}</span><span class="sub${late ? ' late' : ''}">${waitState(r) === 'waiting' ? 'Waiting on ' + esc(r.waitOn) + (r.waitDue ? (waitLate(r) ? ' · late since ' : ' · due ') + esc(dayLabel(r.waitDue)) : '') + ' · follow up ' + esc(dayLabel(r.due)) : waitState(r) === 'back' ? 'Follow up with ' + esc(r.waitOn) + (!r.due ? '' : r.due < t ? ' since ' + esc(dayLabel(r.due)) : ' ' + esc(dayLabel(r.due).toLowerCase())) + (waitLate(r) ? ' · was due ' + esc(dayLabel(r.waitDue)) : '') : r.done ? 'Done' + (r.doneBy ? ' by ' + esc(pName(r.doneBy)) : '') : r.due ? (late ? 'Late since ' : '') + esc(dayLabel(r.due)) + (r.time ? ' ' + esc(hm(r.time)) : '') + (r.every ? ' · ' + esc(everyText(r)) : '') : 'No date'} · ${esc(whoText(r.who))} ${projChip(r.project)} ${linkBadge(r)}</span></button>${shapes(r.who, 20)}${waitState(r) === 'waiting' ? `<span class="minis"><button type="button" class="mini" data-act="wait-stop" data-id="${r.id}">Stop waiting</button></span>` : ''}${late ? `<span class="minis"><button type="button" class="mini" data-act="task-snooze" data-id="${r.id}" data-n="1">Tomorrow</button><button type="button" class="mini" data-act="task-snooze" data-id="${r.id}" data-n="7">Next week</button></span>` : ''}</li>`;
 if (x.k === 'routine') return `<li class="card ${whoCls(r.who)}"><button type="button" class="tick" data-act="routine-done" data-id="${r.id}" aria-label="Done: ${esc(r.title)}">${TICK}</button><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}</span><span class="sub${late ? ' late' : ''}">${late ? 'Late since ' + esc(shortDate(r.next)) : r.next === t ? 'Today' : r.next ? 'Next ' + esc(dayLabel(r.next)) : 'No date'}${takesTurns(r) ? ' · ' + esc(turnText(r)) : ''} · ${esc(everyText({ every: r.every || 1, unit: r.unit || 'months' }))}${r.area ? ' · ' + esc(r.area) : ''}${r.lastDone ? ' · last ' + esc(shortDate(r.lastDone)) + (r.lastBy ? ' by ' + esc(pName(r.lastBy)) : '') : ''}</span></button>${shapes(r.who, 20)}${late ? `<span class="minis"><button type="button" class="mini" data-act="routine-snooze" data-id="${r.id}">Push a week</button></span>` : ''}</li>`;
 if (x.k === 'bill') return `<li class="card ${whoCls(r.who)}${r.paidFor ? ' done' : ''}"><button type="button" class="tick" data-act="bill-paid" data-id="${r.id}" aria-label="Paid: ${esc(r.title)}">${TICK}</button><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}</span><span class="sub${late ? ' late' : ''}">${r.paidFor ? 'Paid' : r.due ? (late ? 'Late since ' : 'Due ') + esc(dayLabel(r.due)) : 'No date'}${r.repeat ? ' · ' + esc(BILLREP[r.repeat].toLowerCase()) : ''} ${r.autopay ? '<span class="badge">Autopay</span>' : ''} ${linkBadge(r)}</span></button><span class="amt">${money(r.amount)}</span></li>`;
 if (x.k === 'goal') return `<li class="card ${areaCls(r.category)}"><button type="button" class="tick" data-act="goal-done" data-id="${r.id}" aria-label="Done: ${esc(r.title)}">${TICK}</button><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}</span><span class="sub${r.due < t ? ' late' : ''}">${icon('flag', 14)} Goal deadline · ${esc(r.category || '')}</span></button>${shapes(r.who, 20)}</li>`;
 if (x.k === 'trip') return `<li class="card appointment p0"><span class="kind">${icon('plane')}</span><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}</span><span class="sub">${o.day === r.start ? 'Trip starts' : o.day === r.end ? 'Trip ends' : 'On the trip'}${r.where ? ' · ' + esc(r.where) : ''}</span></button></li>`;
 return `<li class="card appointment p3"><span class="kind">${icon('meal')}</span><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}</span><span class="sub">Dinner${r.cook ? ' · ' + esc(pName(r.cook)) + ' cooking' : ''}</span></button></li>`;
}
const cards = (xs, o) => `<ul class="cards">${xs.map(x => card(x, o)).join('')}</ul>`;
function habitCard(g) {
 const on = doneNow(g), s = streak(g);
 return `<li class="habit ${areaCls(g.category)}"><button type="button" class="tick${on ? ' on' : ''}" data-act="habit" data-id="${g.id}" aria-pressed="${on}" aria-label="${on ? 'Undo check-in' : 'Check in'}: ${esc(g.title)}">${TICK}</button><button type="button" class="body" data-act="open-rec" data-id="${g.id}"><span class="ttl" dir="auto">${esc(g.title)}</span><span class="sub">${esc(g.cadence)} · ${on ? 'done ' + PER[g.cadence] : 'not yet ' + PER[g.cadence]}</span><span class="weeks" aria-hidden="true">${lastPeriods(g, 10).map(b => `<i${b ? ' class="on"' : ''}></i>`).join('')}</span></button><span class="streak">${s}<small>${UNIT[g.cadence]}${s === 1 ? '' : 's'}</small></span></li>`;
}

/* ================= quick capture ================= */
const DOWS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];
// What events can do, of all the ways a task can repeat.
const EVENTREP = { '1 weeks': 'weekly', '2 weeks': 'biweekly', '1 months': 'monthly', '1 years': 'yearly' };
function parseCapture(raw, noList) {
 let s = ' ' + String(raw || '').trim() + ' ', date = '', time = '', list = null, kind = null;
 const t = today(), cut = re => { s = s.replace(re, ' '); };
 let m;
 if ((m = /\s(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm|a\.m\.|p\.m\.)(?=[\s,.]|$)/i.exec(s))) { let h = +m[1] % 12; if (/p/i.test(m[3])) h += 12; time = pad(h) + ':' + pad(+(m[2] || 0)); cut(m[0]); }
 else if ((m = /\s(?:at\s+)?(noon|midday)\b/i.exec(s))) { time = '12:00'; cut(m[0]); }
 else if ((m = /\sat\s+(\d{1,2}):(\d{2})\b/i.exec(s))) { time = pad(+m[1]) + ':' + m[2]; cut(m[0]); }
 // "every Thursday", "every other week", "every 3 months"
 let every = 0, unit = '';
 if ((m = /\severy\s+(other\s+|second\s+|\d{1,2}\s+)?(day|week|month|year)s?\b/i.exec(s))) { every = m[1] ? parseInt(m[1], 10) || 2 : 1; unit = m[2].toLowerCase() + 's'; cut(m[0]); }
 else if ((m = /\severy\s+(other\s+|second\s+)?(?=(sun|mon|tue|wed|thu|fri|sat)(day|nesday|rsday|urday|sday)?s?\b)/i.exec(s))) { every = m[1] ? 2 : 1; unit = 'weeks'; s = s.replace(m[0], ' ').replace(/\b((?:sun|mon|tues|wednes|thurs|fri|satur)day)s\b/i, '$1'); }
 if (every > 99) { every = 0; unit = ''; }
 if ((m = /\s(today|tonight)\b/i.exec(s))) { date = t; if (/tonight/i.test(m[1]) && !time) time = '19:00'; cut(m[0]); }
 else if ((m = /\s(tomorrow|tmrw|tmr)\b/i.exec(s))) { date = addDays(t, 1); cut(m[0]); }
 else if ((m = /\s(?:on\s+)?(next\s+)?(sun|mon|tue|tues|wed|thu|thur|thurs|fri|sat)(?:day|nesday|rsday|urday)?\b/i.exec(s))) { const dow = DOWS.indexOf(m[2].slice(0, 3).toLowerCase()); let n = (dow - new Date().getDay() + 7) % 7; if (n === 0) n = 7; if (m[1]) n += n < 7 ? 7 : 0; date = addDays(t, n); cut(m[0]); }
 else if ((m = /\s(?:on\s+)?(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b/i.exec(s))) { const mo = MO.findIndex(x => x.toLowerCase() === m[1].slice(0, 3).toLowerCase()); let y = new Date().getFullYear(); let d = ymd(new Date(y, mo, +m[2])); if (d < t) d = ymd(new Date(y + 1, mo, +m[2])); date = d; cut(m[0]); }
 else if ((m = /\s(?:on\s+)?(\d{1,2})\/(\d{1,2})\b/.exec(s))) { let y = new Date().getFullYear(); let d = ymd(new Date(y, +m[1] - 1, +m[2])); if (d < t) d = ymd(new Date(y + 1, +m[1] - 1, +m[2])); date = d; cut(m[0]); }
 else if ((m = /\s(next week)\b/i.exec(s))) { date = addDays(startOfWeek(t), 7); cut(m[0]); }
 if (!noList) for (const l of lists()) { const re = new RegExp('\\s(?:to|for|on|at)\\s+(?:the\\s+)?' + l.title.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?:\\s+list)?\\b', 'i'); if (re.test(s)) { list = l; s = s.replace(re, ' '); break; } }
 if (!noList && (m = /^\s*(we('re| are)\s+out of|we('re| are)\s+low on|out of|low on|buy|need to buy|need|pick up|add)\s+/i.exec(s))) { if (!list) list = /^\s*add/i.test(m[0]) ? null : groceryList(); if (list || !/^\s*add/i.test(m[0])) cut(m[0]); }
 // A time with no day means today ("call mom at 3pm"), so reminders know when to fire.
 if ((time || every) && !date) date = t;
 let title = s.replace(/\s+/g, ' ').trim().replace(/^[,.\-–]+|[,.\-–]+$/g, '').trim();
 title = title.charAt(0).toUpperCase() + title.slice(1);
 const repeat = EVENTREP[every + ' ' + unit] || '';
 kind = list ? 'item' : time && (!every || repeat) ? 'event' : 'task';
 return { title, date, time, list, kind, every, unit, repeat, dates: { due: date, time, every, unit, from: every ? date : '' } };
}
function captureBox(id) {
 return `<form data-form="capture" autocomplete="off" class="capbox"><div class="capture">${icon('plus',20)}<label class="vh" for="${id}">Add anything</label><input type="text" id="${id}" name="t" placeholder="Quick add… “Dentist Tue 3pm”" enterkeyhint="done"><button type="submit" class="submit-capture" aria-label="Add" title="Add">${icon('enter',18)}</button></div><div class="cprev" id="${id}-prev" aria-live="polite"></div></form>`;
}
function capPreview(inp) {
 const box = $(inp.id + '-prev'); if (!box) return;
 const v = inp.value.trim(); if (!v) { box.innerHTML = ''; delete inp.dataset.kind; return; }
 const p = parseCapture(v); const k = inp.dataset.kind || p.kind;
 const when = p.date ? dayLabel(p.date) + (p.time ? ' ' + hm(p.time) : '') : p.time ? 'Today ' + hm(p.time) : '';
 const kinds = [['task', 'Task'], ['event', 'Event'], ['item', 'List'], ['page', 'Note']];
 box.innerHTML = `<span>Adds:</span>${kinds.map(([x, l]) => `<button type="button" data-act="cap-kind" data-id="${x}" aria-pressed="${k === x}">${l}</button>`).join('')}<span>“${esc(p.title || '…')}”${k === 'item' ? ' to ' + esc((p.list || groceryList() || { title: 'a list' }).title) : when ? ' · ' + esc(when) + (p.every && (k === 'task' || (k === 'event' && p.repeat)) ? ', ' + esc(everyText(p)) : '') : ''}</span>`;
}
function doCapture(inp) {
 const v = inp.value.trim(); if (!v) return;
 const p = parseCapture(v); const k = inp.dataset.kind || p.kind;
 if (!p.title) return;
 if (k === 'item') { const l = p.list || groceryList(); if (!l) { toast('Make a list first.'); return; } put({ id: uid('it'), type: 'item', list: l.id, title: p.title, done: false, order: Date.now(), qty: '', section: guessSection(p.title) }, 'added'); toast('Added to ' + l.title); }
 else if (k === 'event') { const d = p.date || today(); put({ id: uid('ev'), type: 'event', title: p.title, date: d, start: p.time, end: '', who: U.who === 'all' ? [] : [U.who], repeat: p.repeat, where: '', notes: '', links: [] }, 'added'); toast('Added to the calendar, ' + dayLabel(d)); }
 else if (k === 'page') { put({ id: uid('pg'), type: 'page', title: p.title, body: '', icon: 'page', links: [] }, 'added'); toast('Page created'); }
 else { put({ id: uid('tk'), type: 'task', title: p.title, ...p.dates, who: U.who === 'all' ? [me()] : [U.who], done: false, links: [], notes: '' }, 'added'); toast('Task added' + (p.date ? ' for ' + dayLabel(p.date) : '')); }
 // Saving redraws Today. Clear the field that is now on screen.
 const field = $(inp.id);
 field.value = ''; capPreview(field); field.focus({ preventScroll: true });
}

/* ================= Today ================= */
function viewToday() {
 const t = today(), d = new Date(), hr = d.getHours();
 const part = hr < 12 ? 'Good morning' : hr < 18 ? 'Good afternoon' : 'Good evening';
 const its = itemsOn(t), nowHm = `${pad(hr)}:${pad(d.getMinutes())}`;
 const lateT = openTasks().filter(k => taskLate(k) && forF(k)).sort((a, b) => (a.waitDue || a.due).localeCompare(b.waitDue || b.due));
 const lateR = routines().filter(r => routineLate(r) && forF(r));
 const lateB = bills().filter(b => billLate(b) && forF(b));
 const lateN = lateT.length + lateR.length + lateB.length;
 const waitingT = openTasks().filter(k => waitState(k) === 'waiting' && !waitLate(k) && forF(k)).sort((a, b) => a.due.localeCompare(b.due));
 const habits = goals().filter(g => g.cadence && g.status !== 'Done' && forF(g));
 const focusH = habits.filter(g => !doneNow(g) && ['Daily', 'Weekly', 'Biweekly'].includes(g.cadence)).sort((a, b) => CAD.indexOf(a.cadence) - CAD.indexOf(b.cadence));
 const nextEv = its.find(x => x.k === 'event' && x.r.start && x.r.start >= nowHm);
 const week = Array.from({ length: 7 }, (_, i) => addDays(t, i));
 const strip = `<div class="strip" role="group" aria-label="Next 7 days">${week.map(dd => { const n = itemsOn(dd); const dt = pd(dd); return `<button type="button" class="day${dd === t ? ' on' : ''}" data-act="cal-day" data-id="${dd}" aria-label="${WDL[dt.getDay()]} ${dt.getDate()}, ${n.length} things"><span>${WD[dt.getDay()]}</span><b>${dt.getDate()}</b><span class="pips">${n.slice(0, 3).map(x => `<i class="${x.k === 'goal' ? areaCls(x.r.category) : whoCls(x.who)}"></i>`).join('')}</span></button>`; }).join('')}</div>`;
 const groc = groceryList(); const gl = groc ? itemsOf(groc.id).filter(i => !i.done) : [];
 const tonight = of('meal').find(m => m.date === t);
 const due30 = bills().filter(b => !b.paidFor && b.due && b.due <= addDays(t, 30));
 const activeP = projects().filter(p => p.status === 'In progress' || p.status === 'Planning');
 const q = quarterOf(addDays(t, 12)), [qs, qe] = qRange(q.y, q.q);
 const qGoals = goals().filter(g => !g.cadence && g.status !== 'Done' && g.due && g.due >= qs && (g.start || g.due) <= qe);
 const nextTrip = trips().find(x => (x.end || x.start || '9') >= t);
 const tile = (cls, ic, act, v, id, name, big, small) => `<button type="button" class="summary ${cls}" data-act="${act}"${v ? ` data-v="${v}"` : ''}${id ? ` data-id="${esc(id)}"` : ''}>
 <span class="summary-icon">${icon(ic, 20)}</span><span class="summary-copy"><b>${esc(name)}</b><small>${esc(small)}</small></span>
 ${big ? `<span class="value" dir="auto">${esc(big)}</span>` : ''}${icon('chevron', 15)}</button>`;
 const lastReset = HOME.lastReset ? diffDays(t, HOME.lastReset) : 99;
 const showReset = [0, 6, 1].includes(d.getDay()) || lastReset > 7;
 const heading = (ic, title, n, action = '') => `<h2>${icon(ic, 21)}${title}${n ? `<small>${n}</small>` : ''}${action}</h2>`;
 const add = kind => `<button type="button" class="section-add" data-act="new-${kind}" data-id="${t}" aria-label="Add ${kind} today" title="Add ${kind} today">${icon('plus', 19)}</button>`;
 const scheduled = x => ['event', 'trip', 'meal'].includes(x.k);
 const agenda = its.filter(scheduled);
 const due = its.filter(x => !scheduled(x) && !(x.k === 'task' && taskLate(x.r)));
 const late = [...lateT.map(r => ({ k: 'task', r })), ...lateR.map(r => ({ k: 'routine', r })), ...lateB.map(r => ({ k: 'bill', r }))];
 const nextTask = !nextEv && !lateN && (due.find(x => x.k === 'task')?.r ||
  openTasks().filter(k => k.due > t && forF(k) && waitState(k) !== 'waiting').sort((a, b) => a.due.localeCompare(b.due))[0]);
 return `<header class="welcome">
 <div class="greeting"><div class="date">${icon('today', 20)}${WDL[d.getDay()]}, ${MOL[d.getMonth()]} ${d.getDate()}
 ${lateN ? `<button type="button" class="late-link" data-act="show-late">${lateN} late</button>` : ''}</div>
 <h1 id="screen-title" tabindex="-1">${part}${ME ? ', ' + esc(pName(ME)) : ''}</h1></div>
 <img class="landscape" src="cottage.png" alt="">
 ${whoFilter()}
</header>
<div class="day-plan">
 <div class="agenda">
 ${captureBox('cap-today')}
 <section>${heading('cal', 'Schedule', agenda.length, add('event'))}
 ${agenda.length ? cards(agenda, { day: t, nextEv }) : '<p class="empty">Nothing scheduled today.</p>'}</section>
 ${lateN ? `<section class="overdue" id="overdue" tabindex="-1">${heading('clock', 'Late', lateN)}${cards(late, { late: true })}</section>` : ''}
 <section>${heading('task', 'To do', due.length, add('task'))}
 ${due.length ? cards(due, { day: t, nextTask }) : '<p class="empty">Nothing due today.</p>'}</section>
 ${nextTask && nextTask.due > t ? `<section>${heading('arrow', 'Next up')}${cards([{ k: 'task', r: nextTask }])}</section>` : ''}
 ${waitingT.length ? `<section>${heading('clock', 'Waiting', waitingT.length)}${cards(waitingT.map(r => ({ k: 'task', r })))}</section>` : ''}
 ${focusH.length ? `<section>${heading('goal', 'Habit check-ins', focusH.length, '<button type="button" class="linkish" data-act="gview" data-id="habits">All habits</button>')}<ul class="cards">${focusH.slice(0, 5).map(habitCard).join('')}</ul></section>` : ''}
 </div>
 <div class="overview">
 <section class="week-box"><h2>Next 7 days<button type="button" class="linkish" data-act="nav" data-v="calendar">Calendar ${icon('arrow', 16)}</button></h2>${strip}</section>
 <section class="glance"><h2>At a glance</h2>
${tile('p2', 'cart', 'open-list', '', groc && groc.id, groc ? groc.title : 'Shopping', gl.length + (gl.length === 1 ? ' item' : ' items'), gl.slice(0, 3).map(i => i.title).join(', ') || (groc ? 'All done' : 'Create a list'))}
${tile('p3', 'meal', 'nav', 'meals', '', 'Dinner tonight', tonight ? tonight.title : 'Not planned', tonight ? (tonight.cook ? pName(tonight.cook) + ' cooking' : 'Planned') : 'Plan the week')}
${tile('p1', 'bill', 'nav', 'money', '', 'Bills, next 30 days', money(due30.reduce((s, b) => s + (+b.amount || 0), 0)), due30.length ? due30.length + (due30.length === 1 ? ' bill' : ' bills') + ', next ' + due30[0].title : bills().length ? 'Nothing due' : 'Add your bills')}
${tile('p3', 'project', 'nav', 'projects', '', 'Projects', activeP.length + ' active', activeP[0] ? activeP[0].title : projects().length ? 'None active' : 'Start one')}
${tile('p4', 'goal', 'gview', '', 'quarter', 'Goals this quarter', qGoals.length + ' in Q' + q.q, qGoals[0] ? 'Next: ' + qGoals.sort((a, b) => a.due.localeCompare(b.due))[0].title : 'Nothing due')}
${tile('p0', 'plane', nextTrip ? 'open-rec' : 'nav', nextTrip ? '' : 'trips', nextTrip && nextTrip.id, 'Next trip', nextTrip ? nextTrip.title : 'Plan a trip', nextTrip && nextTrip.start ? (diffDays(nextTrip.start, t) > 0 ? diffDays(nextTrip.start, t) + ' days away' : 'Happening now') : nextTrip ? 'Dates not set' : trips().length + ' trips')}
</section>
 ${showReset ? tile('reset-link', 'reset', 'nav', 'reset', '', 'Sunday reset', '', (HOME.lastReset ? 'Last done ' + dayLabel(HOME.lastReset) : 'Plan the week together') + (pointsOn() ? ' · ' + weekPoints(thisWeek()) + ' of ' + targetFor(thisWeek()) + ' points this week' : '')) : ''}
 </div>
</div>`;
}

/* ================= Calendar ================= */
function viewCalendar() {
 const sel = U.calDay || today();
 const mStart = sel.slice(0, 8) + '01';
 const m0 = pd(mStart), first = (m0.getDay() + 6) % 7, daysIn = new Date(m0.getFullYear(), m0.getMonth() + 1, 0).getDate();
 const seg = `<div class="seg" role="group" aria-label="Calendar view">
 <button type="button" data-act="cal-mode" data-id="month" aria-pressed="${U.calMode === 'month'}">Month</button>
 <button type="button" data-act="cal-mode" data-id="week" aria-pressed="${U.calMode === 'week'}">Week</button>
 <button type="button" data-act="cal-day" data-id="${today()}">Today</button></div>`;
 let body;
 if (U.calMode === 'week') {
  const ws = startOfWeek(sel);
  body = `<div class="monthbar"><button type="button" class="round" data-act="cal-week" data-id="-7" aria-label="Previous week">‹</button><b>Week of ${esc(shortDate(ws))}</b><button type="button" class="round" data-act="cal-week" data-id="7" aria-label="Next week">›</button></div>` +
   Array.from({ length: 7 }, (_, i) => addDays(ws, i)).map(dd => { const its = itemsOn(dd); return `<h2><span>${esc(dayLabel(dd))}</span><small>${esc(shortDate(dd))}</small></h2>${its.length ? `<ul class="cards">${its.map(x => card(x, { day: dd })).join('')}</ul>` : `<button type="button" class="empty" style="width:100%;text-align:left;border:0" data-act="new-event" data-id="${dd}">Free · add something</button>`}`; }).join('');
 } else {
  const cells = [];
  for (let i = 0; i < first; i++) cells.push('<span></span>');
  for (let dn = 1; dn <= daysIn; dn++) {
   const dd = ymd(new Date(m0.getFullYear(), m0.getMonth(), dn)); const its = itemsOn(dd);
   const cls = x => x.k === 'goal' ? areaCls(x.r.category) : x.k === 'trip' ? 'p0' : x.k === 'bill' ? 'p1' : whoCls(x.who);
   cells.push(`<button type="button" class="cd${dd === sel ? ' sel' : ''}${dd === today() ? ' now' : ''}" data-act="cal-day" data-id="${dd}" aria-label="${MOL[m0.getMonth()]} ${dn}, ${its.length} things"${dd === sel ? ' aria-current="date"' : ''}><b>${dn}</b><span class="pips">${its.slice(0, 3).map(x => `<i class="${cls(x)}"></i>`).join('')}</span><span class="lbl">${its.slice(0, 2).map(x => `<span class="${cls(x)}">${esc(x.title)}</span>`).join('')}${its.length > 2 ? `<span class="pn">+${its.length - 2} more</span>` : ''}</span></button>`);
  }
  const its = itemsOn(sel);
  body = `<div class="calendar-layout"><section><div class="monthbar"><button type="button" class="round" data-act="cal-month" data-id="-1" aria-label="Previous month">‹</button><b>${MOL[m0.getMonth()]} ${m0.getFullYear()}</b><button type="button" class="round" data-act="cal-month" data-id="1" aria-label="Next month">›</button></div>
<div class="month"><div class="wd">${[...WD.slice(1), WD[0]].map(x => `<span>${x}</span>`).join('')}</div><div class="cells">${cells.join('')}</div></div></section>
<section class="selected-day"><h2 aria-live="polite">${esc(dayLabel(sel))}${Math.abs(diffDays(sel, today())) <= 1 ? `<small>${esc(shortDate(sel))}</small>` : ''}</h2>${its.length ? `<ul class="cards">${its.map(x => card(x, { day: sel, late: x.k !== 'event' && sel < today() })).join('')}</ul>` : '<p class="empty">Nothing on this day.</p>'}</section></div>`;
 }
 return `<div class="headrow"><h1 id="screen-title" tabindex="-1">Calendar</h1>
 <button type="button" class="btn sm primary" data-act="new-event" data-id="${sel}">${icon('plus', 16)} Add event</button></div>
 <div class="filters">${whoFilter()}${seg}</div>${body}
 <div class="btns calendar-files"><button class="linkish" type="button" data-act="import-ics">${icon('ul', 16)} Import calendar</button><button class="linkish" type="button" data-act="export">${icon('dl', 16)} Export with reminders</button></div>`;
}

/* ================= Tasks ================= */
function viewTasks() {
 const t = today(), all = tasks().filter(forF);
 const ps = projects().filter(p => tasks().some(k => k.project === p.id));
 if (!ps.some(p => p.id === U.taskProject)) U.taskProject = '';
 const pf = U.taskProject;
 const list = all.filter(k => !pf || k.project === pf);
 const open = list.filter(k => !k.done && (waitState(k) !== 'waiting' || waitLate(k))), waiting = list.filter(k => waitState(k) === 'waiting' && !waitLate(k)).sort((a, b) => a.due.localeCompare(b.due)), done = list.filter(k => k.done).sort((a, b) => (b.doneAt || 0) - (a.doneAt || 0));
 const wkEnd = addDays(t, 7);
 const lateK = open.filter(taskLate), ok = open.filter(k => !taskLate(k));
 const groups = [['Late', lateK, true], ['Today', ok.filter(k => k.due === t)], ['This week', ok.filter(k => k.due > t && k.due <= wkEnd)], ['Later', ok.filter(k => k.due > wkEnd)], ['No date', open.filter(k => !k.due)]];
 return `<div class="headrow"><h1 id="screen-title" tabindex="-1">Tasks</h1><button type="button" class="btn sm primary" data-act="new-task">${icon('plus', 16)} Task</button></div>
<p class="lede">${open.length} open${waiting.length ? ' · ' + waiting.length + ' waiting' : ''}${groups[0][1].length ? ` · <span class="late">${groups[0][1].length} late</span>` : ''} · ${done.filter(k => k.doneAt && Date.now() - k.doneAt < 7 * 864e5).length + list.filter(k => k.every && k.lastDone && diffDays(today(), k.lastDone) < 7).length} done this week</p>
<div class="filters">${whoFilter()}
${ps.length ? `<select id="task-project-filter" data-change="task-proj" aria-label="Filter by project"><option value="">All projects</option>${ps.map(p => `<option value="${esc(p.id)}"${pf === p.id ? ' selected' : ''}>${esc(p.title)}</option>`).join('')}</select>` : ''}</div>
<form data-form="task-inline" autocomplete="off"><div class="inline"><label for="newtask" class="vh">New task</label><input type="text" id="newtask" name="t" placeholder="New task… try “call plumber Friday”"><button class="btn primary" type="submit">Add</button></div></form>
${groups.map(([n, g, late]) => g.length ? section(n, cards(g.sort((a, b) => (a.due || '9').localeCompare(b.due || '9')).map(r => ({ k: 'task', r })), { late }), g.length) : '').join('')}
${!open.length ? '<p class="empty" style="margin-top:16px">No open tasks. Nice.</p>' : ''}
${waiting.length ? section('Waiting', cards(waiting.map(r => ({ k: 'task', r }))), waiting.length) : ''}
${done.length ? `<details class="more"><summary>Done (${done.length})</summary>${cards(done.slice(0, 40).map(r => ({ k: 'task', r })))}</details>` : ''}`;
}

/* ================= Lists ================= */
const SECTIONS = ['Produce', 'Dairy & eggs', 'Meat & fish', 'Bakery', 'Pantry', 'Frozen', 'Drinks', 'Household', 'Other'];
function guessSection(t) {
 t = String(t).toLowerCase();
 const m = [[/milk|cream|yog|cheese|butter|egg/, 1], [/chicken|beef|pork|steak|salmon|fish|shrimp|turkey|bacon|sausage|ground/, 2], [/bread|bagel|tortilla|bun|roll|croissant/, 3], [/frozen|ice cream|pizza/, 5], [/water|juice|soda|coffee|tea\b|wine|beer|sparkling/, 6], [/paper|towel|soap|detergent|bleach|trash|foil|wrap|sponge|toilet|battery|bulb|filter/, 7], [/apple|banana|berr|avocado|lettuce|spinach|kale|onion|garlic|tomato|pepper|lime|lemon|carrot|potato|cilantro|herb|broccoli|fruit|veg/, 0], [/rice|pasta|bean|flour|sugar|oil|sauce|salt|spice|cereal|oat|stock|broth|can|noodle|salsa/, 4]];
 for (const [rx, i] of m) if (rx.test(t)) return SECTIONS[i];
 return 'Other';
}
function itemPic(t) {
 t = String(t).toLowerCase();
 const m = [[/milk|cream|yogurt/, 'milk'], [/egg/, 'egg'], [/bread|tortilla|bagel|bun/, 'bread'], [/apple|banana|fruit|berr|avocado/, 'apple'], [/coffee|tea\b/, 'cup'], [/spinach|lettuce|salad|herb|cilantro|kale|onion|pepper/, 'leaf'], [/water|juice|lime|lemon/, 'drop'], [/bulb|batter|charger/, 'bolt'], [/fish|salmon|tuna|shrimp/, 'fish'], [/chicken|beef|pork|steak|meat/, 'meat'], [/frozen|ice/, 'snow'], [/soap|detergent|bleach|cleaner/, 'soap'], [/screw|nail|tape|paint|caulk|filter|guard|wood/, 'tool'], [/rice|bean|pasta|sauce|stock|can/, 'can'], [/book|card|paper/, 'book']];
 for (const [rx, k] of m) if (rx.test(t)) return k;
 return 'bag';
}
function viewLists() {
 const ls = lists();
 let cur = ls.find(l => l.id === U.listId) || ls[0];
 if (cur) U.listId = cur.id;
 const tabs = `<div class="listtabs" role="group" aria-label="Lists">${ls.map(l => `<button type="button" data-act="open-list" data-id="${l.id}" aria-pressed="${cur && l.id === cur.id}">${icon(isGroceryList(l) ? 'cart' : 'list', 18)}${esc(l.title)} <small>${countOf(l)}</small></button>`).join('')}<button type="button" data-act="new-list" aria-pressed="false">${icon('plus', 18)}New list</button></div>`;
 if (!cur) return `<h1 id="screen-title" tabindex="-1">Lists</h1>${tabs}<p class="empty" style="margin-top:16px">No lists yet. Make one for groceries, the hardware store or errands.</p>`;
 const plain = isPlainList(cur), its = itemsOf(cur.id), open = plain ? its : its.filter(i => !i.done), got = plain ? [] : its.filter(i => i.done), groc = isGroceryList(cur);
 const row = i => `<li class="item${plain ? ' plain' : i.done ? ' done' : ''}">${plain ? '<span class="bullet" aria-hidden="true"></span>' : `<span class="pic">${icon(itemPic(i.title))}</span>`}<button type="button" class="ib" data-act="open-rec" data-id="${i.id}"><span class="ttl" dir="auto">${esc(i.title)}</span>${i.qty || i.by ? `<span class="sub">${esc(i.qty || '')}${i.qty && i.by ? ' · ' : ''}${i.by ? 'added by ' + esc(pName(i.createdBy || i.by)) : ''}</span>` : ''}</button>${plain ? '' : `<button type="button" class="ctick ${i.doneBy ? pc(i.doneBy) : 'p2'}${i.done ? ' on' : ''}" data-act="item-tick" data-id="${i.id}" aria-label="${i.done ? 'Put back' : 'Got it'}: ${esc(i.title)}">${TICK}</button>`}<button type="button" class="xbtn" data-act="item-del" data-id="${i.id}" aria-label="Remove ${esc(i.title)}">${icon('x')}</button></li>`;
 const openHtml = !open.length ? `<p class="empty" style="margin-top:14px">${plain ? 'Nothing here yet.' : 'Everything’s got. Nice.'}</p>` : groc ? SECTIONS.map(s => { const g = open.filter(i => (i.section || guessSection(i.title)) === s); return g.length ? `<p class="sectionrow">${esc(s)}</p><ul class="items" style="margin-top:0">${g.map(row).join('')}</ul>` : ''; }).join('') : `<ul class="items">${open.map(row).join('')}</ul>`;
 const have = new Set(open.map(i => i.title.toLowerCase()));
 const again = plain ? [] : (cur.recent || []).filter(t => !have.has(String(t).toLowerCase())).slice(0, 16);
 return `<div class="headrow"><h1 id="screen-title" tabindex="-1">Lists</h1><button type="button" class="btn sm" data-act="list-menu" data-id="${cur.id}">List settings</button></div>${tabs}
<form data-form="add-item" autocomplete="off"><div class="inline"><label for="newitem" class="vh">Add to ${esc(cur.title)}</label><input type="text" id="newitem" name="t" placeholder="Add to ${esc(cur.title)}…" enterkeyhint="done"><button class="btn primary" type="submit">Add</button></div></form>
${again.length ? `<div class="again" role="group" aria-label="Buy again">${again.map(t => `<button type="button" data-act="again" data-id="${esc(t)}">${icon('plus')}${esc(t)}</button>`).join('')}</div>` : ''}
${openHtml}
${got.length ? `<h2><span>Got</span><button type="button" class="linkish" data-act="clear-got" data-id="${cur.id}">Clear ${got.length}</button></h2><ul class="items">${got.map(row).join('')}</ul>` : ''}`;
}

/* ================= House ================= */
const SUGGESTED_ROUTINES = [['Replace HVAC filter', 3, 'months', 'Utility'], ['Check foundation and door frames for new cracks', 3, 'months', 'Whole house'], ['Test smoke and CO alarms', 6, 'months', 'Whole house'], ['Clean gutters', 6, 'months', 'Outside'], ['Pest control', 3, 'months', 'Outside'], ['Flush water heater', 12, 'months', 'Garage'], ['Clean dryer vent', 12, 'months', 'Laundry'], ['Clean fridge coils', 12, 'months', 'Kitchen'], ['Clean dishwasher filter', 1, 'months', 'Kitchen'], ['Deep clean bathrooms', 2, 'weeks', 'Bathrooms'], ['Change bed sheets', 1, 'weeks', 'Bedroom'], ['Mow and edge the lawn', 1, 'weeks', 'Outside']];
const houseTabs = () => `<div class="seg" role="group" aria-label="House view"><button type="button" data-act="nav" data-v="house" aria-pressed="${U.houseTab !== 'chores'}">${icon('tool', 16)}Jobs</button><button type="button" data-act="nav" data-v="chores" aria-pressed="${U.houseTab === 'chores'}">${icon('broom', 16)}Chores by room</button></div>`;
function viewHouse() {
 if (U.houseTab === 'chores') return viewChores();
 const rs = routines().filter(forF), t = today();
 const late = rs.filter(routineLate), soon = rs.filter(r => !routineLate(r) && r.next && r.next <= addDays(t, 14)), later = rs.filter(r => !routineLate(r) && (!r.next || r.next > addDays(t, 14)));
 const book = pages().find(p => p.kind === 'housebook');
 const areas = [...new Set(rs.map(r => r.area).filter(Boolean))];
 return `<div class="headrow"><h1 id="screen-title" tabindex="-1">House</h1><button type="button" class="btn sm primary" data-act="new-routine">${icon('plus', 16)} House job</button></div>
<p class="lede">Jobs that come back. Tick one off and its next date sets itself.</p>
${houseTabs()}
${whoFilter()}
<div class="tiles" style="margin-top:16px">
<button type="button" class="tile p1" data-act="${book ? 'open-rec' : 'house-book'}"${book ? ` data-id="${book.id}"` : ''}><span class="gi">${icon('book')}</span><span class="gn">House book</span><span class="gb">${book ? 'Open' : 'Create it'}</span><span class="gs">Filters, paint, appliances, warranties, contacts</span></button>
<button type="button" class="tile p3" data-act="nav" data-v="projects"><span class="gi">${icon('project')}</span><span class="gn">Projects</span><span class="gb">${projects().filter(p => p.status !== 'Done').length} open</span><span class="gs">Renovations and repairs</span></button>
</div>
${rs.length ? '' : `<div class="empty" style="margin-top:16px">No house jobs yet. <button type="button" class="btn primary wide" data-act="routines-suggest">Add ${SUGGESTED_ROUTINES.length} common homeowner jobs</button><p class="note">HVAC filter, smoke alarms, gutters, water heater, dryer vent and more, spread over the next few weeks. Delete any you don’t need.</p></div>`}
${late.length ? section('Late', cards(late.map(r => ({ k: 'routine', r })), { late: true }), late.length) : ''}
${soon.length ? section('Next two weeks', cards(soon.map(r => ({ k: 'routine', r }))), soon.length) : ''}
${later.length ? section('Later', cards(later.map(r => ({ k: 'routine', r }))), later.length) : ''}
${areas.length > 1 ? `<p class="note">Rooms: ${areas.map(esc).join(', ')}</p>` : ''}`;
}

/* ================= Chores ================= */
const stateTag = s => `<span class="cst st-${s}">${icon(s === 'ok' ? 'M6 12.5l4 4 8-9' : 'clock', 14)}${CHORE_STATE[s]}</span>`;
function choreCard(r) {
 const s = choreState(r), late = s === 'late', e = effortOf(r);
 const who = takesTurns(r) ? turnText(r) : unassigned(r) ? 'Anyone can take it' : 'Taken by ' + whoText(r.who);
 return `<li class="card ${whoCls(r.who)} chore"><button type="button" class="tick" data-act="routine-done" data-id="${r.id}" aria-label="Done: ${esc(r.title)}">${TICK}</button><button type="button" class="body" data-act="open-rec" data-id="${r.id}"><span class="ttl" dir="auto">${esc(r.title)}</span><span class="sub">${stateTag(s)} · ${r.next ? (late ? 'was due ' : 'next ') + esc(dayLabel(r.next)) : 'no date'}${r.lastDone ? ' · last ' + esc(dayLabel(r.lastDone)) + (r.lastBy ? ' by ' + esc(pName(r.lastBy)) : '') : ''} · ${esc(who)} · ${e ? esc(EFFORT[e][0]) + (pointsOn() ? ', ' + effortPts(r) + (effortPts(r) === 1 ? ' point' : ' points') : '') : 'Effort not set'}</span></button>${shapes(r.who, 20)}${unassigned(r) || late ? `<span class="minis">${unassigned(r) && HOME.people.length > 1 ? `<button type="button" class="mini" data-act="chore-take" data-id="${r.id}">I’ll take it</button>` : ''}${late ? `<button type="button" class="mini" data-act="routine-snooze" data-id="${r.id}">Push a week</button>` : ''}</span>` : ''}</li>`;
}
const AWARD_KIND = { routine: 'Chore', task: 'Task', goal: 'Goal', habit: 'Habit', reset: 'Sunday reset' };
function pointsPanel() {
 const w = thisWeek(), aw = awardsIn(w), n = weekPoints(w), tg = targetFor(w), done = n >= tg;
 const past = [1, 2, 3, 4].map(i => addDays(w, -7 * i)).filter(x => awardsIn(x).length);
 return `<section class="hero p2 meter"><div class="for">${icon('star', 18)} This week, together</div><div class="ttl">${n} of ${tg} points</div><div class="sub">${done ? 'You reached this week’s target. Well done, everyone.' : (tg - n) + ' more to reach this week’s target.'}</div><div class="bar" role="progressbar" aria-label="Points this week" aria-valuemin="0" aria-valuemax="${tg}" aria-valuenow="${n}" aria-valuetext="${n} of ${tg} points"><span style="width:${Math.min(100, Math.round(n / tg * 100))}%"></span></div></section>
<details class="more"><summary>What counted this week (${aw.length})</summary>${aw.length ? `<ul class="rows">${aw.map(a => `<li><div class="rb">${esc(a.title || AWARD_KIND[a.kind])}<small>${esc(AWARD_KIND[a.kind] || 'Done')} · ${esc(dayLabel(a.day))} · ${esc(pName(a.by))}</small></div><span class="amt">+${awardPts(a)}</span></li>`).join('')}</ul>` : '<p class="note">Nothing yet. Chores, tasks, goals, habit check-ins and the Sunday reset all count.</p>'}</details>
${past.length ? `<p class="note">${past.map(x => `Week of ${esc(shortDate(x))}: ${weekPoints(x)} of ${targetFor(x)}${weekPoints(x) >= targetFor(x) ? ', target reached' : ''}`).join(' · ')}</p>` : ''}`;
}
function pointsSettings() {
 if (!pointsOn()) return `<h2>Points</h2><p class="note" style="margin-top:0">Optional. Chores, tasks, goals, habit check-ins and the Sunday reset add up to one weekly total for the whole household, toward a target you choose. Nobody is ranked, and missed days cost nothing.</p><div class="btns"><button type="button" class="btn" data-act="points-on" data-id="1">${icon('star', 18)} Turn on points</button></div>`;
 const w = thisWeek(), nx = addDays(w, 7), step = week => `<div class="tgt"><span>${week === w ? 'This week' : 'Next week'}</span><button type="button" class="round sm" data-act="points-target" data-id="${week}" data-q="-1" aria-label="Lower the target for ${week === w ? 'this' : 'next'} week"${targetFor(week) <= 1 ? ' disabled' : ''}>−</button><b>${targetFor(week)}</b><button type="button" class="round sm" data-act="points-target" data-id="${week}" data-q="1" aria-label="Raise the target for ${week === w ? 'this' : 'next'} week">+</button></div>`;
 return `<h2>Weekly target</h2>${step(w)}${step(nx)}<p class="note">Small, medium and large chores count 1, 2 and 3 points; anything else you finish counts 1. Skipping or swapping a turn counts nothing.</p><div class="btns"><button type="button" class="btn" data-act="points-on" data-id="0">Turn off points</button></div>`;
}
function viewChores() {
 const rs = routines().filter(forF), t = today(), mins = U.choreMin || 10;
 const shown = U.choreQuick ? rs.filter(r => effortOf(r) === 'small') : rs;
 const sug = choreSuggest(rs, mins, t), rooms = choreRooms(shown, t);
 const late = rs.filter(r => choreState(r, t) === 'late').length;
 return `<div class="headrow"><h1 id="screen-title" tabindex="-1">Chores</h1><button type="button" class="btn sm primary" data-act="new-chore">${icon('plus', 16)} Chore</button></div>
<p class="lede">House jobs by room: ${rs.length} ${rs.length === 1 ? 'job' : 'jobs'}${late ? ` · <span class="late">${late} overdue</span>` : ''}. The same jobs as in House, so nothing is entered twice.</p>
${houseTabs()}
${whoFilter()}
${pointsOn() ? pointsPanel() : ''}
${rs.length ? `<h2><span>Got a few minutes?</span></h2><div class="seg" role="group" aria-label="Time you have" style="margin-top:0">${[[10, '10 minutes'], [30, '30 minutes'], [60, 'An hour']].map(([m, l]) => `<button type="button" data-act="chore-min" data-id="${m}" aria-pressed="${mins === m}">${l}</button>`).join('')}</div>${sug.length ? `<ul class="cards">${sug.map(choreCard).join('')}</ul>` : `<p class="empty">${rs.some(r => choreState(r, t) !== 'ok') ? `Nothing overdue or due soon fits in ${mins === 60 ? 'an hour' : mins + ' minutes'}. Pick more time, or set the effort on your jobs.` : 'Nothing is overdue or due soon. Enjoy the time.'}</p>`}
<h2><span>By room</span><button type="button" class="linkish" data-act="chore-quick" aria-pressed="${!!U.choreQuick}">${U.choreQuick ? 'Show all jobs' : 'Quick jobs only'}</button></h2>
${rooms.length ? rooms.map(g => `<section class="room"><h2><span>${esc(g.room || 'No room set')}</span>${stateTag(g.state)}<button type="button" class="linkish" data-act="new-chore" data-id="${esc(g.room)}" aria-label="Add a chore${g.room ? ' to ' + esc(g.room) : ''}">${icon('plus', 16)} Add</button></h2><ul class="cards">${g.jobs.map(choreCard).join('')}</ul></section>`).join('') : '<p class="empty">No quick jobs. Set a job’s effort to Small to see it here.</p>'}`
 : `<div class="empty" style="margin-top:16px">No chores yet. Add one for a room, like “Wipe sink” in Bathroom, and choose how often and how big it is. <button type="button" class="btn primary wide" data-act="new-chore" data-id="Bathroom">Add a chore</button></div>`}
${pointsSettings()}`;
}

/* ================= Bills ================= */
const COMMON_BILLS = ['Mortgage', 'Electric', 'Water', 'Gas', 'Internet', 'Phones', 'Car insurance', 'Home insurance', 'Property tax', 'Trash', 'Streaming'];
function viewMoney() {
 const t = today(), bs = bills();
 const open = bs.filter(b => !b.paidFor), late = open.filter(billLate), d30 = open.filter(b => b.due && b.due <= addDays(t, 30));
 const rest = open.filter(b => !billLate(b));
 const paid = bs.flatMap(b => (b.history || []).map(h => ({ b, h }))).sort((a, b) => b.h.d.localeCompare(a.h.d)).slice(0, 12);
 const monthly = bs.filter(b => b.repeat && !b.paidFor).reduce((s, b) => s + (+b.amount || 0) * ({ monthly: 1, quarterly: 1 / 3, yearly: 1 / 12, biweekly: 26 / 12, weekly: 52 / 12 }[b.repeat] || 0), 0);
 const budget = goals().find(g => /budget/i.test(g.title) && g.cadence);
 return `<div class="headrow"><h1 id="screen-title" tabindex="-1">Bills</h1><button type="button" class="btn sm primary" data-act="new-bill">${icon('plus', 16)} Bill</button></div>
<section class="hero p1"><div class="for">${icon('bill', 18)} Due in the next 30 days</div><div class="ttl">${money(d30.reduce((s, b) => s + (+b.amount || 0), 0))}</div><div class="sub">${d30.length} ${d30.length === 1 ? 'bill' : 'bills'}${monthly ? ' · about ' + money(monthly) + ' a month in recurring bills' : ''}</div>${budget ? `<div class="chips"><button type="button" class="chip${doneNow(budget) ? '' : ' ghost'}" data-act="habit" data-id="${budget.id}">${doneNow(budget) ? 'Budget check-in done' : 'Do this week’s budget check-in'}</button></div>` : ''}</section>
${late.length ? section('Late', cards(late.map(r => ({ k: 'bill', r })), { late: true }), late.length) : ''}
${section('To pay', rest.length ? cards(rest.map(r => ({ k: 'bill', r }))) : '<p class="empty">Nothing to pay.</p>', rest.length || null)}
${!bs.length ? `<p class="note">Quick add:</p><div class="chipsrow">${COMMON_BILLS.map(n => `<button type="button" class="pillbtn" data-act="new-bill" data-id="${n}">${n}</button>`).join('')}</div>` : `<div class="chipsrow">${COMMON_BILLS.filter(n => !bs.some(b => b.title === n)).slice(0, 6).map(n => `<button type="button" class="pillbtn" data-act="new-bill" data-id="${n}">+ ${n}</button>`).join('')}</div>`}
${paid.length ? section('Paid recently', `<ul class="rows">${paid.map(({ b, h }) => `<li><span class="kind p1" style="width:40px;height:40px">${shape(h.by, 18)}</span><div class="rb"><b>${esc(b.title)}</b><small>${esc(shortDate(h.d))}${h.by ? ' · paid by ' + esc(pName(h.by)) : ''}</small></div><span class="amt">${money(h.amt)}</span></li>`).join('')}</ul>`) : ''}
<p class="note">This tracks bills. It never connects to a bank or pays anything.</p>`;
}
