// The phone companion's bridge. homelab serve loads this before app.js in
// place of the desktop app's: each Go method becomes a request to the Mac,
// with the token this phone got when it was paired. Without a token it
// shows the pairing form instead of the screens.
(() => {
  const KEY = 'homelab.companion.token';
  const listeners = {};

  // Kiosk mode, for a TV or a wall screen: #kiosk in the address (kept, as
  // pairing drops the address's #), #kiosk=off to leave it. Status fills
  // the screen, without buttons, and the screen stays on.
  const KIOSK = 'homelab.companion.kiosk';
  let kiosk = false;
  try {
    const k = /(?:^|[#&])kiosk(=off)?(?:&|$)/.exec(location.hash);
    if (k) k[1] ? localStorage.removeItem(KIOSK) : localStorage.setItem(KIOSK, '1');
    kiosk = localStorage.getItem(KIOSK) === '1';
  } catch (e) { kiosk = /(?:^|[#&])kiosk(?:&|$)/.test(location.hash); }
  if (kiosk) document.documentElement.classList.add('kiosk');
  // Someone of the household's own phone (/api/me's person): marked before the first draw, from what the last visit
  // learned, so the owner's Home never shows first.
  const MEMBER = 'homelab.companion.member';
  const member = (is) => {
    document.documentElement.classList.toggle('member', is && !kiosk);
    try { is ? localStorage.setItem(MEMBER, '1') : localStorage.removeItem(MEMBER); } catch (e) { /* learned again */ }
  };
  try { if (localStorage.getItem(MEMBER)) member(true); } catch (e) { /* learned from /api/me */ }
  // Add to Home Screen takes one picture, the one the page names then: in Dark Mode the dark one, as the apps beside it.
  const homeIcon = document.querySelector('link[rel="apple-touch-icon"]');
  if (homeIcon && homeIcon.dataset.dark) {
    const night = matchMedia('(prefers-color-scheme: dark)'), bright = homeIcon.getAttribute('href');
    const pick = () => homeIcon.setAttribute('href', night.matches ? homeIcon.dataset.dark : bright);
    pick();
    night.addEventListener?.('change', pick);
  }
  const emit = (name, data) => (listeners[name] || []).forEach((fn) => fn(data));
  let token = '';
  try { token = localStorage.getItem(KEY) || ''; } catch (e) { /* private browsing: pair each visit */ }

  window.runtime = {
    EventsOn(name, fn) {
      (listeners[name] ??= []).push(fn);
      return () => { listeners[name] = listeners[name].filter((f) => f !== fn); };
    },
    EventsEmit: emit,
  };

  // The last Status, offline: the answers Status is drawn from (Status
  // itself, and the computer, catalog and look it's drawn with) are kept
  // on this phone, with when. When the computer can't be reached (away
  // from home, Tailscale off), they answer instead, and a line at the top
  // says Status is from then; the next Status that comes through puts it
  // away. Nothing else is kept, and all of it goes when the phone is unpaired.
  const LAST = 'homelab.companion.lastStatus';
  const KEPT = ['StatusBoard', 'Host', 'Catalog', 'Appearance', 'MyHome'];
  const keptAll = () => { try { return JSON.parse(localStorage.getItem(LAST) || 'null'); } catch (e) { return null; } };
  const keep = (method, result) => {
    if (lockId) return; // a locked device keeps nothing to read
    const all = keptAll() || { answers: {} };
    all.answers[method] = result;
    if (method === 'StatusBoard') all.at = new Date().toISOString();
    try { localStorage.setItem(LAST, JSON.stringify(all)); } catch (e) { /* not kept */ }
  };
  function away(at) {
    document.documentElement.classList.toggle('away', !!at);
    const note = document.getElementById('awayNote');
    if (!note) return;
    note.hidden = !at;
    if (!at) return;
    const t = new Date(at);
    const today = t.toDateString() === new Date().toDateString();
    const when = t.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) + (today ? '' : ', ' + t.toLocaleDateString([], { weekday: 'long' }));
    note.textContent = `The homelab can't be reached from here (at home, or with Tailscale on, it can). This is Status as it was at ${when}.`;
  }
  // What a call answers while the computer can't be reached.
  function whileAway(method, e) {
    const all = lockId ? null : keptAll();
    if (all?.at && method in all.answers) {
      if (method === 'StatusBoard') away(all.at);
      return all.answers[method];
    }
    if (all?.at && method === 'Screen') return ''; // nothing was asked to open
    const err = new Error("The homelab can't be reached from here: at home, or with Tailscale on, it can.");
    err.name = 'Away'; // the page leaves it to the line at the top (core.ts's showError)
    err.cause = e;
    throw err;
  }

  const never = new Promise(() => {});
  const headers = (more) => ({ ...more, Authorization: 'Bearer ' + token, ...(unlock && { 'X-Homelab-Unlock': unlock }) });

  // This device's own lock (internal/companion/lock.go): with it on, the homelab answers nothing until the passkey this
  // browser keeps signs for it (Face ID, Touch ID, a fingerprint or the device's code), and asks again before a change.
  // The page is covered from its first moment, and again a minute after it was left.
  const LOCK = 'homelab.companion.lock';
  const OWN = 'homelab.companion.lockOwn'; // the passkey was made by the device itself, past a browser add-on
  const SURE = 'homelab.companion.lockSure'; // who made the passkey was looked at, and it isn't a password app
  const AWAY = 60000;
  let lockId = ''; // the passkey's id, '' with no lock
  let unlock = ''; // what the last unlock gave this page, never kept
  try { lockId = (!kiosk && token && localStorage.getItem(LOCK)) || ''; } catch (e) { /* asked for on the first refusal */ }
  const root = document.documentElement.classList;
  if (lockId) root.add('locked');
  function lockIs(id) {
    lockId = id;
    try { if (id) { localStorage.setItem(LOCK, id); localStorage.removeItem(LAST); } else { for (const k of [LOCK, OWN, SURE]) localStorage.removeItem(k); } } catch (e) { /* this visit only */ }
    if (!id) { unlock = ''; root.remove('locked'); }
  }
  const text64 = (buf) => btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  const bytes64 = (s) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0));
  async function lockCall(what) {
    let r;
    try { r = await fetch('api/lock', { method: 'POST', headers: headers({ 'Content-Type': 'application/json' }), body: JSON.stringify(what) }); } catch (e) { throw new Error("The homelab can't be reached from here."); }
    if (r.status === 401) { forget(); return never; }
    const body = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(body.error || refused(r, ''));
    return body;
  }
  // What the lock is called on this device, as its maker says it.
  const agent = navigator.userAgent || '';
  const touch = navigator.maxTouchPoints > 1;
  const faceName = /iPhone/.test(agent) ? 'Face ID' : /iPad/.test(agent) || (/Macintosh/.test(agent) && touch) ? 'Face ID or Touch ID' : /Macintosh/.test(agent) ? 'Touch ID' : /Windows/.test(agent) ? 'Windows Hello' : 'your fingerprint or code';
  const thisOne = /iPhone/.test(agent) ? 'iPhone' : /iPad/.test(agent) || (/Macintosh/.test(agent) && touch) ? 'iPad' : /Macintosh/.test(agent) ? 'Mac' : /Android/.test(agent) ? 'Android' : 'this browser'; // tells several apart in a list
  // A password manager's browser add-on puts its own pop-up in place of the device's, and Face ID may never be asked for
  // (the owner's iPhone, Dec 25: no Face ID, then "that wasn't this device's lock" over and over). An empty frame of this
  // same page has the browser's own, untouched. Only where an add-on is in the way; elsewhere it is the page's as before.
  const addOn = () => {
    try {
      const c = navigator.credentials;
      return Object.hasOwn(navigator, 'credentials') || ['get', 'create'].some((k) => Object.hasOwn(c, k) || c[k].name !== k || !/\[native code\]/.test(Function.prototype.toString.call(c[k])));
    } catch (e) { return false; }
  };
  // A password app can say it checked it's you without asking for Face ID: the page then opened by itself (the owner's
  // iPhone, Dec 29). A new passkey names its maker (its AAGUID), so one of theirs is never the lock. On an iPhone or iPad
  // only Apple's own is; elsewhere the browsers' and Windows Hello's are too many to list, so the password apps are.
  const PASSWORD_APPS = {
    '50726f746f6e5061737350726f746f6e': 'Proton Pass', bada5566a7aa401fbd9645619a55120d: '1Password', d548826e79b4db40a3d811116f7e8349: 'Bitwarden',
    '531126d6e717415c93203d9aa6981239': 'Dashlane', b84e404815dc4dd08640f4f60813c8af: 'NordPass', '0ea242b443c44a1b8b17dd6d0b6baec6': 'Keeper',
    f38095407f1449c1a8b38f813b225541: 'Enpass', b78a0a556ef8d246a042ba0f6d55050c: 'LastPass', fdb141b25d84443e8a354698c205a502: 'KeePassXC',
    b35a26b28f6e4697ab1dd44db4da28c6: 'Zoho Vault', fa37f553f9b64adbac538bbb57ebdf0d: 'Norton',
  };
  const APPLE = ['fbfc3007154e4ecc8c0b6e020557d7bd', 'dd4ec289e01d41c9bb8970fa845d4bf2', '0'.repeat(32)]; // none said, as older iOS does
  function takenBy(c) {
    const data = c.response.getAuthenticatorData && new Uint8Array(c.response.getAuthenticatorData());
    if (!data || data.length < 53) return '';
    const maker = Array.from(data.slice(37, 53), (b) => b.toString(16).padStart(2, '0')).join('');
    return PASSWORD_APPS[maker] || (/^iP/.test(thisOne) && !APPLE.includes(maker) ? 'Another app' : '');
  }
  let pastIt = false; // a password app took it though no add-on could be seen: the next try goes past it
  async function withOwn(run) {
    const frame = document.createElement('iframe');
    frame.title = '';
    frame.style.cssText = 'position:fixed; width:1px; height:1px; opacity:0; border:0; pointer-events:none';
    (document.getElementById('lockBox') || document.body).append(frame);
    try { frame.contentWindow.focus(); return await run(frame.contentWindow.navigator.credentials); } finally { frame.remove(); }
  }
  async function signed(id, own) {
    const { challenge } = await lockCall({ do: 'ask' });
    const want = { publicKey: { challenge: bytes64(challenge), allowCredentials: [{ type: 'public-key', id: bytes64(id) }], userVerification: 'required', timeout: 60000 } };
    let mine = own;
    try { mine ||= !!localStorage.getItem(OWN); } catch (e) { /* the page's */ }
    const c = await (mine ? withOwn((k) => k.get(want)) : navigator.credentials.get(want));
    if (text64(c.rawId) !== id) throw new Error('Another saved passkey answered, not this device’s.');
    return { clientData: text64(c.response.clientDataJSON), authData: text64(c.response.authenticatorData), signature: text64(c.response.signature) };
  }

  // The box over the page: "locked" covers all of it, "again" is a small one before a change. The browser is asked at
  // once; where it wants a tap first (Safari), or it was cancelled, the box has the button.
  let asking = null;
  let dropAgain = null; // puts away the small box when the page locks behind it
  function face(how, act) {
    return new Promise((ok, no) => {
      const box = document.createElement('dialog');
      box.id = 'lockBox';
      box.className = how;
      box.setAttribute('aria-labelledby', 'lockHead');
      box.innerHTML = '<div class="lockin"><img src="logo.svg" alt="" width="56" height="56"><h1 id="lockHead">' + (how === 'locked' ? 'Homelab is locked' : 'Is it you?') + '</h1>'
        + '<p class="locknote" role="status"></p><div class="lockbtns">' + (how === 'locked' ? '' : '<button type="button" class="btn lockno">Cancel</button>')
        + '<button type="button" class="primary small lockgo"></button></div></div>';
      const go = box.querySelector('.lockgo');
      const note = box.querySelector('.locknote');
      const use = (/^your/.test(faceName) ? 'Unlock' : 'Use ' + faceName);
      // It keeps its word while it waits, and is never off: on an iPhone it stood empty under Face ID's pop-up (Dec 25 and 29).
      go.textContent = use;
      const end = (then, v) => { document.removeEventListener('visibilitychange', seen); dropAgain = null; box.remove(); then(v); };
      let trying = false;
      let refusals = 0;
      const attempt = async () => {
        if (trying || document.visibilityState === 'hidden') return;
        trying = true;
        go.setAttribute('aria-busy', 'true');
        note.textContent = '';
        try {
          end(ok, await act());
        } catch (e) {
          // Cancelled, or a tap is wanted first: the button says enough.
          // Refused again and again, the passkey may be gone from this device (deleted in its Passwords): the way back in.
          const refused = e && e.name === 'NotAllowedError';
          refusals++;
          // Before a change, an answer that was no good ends it, with why: asking the same again only went round.
          if (how !== 'locked' && !refused) { end(no, e); return; }
          const why = refused ? '' : String((e && e.message) || e);
          const out = refusals < 3 ? '' : how === 'locked' ? 'Can’t unlock? On the computer, remove this device in Settings › Devices. Then pair it again here.' : 'Nothing was changed. Cancel to go back.';
          note.textContent = [why, out].filter(Boolean).join(' ');
          go.removeAttribute('aria-busy');
          open();
        }
        trying = false;
      };
      const open = () => { if (!box.isConnected) document.body.append(box); if (!box.open) box.showModal(); };
      const seen = () => { if (how === 'locked') attempt(); };
      const cancelled = () => no(Object.assign(new Error('Not changed'), { name: 'Away' })); // said by the box itself
      const drop = () => { document.removeEventListener('visibilitychange', seen); dropAgain = null; box.remove(); cancelled(); };
      if (how !== 'locked') dropAgain = drop;
      box.addEventListener('cancel', (e) => { e.preventDefault(); if (how !== 'locked') drop(); });
      go.onclick = attempt;
      const away = box.querySelector('.lockno');
      if (away) away.onclick = drop;
      document.addEventListener('visibilitychange', seen);
      if (how === 'locked') open();
      attempt();
    });
  }
  // Asks once for everything that waits: "locked", or "again" before a change.
  function ask(how) {
    if (asking) return asking;
    const mine = ready.then(async () => {
      if (!lockId) await me();
      if (!lockId) return; // turned off since
      if (how === 'locked') root.add('locked');
      const got = await face(how, async () => lockCall({ do: 'open', ...await signed(lockId) }));
      unlock = got.unlock;
      root.remove('locked');
    }).finally(() => { if (asking === mine) asking = null; });
    return (asking = mine);
  }
  const ready = new Promise((r) => { if (document.readyState && document.readyState !== 'loading') r(); else window.addEventListener('DOMContentLoaded', () => r()); });
  function lockNow() {
    if (!lockId || !unlock) return;
    if (dropAgain) { dropAgain(); asking = null; }
    fetch('api/lock', { method: 'POST', keepalive: true, headers: headers({ 'Content-Type': 'application/json' }), body: '{"do":"close"}' }).catch(() => {});
    unlock = '';
    root.add('locked');
    ask('locked').catch(() => {});
  }
  let left = 0;
  let leaving;
  document.addEventListener?.('visibilitychange', () => {
    clearTimeout(leaving);
    if (document.visibilityState === 'hidden') { left = Date.now(); leaving = setTimeout(lockNow, AWAY); return; }
    if (left && Date.now() - left >= AWAY) lockNow();
    left = 0;
  });
  // Settings › Devices turns it on and off (settings/Lock.tsx).
  window.phoneLock = {
    on: () => !!lockId,
    // false for a lock made before its maker was looked at: a password app may be keeping it.
    sure: () => { try { return !lockId || !!localStorage.getItem(SURE); } catch (e) { return true; } },
    // '' when this browser can hold one, else why not in a few words.
    async problem() {
      if (!window.isSecureContext) return 'Needs the https address';
      if (!window.PublicKeyCredential || !(await PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable().catch(() => false))) return 'Not in this browser';
      return '';
    },
    async turnOn() {
      // Refused is "NotAllowedError", whether it was cancelled or the password app couldn't save it: Lock.tsx says so.
      const own = pastIt || addOn();
      const want = { publicKey: {
        rp: { name: 'Homelab' }, challenge: crypto.getRandomValues(new Uint8Array(32)),
        user: { id: crypto.getRandomValues(new Uint8Array(16)), name: 'Homelab lock, ' + thisOne, displayName: 'Homelab lock, ' + thisOne },
        pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }],
        authenticatorSelection: { authenticatorAttachment: 'platform', residentKey: 'discouraged', userVerification: 'required' },
      } };
      const c = await (own ? withOwn((k) => k.create(want)) : navigator.credentials.create(want));
      const by = takenBy(c);
      if (by) { pastIt = true; throw new Error(by + ' took it. ' + (/^iP/.test(thisOne) ? 'Pick Passwords in the pop-up.' : 'Pick this device’s own.')); }
      const key = c.response.getPublicKey && c.response.getPublicKey();
      if (!key) throw new Error("This browser's passkey can't lock the page.");
      const lock = { credential: text64(c.rawId), key: text64(key), origin: location.origin };
      // Tried before it's on, so a passkey that can't unlock never locks the device.
      const got = await face('again', async () => lockCall({ do: 'on', lock, ...await signed(lock.credential, own) }));
      lockIs(lock.credential);
      try { localStorage.setItem(SURE, '1'); if (own) localStorage.setItem(OWN, '1'); } catch (e) { /* this visit only */ }
      unlock = got.unlock;
    },
    async turnOff() {
      await face('again', async () => lockCall({ do: 'off', ...await signed(lockId) }));
      lockIs('');
    },
  };

  const pause = (ms) => new Promise((go) => setTimeout(go, ms));
  const newJob = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');

  async function call(method, args, tries = 0) {
    if (!token) return never; // the pairing form is showing
    let r;
    const id = newJob();
    try {
      r = await fetch('api/call/' + method, {
        method: 'POST',
        headers: headers({ 'Content-Type': 'application/json', 'X-Homelab-Job': id }),
        body: JSON.stringify(args),
        // A computer that can't be reached may not refuse at once: Status waits 20 seconds for it.
        signal: method === 'StatusBoard' && AbortSignal.timeout ? AbortSignal.timeout(20000) : undefined,
      });
    } catch (e) {
      return whileAway(method, e);
    }
    if (r.ok && (r.headers.get('Content-Type') || '').startsWith('application/x-ndjson')) {
      // A change the homelab runs to its end whoever is listening (internal/companion/job.go): a line lost on the way is
      // picked up where it was, never told as a failure.
      const result = r.headers.get('X-Homelab-Job') ? carried(id, r, method, args) : lines(r);
      if (KEPT.includes(method)) result.then((st) => { keep(method, st); if (method === 'StatusBoard') away(''); }, () => {});
      return result;
    }
    const raw = await r.text().catch(() => '');
    let body = {};
    try { body = JSON.parse(raw) || {}; } catch { /* not the homelab's own answer: refused says whose */ }
    (body.log || []).forEach((line) => emit('cli:log', line));
    if (r.status === 401) { forget(); return never; }
    if (r.status === 423 && tries < 3) {
      // Locked, or a change that waits for Face ID: asked for, then sent again.
      try { await ask(body.lock); } catch (e) { if (body.lock === 'again') throw e; }
      return call(method, args, tries + 1);
    }
    if (!r.ok) {
      const err = new Error(body.error || refused(r, raw));
      // Not served to phones (or not by this computer's version): the page
      // can tell that from a failure (core.ts's notOnPhone).
      if (r.status === 404) err.name = 'NotOnPhone';
      throw err;
    }
    if (KEPT.includes(method)) keep(method, body.result);
    return body.result;
  }

  // A refusal that is not the homelab's own answer, said plainly, never a
  // bare "Forbidden" (DEV-20): the homelab's front door turning away what
  // came from outside the home and the tailnet answers in plain text, and
  // the proxy in front of it (Nginx Proxy Manager, CrowdSec) in a page of
  // its own. The computer's mirror says the same (app/mirror.go's refusedWhy).
  function refused(r, raw) {
    const text = raw.trim();
    const kind = r.headers.get('Content-Type') || '';
    if (kind.startsWith('text/plain') && text && text.length <= 200 && !text.includes('<')) return text;
    if (/crowdsec/i.test(text)) return "the homelab's proxy blocked it (CrowdSec)";
    if (r.status === 413) return "too large for the homelab's proxy";
    if ([502, 503, 504].includes(r.status)) return "Homelab Wizard isn't answering";
    const server = (r.headers.get('Server') || '').toLowerCase();
    if (/nginx|openresty|cloudflare/.test(server) || kind.startsWith('text/html')) return `the homelab's proxy turned it down (${r.status})`;
    return `the homelab turned it down (${r.status})`;
  }

  // A change's answer, asked for again from the line it had come to for as long as it takes: the iPad slept, the Wi-Fi
  // changed, the proxy started again. Meanwhile the job's own bar says so (jobs.ts's jobAway).
  // The page itself may go meanwhile (Safari loads one anew that was away for a while): the job is noted for this tab
  // until its end, and the page that comes back follows it from its start (screens/backups.ts's resumeBackup).
  const JOB = 'homelab.companion.job';
  const noted = (job) => { try { if (job) sessionStorage.setItem(JOB, JSON.stringify(job)); else sessionStorage.removeItem(JOB); } catch (e) { /* this page only */ } };
  const leftJob = () => { try { return JSON.parse(sessionStorage.getItem(JOB) || 'null'); } catch (e) { return null; } };
  window.homelabJob = { left: leftJob, again: () => carried(leftJob()?.id, null, '', []) };
  async function carried(id, r, method, args) {
    if (method === 'Homelab') noted({ id, action: args[0], at: Date.now() });
    try { return await carry(id, r); } finally { if (leftJob()?.id === id) noted(null); }
  }
  async function carry(id, r) {
    const anew = !r;
    const at = { n: 0 };
    let lost = false;
    const found = (yes) => { if (lost === yes) { lost = !yes; emit('job:away', lost); } };
    for (let wait = 500; ; wait = Math.min(wait * 2, 5000)) {
      if (r) {
        found(true);
        try { return await lines(r, at); } catch (e) { if (e.name !== 'Cut') throw e; }
      }
      if (!anew || at.n || lost) await pause(wait);
      r = null;
      let again;
      try { again = await fetch(`api/job/${id}?from=${at.n}`, { headers: headers() }); } catch (e) { found(false); continue; }
      if (again.ok) { r = again; wait = 500; } else if (again.status === 401) { forget(); return never; } else if (again.status === 423) await ask('locked').catch(() => {});
      else if (again.status === 404) {
        found(true);
        throw Object.assign(new Error('The homelab restarted before this was done'), { name: 'Gone' });
      } else found(false);
    }
  }

  // An answer in lines (StatusBoard, a longer job): the result, and events before or
  // after it, each emitted as it comes; the call is answered with the
  // result while the events still come. at counts the lines read, for carried.
  function lines(r, at = { n: 0 }) {
    return new Promise((resolve, reject) => {
      const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
      let buf = '';
      let answered = false;
      const line = (l) => {
        if (!l.trim()) return;
        let m;
        try { m = JSON.parse(l); } catch (e) { return; }
        at.n++;
        if ('event' in m) emit(m.event, m.data);
        else if (!answered) {
          answered = true;
          'error' in m ? reject(new Error(m.error)) : resolve(m.result);
        }
      };
      (async () => {
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          buf += value;
          for (let i; (i = buf.indexOf('\n')) >= 0;) {
            line(buf.slice(0, i));
            buf = buf.slice(i + 1);
          }
        }
        line(buf);
        throw new Error('the answer ended early');
      })().catch((e) => { if (!answered) reject(Object.assign(new Error('the answer ended early', { cause: e }), { name: 'Cut' })); });
    });
  }

  // A password or key the computer would put on its own clipboard: the computer sends it, and it goes on this device's.
  // Safari keeps the click's permission only for a write started in it, so the write starts now with the value to come.
  function copied(method, args) {
    const value = call(method, args);
    const text = value.then((v) => new Blob([String(v)], { type: 'text/plain' }));
    if (navigator.clipboard && window.ClipboardItem) {
      return navigator.clipboard.write([new ClipboardItem({ 'text/plain': text })]).catch(() => value.then((v) => navigator.clipboard.writeText(String(v)))).then(() => undefined);
    }
    return value.then((v) => navigator.clipboard.writeText(String(v)));
  }
  // What this device does itself.
  const local = {
    Open: (url) => { window.open(url, '_blank', 'noopener'); },
    // What needs attention, on the page's own icon where it was added to the Home Screen or the Dock.
    SetAttention: (n) => Promise.resolve(n ? navigator.setAppBadge?.(n) : navigator.clearAppBadge?.()).catch(() => {}),
    CopySetting: (...args) => copied('CopySetting', args),
    CopyAppKey: (...args) => copied('CopyAppKey', args),
    // A page the computer opens in its browser (the recovery kit, a person's welcome page or sheet): opened here, in a
    // window opened in the click, to print or send.
    RecoveryKit: () => opened('RecoveryKit', []),
    OpenWelcome: (...args) => opened('OpenWelcome', args),
    OpenSheet: (...args) => opened('OpenSheet', args),
  };
  function opened(method, args) {
    const w = window.open('', '_blank');
    return call(method, args).then((page) => {
      if (w) { w.document.open(); w.document.write(page); w.document.close(); }
    }, (e) => { if (w) w.close(); throw e; });
  }
  window.go = { main: { App: new Proxy({}, {
    get: (_, method) => local[method] || ((...args) => call(method, args)),
  }) } };

  function forget() {
    token = '';
    member(false);
    try { localStorage.removeItem(KEY); localStorage.removeItem(LAST); } catch (e) { /* nothing kept */ }
    lockIs('');
    document.getElementById('lockBox')?.remove();
    // A member's private Finances kept for offline: sealed, but this phone's no more (finances/privacy.ts).
    try { indexedDB.deleteDatabase('homelab-private'); } catch (e) { /* none kept */ }
    // Nor its alerts: the homelab has dropped it, and the browser stops taking them.
    navigator.serviceWorker?.getRegistration().then((r) => r?.pushManager?.getSubscription()).then((s) => s?.unsubscribe()).catch(() => {});
    navigator.clearAppBadge?.().catch(() => {});
    pairForm('This phone is not paired, or it was removed on the Mac.');
  }

  // The pairing form: the code from `homelab phone pair` (or the QR code),
  // filled in from the link's #pair=CODE.
  function pairForm(note) {
    document.documentElement.classList.add('unpaired');
    let box = document.getElementById('pairBox');
    if (!box) {
      box = document.createElement('div');
      box.id = 'pairBox';
      box.className = 'pairbox';
      box.innerHTML = '<div class="card"><h1>' + (kiosk ? 'Pair this screen' : 'Pair this phone') + '</h1>'
        + '<p class="lead">On the computer, run <code>./homelab phone pair</code> (or open Homelab Wizard › Settings › Devices), then enter the code it shows.</p>'
        + '<label class="field">Code <input id="pairCode" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false"></label>'
        + '<label class="field">Name for this phone <input id="pairName" placeholder="Anna’s iPhone"></label>'
        + '<button id="pairBtn" class="primary">Pair</button><p id="pairNote" class="muted"></p></div>';
      document.body.append(box);
      document.getElementById('pairBtn').onclick = pair;
    }
    const m = /(?:^|[#&])pair=([A-Za-z0-9]+)/.exec(location.hash);
    if (m) document.getElementById('pairCode').value = m[1];
    document.getElementById('pairNote').textContent = note || '';
  }

  async function pair() {
    const btn = document.getElementById('pairBtn');
    const note = document.getElementById('pairNote');
    btn.disabled = true;
    note.textContent = 'Pairing…';
    try {
      const r = await fetch('api/pair', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code: document.getElementById('pairCode').value, name: document.getElementById('pairName').value, kiosk }),
      });
      const body = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(body.error || r.statusText);
      try { localStorage.setItem(KEY, body.token); } catch (e) { /* kept for this visit only */ }
      history.replaceState(null, '', location.pathname);
      location.reload();
    } catch (e) {
      note.textContent = String(e.message || e);
      btn.disabled = false;
    }
  }

  // Who this phone is: whether it may make changes (start, stop, back up),
  // and whether it sees Finances (the screen itself says if it may change them).
  // The answer is window.phoneMe too: a member's private Finances need whose phone it is.
  let told;
  window.phoneMe = new Promise((r) => { told = r; });
  async function me() {
    const r = await fetch('api/me', { headers: headers() });
    if (r.status === 401) return forget();
    const d = await r.json().catch(() => ({}));
    if (r.ok && (d.lock || '') !== lockId) lockIs(d.lock || '');
    if (r.ok) member(!!d.person);
    told(d);
    document.documentElement.classList.toggle('can-change', !!d.canChange);
    document.documentElement.classList.toggle('finances', !kiosk && (d.finances === 'view' || d.finances === 'edit'));
    // The money card on Status: a phone allowed only it, or a wall screen allowed it or more.
    document.documentElement.classList.toggle('wallcard', d.finances === 'card' || (kiosk && (d.finances === 'view' || d.finances === 'edit')));
    const foot = document.getElementById('foot');
    if (foot && d.name) foot.dataset.phone = d.name;
  }

  // Finances read forward on this phone (cmd/financewasm), for a household
  // member's private Finances, which the computer can't open: the Go runner
  // and finance.wasm, loaded the first time they're wanted. finances/privacy.ts calls it.
  let projection = null;
  window.phoneProjection = () => (projection ??= new Promise((ok, no) => {
    if (window.homelabFinance || window.Go) return ok();
    const s = document.createElement('script');
    s.src = 'wasm_exec.js';
    s.onload = ok;
    s.onerror = () => no(new Error('no wasm_exec.js'));
    document.head.append(s);
  }).then(async () => {
    if (window.homelabFinance) return;
    const g = new window.Go();
    const r = await WebAssembly.instantiateStreaming(fetch('finance.wasm'), g.importObject);
    g.run(r.instance); // sets window.homelabFinance, then waits for its calls
  }).catch((e) => { projection = null; throw e; }));

  // Status follows the computer's engine (api/events), as on the computer:
  // each change comes as status:changed. fetch reads the stream, since it
  // can send the token; it starts again a few seconds after it ends.
  async function follow() {
    for (;;) {
      try {
        const r = await fetch('api/events', { headers: headers() });
        if (r.status === 401) return forget();
        if (r.status === 423) { await ask('locked').catch(() => {}); continue; }
        if (r.status === 404) return; // a computer from before the stream
        if (r.ok && r.body) {
          const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
          let buf = '';
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buf += value;
            for (let i; (i = buf.indexOf('\n\n')) >= 0;) {
              const data = buf.slice(0, i).split('\n').find((l) => l.startsWith('data: '));
              buf = buf.slice(i + 2);
              // A page the computer sent this phone (Send to my phone) comes as phone:open, every other change as status:changed.
              if (data) { try { const c = JSON.parse(data.slice(6)); if (c.open) emit('phone:open', c.open); else emit('status:changed', c); } catch (e) { /* not a change */ } }
            }
          }
        }
      } catch (e) { /* the computer is away: try again */ }
      await new Promise((r) => setTimeout(r, 5000));
    }
  }

  // A screen on the wall stays on while the page shows, where the browser
  // can (it lets go when the page is hidden, so ask again on return).
  async function stayAwake() {
    try { if (navigator.wakeLock && document.visibilityState === 'visible') await navigator.wakeLock.request('screen'); } catch (e) { /* not offered here */ }
  }

  // The time, large in the corner, so a wall screen is also a clock and
  // shows at a glance that it is live.
  function clock() {
    const el = document.createElement('div');
    el.id = 'kioskClock';
    el.setAttribute('aria-hidden', 'true');
    document.body.append(el);
    const tick = () => { el.textContent = new Date().toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }); };
    tick();
    setInterval(tick, 10000);
  }

  // The page itself, for when the computer can't be reached (sw.js). A
  // service worker needs HTTPS, so a phone on the computer's plain address
  // at home has none, and needs none there.
  if (navigator.serviceWorker && window.isSecureContext) navigator.serviceWorker.register('sw.js').catch(() => {});

  window.addEventListener('DOMContentLoaded', () => {
    if (!token) return pairForm(kiosk ? 'Pair this screen as you would a phone; it then shows Status only.' : '');
    if (lockId) ask('locked').catch(() => {});
    me().catch(() => told({})); // away: not known, so Finances answer as the computer does
    follow();
    if (kiosk) {
      clock();
      stayAwake();
      document.addEventListener('visibilitychange', stayAwake);
    }
  });
})();
