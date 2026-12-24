// Notifications when self-hosted (the server adds this script; the Claude artifact has no
// push, so the app only shows this section when window.VESTA_PUSH exists).
// On iPhone, web push works only from the Home Screen app, over https.
'use strict';
(() => {
  const ios = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const standalone = () => (window.matchMedia && matchMedia('(display-mode: standalone)').matches) || navigator.standalone === true;
  const supported = () => window.isSecureContext && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
  const H = { 'Content-Type': 'application/json', 'X-Vesta': '1' };
  const post = (p, body) => fetch(p, { method: 'POST', headers: H, body: JSON.stringify(body) }).then(r => r.json().catch(() => ({})).then(j => ({ ok: r.ok, ...j })));
  const redraw = () => { try { if (typeof U !== 'undefined' && U.view === 'family' && typeof render === 'function') render(); } catch (e) {} };
  const say = m => { try { toast(m); } catch (e) {} };
  const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
  const keyBytes = k => { const s = atob(k.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((k.length + 3) % 4)); return Uint8Array.from(s, c => c.charCodeAt(0)); };

  const S = { phase: 'checking', prefs: { reminders: true, changes: true }, busy: false };
  let reg = null;

  async function refresh() {
    if (!window.isSecureContext) S.phase = 'http';
    else if (!supported()) S.phase = ios && !standalone() ? 'install' : 'unsupported';
    else if (ios && !standalone()) S.phase = 'install';
    else if (Notification.permission === 'denied') S.phase = 'denied';
    else {
      try {
        reg = reg || await navigator.serviceWorker.register('sw.js');
        const sub = await reg.pushManager.getSubscription();
        if (!sub) S.phase = 'off';
        else {
          const st = await post('/api/push/status', { endpoint: sub.endpoint });
          // The server doesn't have this device under this sign-in: tell it again.
          if (!st.subscribed) { const r = await post('/api/push/subscribe', { subscription: sub.toJSON(), prefs: st.prefs || S.prefs }); if (r.ok) S.prefs = r.prefs; }
          else S.prefs = st.prefs;
          S.phase = 'on';
        }
      } catch (e) { console.warn('push status', e); S.phase = 'error'; }
    }
    redraw();
  }

  async function on() {
    // Ask first, straight from the tap: iOS only shows the prompt for a user gesture.
    const perm = await Notification.requestPermission();
    if (perm !== 'granted') { S.phase = perm === 'denied' ? 'denied' : 'off'; redraw(); return; }
    S.busy = true; redraw();
    try {
      reg = reg || await navigator.serviceWorker.register('sw.js');
      await navigator.serviceWorker.ready;
      const { key } = await fetch('/api/push/key').then(r => r.json());
      let sub = await reg.pushManager.getSubscription();
      if (!sub) sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) });
      const r = await post('/api/push/subscribe', { subscription: sub.toJSON(), prefs: S.prefs });
      if (!r.ok) throw new Error(r.message || 'server refused');
      S.prefs = r.prefs; S.phase = 'on';
      say('Notifications are on for this device');
    } catch (e) { console.warn('push on', e); say('Couldn’t turn on notifications: ' + (e.message || e)); }
    S.busy = false; redraw();
  }
  async function off() {
    try { const sub = reg && await reg.pushManager.getSubscription(); if (sub) { await post('/api/push/unsubscribe', { endpoint: sub.endpoint }); await sub.unsubscribe(); } } catch (e) {}
    S.phase = 'off'; redraw(); say('Notifications are off for this device');
  }
  // Signing out: stop on this device without a word.
  async function drop() { const r = reg || (navigator.serviceWorker && await navigator.serviceWorker.getRegistration()), sub = r && r.pushManager && await r.pushManager.getSubscription(); if (sub) { await post('/api/push/unsubscribe', { endpoint: sub.endpoint }); await sub.unsubscribe(); } }
  // "later": the server waits about 20 seconds, so Vesta can be closed first, as it is when
  // real notifications arrive.
  async function test(when) {
    const sub = reg && await reg.pushManager.getSubscription(); if (!sub) return refresh();
    const later = when === 'later', r = await post('/api/push/test', { endpoint: sub.endpoint, later });
    say(!r.ok ? 'The test didn’t go through (' + (r.status || 'no connection') + ').' : later ? 'Close Vesta now. The test arrives in about 20 seconds.' : 'Sent. It should arrive in a few seconds.');
  }
  async function pref(k) {
    S.prefs = { ...S.prefs, [k]: !S.prefs[k] }; redraw();
    const sub = reg && await reg.pushManager.getSubscription(); if (sub) await post('/api/push/subscribe', { subscription: sub.toJSON(), prefs: S.prefs });
  }

  function html() {
    const h = '<h2>Notifications</h2>';
    const note = t => `${h}<p class="note" style="margin-top:0">${t}</p>`;
    switch (S.phase) {
      case 'checking': return note('Checking…');
      case 'http': return note(`Notifications need the secure address. Open <b>https://${esc(location.hostname.split('.')[0])}.</b><i>your-tailnet</i><b>.ts.net</b> instead, add it to your Home Screen, and turn them on there.`);
      case 'install': return note('Add Vesta to your Home Screen first: tap <b>Share</b>, then <b>Add to Home Screen</b>. Open it from the new icon and come back here to turn notifications on.');
      case 'unsupported': return note('This browser can’t receive notifications from Vesta.');
      case 'denied': return note(ios ? 'Notifications are blocked. Turn them on in the iPhone’s <b>Settings → Notifications → Vesta</b>, then come back here.' : 'Notifications are blocked for this site. Allow them in the browser’s site settings, then reload.');
      case 'error': return note('Couldn’t check notifications. <button type="button" class="btn sm" data-act="push-refresh">Try again</button>');
      case 'off': return `${h}<p class="note" style="margin-top:0">Get reminders for events and tasks, an 8am summary of what’s due today, and a heads-up when someone else adds or finishes something. Each device is set up separately.</p><div class="btns"><button type="button" class="btn primary" data-act="push-on"${S.busy ? ' disabled' : ''}>${S.busy ? 'Turning on…' : 'Turn on notifications'}</button></div>`;
      case 'on': {
        const tog = (k, label) => `<button type="button" class="btn" data-act="push-pref" data-id="${k}" aria-pressed="${!!S.prefs[k]}">${S.prefs[k] ? '✓ ' : ''}${label}</button>`;
        let name = ''; try { name = ME ? pName(ME) : ''; } catch (e) {}
        return `${h}<p class="note" style="margin-top:0">On for this device${name ? ', for ' + esc(name) : ''}. Reminders are events at their reminder time, tasks with a time, and an 8am summary of what’s due today.</p><div class="btns">${tog('reminders', 'Reminders')}${tog('changes', 'Changes by others')}</div><div class="btns"><button type="button" class="btn" data-act="push-test">Send a test</button><button type="button" class="btn" data-act="push-test" data-id="later">Test with Vesta closed</button><button type="button" class="btn" data-act="push-off">Turn off on this device</button></div>`;
      }
    }
    return '';
  }

  window.VESTA_PUSH = { html, on, off, drop, test, pref, refresh, state: S };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', refresh); else refresh();
  document.addEventListener('visibilitychange', () => { if (!document.hidden && S.phase !== 'on') refresh(); });
})();
