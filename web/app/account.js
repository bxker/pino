// The members, household and account parts of Family & settings.
'use strict';
const ACCOUNT = (() => {
  let roster = null, asking = false;
  let backup = null; // when the server last made one
  const H = () => VESTA.household;
  const nameOf = id => id ? (person(id) || {}).name : '';
  async function load() {
    if (asking) return; asking = true;
    try { roster = await VESTA.home('members'); } catch (e) { roster = roster || { members: [], invites: [], error: e.message }; }
    asking = false; if (U.view === 'family') render();
  }
  const btn = (act, label, id, cls = 'mini') => `<button type="button" class="${cls}" data-acc="${act}"${id ? ` data-id="${esc(id)}"` : ''}>${label}</button>`;
  function html() {
    if (!roster) { load(); }
    const r = roster || { members: [], invites: [] }, owner = H().owner, many = VESTA.households.length > 1;
    const row = m => `<div class="entry">${shape(m.person, 26)}<div class="tx"><b>${esc(nameOf(m.person) || m.email)}</b>${m.you ? ' (you)' : ''}<small>${nameOf(m.person) ? esc(m.email) + ' · ' : ''}${m.owner ? 'Owner' : 'Member'}</small>${owner && !m.you ? `<div class="minis">${btn(m.owner ? 'unowner' : 'owner', m.owner ? 'Make a member' : 'Make an owner', m.account)}${btn('remove', 'Remove', m.account)}</div>` : ''}</div></div>`;
    const inv = i => `<div class="entry">${shape(i.person, 26)}<div class="tx"><b>${esc(nameOf(i.person) || 'Someone')}</b><small>Invited · link works until ${esc(dayLabel(ymd(new Date(i.expires))))}</small></div>${btn('cancel', 'Cancel', i.id)}</div>`;
    return `<h2>Who can open this household</h2>${r.error ? `<p class="note">${esc(r.error)}</p>` : ''}${roster ? r.members.map(row).join('') + r.invites.map(inv).join('') : '<p class="note" style="margin-top:0">Loading…</p>'}
<div class="btns">${btn('invite', 'Invite someone', '', 'btn primary')}</div><p class="note">Everyone here sees and can change everything in this household. ${owner ? 'As an owner, you can remove people.' : 'Only an owner can remove people.'}</p>
<h2>Your households</h2>${VESTA.households.map(h => `<div class="entry"><div class="tx"><b>${esc(h.id === H().id ? HOME.name || h.name : h.name)}</b><small>${h.id === H().id ? 'Open now' : h.owner ? 'Owner' : 'Member'}</small></div>${h.id === H().id ? (many ? btn('leave', 'Leave') : '') : btn('switch', 'Open', h.id)}</div>`).join('')}
<div class="btns">${btn('new-home', 'New household', '', 'btn')}${btn('join', 'Join with a link', '', 'btn')}</div>
<h2>Your account</h2><p class="note" style="margin-top:0">Signed in as ${esc(VESTA.me.email)}.</p><div class="btns">${btn('devices', 'Signed-in devices', '', 'btn')}${btn('password', 'Change password', '', 'btn')}${btn('recovery', 'New recovery code', '', 'btn')}${btn('sign-out', 'Sign out', '', 'btn')}</div>${providers()}`;
  }

  // Other ways to sign in. Links stay listed when the provider is off, so they can be removed.
  function providers() {
    const { provider, logins = [] } = VESTA.me; if (!provider && !logins.length) return '';
    return `<h2>Other ways to sign in</h2>${logins.map(l => `<div class="entry"><div class="tx"><b>${esc(l.label || 'Linked sign-in')}</b><small>${provider ? esc(provider) : 'Off on this server'}</small></div>${btn('unlink', 'Remove', l.id)}</div>`).join('')}
${provider ? `<div class="btns">${btn('link', 'Link ' + esc(provider), '', 'btn')}</div>` : ''}<p class="note">Your password still works, and you need it once on each new device to unlock your household.</p>`;
  }

  const say = m => `<p class="err" id="acc-err" role="alert">${m || ''}</p>`;
  const pw = (name, label, auto) => `<label class="field"><span>${label}</span><input type="password" name="${name}" autocomplete="${auto}" ${auto === 'new-password' ? 'minlength="12" ' : ''}maxlength="200" required></label>`;
  const who = `<input type="email" value="" autocomplete="username" class="vh" tabindex="-1" aria-hidden="true" readonly>`;
  const form = (kind, body, label, busy) => `<form data-acc-form="${kind}">${body}${say()}<button type="submit" class="btn primary wide" data-busy="${busy}">${label}</button></form>`;
  const sure = (title, text, act, id, label) => openSheet(shead(title) + `<p class="lede">${text}</p>${say()}<button type="button" class="btn danger wide" data-acc="${act}!" data-id="${esc(id || '')}">${label}</button>`);
  const withEmail = f => { const e = $('sheet-in').querySelector('input[autocomplete=username]'); if (e) e.value = VESTA.me.email; };

  async function devices() {
    const { devices } = await VESTA.api('auth/devices');
    const ago = t => Date.now() - t < 2 * 36e5 ? 'in the last couple of hours' : dayLabel(ymd(new Date(t))).toLowerCase();
    openSheet(shead('Signed-in devices') + devices.map(d => `<div class="entry"><div class="tx"><b>${esc(d.device)}</b>${d.current ? ' (this one)' : ''}<small>Last used ${esc(ago(d.seen))} · signed in ${esc(dayLabel(ymd(new Date(d.created))).toLowerCase())}</small></div>${d.current ? '' : btn('device', 'Sign out', d.id)}</div>`).join('') + '<p class="note">Lost a phone? Sign it out here, then change your password.</p>' + say());
  }
  function invite() {
    const taken = new Set([...(roster ? roster.members : []), ...(roster ? roster.invites : [])].map(m => m.person));
    const free = HOME.people.filter(p => !taken.has(p.id));
    openSheet(shead('Invite someone') + `<p class="lede">You’ll get a link to send them. It works once, for 7 days.</p>` + form('invite', `<label class="field"><span>Who is it for?</span><select name="person">${free.map(p => `<option value="${esc(p.id)}">${esc(p.name)}</option>`).join('')}${HOME.people.length < 6 ? '<option value="">Someone new</option>' : ''}</select></label><label class="field" id="inv-name"${free.length ? ' hidden' : ''}><span>Their first name</span><input type="text" name="name" maxlength="24" autocomplete="off"></label>`, 'Make a link', 'Making a link…'));
  }

  /* what the buttons do */
  const acts = {
    invite, devices,
    share: async (id, el) => { const url = el.dataset.url; try { await navigator.share({ title: 'Vesta', text: 'Join our household on Vesta', url }); } catch (e) { if (e.name !== 'AbortError') throw e; } },
    copy: async (id, el) => { await navigator.clipboard.writeText(el.dataset.url); toast('Copied'); },
    cancel: async id => { await VESTA.home('cancel-invite', { id }); await load(); toast('Invite cancelled'); },
    owner: async id => { await VESTA.home('owner', { account: id, owner: true }); await load(); },
    unowner: async id => { await VESTA.home('owner', { account: id, owner: false }); await load(); },
    remove: id => { const m = roster.members.find(x => x.account === id); sure('Remove ' + esc(nameOf(m.person) || m.email) + '?', 'They lose access right away. What they added stays.', 'remove', id, 'Remove'); },
    'remove!': async id => { await VESTA.home('remove-member', { account: id }); closeSheet(); await load(); toast('Removed'); },
    leave: () => sure('Leave this household?', 'You’ll need a new invite to come back. What you added stays.', 'leave', '', 'Leave'),
    'leave!': async () => { await VESTA.home('remove-member', { account: VESTA.me.account }); VESTA.pick(null); location.replace('/'); },
    switch: id => { VESTA.pick(id); location.replace('/'); },
    'new-home': () => openSheet(shead('New household') + '<p class="lede">It has its own people and data, separate from this one.</p>' + form('new-home', '<label class="field"><span>Household name</span><input type="text" name="home" maxlength="40" required></label><label class="field"><span>Your first name there</span><input type="text" name="person" maxlength="24" autocomplete="given-name" required></label>', 'Start household', 'Starting…')),
    join: () => openSheet(shead('Join with a link') + form('join', '<label class="field"><span>Invite link</span><input type="text" name="link" autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="https://…" required></label>', 'Continue', 'Opening…')),
    device: async id => { await VESTA.api('auth/remove-device', { id }); await devices(); toast('Signed out'); },
    password: () => { openSheet(shead('Change password') + '<p class="lede">Your other devices will be signed out.</p>' + form('password', who + pw('old', 'Current password', 'current-password') + pw('next', 'New password', 'new-password') + '<p class="note">At least 12 characters.</p>', 'Change password', 'Changing…')); withEmail(); },
    recovery: () => { openSheet(shead('New recovery code') + '<p class="lede">The old code stops working.</p>' + form('recovery', who + pw('old', 'Your password', 'current-password'), 'Make a new code', 'Making…')); withEmail(); },
    link: () => { openSheet(shead('Link ' + esc(VESTA.me.provider)) + '<p class="lede">You’ll sign in there next, then come back here.</p>' + form('link', who + pw('old', 'Your Vesta password', 'current-password'), 'Continue', 'Opening…')); withEmail(); },
    unlink: id => sure('Remove this sign-in?', 'You can still sign in with your password.', 'unlink', id, 'Remove'),
    'unlink!': async id => { await VESTA.api('auth/provider/unlink', { id }); VESTA.me.logins = VESTA.me.logins.filter(l => l.id !== id); closeSheet(); render(); toast('Removed'); },
    'sign-out': () => sure('Sign out?', 'You’ll need your password to sign in again. Notifications stop on this device.', 'sign-out', '', 'Sign out'),
    'sign-out!': () => VESTA.signOut()
  };
  // The account key itself, which only the password can bring back out.
  async function unlocked(password) {
    const k = await Keys.fromPassword(password, VESTA.me.kdf);
    try { return { auth: k.auth, raw: await Keys.accountRaw(k, VESTA.me.key, 'password') }; } catch (e) { throw new Error('That password isn’t right.'); }
  }
  const forms = {
    async invite(v) {
      let pid = v.person;
      if (!pid) {
        if (!v.name.trim()) throw new Error('Add their first name.');
        const h = JSON.parse(JSON.stringify(HOME)); pid = uid('p'); h.people.push({ id: pid, name: v.name.trim(), c: h.people.length % 5 }); saveHome(h, 'edited');
      }
      const i = await Keys.newInvite(await Keys.openHousehold(VESTA.key, H().key));
      const { id } = await VESTA.home('invite', { auth: i.auth, key: i.key, person: pid });
      const url = location.origin + '/#join=' + id + '.' + i.secret; load();
      openSheet(shead('Invite for ' + esc(nameOf(pid))) + `<p class="lede">Send this link only to ${esc(nameOf(pid))}. Whoever opens it first can join. They need to reach this address too, so on a tailnet they need Tailscale on.</p><div class="code small">${esc(url)}</div><div class="btns">${navigator.share ? `<button type="button" class="btn primary" data-acc="share" data-url="${esc(url)}">Send</button>` : ''}<button type="button" class="btn" data-acc="copy" data-url="${esc(url)}">Copy</button></div>` + say());
    },
    async 'new-home'(v) { await VESTA.startHousehold(v); location.replace('/'); },
    async join(v) { const i = VESTA.readInvite(v.link); if (!i) throw new Error('That isn’t a complete invite link.'); location.href = '/#join=' + i.id + '.' + i.secret; },
    async password(v) {
      if (v.next.length < 12) throw new Error('Use at least 12 characters for the new password.');
      const u = await unlocked(v.old), password = await Keys.newPassword(v.next, u.raw);
      await VESTA.api('auth/password', { auth: u.auth, password });
      VESTA.me.kdf = password.kdf; VESTA.me.key = password.key; closeSheet(); toast('Password changed');
    },
    async link(v) { const u = await unlocked(v.old); await VESTA.toProvider('auth/provider/link', { auth: u.auth }); },
    async recovery(v) {
      const u = await unlocked(v.old), r = await Keys.newRecovery(u.raw);
      await VESTA.api('auth/recovery', { auth: u.auth, recovery: r.body });
      openSheet(shead('Your new recovery code') + `<p class="lede">Save it somewhere safe. Vesta won’t show it again.</p><div class="code">${esc(r.code)}</div><div class="btns"><button type="button" class="btn" data-acc="copy" data-url="${esc(r.code)}">Copy</button><button type="button" class="btn primary" data-act="close">I’ve saved it</button></div>` + say());
    }
  };
  async function attempt(btn, f) {
    if (btn.disabled) return; const label = btn.innerHTML; btn.disabled = true; if (btn.dataset.busy) btn.textContent = btn.dataset.busy;
    const er = $('acc-err'); if (er) er.textContent = '';
    await new Promise(r => setTimeout(r, 30));
    try { await f(); } catch (e) { console.warn(e); const x = $('sheet').classList.contains('on') && $('acc-err'); if (x) x.textContent = e.message; else toast(e.message); }
    if (document.contains(btn)) { btn.disabled = false; btn.innerHTML = label; }
  }
  document.addEventListener('click', e => { const el = e.target.closest('[data-acc]'); if (el && acts[el.dataset.acc]) attempt(el, async () => acts[el.dataset.acc](el.dataset.id, el)); });
  document.addEventListener('submit', e => { const k = e.target.dataset.accForm; if (!k) return; e.preventDefault(); const v = Object.fromEntries(new FormData(e.target)); attempt(e.target.querySelector('[type=submit]'), () => forms[k](v)); });
  document.addEventListener('change', e => { if (e.target.name === 'person' && e.target.closest('[data-acc-form=invite]')) $('inv-name').hidden = !!e.target.value; });

  // The server only sees the household's name sealed, so whoever renames it seals it again.
  async function named(name) {
    if (!name || name === H().name) return; H().name = name;
    try { await VESTA.home('label', { label: await Keys.sealLabel(await Keys.openHousehold(VESTA.key, H().key), name) }); } catch (e) { console.warn('name', e); }
  }
  async function claim(pid) { await VESTA.home('claim', { person: pid }); VESTA.person = H().person = pid; roster = null; }
  const taken = pid => !!roster && roster.members.some(m => m.person === pid && !m.you);
  function backupNote() {
    if (!backup) { backup = {}; VESTA.api('backup').then(b => { backup = b; if (U.view === 'family') render(); }, () => {}); }
    if (backup.on === undefined) return '';
    if (!backup.on) return '<p class="note">The server isn’t making backups of its own. Whoever runs it can turn them on.</p>';
    const d = backup.last && new Date(backup.last), late = !d || Date.now() - backup.last > 48 * 36e5;
    return `<p class="${late || backup.failed ? 'err' : 'note'}">${d ? `Last nightly backup: ${esc(dayLabel(ymd(d)).toLowerCase())} at ${d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}.` : 'No nightly backup yet.'}${late || backup.failed ? ' Something is wrong: check the server’s log.' : ` Each one covers every household and is kept for ${backup.days} days.`}</p>`;
  }
  return { html, named, claim, taken, backupNote };
})();
if (homeSaved) ACCOUNT.named(HOME.name);
if (U.view === 'family') render();
if (VESTA.notice) toast(VESTA.notice);
