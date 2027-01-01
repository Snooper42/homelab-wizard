// Settings' smokes: People and Devices: adding a person, pairing phones and wall screens, what each may do.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { readFileSync } from 'node:fs';
import { hoursAgo } from '../fixtures/base.mjs';
import { status } from '../fixtures/home.mjs';
import { findApp, phoneSettings, settingsPage, webSettingsPage } from '../fixtures/steps.mjs';

// Opens the page again in a browser with (or without) notifications of its own, on Settings › Alerts unless at says where:
// file:// has no service worker, so the browser's part is a stand-in (window.__PUSH), the page's its own.
async function withPush(page, o) {
  await page.addInitScript((o) => {
    const P = window.__PUSH = { asked: 0, sub: null, tell: () => {} };
    const make = () => ({ endpoint: 'https://web.push.apple.com/one', toJSON: () => ({ keys: { p256dh: 'p', auth: 'a' } }), unsubscribe: async () => { P.sub = null; return true; } });
    if (o.granted) P.sub = make();
    const put = (at, name, value) => Object.defineProperty(at, name, { configurable: true, value });
    if (o.ipad) { put(navigator, 'platform', 'MacIntel'); put(navigator, 'maxTouchPoints', 5); put(navigator, 'userAgent', 'Mozilla/5.0 (Macintosh) AppleWebKit Safari'); }
    if (o.none) { delete window.PushManager; return; }
    put(window, 'PushManager', class {});
    put(window, 'Notification', { permission: o.denied ? 'denied' : o.granted ? 'granted' : 'default', requestPermission: async () => { P.asked++; window.Notification.permission = 'granted'; return 'granted'; } });
    const reg = { pushManager: { getSubscription: async () => P.sub, subscribe: async (x) => { if (x.applicationServerKey.length !== 65) throw new Error('a key of ' + x.applicationServerKey.length); P.sub = make(); return P.sub; } } };
    put(navigator, 'serviceWorker', { ready: Promise.resolve(reg), getRegistration: async () => reg, register: async () => reg, addEventListener: (n, f) => { P.tell = f; } });
    if (o.was) localStorage.setItem('homelab.companion.push', o.was);
    window.__MOCK.pushFails = o.fails;
  }, o);
  if (o.at) await page.evaluate((h) => history.replaceState(null, '', h), o.at);
  await page.reload();
  if (o.at) return;
  await page.setViewportSize({ width: 1180, height: 820 });
  await settingsPage(page, 'Alerts');
}

const withPocket = { ...status, apps: [...status.apps, { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] };
const openPerson = async (page, name) => {
  await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
  await page.click(`#household .boxrow:has-text("${name}")`, { timeout: 5000 });
  await page.waitForSelector('#personSheet', { timeout: 3000 });
};

export const settingsPeopleSmokes = [
  // The owner, Dec 3: Settings › Phones lists a MacBook, an iPhone, a PC and a wall screen: it is Devices. Its words
  // with it; Pair a phone and Pair a wall screen stay. No Phones page is left.
  ...[undefined, ['companion', 'can-change']].map((phone) => ({ name: `Settings › Devices, not Phones${phone ? ', on the web page' : ''}`, screen: 'settings', phone, run: async (page) => {
    await page.waitForSelector('#settings.active', { timeout: 8000 });
    await page.click('#settingsNav .pagebtn[data-page="Devices"]:visible, #settingsPick .boxrow[data-page="Devices"]', { timeout: 5000 });
    await page.locator('#phonesCard h2:has-text("Paired")').first().waitFor({ timeout: 5000 });
    for (const b of ['#pairPhone:text-is("Pair a phone")', '#pairWall:text-is("Pair a wall screen")']) if (!(await page.locator(b).count())) throw new Error('missing ' + b);
    if (await page.locator('#settingsNav .pagebtn[data-page="Phones"], #settingsPick [data-page="Phones"]').count()) throw new Error('a Phones page is still listed');
    if (/\bPhones\b/.test(await page.textContent('#settingsNav').catch(() => '') || '')) throw new Error('the list still says Phones');
    if (/\bPhones\b/.test(await page.textContent('#phonesCard'))) throw new Error('the card still says Phones: ' + await page.textContent('#phonesCard'));
    await page.click('nav button[data-screen="status"]');
    await page.click('nav button[data-screen="settings"]');
    // General repeats no other page (the owner, Dec 19): Devices are on their own page only.
    if (phone) await phoneSettings(page, 'General');
    else await page.click('#settingsNav .pagebtn[data-page="General"]', { timeout: 5000 });
    await page.locator('#genBasics').waitFor({ timeout: 5000 });
    if (await page.locator('#genPhones').count()) throw new Error('General repeats Devices');
  } })),
  // The owner, Dec 23 ("Real notifications"): on the web page, Settings › Alerts turns the homelab's alerts on for this
  // very device: asked once from the tap, off again, why not where a browser can't, and what went wrong.
  { name: 'The web page: Settings › Alerts turns them on and off for this device', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await withPush(page, {});
    const sw = page.locator('#ownCard .switch').first();
    await sw.waitFor({ timeout: 5000 });
    if ((await page.textContent('#ownCard .boxhead')) !== 'On this browser') throw new Error('it is named ' + await page.textContent('#ownCard .boxhead'));
    await page.waitForSelector('#alertKinds', { timeout: 5000 }); // the choices are read on their own, and can come after
    // First on the page, and the computer's own notifications are said to be the computer's.
    const heads = await page.$$eval('#settings .boxhead', (hs) => hs.filter((h) => h.checkVisibility()).map((h) => h.textContent));
    if (heads.slice(0, 2).join() !== 'On this browser,What to tell you' || !heads.some((h) => /^On this (Mac|PC|machine)$/.test(h))) throw new Error('the headings: ' + heads.join(', '));
    await page.waitForFunction(() => !document.querySelector('#ownCard .switch').disabled);
    if (await sw.isChecked()) throw new Error('on before it was asked for');
    if (await page.evaluate(() => window.__PUSH.asked)) throw new Error('the browser was asked before a tap');
    await sw.click();
    await page.waitForFunction(() => { const b = document.querySelector('#ownCard .switch'); return b.checked && !b.disabled; }, null, { timeout: 5000 });
    const sent = await page.evaluate(() => window.__MOCK.pushed);
    if (JSON.stringify(sent) !== '[{"endpoint":"https://web.push.apple.com/one","quiet":false}]') throw new Error('the homelab was sent ' + JSON.stringify(sent));
    // On, what this device hears is its own to choose, and a test comes here.
    await page.click('#ownCard [aria-label^="Show details on"]');
    await page.click('#ownCard .alertmore > .boxrow');
    await page.click('#ownCard [aria-label^="Weekly summary on"]');
    const mine = await page.evaluate(() => JSON.stringify(window.__MOCK.alertSets));
    if (mine !== '[{"mine":{"muted":[],"private":true}},{"mine":{"muted":["weekly"],"private":true}}]' && mine !== '[{"mine":{"private":true}},{"mine":{"muted":["weekly"],"private":true}}]') throw new Error('this device sent ' + mine);
    await page.click('#ownCard .alerttest button');
    await page.waitForSelector('#ownCard .alerttest [role=status]:text-is("Sent")', { timeout: 3000 });
    // The browser gave it another address since: sent on quietly as the page opens.
    await page.evaluate(() => { localStorage.setItem('homelab.companion.push', 'https://web.push.apple.com/before'); });
    await sw.click();
    await page.waitForFunction(() => { const b = document.querySelector('#ownCard .switch'); return !b.checked && !b.disabled; }, null, { timeout: 5000 });
    if (await page.evaluate(() => window.__PUSH.sub || localStorage.getItem('homelab.companion.push'))) throw new Error('turned off, the browser still takes them');
    // Off the Alerts page, it's gone.
    await settingsPage(page, 'General');
    if (await page.locator('#ownCard .switch').count()) throw new Error('it shows on General too');
  } },
  // The owner, Dec 23 ("Lock with Face ID"): on Settings › Devices, for this very device.
  { name: 'The web page: Settings › Devices locks this device, off again, and why not', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.evaluate(() => { let on = false; window.__say = ''; window.__fails = ''; window.phoneLock = { on: () => on, sure: () => !window.__older, problem: async () => window.__say, turnOn: async () => { if (window.__fails) throw new Error(window.__fails); on = true; }, turnOff: async () => { on = false; } }; });
    await settingsPage(page, 'Devices');
    const sw = page.locator('#ownCard .switch'), settled = (want) => page.waitForFunction((w) => { const b = document.querySelector('#ownCard .switch'); return b && b.checked === w && !b.disabled; }, want, { timeout: 5000 });
    await settled(false);
    if (!(await page.textContent('#ownCard .boxname')).startsWith('Lock this page')) throw new Error('it is named ' + await page.textContent('#ownCard .boxname'));
    const top = await page.evaluate(() => document.querySelector('#ownCard').getBoundingClientRect().top < document.querySelector('#phonesCard').getBoundingClientRect().top);
    if (!top) throw new Error('it comes after the other devices');
    await sw.click(); await settled(true);
    if (await page.locator('#ownCard .boxsub').count()) throw new Error('a lock just made has something to say');
    // One made before its maker was looked at (a password app may keep it) asks to be made again; off, it says nothing.
    await page.evaluate(() => { window.__older = true; });
    await settingsPage(page, 'General'); await settingsPage(page, 'Devices');
    await page.locator('#ownCard .boxsub:text-is("Turn off and on again")').waitFor({ timeout: 5000 });
    if (process.env.SMOKE_SHOTS) await page.locator('#ownCard').screenshot({ path: `${process.env.SMOKE_SHOTS}/lock-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}-older.png` });
    await sw.click(); await settled(false);
    if (await page.locator('#ownCard .boxsub:text-is("Turn off and on again")').count()) throw new Error('off, it still asks to be turned off');
    await page.evaluate(() => { window.__older = false; });
    await page.evaluate(() => { window.__fails = 'the homelab did not take it'; });
    await sw.click();
    await page.locator('#ownCard .boxsub .bad:has-text("did not take it")').waitFor({ timeout: 5000 });
    await settled(false);
    // Its passkey wasn't saved (a password app that couldn't, or cancelled): said, where the switch just went back before.
    await page.evaluate(() => { window.phoneLock.turnOn = async () => { throw new DOMException('not allowed', 'NotAllowedError'); }; });
    await sw.click();
    await page.locator('#ownCard .boxsub .bad:text-is("Not saved")').waitFor({ timeout: 5000 });
    await settled(false);
    // On an iPad the pop-up offers other apps: which one to pick is said, in one line of the row.
    await page.evaluate(() => Object.defineProperty(navigator, 'userAgent', { get: () => 'iPhone', configurable: true }));
    await sw.click();
    const say = page.locator('#ownCard .boxsub .bad:text-is("Not saved. Pick Passwords in the pop-up.")');
    await say.waitFor({ timeout: 5000 });
    if ((await say.boundingBox()).height > 24) throw new Error('it wraps');
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/lock-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}-not-saved.png` });
    await settled(false);
    await page.evaluate(() => { delete navigator.userAgent; });
    // A browser that can't: a few words, and a switch that waits.
    await page.evaluate(() => { window.__say = 'Not in this browser'; });
    await settingsPage(page, 'General');
    if (await page.locator('#ownCard .switch').count()) throw new Error('it shows on General too');
    await settingsPage(page, 'Devices');
    await page.locator('#ownCard .boxsub:has-text("Not in this browser")').waitFor({ timeout: 5000 });
    if (await sw.isEnabled()) throw new Error('a switch that can do nothing');
  } },
  { name: 'The computer has no lock of its own on Settings › Devices', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Devices');
    await page.locator('#phonesCard h2').first().waitFor({ timeout: 5000 });
    if (await page.locator('#ownCard .switch').count()) throw new Error('the app offers the web page\'s lock');
  } },
  // The page's own script with a stand-in homelab, and the browser's stand-in Face ID (internal/companion/lock_test.go
  // has the homelab's side): nothing shows while locked, a change asks again, and a minute away locks it.
  { name: "The web page's lock: covered until Face ID, asked again before a change and after a minute away", screen: 'settings', run: async (page) => {
    const scheme = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
    const ctx = page.context(), p = await ctx.newPage(), at = 'https://homelab.example.test';
    const dist = (f) => readFileSync(new URL('../../../web/dist/' + f, import.meta.url));
    let id = '', unlock = '', again = false, wrong = '';
    const calls = [];
    const json = (r, status, v) => r.fulfill({ status, contentType: 'application/json', body: JSON.stringify(v) });
    await p.route(at + '/**', async (r) => {
      const q = r.request(), path = new URL(q.url()).pathname, head = q.headers()['x-homelab-unlock'] || '';
      if (path === '/') return r.fulfill({ contentType: 'text/html', body: '<!doctype html><html class="companion"><meta charset="utf-8"><link rel="stylesheet" href="style.css"><body><nav>Private</nav><script src="companion.js"></script></body></html>' });
      if (path === '/api/me') return json(r, 200, { id: 'p1', name: 'iPad', canChange: true, lock: id || undefined });
      if (path === '/api/events') return json(r, 404, {});
      if (path === '/api/lock') {
        const b = q.postDataJSON();
        calls.push(b.do);
        if (b.do === 'ask') return json(r, 200, { challenge: 'AAECAwQFBgcICQoLDA0ODw' });
        if (b.do === 'close') { unlock = ''; return json(r, 200, {}); }
        if (!b.signature || !b.authData || JSON.parse(Buffer.from(b.clientData, 'base64url')).challenge !== 'AAECAwQFBgcICQoLDA0ODw') return json(r, 403, { error: 'not signed' });
        if (wrong) return json(r, 403, { error: wrong });
        if (b.do === 'on') id = b.lock.credential;
        if (b.do === 'off') { id = ''; return json(r, 200, {}); }
        unlock = 'u' + calls.length;
        again = false;
        return json(r, 200, { unlock });
      }
      if (path.startsWith('/api/call/')) {
        if (id && (!unlock || head !== unlock)) return json(r, 423, { error: 'locked', lock: 'locked' });
        if (path.endsWith('/AppAction') && again) return json(r, 423, { error: 'locked', lock: 'again' });
        return json(r, 200, { result: path.slice(10) });
      }
      try { return await r.fulfill({ contentType: path.endsWith('.css') ? 'text/css' : path.endsWith('.js') ? 'text/javascript' : 'image/svg+xml', body: dist(path.slice(1)) }); } catch { return r.fulfill({ status: 404 }); }
    });
    await p.addInitScript(() => { delete Navigator.prototype.serviceWorker; }); // its own requests would leave the stand-in
    const cdp = await ctx.newCDPSession(p);
    await cdp.send('WebAuthn.enable');
    const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
    const itIsYou = (v) => cdp.send('WebAuthn.setUserVerified', { authenticatorId, isUserVerified: v });
    const covered = () => p.evaluate(() => getComputedStyle(document.querySelector('nav')).opacity === '0' && !!document.querySelector('#lockBox.locked[open]'));
    const call = (m) => p.evaluate((n) => window.go.main.App[n]().then((v) => v, (e) => e.name), m).catch(() => 'gone'); // gone: the page closed on it
    const ended = () => p.waitForSelector('#lockBox', { state: 'detached', timeout: 5000 });
    await p.goto(at + '/');
    await p.evaluate(() => localStorage.setItem('homelab.companion.token', 't'));
    await p.reload();
    if ((await p.evaluate(() => window.phoneLock.problem())) !== '') throw new Error('it says this browser has none');
    await call('StatusBoard');
    if (!(await p.evaluate(() => localStorage.getItem('homelab.companion.lastStatus')))) throw new Error('the last Status is not kept without a lock');
    await p.evaluate(() => window.phoneLock.turnOn());
    if (!id || !(await p.evaluate(() => window.phoneLock.on()))) throw new Error('it is not on');
    if (await p.evaluate(() => localStorage.getItem('homelab.companion.lastStatus'))) throw new Error('a locked device keeps the last Status');
    if (!(await p.evaluate(() => window.phoneLock.sure()))) throw new Error('a lock just made is said to need making again');
    // Opened anew by someone else: covered, Escape does nothing, and nothing is answered. Then by its owner.
    await itIsYou(false);
    unlock = '';
    await p.reload();
    await p.waitForSelector('#lockBox .lockgo:not([aria-busy])', { timeout: 5000 });
    await p.keyboard.press('Escape');
    if (!(await covered())) throw new Error('the page shows while it is locked');
    // An error or a pop-up that comes up behind the lock, in the browser's own top layer, would be drawn over it.
    const over = await p.evaluate(() => { const e = document.createElement('div'); e.popover = 'manual'; e.textContent = 'Private'; document.querySelector('nav').append(e); e.showPopover(); const seen = getComputedStyle(e).visibility; e.remove(); return seen; });
    if (over !== 'hidden') throw new Error('a pop-up shows over the lock');
    const small = await p.evaluate(() => [...document.querySelectorAll('#lockBox button')].map((b) => b.getBoundingClientRect().height)).then((hs) => hs.some((h) => h < 36));
    if (small) throw new Error('a button too small to tap');
    // The button says what it does, and still does after a refusal (the owner's iPhone, Dec 25: it came back empty).
    const word = () => p.textContent('#lockBox .lockgo');
    if (!/^(Use |Unlock)/.test(await word())) throw new Error('the button reads ' + JSON.stringify(await word()));
    if (process.env.SMOKE_SHOTS) await p.screenshot({ path: `${process.env.SMOKE_SHOTS}/lock-${scheme}-locked.png` });
    // Refused time after time, as with the passkey deleted: the way back in is said, and not before.
    const note = () => p.textContent('#lockBox .locknote');
    if (await note()) throw new Error('the first refusal already says more: ' + (await note()));
    for (let i = 0; i < 2; i++) { await p.click('#lockBox .lockgo'); await p.waitForSelector('#lockBox .lockgo:not([aria-busy])', { timeout: 5000 }); }
    if (!/remove this device in Settings › Devices/.test(await note())) throw new Error('locked for good, and no way back in: ' + (await note()));
    if (process.env.SMOKE_SHOTS) await p.screenshot({ path: `${process.env.SMOKE_SHOTS}/lock-${scheme}-stuck.png` });
    const waits = call('Settings');
    await itIsYou(true);
    await p.click('#lockBox .lockgo');
    await ended();
    if ((await waits) !== 'Settings') throw new Error('what waited was not sent again');
    if (await p.evaluate(() => getComputedStyle(document.querySelector('nav')).opacity !== '1')) throw new Error('still covered');
    // A change: refused by someone else and not made, made by its owner.
    again = true;
    await itIsYou(false);
    const change = call('AppAction');
    await p.waitForSelector('#lockBox.again .lockno', { timeout: 5000 });
    await p.waitForSelector('#lockBox.again .lockgo:not([aria-busy])', { timeout: 5000 });
    const row = await p.evaluate(() => [...document.querySelectorAll('#lockBox button')].map((b) => { const c = b.getBoundingClientRect(); const r = document.createRange(); r.selectNodeContents(b); const t = r.getBoundingClientRect(); if (Math.abs(t.left + t.right - c.left - c.right) > 2) throw new Error(b.textContent + ' is off its button\'s middle'); return [c.top, c.height, getComputedStyle(b).borderRadius].join(); }));
    if (row[0] !== row[1]) throw new Error('its two buttons differ: ' + row.join(' | '));
    if (process.env.SMOKE_SHOTS) await p.screenshot({ path: `${process.env.SMOKE_SHOTS}/lock-${scheme}-again.png` });
    await p.click('#lockBox .lockno');
    if ((await change) !== 'Away' || !again) throw new Error('cancelled, the change was made');
    await itIsYou(true);
    if ((await call('AppAction')) !== 'AppAction') throw new Error('the change was not made');
    // Half a minute away keeps it open; a minute locks it, and tells the homelab.
    const away = (ms) => p.evaluate((t) => { const now = Date.now(); Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => window.__seen || 'visible' }); window.__seen = 'hidden'; document.dispatchEvent(new Event('visibilitychange')); Date.now = () => now + t; window.__seen = 'visible'; document.dispatchEvent(new Event('visibilitychange')); }, ms);
    await itIsYou(false);
    await away(30000);
    if (await p.locator('#lockBox').count()) throw new Error('locked after half a minute');
    await away(61000);
    await p.waitForSelector('#lockBox.locked[open]', { timeout: 5000 });
    await p.waitForSelector('#lockBox .lockgo:not([aria-busy])', { timeout: 5000 });
    if (!calls.includes('close') || !(await covered())) throw new Error('left for a minute, it is open: ' + calls);
    await itIsYou(true);
    await p.click('#lockBox .lockgo');
    await ended();
    // An answer that is no good ends the small box with why: "try again" went round and round (Dec 25).
    wrong = 'That passkey isn\'t this device\'s';
    const said = await p.evaluate(() => window.phoneLock.turnOff().then(() => 'off', (e) => e.message));
    if (said !== wrong || (await p.locator('#lockBox').count())) throw new Error('a wrong passkey: ' + said + ', and the box is ' + (await p.locator('#lockBox').count() ? 'still up' : 'gone'));
    wrong = '';
    await p.evaluate(() => window.phoneLock.turnOff());
    if (id || (await p.evaluate(() => window.phoneLock.on() || localStorage.getItem('homelab.companion.lock')))) throw new Error('it is still on');
    // A password app that keeps the passkey can open the page with no Face ID: it is never the lock, and is named. On an
    // iPhone neither is one nobody knows; Apple's own is.
    const madeBy = (maker) => p.evaluate((hex) => {
      const P = AuthenticatorAttestationResponse.prototype;
      window.__data ||= P.getAuthenticatorData;
      P.getAuthenticatorData = function () { const d = new Uint8Array(window.__data.call(this).slice(0)); d.set(hex.match(/../g).map((b) => parseInt(b, 16)), 37); return d.buffer; };
      return window.phoneLock.turnOn().then(() => 'on', (e) => e.message);
    }, maker);
    const proton = await madeBy('50726f746f6e5061737350726f746f6e');
    if (!/^Proton Pass took it\./.test(proton) || id || (await p.evaluate(() => window.phoneLock.on()))) throw new Error('a lock Proton Pass keeps: ' + proton);
    await p.addInitScript(() => { if (sessionStorage.getItem('iPhone')) Object.defineProperty(Navigator.prototype, 'userAgent', { get: () => 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)' }); });
    await p.evaluate(() => sessionStorage.setItem('iPhone', '1'));
    await p.reload();
    const unknown = await madeBy('11'.repeat(16));
    if (unknown !== 'Another app took it. Pick Passwords in the pop-up.' || id) throw new Error('an unknown app on an iPhone: ' + unknown);
    await p.reload();
    const apple = await madeBy('fbfc3007154e4ecc8c0b6e020557d7bd');
    if (apple !== 'on' || !id) throw new Error("Apple's own on an iPhone: " + apple);
    // One made before that was looked at says so in Settings.
    await p.evaluate(() => localStorage.removeItem('homelab.companion.lockSure'));
    if (await p.evaluate(() => window.phoneLock.sure())) throw new Error('an older lock is taken for a checked one');
    // While Face ID's pop-up is up the button keeps its words (the owner's iPhone, Dec 29: it was empty).
    unlock = '';
    await p.evaluate(() => sessionStorage.setItem('waits', '1'));
    await p.addInitScript(() => { if (sessionStorage.getItem('waits')) CredentialsContainer.prototype.get = function get() { return new Promise(() => {}); }; });
    await p.reload();
    await p.waitForSelector('#lockBox .lockgo[aria-busy]', { timeout: 5000 });
    if ((await word()) !== 'Use Face ID') throw new Error('waiting, the button reads ' + JSON.stringify(await word()));
    if (process.env.SMOKE_SHOTS) await p.screenshot({ path: `${process.env.SMOKE_SHOTS}/lock-${scheme}-waiting.png` });
    await p.evaluate(() => { document.getElementById('lockBox').remove(); });
    id = '';
    await p.evaluate(() => { localStorage.removeItem('homelab.companion.lock'); sessionStorage.clear(); });
    // A password manager's add-on that answers in the browser's place: the device's own is asked all the same, to turn
    // the lock on, to open the page, and to turn it off.
    await p.addInitScript(() => { if (window !== top) return; window.__addOn = 0; for (const k of ['get', 'create']) navigator.credentials[k] = async () => { window.__addOn++; throw new Error('the add-on answered'); }; });
    await p.reload();
    await p.evaluate(() => window.phoneLock.turnOn());
    if (!id) throw new Error('with an add-on, the lock is not on');
    unlock = '';
    await p.reload();
    await p.waitForFunction(() => !document.querySelector('#lockBox') && !document.documentElement.classList.contains('locked'), null, { timeout: 5000 });
    await p.evaluate(() => window.phoneLock.turnOff());
    if (id || await p.evaluate(() => window.__addOn || document.querySelectorAll('iframe').length || localStorage.getItem('homelab.companion.lockOwn'))) throw new Error('the add-on was asked, or something was left behind');
    await p.close();
  } },
  { name: "The web page: a first alert that doesn't get through leaves the switch off and says why", screen: 'settings', phone: ['companion'], run: async (page) => {
    await withPush(page, { fails: "the first one didn't get through: web.push.apple.com refused it (403)" });
    await page.waitForFunction(() => { const b = document.querySelector('#ownCard .switch'); return b && !b.disabled; }, null, { timeout: 5000 });
    await page.click('#ownCard .switch');
    await page.locator('#ownCard .boxsub .bad:has-text("403")').waitFor({ timeout: 5000 });
    if (await page.locator('#ownCard .switch').isChecked()) throw new Error('on, though it did not get through');
  } },
  ...[['none', 'Add to the Home Screen first'], ['denied', 'Turned off for this page']].map(([how, say]) => ({ name: `The web page on an iPad: alerts that can't be turned on say “${say}”`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await withPush(page, { [how]: true, ipad: true });
    await page.locator(`#ownCard .boxsub:text-is("${say}")`).waitFor({ timeout: 5000 });
    if ((await page.textContent('#ownCard .boxhead')) !== 'On this iPad') throw new Error('it is named ' + await page.textContent('#ownCard .boxhead'));
    if (await page.locator('#ownCard .switch:not([disabled])').count()) throw new Error('its switch can be turned');
  } })),
  { name: "The Mac app's Settings › Alerts has no switch for this device", screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Alerts');
    await page.waitForSelector('#alertHistoryCard:not(.offpage)', { timeout: 5000 });
    if (await page.locator('#ownCard > *').count()) throw new Error('the web page’s switch shows in the app');
  } },
  // A tap on one opens its page: in the window that's open (from the service worker), or the address a new one opens at.
  { name: 'The web page: an alert tapped opens its page', screen: 'status', phone: ['companion', 'can-change'], run: async (page) => {
    // The rest of the page comes after it, as on a phone away from home: it stays on what was tapped, never on Home.
    await page.addInitScript(() => { addEventListener('DOMContentLoaded', () => { const app = window.go.main.App, was = app.Screen; app.Screen = async () => { await new Promise((r) => { setTimeout(r, 700); }); setTimeout(() => { window.__OPENED = true; }, 100); return was(); }; }); });
    await withPush(page, { granted: true, was: 'https://web.push.apple.com/before', at: '#open=' + encodeURIComponent('homelab://app/vikunja') });
    await page.waitForSelector('#app.active h1:has-text("Vikunja")', { timeout: 8000 });
    if (await page.evaluate(() => location.hash)) throw new Error('the address keeps the link');
    await page.waitForFunction(() => window.__OPENED, null, { timeout: 8000 });
    if (!(await page.isVisible('#app.active h1:has-text("Vikunja")'))) throw new Error('left what was tapped once the page was read: ' + await page.evaluate(() => document.querySelector('.screen.active').id));
    // This browser changed its address on its own: sent on, with no first alert again.
    await page.waitForFunction(() => window.__MOCK.pushed?.length, null, { timeout: 5000 });
    const sent = await page.evaluate(() => window.__MOCK.pushed);
    if (JSON.stringify(sent) !== '[{"endpoint":"https://web.push.apple.com/one","quiet":true}]') throw new Error('sent on: ' + JSON.stringify(sent));
    await page.evaluate(() => { for (const open of ['homelab://nowhere', 'https://example.test/', 'homelab://backups']) window.__PUSH.tell({ data: { open } }); });
    await page.waitForSelector('#backups.active', { timeout: 5000 });
    await page.evaluate(() => window.__PUSH.tell({ data: { open: 'homelab://library' } })); // Ready to watch
    await page.waitForSelector('#tidy.active', { timeout: 5000 });
  } },
  { name: 'The web page’s service worker shows an alert, counts it on the icon, and a tap opens it', screen: 'status', phone: ['companion'], run: async (page) => {
    const got = await page.evaluate(async (code) => {
      const on = {}, log = [], wait = [];
      let windows = [];
      const self = { addEventListener: (n, f) => { on[n] = f; }, skipWaiting() {}, location: { origin: 'https://example.test' }, navigator: { setAppBadge: async (n) => { log.push(`badge ${n}`); } },
        clients: { claim() {}, matchAll: async () => windows, openWindow: async (u) => { log.push('open ' + u); } },
        registration: { showNotification: async (t, o) => { log.push(`show ${t} | ${o.body} | ${o.silent} | ${o.data.link}`); }, getNotifications: async () => [1, 2] } };
      new Function('self', code)(self);
      const run = async (n, e) => { on[n]({ ...e, waitUntil: (p) => wait.push(p) }); await Promise.all(wait); };
      await run('push', { data: { json: () => ({ title: 'Immich is down', body: 'Since 10:02', link: 'homelab://app/immich', silent: true }) } });
      await run('push', { data: null });
      const tapped = { notification: { close: () => log.push('closed'), data: { link: 'homelab://app/immich' } } };
      await run('notificationclick', tapped);
      windows = [{ postMessage: (m) => log.push('told ' + m.open), focus: async () => log.push('front') }];
      await run('notificationclick', tapped);
      return log;
    }, readFileSync(new URL('../../../web/dist/sw.js', import.meta.url), 'utf8'));
    const want = ['show Immich is down | Since 10:02 | true | homelab://app/immich', 'badge 2', 'show Homelab Wizard |  | false | ', 'badge 2', 'closed', 'open ./#open=homelab%3A%2F%2Fapp%2Fimmich', 'closed', 'told homelab://app/immich', 'front'];
    if (JSON.stringify(got) !== JSON.stringify(want)) throw new Error(JSON.stringify(got));
  } },
  { name: 'The web page has Settings › People and Phones, and pairs a phone', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.waitForSelector('#peopleCard:not([hidden])', { timeout: 5000 });
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.click('#pairPhone', { timeout: 5000 });
    await page.waitForSelector('#pairing img', { timeout: 5000 });
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } },
  // The web page's Settings as the app's (the owner, Dec 3: "it's all pretty rough all around", on an iPad, an iPhone
  // and a browser): on an iPad or a browser, the list in the sidebar with its coloured squares and the search at its
  // top, the page's name in the bar, General first; on an iPhone, the pop-up of pages over General. Not on any: the
  // app's own Updates (the Mac app updates itself), Change… the homelab folder, or the jobs the Mac runs.
  ...[[820, 1180], [1180, 820], [1280, 800], [390, 844]].map(([w, h]) => ({ name: `The web page's Settings is the app's, at ${w}×${h}`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.waitForTimeout(400);
    const wide = w > 700;
    const seen = await page.evaluate(() => ({
      inSide: !!document.querySelector('#settingsSide #settingsNav') && document.querySelector('#settingsSide').checkVisibility(),
      squares: [...document.querySelectorAll('#settingsNav .sq')].filter((e) => e.checkVisibility()).length,
      searchInSide: !!document.querySelector('#settingsSide > #settingsSearch'),
      picker: !!document.querySelector('#settingsPick select')?.checkVisibility(),
      list: [...document.querySelectorAll('#settingsPick .boxrow .sq')].filter((e) => e.checkVisibility()).length,
      title: document.querySelector('#settingsTitle').textContent,
      marked: document.querySelector('#settingsNav .pagebtn.active')?.dataset.page || '',
      bar: document.getElementById('shellNav')?.childElementCount || 0,
      general: !!document.querySelector('#generalCard .genboard')?.checkVisibility(),
    }));
    const want = wide ? { inSide: true, searchInSide: true, picker: false } : { inSide: false, searchInSide: false, picker: false };
    for (const [k, v] of Object.entries(want)) if (seen[k] !== v) throw new Error(`${k} is ${seen[k]}, not ${v}: ${JSON.stringify(seen)}`);
    if (wide && seen.squares < 5) throw new Error(`the list's coloured squares: ${seen.squares} shown`);
    if (!wide && (seen.list < 8 || seen.title !== 'Settings' || seen.general)) throw new Error('an iPhone does not open on the list of pages: ' + JSON.stringify(seen));
    if (wide && !seen.general) throw new Error('Settings does not open on General: ' + JSON.stringify(seen));
    // The page's name: marked in the sidebar's list on an iPad or a browser, an iPhone's own list; no bar
    // over it either way (the owner, Dec 18: a page of the sidebar has none).
    if (wide && seen.marked !== 'General') throw new Error(`the page's name is not General: ${JSON.stringify(seen)}`);
    if (seen.bar) throw new Error('a bar over Settings: ' + JSON.stringify(seen));
    if (!wide) await phoneSettings(page, 'General');
    // General: the time zone, and none of the computer's own (Start at login, Appearance) nor another page's.
    if (!(await page.locator('#genBasics #genTimeZone').count())) throw new Error('General lacks the time zone');
    if (await page.locator('#genPeople, #genPhones, #genCare').count()) throw new Error('General repeats People, Devices or Automatic care');
    if (await page.locator('#generalCard :text-is("Appearance"), #generalCard #trayAtLogin').count()) throw new Error('General lists Appearance or Start at login, which are the computer window’s own');
    // This Mac's page: what the Mac alone does is not on it.
    if (wide) await settingsPage(page, 'This Mac'); else await phoneSettings(page, 'This Mac');
    await page.waitForSelector('#thisMacCard:not(.offpage) #hostInfo', { timeout: 5000 });
    for (const sel of ['#updatesSettings', '#upgradeBack', '#bgToggle', '#hostInfo :text-is("Change…")', '#uninstallGroup']) {
      if (await page.locator(sel).filter({ visible: true }).count()) throw new Error(`${sel} shows on the web page's This Mac`);
    }
    const blank = await page.$$eval('#hostInfo > *', (l) => l.filter((r) => r.checkVisibility()).map((r) => r.textContent.trim()).filter((t) => /^(Machine|Container runtime|Homelab folder)$/.test(t)));
    if (blank.length) throw new Error('nothing beside ' + blank.join(', '));
    // Its Updates box says the version, never an empty box (the Mac's app updates itself when the page asks).
    if (!/\d+\.\d+/.test(await page.textContent('#thisMacCard .setgroup:has(.boxhead:text-is("Updates")) #versionRows #versionNumber', { timeout: 5000 }))) throw new Error('no version in Updates on the web page');
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } })),
  // Taps on an iPad: its sidebar's rows, the bar's ‹ › and a page's buttons sized for a finger (pointer: coarse), as
  // the phone's already were; a browser with a mouse at the same width keeps the computer's.
  ...[[true, 'an iPad'], [false, 'a browser with a mouse']].map(([touch, who]) => ({ name: `The web page's taps on ${who}`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    if (touch) {
      const cdp = await page.context().newCDPSession(page);
      await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
      await cdp.send('Emulation.setEmitTouchEventsForMouse', { enabled: true, configuration: 'mobile' });
      await page.reload();
      await page.evaluate(() => document.documentElement.classList.add('preview', 'companion', 'can-change'));
      await page.waitForTimeout(600);
    }
    await page.setViewportSize({ width: 820, height: 1180 });
    if ((await page.evaluate(() => matchMedia('(pointer: coarse)').matches)) !== touch) throw new Error('pointer: coarse is not ' + touch);
    await page.waitForSelector('#settingsSide #settingsNav .pagebtn', { timeout: 8000 });
    // A page's buttons: Devices' (General has none now, the owner, Dec 19).
    await page.evaluate(() => document.querySelector('#settingsNav .pagebtn[data-page="Devices"]').click());
    await page.waitForSelector('#phonesCard:not(.offpage) #pairPhone', { timeout: 5000 });
    const h = await page.evaluate(() => ({
      row: document.querySelector('#settingsNav .pagebtn').getBoundingClientRect().height,
      button: Math.min(...[...document.querySelectorAll('#phonesCard button.small')].filter((b) => b.checkVisibility()).map((b) => b.getBoundingClientRect().height)),
    }));
    // The bar's ‹ shows on a page reached from another (the owner, Dec 18): an app's page.
    // Opened by the page's own click: the emulated touch turns the mouse's clicks into taps this harness can't aim.
    await findApp(page, 'Vikunja');
    await page.waitForSelector('#statusPart .cattile:not(.toadd) .catname:text-is("Vikunja")', { timeout: 5000 });
    await page.evaluate(() => document.querySelector('#statusPart .cattile:not(.toadd) .catname').click());
    await page.waitForSelector('#shellNav button.back', { timeout: 5000 });
    h.back = await page.$eval('#shellNav button.back', (b) => b.getBoundingClientRect().height);
    const big = h.row >= 40 && h.back >= 40 && h.button >= 36;
    if (touch !== big) throw new Error(`${who}: ${JSON.stringify(h)}`);
  } })),
  { name: 'The web page on a device that only looks: no People or Phones in Settings', screen: 'settings', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.waitForTimeout(500);
    if (await page.isVisible('#peopleCard') || await page.isVisible('#phonesCard')) throw new Error('People or Phones on a device that only looks');
  } },
  { name: 'Add a person needs Pocket ID', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 }); 
    await page.waitForSelector('#peopleCard .setbox:has-text("One sign-in for everyone") button:text-is("Set up")', { timeout: 5000 });
  } },
  { name: 'Add a person', screen: 'settings', mock: { status: withPocket }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.fill('#personName', 'Anna Smith', { timeout: 5000 });
    // Pocket ID takes nobody without an email: the field is asked for, and nothing is sent without one.
    if ((await page.getAttribute('#personEmail', 'placeholder')) === 'Optional') throw new Error('the email still says Optional');
    for (const typed of ['', 'anna']) {
      await page.fill('#personEmail', typed);
      await page.click('#addPerson');
      await page.waitForFunction(() => document.activeElement?.id === 'personEmail', null, { timeout: 3000 });
      if (await page.evaluate(() => window.__MOCK.personActions?.length)) throw new Error(`asked to add with the email "${typed}"`);
    }
    await page.fill('#personEmail', 'anna@example.com');
    if ((await page.inputValue('#personApps')) !== 'all') throw new Error('All the apps is not the first choice');
    await page.selectOption('#personApps', 'some');
    await page.click('#peopleCard label.check:has-text("Vikunja") input');
    await page.click('#addPerson');
    // Their sheet opens by itself, with how to get them started first; the welcome page only when asked for.
    const sheet = page.locator('#personSheet');
    await sheet.waitFor({ timeout: 5000 });
    const [act] = await page.evaluate(() => window.__MOCK.personActions);
    if (act.join('|') !== 'add|Anna Smith|anna@example.com|vikunja') throw new Error(`asked ${act}`);
    if (await page.evaluate(() => window.__MOCK.opened)) throw new Error('the welcome page opened by itself');
    if ((await sheet.locator('.persontop').innerText()).replace(/\s+/g, ' ').trim() !== 'A Anna Smith Added') throw new Error('its top: ' + await sheet.locator('.persontop').innerText());
    if ((await sheet.locator('.boxhead').first().innerText()) !== 'Get Anna started') throw new Error('getting started is not first');
    await sheet.locator('button:text-is("Show it")').click();
    await page.waitForFunction(() => window.__MOCK.opened === 'anna', null, { timeout: 3000 });
    await sheet.locator('button:text-is("Open")').click();
    await page.waitForFunction(() => window.__MOCK.openedSheet === 'anna', null, { timeout: 3000 });
    // The code for their phone, in place of its row.
    await page.click('#personPair');
    await sheet.locator('.paircode img').waitFor({ timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.pairedPerson)) !== 'anna') throw new Error('the code is not hers');
    if (await page.locator('#personPair, #personOnlyLooks').count()) throw new Error('Show the code stays beside the code, or it warns over https');
    await sheet.locator('button:text-is("Done")').click();
    await page.waitForSelector('#personSheet', { state: 'hidden', timeout: 3000 });
    // Said once, in the sheet: not a note on the page, nor buttons in the row.
    await page.waitForSelector('#household .boxrow:has-text("Anna Smith"):has-text("1 app"):has-text("No phone yet")', { timeout: 3000 });
    if (await page.locator('#personAdded, .addednote, #household button button, #household button:text-is("Welcome page")').count()) throw new Error('the old note or buttons stayed on the page');
  } },
  // A guest: added with the day their access ends, which their row says; changed in their sheet, and taken off again.
  { name: 'Settings › People: a guest’s access ends by itself, on a day you pick', screen: 'settings', mock: { status: withPocket, people: [] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.fill('#personName', 'Sam Lee', { timeout: 5000 });
    await page.fill('#personEmail', 'sam@example.com');
    if ((await page.inputValue('#personEnds')) !== 'never') throw new Error('someone added is a guest by default');
    await page.selectOption('#personEnds', 'day');
    // No day yet: it is asked for, and nobody is added without the end that was wanted.
    await page.click('#addPerson');
    await page.waitForFunction(() => document.activeElement?.id === 'personEndsDay', null, { timeout: 3000 });
    if (await page.evaluate(() => window.__MOCK.personActions?.length)) throw new Error('added with no day picked');
    const day = await page.evaluate(() => { const d = new Date(Date.now() + 9 * 864e5); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
    await page.fill('#personEndsDay', day);
    await page.click('#addPerson');
    const sheet = page.locator('#personSheet');
    await sheet.waitFor({ timeout: 5000 });
    const [act] = await page.evaluate(() => window.__MOCK.personActions);
    if (act.join('|') !== `add|Sam Lee|sam@example.com|until=${day}`) throw new Error(`asked ${act}`);
    const says = await page.evaluate((d) => new Date(d + 'T12:00:00').toLocaleDateString('en-US', { month: 'short', day: 'numeric' }), day);
    if ((await page.locator('#personUntil option').first().innerText()).trim() !== says) throw new Error('its end reads ' + await page.locator('#personUntil option').first().innerText());
    if (await page.locator('#personSave').count()) throw new Error('Save before anything changed');
    await page.selectOption('#personUntil', 'never');
    await page.click('#personSave');
    await page.waitForFunction(() => window.__MOCK.personActions.at(-1).join('|') === 'until|sam||never', null, { timeout: 3000 });
    await page.waitForFunction(() => !document.querySelector('#personSave'), null, { timeout: 3000 });
    await page.selectOption('#personUntil', '7d');
    await page.click('#personSave');
    await page.waitForFunction(() => window.__MOCK.personActions.at(-1).join('|') === 'until|sam||7d', null, { timeout: 3000 });
    await sheet.locator('button:text-is("Done")').click();
    await page.waitForSelector('#household .boxrow:has-text("Sam Lee"):has-text("Every app, until ")', { timeout: 3000 });
  } },
  // Someone's own sheet: which apps, what of your Finances, and Save only once something changed.
  { name: 'Settings › People: their apps, what you share, and a new sign-in, in their sheet', screen: 'settings', mock: { status: withPocket, people: [{ username: 'anna', name: 'Anna Smith', apps: ['vikunja'], shares: ['bills'], lockFinances: true }], phones: [{ id: 'p9', name: 'Anna’s phone', person: 'anna', personName: 'Anna Smith', paired: '2026-11-01T10:00:00Z', lastSeen: '2026-11-13T10:00:00Z' }] }, run: async (page) => {
    await openPerson(page, 'Anna Smith');
    const sheet = page.locator('#personSheet');
    if (await page.locator('#personSave, #personAdded').count()) throw new Error('Save, or Added, before anything changed');
    if (!/Anna’s phone/.test(await sheet.locator('.setgroup').first().innerText())) throw new Error('her phone is not listed');
    if ((await page.locator('#personPair').innerText()) !== 'Add another') throw new Error('not Add another with a phone paired');
    if ((await page.locator('#personFinances').innerText()) !== 'Not set up yet') throw new Error('her Finances: ' + await page.locator('#personFinances').innerText());
    await page.selectOption('#personUses', 'all');
    await page.click('#share-budgets');
    await page.click('#personSave');
    await page.waitForFunction(() => window.__MOCK.personActions?.length === 2, null, { timeout: 3000 });
    const did = await page.evaluate(() => window.__MOCK.personActions.map((a) => [a[0], a[1], (a[3] || []).join('+')].join(' ')));
    if (did.join('|') !== 'apps anna |share anna bills+budgets') throw new Error('asked ' + did.join('|'));
    await page.waitForSelector('#personSave', { state: 'detached', timeout: 3000 });
    await sheet.locator('.boxrow:has-text("New sign-in link") button').click();
    await page.waitForFunction(() => window.__MOCK.opened === 'anna', null, { timeout: 3000 });
    // Remove asks once more, then closes the sheet and takes the row away.
    await page.click('#personRemove');
    if ((await page.evaluate(() => window.__MOCK.personActions.length)) !== 3) throw new Error('Remove did not ask first');
    await page.click('#personRemove');
    await page.waitForSelector('#personSheet', { state: 'hidden', timeout: 3000 });
    await page.waitForSelector('#household', { state: 'detached', timeout: 3000 });
  } },
  // Over plain Wi-Fi their phone gets neither Finances nor the Library: said under the code.
  { name: 'Settings › People: their code over the home Wi-Fi only says what it lacks', screen: 'settings', mock: { status: withPocket, people: [{ username: 'anna', name: 'Anna Smith' }], pairLinks: ['http://192.168.1.10:8099/#pair=K7QX4MRA'] }, run: async (page) => {
    await openPerson(page, 'Anna Smith');
    await page.click('#personPair');
    await page.waitForSelector('#personOnlyLooks', { timeout: 3000 });
  } },
  // Devices says whose a phone is, and gives it to someone or back to you.
  { name: 'Settings › Devices: a phone given to someone, and back', screen: 'settings', mock: { status: withPocket, people: [{ username: 'anna', name: 'Anna Smith' }] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.click('#phonesCard li:has-text("Kitchen iPad") .devicegear', { timeout: 5000 });
    const pick = page.locator('#phonesCard li:has-text("Kitchen iPad") select').first();
    await pick.selectOption({ label: 'Anna’s own' });
    await page.waitForFunction(async () => (await window.go.main.App.Phones()).some((p) => p.name === 'Kitchen iPad' && p.person === 'anna'), null, { timeout: 3000 });
    await pick.selectOption('look');
    await page.waitForFunction(async () => (await window.go.main.App.Phones()).some((p) => p.name === 'Kitchen iPad' && !p.person), null, { timeout: 3000 });
  } },
  // Usability task 7, item 14: at 320px with big text (1.25×, as the tester's picture), a person's row keeps their
  // name in words and its buttons wrap under it, none past the card's right edge.
  { name: 'Settings › People at 320px with big text: names in words, buttons inside the card', screen: 'settings', mock: { status: { ...status, apps: [...status.apps, { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] }, people: [{ username: 'anna', name: 'Anna Smith', email: 'anna.smith@example.com' }] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.waitForSelector('#household .boxrow:has-text("Anna Smith")', { timeout: 5000 });
    await page.setViewportSize({ width: 320, height: 640 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.25'));
    await page.waitForTimeout(200);
    const bad = await page.$eval('#peopleCard', (card) => {
      const edge = card.getBoundingClientRect().right + 1, out = [];
      for (const el of card.querySelectorAll('.boxname, .boxend, button, input, select')) {
        const r = el.getBoundingClientRect();
        if (r.right > edge) out.push(`${el.id || el.className || el.textContent} ${Math.round(r.right - edge)}px past the edge`);
      }
      const name = card.querySelector('#household .boxname');
      const line = parseFloat(getComputedStyle(name).lineHeight) || parseFloat(getComputedStyle(name).fontSize) * 1.3;
      const words = document.createRange(); words.selectNode(name.firstChild);
      if (words.getBoundingClientRect().height > line * 2.2) out.push(`the name on ${Math.round(words.getBoundingClientRect().height / line)} lines`);
      return out;
    });
    if (bad.length) throw new Error(bad.join('; '));
    // This machine's facts (Settings › This Mac): each value wraps between its words, never a letter a line.
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#settingsNav .pagebtn[data-page="This Mac"]', { timeout: 5000 });
    await page.waitForSelector('.hostcard dd', { timeout: 5000 });
    await page.setViewportSize({ width: 320, height: 640 });
    await page.waitForTimeout(200);
    const thin = await page.$$eval('.hostcard dd', (dds) => dds.filter((d) => d.textContent.trim() && d.getBoundingClientRect().width < 64).map((d) => `${d.previousElementSibling?.textContent}: ${Math.round(d.getBoundingClientRect().width)}px`));
    if (thin.length) throw new Error(`values a few letters wide: ${thin.join(', ')}`);
  } },
  // Usability task 7, item 16: People in plain words: no "passkey", no bare "Pocket ID", the films and music
  // password named on its button, and All the apps a choice of its own beside Only these.
  { name: 'Settings › People in plain words', screen: 'settings', mock: { status: withPocket, people: [{ username: 'anna', name: 'Anna Smith' }] }, run: async (page) => {
    await openPerson(page, 'Anna Smith');
    const text = await page.$eval('#peopleCard', (c) => c.innerText);
    if (/passkey|Infuse|Reset password|none ticked|username/i.test(text)) throw new Error(`words: ${text.match(/passkey|Infuse|Reset password|none ticked|username/i)[0]}`);
    if (/Pocket ID/.test(text)) throw new Error('Pocket ID named without saying what it is');
    if (!/New music and films password/.test(text)) throw new Error('the password is not named');
    if (await page.locator('#peopleCard .helptip, #peopleCard [title]').evaluateAll((l) => l.some((e) => /passkey|Pocket ID/i.test(e.title || '')))) throw new Error('jargon on hover');
  } },
  // A member who keeps their Finances locked (private-finances.md 3.3): their sheet says so and when they last saved,
  // and nothing more; Remove's title says the owner can delete them but never open them.
  { name: 'Settings › People: a member’s private Finances, the fact only', screen: 'settings', mock: { status: withPocket, people: [{ username: 'anna', name: 'Anna Smith' }, { username: 'sam', name: 'Sam Smith' }], privateFinances: { anna: '2026-11-13T15:04:00-05:00' } }, run: async (page) => {
    await openPerson(page, 'Anna Smith');
    const row = page.locator('#personSheet .boxrow:has(#personFinances)');
    if ((await page.innerText('#personFinances')) !== 'Locked' || !/Saved Nov 13/.test(await row.innerText())) throw new Error('her Finances: ' + await row.innerText());
    if (!/delete .*never open/.test(await page.getAttribute('#personRemove', 'title'))) throw new Error('Remove doesn’t say their Finances can be deleted but never opened');
    await page.click('#personSheet button:text-is("Done")');
    await openPerson(page, 'Sam Smith');
    if ((await page.innerText('#personFinances')) !== 'Not locked') throw new Error('Sam’s: ' + await page.innerText('#personFinances'));
    if (/delete/.test(await page.getAttribute('#personRemove', 'title'))) throw new Error('Sam’s Remove speaks of locked Finances');
  } },
  // With no https link yet (no domain, no Tailscale), a phone pairs over the
  // home Wi-Fi and can only look, without Finances, whatever was picked:
  // the pairing says so for this phone, where what was picked would not hold.
  ...[[['http://192.168.1.10:8099/#pair=K7QX4MRA'], true, true], [['http://192.168.1.10:8099/#pair=K7QX4MRA'], false, false], [undefined, true, false]].map(([links, pick, warns]) => ({ name: `Pairing says when a phone will only look: ${links ? 'http only' : 'with https'}, ${pick ? 'changes and Finances picked' : 'nothing picked'}`, screen: 'settings', mock: links ? { pairLinks: links } : {}, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    if (pick) {
      await page.check('#phoneCanChange');
      await page.selectOption('#phoneFinances', 'edit');
    }
    await page.click('#pairPhone');
    await page.waitForSelector('#pairing img', { timeout: 5000 });
    const shown = await page.isVisible('#pairOnlyLooks');
    if (shown !== warns) throw new Error(warns ? 'nothing says this phone will only look' : 'says it will only look when it will not');
    if (warns && !/only look/.test(await page.textContent('#pairOnlyLooks'))) throw new Error('the note does not say it will only look');
  } })),
  // Once paired, a screen can be allowed only the money card; a new phone's pick does not offer it (a screen pairs without Finances).
  { name: 'Settings › Devices: a paired screen may show the money card only', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.click('#phonesCard li:has-text("Kitchen iPad") .devicegear', { timeout: 5000 });
    const pick = page.locator('#phonesCard li:has-text("Kitchen iPad") select.finpick');
    await pick.waitFor({ timeout: 5000 });
    await pick.selectOption('card');
    await page.waitForFunction(async () => (await window.go.main.App.Phones()).some((p) => p.name === 'Kitchen iPad' && p.finances === 'card'), null, { timeout: 3000 });
    if ((await pick.inputValue()) !== 'card') throw new Error('its pick does not say the money card: ' + await pick.inputValue());
    if (await page.locator('#phoneFinances option[value="card"]').count()) throw new Error('a new phone is offered the money card');
  } },
  // The owner, Jan 1: "a lot cleaner with like a gear icon or a drop down". A row says what its device may do, its gear
  // has the choices; a new one's picks are rows of a box of their own.
  { name: 'Settings › Devices: a device is a row with a gear that opens its choices, and Add a device has a row each', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#pairBox #phoneName', { timeout: 5000 });
    const under = await page.$$eval('#phonesCard .alertlist > li > .grow', (l) => l.map((x) => x.textContent));
    if (!under.length || under.some((t) => !/Makes changes|Looks only|’s own/.test(t))) throw new Error('a row does not say what its device may do: ' + under.join(' | '));
    if (await page.locator('#phonesCard li :is(select, .danger)').count()) throw new Error('a device’s choices stand open');
    const gear = page.locator('#phonesCard .devicegear').first();
    await gear.click();
    await page.waitForSelector('#phonesCard .deviceset button:text-is("Remove")', { timeout: 3000 });
    if (await gear.getAttribute('aria-expanded') !== 'true' || await page.locator('#phonesCard .deviceset').count() !== 1) throw new Error('the gear opens more than its own');
    await gear.click();
    await page.waitForSelector('#phonesCard .deviceset', { state: 'detached', timeout: 3000 });
    if (await page.locator('.pairrow').count()) throw new Error('the old one-line pairing form is still there');
    const rows = await page.$$eval('#pairBox .boxrow .boxname', (l) => l.map((x) => x.textContent));
    if (rows.join() !== 'Name,Can make changes,Finances') throw new Error('Add a device: ' + rows.join());
    await page.click('#pairPhone');
    await page.waitForSelector('#pairBox #pairing img');
    if (await page.locator('#phoneName, #pairPhone').count()) throw new Error('the picks stay beside the code they made');
    await page.click('#pairing button:text-is("Done")');
    await page.waitForSelector('#pairBox #phoneName');
  } },
  { name: 'Pair a phone, then let it make changes and remove it', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 }); 
    await page.waitForSelector('#phonesCard li:has-text("Kitchen iPad"):has-text("Looks only")', { timeout: 5000 });
    await page.click('#pairPhone');
    await page.waitForSelector('#pairing img[src^="data:image/svg"]');
    await page.waitForSelector('#pairing code:has-text("K7QX4MRA")');
    await page.click('#phonesCard li:has-text("Kitchen iPad") .devicegear');
    await page.selectOption('#phonesCard select[aria-label="What Kitchen iPad may do"]', 'change');
    await page.waitForFunction(() => document.querySelector('#phonesCard select[aria-label="What Kitchen iPad may do"]').value === 'change');
    await page.click('#phonesCard li:has-text("Kitchen iPad") button:has-text("Remove")');
    await page.waitForSelector('#phonesCard .row:has-text("Paired"):has(> .muted:text-is("1"))');
    if (await page.isVisible('#phonesCard li:has-text("Kitchen iPad")')) throw new Error('the removed phone is still listed');
  } },
  // Usability task 6 (items 6 to 10): a phone and a wall screen pair as two choices, each with its own QR code
  // (the wall screen's with kiosk in it, nothing to edit), the link the QR code holds named as the one to use, the
  // home Wi-Fi link behind "If the phone can't open it" saying it only looks; every phone's row has the same
  // controls (an end only where something can end), and no warning mark nothing explains.
  { name: 'Settings › Devices: Pair a phone or a wall screen, each with its own QR code and the link to use', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.click('#pairPhone', { timeout: 5000 });
    await page.waitForSelector('#pairing[data-kind="phone"] img', { timeout: 5000 });
    const use = await page.textContent('#pairing .pairuse');
    if (!/QR code holds it/.test(use) || !use.includes('https://homelab.example.com/#pair=K7QX4MRA') || use.includes('kiosk')) throw new Error(`the phone's link to use: ${use}`);
    const wifi = page.locator('#pairing details.pairwifi');
    if (!/can’t open it/.test(await wifi.locator('summary').textContent())) throw new Error('the home Wi-Fi link is not behind "If the phone can’t open it"');
    await wifi.locator('summary').click();
    if (!/192\.168\.1\.10:8099.*can only look/s.test(await wifi.textContent())) throw new Error(`the home Wi-Fi link: ${await wifi.textContent()}`);
    const text = await page.textContent('#phonesCard');
    for (const word of ['tailnet', 'kiosk', 'https:', 'http:', ' key']) {
      if (text.replace(/(https?:\/\/\S+)/g, '').includes(word)) throw new Error(`"${word}" on the Phones card, outside a link`);
    }
    await page.click('#pairing button:text-is("Done")');
    await page.click('#pairWall');
    await page.waitForSelector('#pairing[data-kind="wall"] img[alt*="wall screen"]', { timeout: 5000 });
    const wall = await page.textContent('#pairing .pairuse');
    if (!wall.includes('#pair=K7QX4MRA&kiosk')) throw new Error(`the wall screen's link holds no kiosk: ${wall}`);
    const paired = await page.evaluate(() => window.__MOCK.paired);
    if (paired?.canChange || paired?.finances) throw new Error(`a wall screen paired to do more than look: ${JSON.stringify(paired)}`);
    if (await page.locator('#phonesCard .dot.warn, #phonesCard .dot.bad').count()) throw new Error('a phone carries a warning mark nothing explains');
    for (const g of await page.locator('#phonesCard .devicegear').all()) await g.click();
    const controls = await page.$$eval('#phonesCard li', (rows) => rows.map((r) => [...r.querySelectorAll('select:not(.untilpick), button')].map((c) => c.className.split(' ')[0] + (c.tagName === 'BUTTON' ? ':' + c.textContent : '')).join(',')));
    if (new Set(controls).size !== 1) throw new Error(`the phones' controls differ: ${controls.join(' | ')}`);
  } },
  { name: 'Settings › Devices: Finances phone by phone, and for a phone being paired', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#phonesCard li:has-text("Anna’s iPhone"):has-text("Finances too")', { timeout: 5000 });
    await page.click('#phonesCard li:has-text("Kitchen iPad") .devicegear');
    await page.selectOption('#phonesCard select[aria-label="Finances on Kitchen iPad"]', 'view');
    await page.waitForSelector('#phonesCard li:has-text("Kitchen iPad"):has-text("sees Finances")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.phones.find((p) => p.name === 'Kitchen iPad').finances)) !== 'view') throw new Error('the pick was not kept');
    await page.selectOption('#phoneFinances', 'edit');
    await page.click('#pairPhone');
    await page.waitForSelector('#pairing code:has-text("K7QX4MRA")');
    const paired = await page.evaluate(() => window.__MOCK.paired);
    if (paired?.finances !== 'edit' || paired.canChange) throw new Error(`paired with ${JSON.stringify(paired)}`);
  } },
  // Phones that expire: a guest's phone keeps changes and Finances for a week, the row says until when, and a phone
  // that only looks (the kitchen screen) has nothing to end.
  // Devices on your tailnet (Settings › Devices): Tailscale's own list, this machine first; one not seen for a month
  // is marked; Remove opens it in Tailscale's admin console. Hidden while Tailscale is not running.
  { name: 'Settings › Devices: the devices on the tailnet, a lost one marked, Remove in the admin console', screen: 'settings', mock: { tailnetDevices: [
    { name: 'homelab', os: 'linux', ip: '100.64.0.1', online: true, self: true, admin: 'https://login.tailscale.com/admin/machines/100.64.0.1' },
    { name: 'bens-macbook-air', os: 'macOS', ip: '100.64.0.3', online: true, admin: 'https://login.tailscale.com/admin/machines/100.64.0.3' },
    { name: 'old-pixel', os: 'android', ip: '100.64.0.4', online: false, lastSeen: hoursAgo(5 * 24), admin: 'https://login.tailscale.com/admin/machines/100.64.0.4' },
    { name: 'annas-iphone', os: 'iOS', ip: '100.64.0.2', online: false, lastSeen: hoursAgo(97 * 24), admin: 'https://login.tailscale.com/admin/machines/100.64.0.2' },
  ] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#tailnetCard:has-text("4 devices, 2 online")', { timeout: 5000 });
    const rows = (await page.locator('#tailnetCard li').allInnerTexts()).map((r) => r.replace(/\s+/g, ' '));
    if (!/homelab.*Linux · this machine/.test(rows[0]) || /Remove/.test(rows[0])) throw new Error(`this machine: ${rows[0]}`);
    if (!/old-pixel.*Android · last seen 5 days ago/.test(rows[2]) || /Not seen for a month/.test(rows[2])) throw new Error(`old-pixel: ${rows[2]}`);
    if (!/annas-iphone.*iPhone or iPad · last seen .*Not seen for a month: if it is lost, remove it/.test(rows[3])) throw new Error(`annas-iphone: ${rows[3]}`);
    await page.click('#tailnetCard button[aria-label="Remove annas-iphone"]');
    await page.waitForFunction(() => window.__MOCK.opened === 'https://login.tailscale.com/admin/machines/100.64.0.2', null, { timeout: 3000 });
  } },
  { name: 'Settings › Devices without Tailscale: no tailnet card', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#phonesCard li', { timeout: 5000 });
    if (await page.isVisible('#tailnetCard')) throw new Error('the tailnet card shows without Tailscale');
  } },
  { name: 'Settings › Devices: access for a week, then it only looks', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    const anna = '#phonesCard li:has-text("Anna’s iPhone")';
    await page.click(`${anna} .devicegear`, { timeout: 5000 });
    await page.waitForSelector(`${anna} select[aria-label="How long Anna’s iPhone keeps it"]`, { timeout: 5000 });
    await page.click('#phonesCard li:has-text("Kitchen iPad") .devicegear', { timeout: 5000 });
    if (await page.locator('#phonesCard select[aria-label="How long Kitchen iPad keeps it"]').count()) throw new Error('a phone that only looks offers an end');
    await page.selectOption(`${anna} select[aria-label="How long Anna’s iPhone keeps it"]`, String(24 * 7));
    await page.waitForSelector(`${anna} .phoneuntil:has-text("then it only looks")`, { timeout: 5000 });
    const until = await page.evaluate(() => window.__MOCK.phones.find((p) => p.name === 'Anna’s iPhone').until);
    const days = (new Date(until).getTime() - Date.now()) / 864e5;
    if (!(days > 6.9 && days < 7.1)) throw new Error(`kept until ${until}`);
    const want = new Date(until).toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' });
    if (!(await page.textContent(`${anna} .phoneuntil`)).includes(want)) throw new Error(`the row does not say ${want}: ${await page.textContent(`${anna} .phoneuntil`)}`);
    // Until you change it: the end goes.
    await page.selectOption(`${anna} select[aria-label="How long Anna’s iPhone keeps it"]`, '0');
    await page.waitForSelector(`${anna} .phoneuntil`, { state: 'detached', timeout: 5000 });
  } },
  { name: 'Settings: on a phone, a device’s gear sits beside its name, its choices under it, and nothing greyed out is shown', phone: ['companion', 'can-change', 'finances'], screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await webSettingsPage(page, 'Devices');
    const row = (n) => page.locator('#phonesCard .alertlist > li', { has: page.locator(`strong:has-text("${n}")`) });
    await row('Kitchen iPad').waitFor({ timeout: 5000 });
    const y = async (l) => { const b = await l.boundingBox(); return b.y + b.height / 2; };
    for (const n of ['iPhone', 'Kitchen iPad']) {
      await row(n).locator('.devicegear').click();
      const [name, gear, first, remove] = [await y(row(n).locator('.grow')), await y(row(n).locator('.devicegear')), await y(row(n).locator('select').first()), await y(row(n).locator('button:text-is("Remove")'))];
      if (Math.abs(name - gear) > 8) throw new Error(`${n}: the gear is ${Math.round(gear - name)}px off its name`);
      if (first < gear + 20 || remove < first + 20) throw new Error(`${n}: its choices are not under its name, Remove last`);
    }
    if (await row('Kitchen iPad').locator('select.untilpick').isVisible()) throw new Error('how long shows for a device that only looks');
    if (!await row('iPhone').locator('select.untilpick').isVisible()) throw new Error('how long is gone where it means something');
  } },
];
