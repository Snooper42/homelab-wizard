// The shared layout check (CLAUDE.md, the geometry check), and the screens it runs on.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { guides, hoursAgo } from './base.mjs';
import { copyDoing, copyHeld, copyOff, copyOn, asides, backups, domainEnds, duplicatiJobs, logTrouble, alertLogRich, byHand, firstSteps, setup, noEngineSteps, dnsOnMac, dnsReached, dnsUnreached, fillingDisks, host, linksBroken, linksDown, linksHeld, linksNone, linksPlaying, linksUnchecked, linksUnprotected, playerDown, playerLost, playerOn, lastUpdate, notesAsked, notesNone, notesView, otherContainers, pastedRead, runningToo, status, update, upgrade, usageSeries, watchdog, withOwnStack, ownAddresses, films, playerNew } from './home.mjs';
import { finances, insightLedger, ledger as ledgerData, reviewLedger, financesPending, financesTwo } from './finances.mjs';
import { openUpdateAllRunning, storeGuide, updateAllRunning, wiredLinks, openUpdateAllGetting, updateFour } from '../smokes/home-add.mjs';
import { tidy, absMatched, absTidy, gamesBiosTidy, gamesFiled, gamesToFile, gamesUnseen, comicsBooks, comicsChecked, comicsFiled, comicsLeft, comicsNoKey, comicsNoTagger, comicsUnchecked, arrNeeds, mirrorTidyBusy, podsBehind, podsDown, podsUp, tidyAway } from './library.mjs';
import { findApp, installSheet, newStack, openSet, pick, settingsPage, stackPage, toStacks, toStatusPart, webSettingsPage } from './steps.mjs';
import { finAdd, finTab } from './steps-finances.mjs';
import { tidyHistory, tidyTab } from './steps-library.mjs';
import { best, bestMock, bestNoKey, bestQuiet, space, spaceDone, spaceRunning, withSpace } from './library-best.mjs';
import { ahead, bestOff, gaps, nameless, requestHits, requestTop, running, usual } from './library-requests.mjs';
import { clean, explicitTidy } from './library-explicit.mjs';
import { triedOne, tryMock, fixDone, fixFound, fixMock, fixPartly, fixUnlooked, openFix, startFix } from './library-fix.mjs';
import { cleanupTidy, found as cleanupFound } from './library-cleanup.mjs';
import { mirrorMock, noHomelab } from './mirror.mjs';
import { domainNear, needsWatchdog, fullDisks, numbersWatchdog, proxied } from '../smokes/home-numbers.mjs';
// Update apps' layout plan: Immich with a known newer release (on its v3 line), Tailscale whose version isn't labelled
// (folded, no row), the rest up to date or not told, one held.
const layoutUpdatePlan = { apps: [
  { id: 'immich', name: 'Immich', news: 'new', running: 'v3.4.3', newest: 'v3.4.4', releases: 1, page: 'https://github.com/immich-app/immich/releases' },
  { id: 'tailscale', name: 'Tailscale', news: 'newer', newest: 'v1.106.7', page: 'https://github.com/tailscale/tailscale/releases' },
  ...['vikunja', 'mealie', 'navidrome', 'jellyfin', 'vaultwarden', 'paperless', 'ntfy', 'audiobookshelf', 'calibre-web', 'komga'].map((id) => ({ id, name: id, news: 'current' })),
  { id: 'couchdb', name: 'CouchDB', news: '' },
  { id: 'tdarr', name: 'Tdarr', news: '', image: 'ready' },
], held: [{ id: 'sonarr', name: 'Sonarr' }] };
// Opens every pop-up it finds on the screen and says which is cut off, out of the window, covered, or far from what opened it.
// Safari's 100vh is the page's height with its own bars gone, about a tenth more than what shows; Chromium's is what
// shows. This gives Chromium's page Safari's: whatever is sized by vh alone ends below the window (the owner's iPad, Dec 24).
const safariBars = async (page) => {
  const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..', 'web', 'dist', 'style.css'), 'utf8');
  await page.addStyleTag({ content: css.replace(/(\d+(?:\.\d+)?)vh\b/g, 'calc($1 * 1.1vh)') });
};
const popupsWhole = async () => {
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const vis = (e) => e && e.checkVisibility() && e.getBoundingClientRect().width > 0;
  const out = [];
  const name = (e) => (e.getAttribute('aria-label') || e.title || e.textContent || e.className || e.tagName).trim().slice(0, 40);
  const checkBox = (what, box, items, trigger) => {
    const r = box.getBoundingClientRect();
    if (r.left < -1 || r.top < -1 || r.right > innerWidth + 1 || r.bottom > innerHeight + 1) out.push(`${what}: out of the window ${Math.round(r.left)},${Math.round(r.top)}–${Math.round(r.right)},${Math.round(r.bottom)} in ${innerWidth}×${innerHeight}`);
    const main = document.querySelector('main')?.getBoundingClientRect();
    if (trigger) {
      const t = trigger.getBoundingClientRect();
      const gap = Math.max(0, r.left - t.right, t.left - r.right, r.top - t.bottom, t.top - r.bottom);
      if (gap > 40) out.push(`${what}: ${Math.round(gap)}px away from its trigger`);
    }
    for (const it of items) {
      const b = it.getBoundingClientRect();
      if (box.scrollHeight > box.clientHeight + 1 && (b.top < r.top || b.bottom > r.bottom)) continue; // scrolled out of a scrolling menu

      for (const [x, y] of [[b.left + 4, b.top + b.height / 2], [b.right - 4, b.top + b.height / 2]]) {
        const at = document.elementFromPoint(x, y);
        if (!at || !box.contains(at)) { out.push(`${what}: "${name(it)}" covered by ${at ? (at.id || at.className || at.tagName) : 'nothing (offscreen)'}`); break; }
      }
    }
  };
  // Menus behind a button.
  for (const btn of [...document.querySelectorAll('[aria-haspopup]')].filter(vis)) {
    // A button that opens a small panel (the calculator) says so: the panel is checked the same, but floats where it likes.
    const panel = btn.getAttribute('aria-haspopup') === 'dialog';
    const pops = '[role=menu],[role=listbox],.menu,.sidemenulist' + (panel ? ',[role=dialog]' : '');
    const before = new Set([...document.querySelectorAll(pops)].filter(vis));
    btn.scrollIntoView({ block: 'center' });
    btn.click(); await sleep(150);
    const menus = [...document.querySelectorAll(pops)].filter((m) => vis(m) && !before.has(m));
    if (!menus.length) out.push(`menu of "${name(btn)}": nothing opened`);
    for (const m of menus) checkBox(`menu of "${name(btn)}"`, m, [...m.querySelectorAll('[role=menuitem],[role=option],button')].filter(vis), panel && m.matches('[role=dialog]') ? null : btn);
    document.activeElement?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })); await sleep(80);
    if (btn.getAttribute('aria-expanded') === 'true') { btn.click(); await sleep(80); }
  }
  // The cards an ⓘ or a badge opens. A button that goes somewhere instead has none.
  for (const t of [...document.querySelectorAll('[aria-describedby]')].filter(vis)) {
    const card = document.getElementById(t.getAttribute('aria-describedby'));
    if (!card || !card.classList.contains('hovercard')) continue;
    t.scrollIntoView({ block: 'center' });
    t.click(); await sleep(80);
    if (vis(card)) checkBox(`hover card of "${name(t)}"`, card, [card], t);
    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true })); await sleep(30);
  }
  // Right-click menus on rows and tiles.
  for (const row of [...document.querySelectorAll('#statusRows tr, .cattile, .tile')].filter(vis).slice(0, 3)) {
    row.scrollIntoView({ block: 'center' });
    const r = row.getBoundingClientRect();
    row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: r.left + 20, clientY: r.top + r.height / 2 })); await sleep(120);
    const m = document.querySelector('.rowmenu');
    if (vis(m)) { checkBox(`right-click menu of "${name(row)}"`, m, [...m.querySelectorAll('[role=menuitem]')], null);
      const mr = m.getBoundingClientRect(); if (Math.abs(mr.left - (r.left + 20)) > 40 && Math.abs(mr.right - (r.left + 20)) > 40) out.push(`right-click menu of "${name(row)}": opened ${Math.round(mr.left - r.left - 20)}px from the pointer`); }
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })); await sleep(50);
  }
  return out;
};

// The shared layout check (CLAUDE.md, *UI Definition of Done*; the owner, Nov 29): on the screen showing, it fails with
// each culprit's selector and box when a visible child spills out of its card or panel, two controls side by side
// overlap, words are printed over other words, the page scrolls sideways, a button's label is cut without an ellipsis meant, or more than one main button
// is in view. 2px of slack for subpixel rounding. opts.allow: selectors left out (a table meant to scroll sideways, a
// card's own hover pop-up); opts.primaries: how many main buttons may show (1).
async function assertCleanLayout(page, opts = {}) {
  // What is drawn, not what is still being worked out: right after the window changes size, packed cards stand in their old
  // places until the frame is drawn, which nobody sees (By month at 1024, Dec 25).
  await page.evaluate(() => new Promise((done) => { requestAnimationFrame(() => requestAnimationFrame(done)); }));
  const found = await page.evaluate((o) => {
    const out = [];
    const slack = 2;
    const root = document.querySelector('.screen.active') || document.body;
    const allowed = (e) => (o.allow || []).some((sel) => e.closest(sel));
    const shown = (e) => {
      if (!e.checkVisibility || !e.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return false;
      const r = e.getBoundingClientRect();
      return r.width > 2 && r.height > 2;
    };
    const name = (e) => (e.id ? '#' + e.id : e.tagName.toLowerCase() + (typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\s+/).slice(0, 3).join('.') : ''));
    const path = (e) => { const c = e.closest('[id]'); return (c && c !== e ? name(c) + ' ' : '') + name(e); };
    const box = (r) => `[${Math.round(r.left)},${Math.round(r.top)} ${Math.round(r.width)}×${Math.round(r.height)}]`;
    // Pop-ups, menus and the screen-reader text sit outside their card on purpose.
    const floats = (e) => { for (let x = e; x && x !== document.body; x = x.parentElement) { const p = getComputedStyle(x).position; if (p === 'fixed' || (p === 'absolute' && x !== e && /tip|pop|menu|hover/i.test(x.className))) return true; } return false; };
    const scrolls = (e, card) => { for (let x = e.parentElement; x && x !== card; x = x.parentElement) { const cs = getComputedStyle(x); if (/(auto|scroll)/.test(cs.overflowX + cs.overflowY)) return true; } return false; };
    // 0. The page itself past the window's edge: everything on it is cut off, and nothing on it says so.
    const page = root.closest('main');
    if (page && shown(page) && page.getBoundingClientRect().right > innerWidth + slack) out.push(`the page is wider than the window: ${box(page.getBoundingClientRect())} in ${innerWidth}`);
    // 1. A child out of its card.
    for (const card of root.querySelectorAll('.card, .tile, .subtile, .fx-card')) {
      if (!shown(card) || allowed(card)) continue;
      const c = card.getBoundingClientRect();
      for (const e of card.querySelectorAll('*')) {
        if (e.matches('.sr, .sr *, svg *, option') || allowed(e) || !shown(e) || floats(e) || scrolls(e, card)) continue;
        const r = e.getBoundingClientRect();
        if (r.left < c.left - slack || r.right > c.right + slack || r.bottom > c.bottom + slack || r.top < c.top - slack) {
          out.push(`${path(e)} ${box(r)} spills out of ${path(card)} ${box(c)}`);
          break; // its first: the rest are usually the same fault
        }
      }
    }
    // 2. Controls side by side that overlap.
    const controls = [...root.querySelectorAll('button, a[href], input:not([type=hidden]), select, [role=button], .pill[tabindex]')].filter((e) => shown(e) && !allowed(e) && !floats(e));
    const byParent = new Map();
    for (const e of controls) { const k = e.parentElement; byParent.set(k, [...(byParent.get(k) || []), e]); }
    for (const [, list] of byParent) {
      for (let i = 0; i < list.length; i++) for (let j = i + 1; j < list.length; j++) {
        const a = list[i].getBoundingClientRect(), b = list[j].getBoundingClientRect();
        const w = Math.min(a.right, b.right) - Math.max(a.left, b.left), h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
        if (w > slack && h > slack) out.push(`${path(list[i])} ${box(a)} overlaps ${path(list[j])} ${box(b)}`);
      }
    }
    // 2c. Buttons with edges of their own, touching: a few to choose from belong in one control (Segmented, Choices), and
    // others need air between them (the owner's iPad, Dec 28). Joined on purpose, their facing corners are square.
    const edged = (e) => { const c = getComputedStyle(e); return e.matches('button, .btn, [role=button]') && (parseFloat(c.borderTopWidth) > 0 && !/rgba?\([^)]*, 0\)|transparent/.test(c.borderTopColor) || (c.boxShadow !== 'none' && !/inset/.test(c.boxShadow))); };
    for (const [, list] of byParent) {
      const l = list.filter(edged);
      for (let i = 0; i < l.length; i++) for (let j = 0; j < l.length; j++) {
        if (i === j) continue;
        const a = l[i].getBoundingClientRect(), b = l[j].getBoundingClientRect(), ca = getComputedStyle(l[i]), cb = getComputedStyle(l[j]);
        const beside = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > slack && b.left - a.right > -slack && b.left - a.right < 4 && parseFloat(ca.borderTopRightRadius) > 2 && parseFloat(cb.borderTopLeftRadius) > 2;
        const under = Math.min(a.right, b.right) - Math.max(a.left, b.left) > slack && b.top - a.bottom > -slack && b.top - a.bottom < 4 && parseFloat(ca.borderBottomLeftRadius) > 2 && parseFloat(cb.borderTopLeftRadius) > 2;
        if (beside || under) out.push(`${path(l[i])} "${l[i].textContent.trim().slice(0, 20)}" ${box(a)} touches "${l[j].textContent.trim().slice(0, 20)}" ${box(b)}`);
      }
    }
    // 2b. Words printed over other words: a name too long for its box runs out of it and over its neighbour, which no
    // box shows. Each line of text, cut to what its scrolling or clipping parents show; pop-ups and stuck bars lie over
    // the page on purpose.
    const lines = [], walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    const stuck = (e) => { for (let x = e; x && x !== root; x = x.parentElement) if (getComputedStyle(x).position === 'sticky') return true; return false; };
    while (walk.nextNode()) {
      const t = walk.currentNode, e = t.parentElement;
      if (!t.textContent.trim() || e.closest('.sr, svg, option, script, style') || allowed(e) || !shown(e) || floats(e) || stuck(e)) continue;
      let l = -Infinity, r = Infinity, top = -Infinity, end = Infinity;
      for (let a = e; a && a !== root; a = a.parentElement) {
        const cs = getComputedStyle(a); if (cs.overflowX === 'visible' && cs.overflowY === 'visible') continue;
        const c = a.getBoundingClientRect(); l = Math.max(l, c.left); r = Math.min(r, c.right); top = Math.max(top, c.top); end = Math.min(end, c.bottom);
      }
      const range = document.createRange(); range.selectNodeContents(t);
      for (const q of range.getClientRects()) { // the middle of the line: what letters fill, not the space above and below
        const b = { left: Math.max(l, q.left), right: Math.min(r, q.right), top: Math.max(top, q.top + q.height * 0.2), bottom: Math.min(end, q.bottom - q.height * 0.2) };
        if (b.right - b.left > slack && b.bottom - b.top > slack) lines.push({ e, b, text: t.textContent.trim().slice(0, 30) });
      }
    }
    lines.sort((x, y) => x.b.top - y.b.top);
    for (let i = 0; i < lines.length; i++) for (let j = i + 1; j < lines.length && lines[j].b.top < lines[i].b.bottom - slack; j++) {
      const x = lines[i], y = lines[j];
      if (x.e !== y.e && Math.min(x.b.right, y.b.right) - Math.max(x.b.left, y.b.left) > slack && Math.min(x.b.bottom, y.b.bottom) - y.b.top > slack) out.push(`"${x.text}" (${path(x.e)}) is printed over "${y.text}" (${path(y.e)})`);
    }
    // 3. The page scrolling sideways; a button's label cut without an ellipsis meant.
    for (const e of [document.scrollingElement, root, ...root.querySelectorAll('.finbody, .subpage, main')]) {
      if (e && !allowed(e) && e.scrollWidth > e.clientWidth + slack && !['hidden', 'clip'].includes(getComputedStyle(e).overflowX)) {
        // Which one is too wide: the last (deepest) element reaching past its right edge.
        const edge = e.getBoundingClientRect().left + e.clientWidth;
        const wide = [...e.querySelectorAll('*')].filter((x) => shown(x) && x.getBoundingClientRect().right > edge + slack).pop();
        out.push(`${path(e)} scrolls sideways: ${e.scrollWidth}px in ${e.clientWidth}px${wide ? `, past its edge: ${path(wide)} ${box(wide.getBoundingClientRect())}` : ''}`);
      }
    }
    for (const b of controls.filter((e) => e.matches('button'))) {
      if (b.scrollWidth > b.clientWidth + slack && getComputedStyle(b).textOverflow !== 'ellipsis' && !b.querySelector('[style*="ellipsis"]')) out.push(`${path(b)} "${b.textContent.trim().slice(0, 30)}" cuts its label: ${b.scrollWidth}px in ${b.clientWidth}px`);
    }
    // 4. One main button in view.
    const inView = (r) => r.bottom > 0 && r.right > 0 && r.top < innerHeight && r.left < innerWidth;
    const mains = controls.filter((e) => e.matches('button.primary:not([disabled]), .btn.primary:not([disabled])') && inView(e.getBoundingClientRect()));
    if (mains.length > (o.primaries ?? 1)) out.push(`${mains.length} main buttons in view: ${mains.map((e) => `"${e.textContent.trim()}"`).join(', ')}`);
    return out;
  }, { allow: opts.allow || [], primaries: opts.primaries });
  if (found.length) throw new Error(`layout (${await page.evaluate(() => `${innerWidth}×${innerHeight}`)}): ` + found.slice(0, 6).join('; ') + (found.length > 6 ? ` and ${found.length - 6} more` : ''));
}

const household = { status: { ...status, apps: [...status.apps.map((a) => (a.id === 'vikunja' ? { ...a, oneSignIn: 'off' } : a.id === 'paperless' ? { ...a, oneSignIn: 'on' } : a)), { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] },
  people: [{ username: 'anna', name: 'Anna Smith', email: 'anna@example.com', apps: ['immich-server', 'vikunja'], shares: ['bills'], lockFinances: true }, { username: 'sam', name: 'Sam Smith' }],
  phones: [{ id: 'p9', name: 'Anna’s phone', person: 'anna', personName: 'Anna Smith', paired: hoursAgo(300), lastSeen: hoursAgo(3) }], privateFinances: { anna: hoursAgo(28) } };
const layoutScreens = [
  // What's new: an update that waits, one long plain list, and the last one from Settings.
  ["What's new, an update waiting", 'status', async (page) => { await page.click('#updateWhatsNew', { timeout: 5000 }); await page.waitForSelector('#whatsNewSheet .newsgroup.fixed', { timeout: 3000 }); }, { mock: { update } }],
  ["What's new, twenty plain notes", 'status', async (page) => { await page.click('#updateWhatsNew', { timeout: 5000 }); await page.waitForSelector('#whatsNewSheet li:nth-child(20)', { timeout: 3000 }); },
    { mock: { update: { ...update, news: undefined, notes: Array.from({ length: 20 }, (_, i) => `Change ${i + 1}, said in one plain sentence`) } } }],
  // The sidebar dragged to its widest (the owner, Dec 18): each page reflows in what is left, nothing clipped.
  ...[['Home', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); }],
    ['Install slskd', 'status', async (page) => { await pick(page, 'slskd'); await page.click('#inputs button.info', { timeout: 5000 }); await page.waitForSelector('#inputs .walk', { timeout: 5000 }); }],
    ["Vikunja's page", 'app:vikunja', async (page) => { await page.waitForSelector('.pagehead', { timeout: 5000 }); }],
    ['Analytics', 'status', async (page) => { await toStatusPart(page, 'analytics'); await page.waitForTimeout(500); }],
    ['Settings', 'settings', async (page) => { await page.waitForSelector('#settingsNav .pagebtn', { timeout: 5000 }); }],
  ].map(([label, screen, go]) => [`${label}, the sidebar dragged wide`, screen, async (page) => {
    // As the grip leaves it, dragged to its widest (a reload to read it back raced the page's own storage).
    await page.evaluate(() => { document.documentElement.style.setProperty('--side-w', '360px'); document.documentElement.classList.add('side-sized'); });
    await go(page);
    const side = await page.$eval('nav[aria-label="Screens"]', (n) => Math.round(n.getBoundingClientRect().width));
    if (side !== 360) throw new Error(`the sidebar is ${side}px wide, not 360`);
  }]),
  // DEV-11: Setup on a Mac with Homebrew and no OrbStack yet.
  // DEV-12: Setup in its stages, the next stage and the optional ones folded; Home's Worth doing once it is done.
  ['Setup in three stages', 'setup', async (page) => { await page.waitForSelector('#checklist li.grouphead[data-stage]', { timeout: 5000 }); }],
  ['Setup in three stages, every fold open', 'setup', async (page) => { await page.click('#toggleNextStage', { timeout: 5000 }); await page.click('#toggleLater'); await page.click('#toggleDone'); }],
  ['Home with Worth doing', 'status', async (page) => { await page.waitForSelector('#worthDoingCard', { timeout: 8000 }); },
    { mock: { statusOpen: '', setup: setup.map((s) => (s.stage < 3 ? { ...s, state: 'done' } : s.id === 'alerts' ? { ...s, state: 'todo', home: true } : s)) } }],
  ['Setup, Install OrbStack with Homebrew', 'setup', async (page) => { await page.waitForSelector('#runtimeCard #installRuntime', { timeout: 5000 }); },
    { mock: { host: { ...host, runtimeOK: false, runtimeInstalled: false, brew: true, runtimeDownload: 'https://orbstack.dev/download' }, setup: noEngineSteps } }],
  // The first run (DEV-10): the picks, OrbStack not running yet, the one bar, and a stop.
  ['The Welcome', '', async (page) => { await page.click('#welcomeStarters .starter:has(strong:text-is("Photos"))', { timeout: 5000 }); },
    { mock: { status: { ...status, apps: [] }, setup: firstSteps } }],
  ['The Welcome, OrbStack not running', '', async (page) => { await page.waitForSelector('#welcome.active #welcomeRuntime', { timeout: 5000 }); },
    { mock: { status: { ...status, apps: [] }, setup: firstSteps, host: { ...host, runtimeOK: false, runtimeInstalled: true } } }],
  ['The Welcome, an app to download', '', async (page) => {
    await page.click('#welcomeStarters .starter:has(strong:text-is("Movies and TV"))', { timeout: 5000 });
    await page.click('#welcomeStart');
    await page.waitForSelector('#welcomeByHand', { timeout: 15000 });
  }, { mock: { status: { ...status, apps: [] }, setup: firstSteps, byHand } }],
  ['The Welcome, getting ready', '', async (page) => {
    await page.click('#welcomeStarters .starter:has(strong:text-is("Music"))', { timeout: 5000 });
    await page.click('#welcomeStart');
    await page.waitForSelector('#welcomeApps .jobapp, #welcomeApps li, #welcomeProgress:not([hidden])', { timeout: 5000 });
  }, { mock: { status: { ...status, apps: [] }, setup: firstSteps, runSteps: { started: [{ n: 1, total: 2, text: 'Starting duplicati, ntfy, uptime-kuma' }, { n: 2, total: 2, text: 'Starting duplicati, ntfy, uptime-kuma' }] } } }],
  ['The Welcome, a stop', '', async (page) => {
    await page.click('#welcomeStart', { timeout: 5000 });
    await page.waitForSelector('#welcomeRetry', { timeout: 8000 });
  }, { mock: { status: { ...status, apps: [] }, setup: firstSteps, runFails: { started: 'OrbStack stopped answering' } } }],
  ['The Welcome, a restore that lacks folders', '', async (page) => { await page.waitForSelector('#restoreForm #missingFolders', { timeout: 5000 }); },
    { mock: { status: { ...status, apps: [] }, setup: firstSteps, restoreLeft: { from: '/Volumes/Backup/Homelab', restored: true, missing: [{ key: 'MEDIA_ROOT', what: 'the media drive', path: '/Volumes/Media' }, { key: 'KIWIX_ZIM_ROOT', what: "Kiwix's library", path: '/Volumes/Archive/Offline library/Kiwix' }] } } }],
  // Pinned apps (the owner, Dec 4: "when i shrink the overview tab this pops up. It shouldn't show the pinned").
  ['Home › Overview, with pinned apps', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); },
    { mock: { status: { ...status, pinned: ['navidrome', 'vaultwarden', 'immich-server'] } } }],
  ['Install Decypharr, asking for the TorBox key', 'status', async (page) => { await pick(page, 'decypharr'); await page.click('#inputs button.info', { timeout: 5000 }); await page.waitForSelector('#inputs .walk', { timeout: 5000 }); }],
  ['Update all apps now, running 13 apps', 'status', openUpdateAllRunning, { mock: updateAllRunning }],
  ['Update all apps now, getting the updates', 'status', openUpdateAllGetting, { mock: updateFour }],
  // Fix it (the owner's mock-up, Dec 19): a row per app, then each one's result.
  ['Fix it, three apps', 'status', async (page) => { await page.click('#fixIt', { timeout: 5000 }); await page.waitForSelector('#cliPanel .fixrows li', { timeout: 5000 }); }, { mock: { status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running').map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) }, fixPlan: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }, { kind: 'changed', apps: [{ id: 'prowlarr', name: 'Prowlarr' }, { id: 'qbittorrent', name: 'qBittorrent' }] }] }, fixPlanAfter: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] } } }],
  ['Fix it, one that didn’t work', 'status', async (page) => { await page.click('#fixIt', { timeout: 5000 }); await page.click('#cliActions button.primary', { timeout: 5000 }); await page.waitForSelector('#cliPanel .fixrows .bad', { timeout: 8000 }); }, { mock: { status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running').map((a) => (a.id === 'navidrome' ? { ...a, health: 'restarting', restarts: 7 } : a)) }, fixPlan: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }, { kind: 'changed', apps: [{ id: 'prowlarr', name: 'Prowlarr' }, { id: 'qbittorrent', name: 'qBittorrent' }] }] }, fixPlanAfter: { runtime: true, items: [{ kind: 'unwell', apps: [{ id: 'navidrome', name: 'Navidrome' }] }] } } }],
  // Update apps as Fix it (the owner, Dec 19): a row per newer release, the rest folded; done, each row's result.
  ['Update apps, an update and the rest folded open', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.click('#cliPanel .updrest summary', { timeout: 5000 }); }, { mock: { updatePlan: layoutUpdatePlan } }],
  ['Update apps, done', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.click('#cliActions button:text-is("Update all")', { timeout: 5000 }); await page.waitForSelector('#cliActions button:text-is("Done")', { timeout: 10000 }); }, { mock: { updatePlan: layoutUpdatePlan, cliLog: { 'update-all': ['Updated: Immich v3.4.3 → v3.4.4.', 'Already up to date: Vikunja.'] } } }],
  ['Update apps, What’s new open', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.click('#cliApps li button:text-is("What’s new")', { timeout: 5000 }); await page.waitForSelector('#cliApps .updnews', { timeout: 5000 }); await page.waitForTimeout(400); }, { mock: { updatePlan: layoutUpdatePlan } }],
  ['Update apps, one that didn’t update', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.click('#cliActions button:text-is("Update all")', { timeout: 5000 }); await page.waitForSelector('#cliApps .bad', { timeout: 10000 }); }, { mock: { updatePlan: layoutUpdatePlan, homelabFails: { 'update-all': 'not updated: immich (the rest were)' }, cliLog: { 'update-all': ['✗ immich: could not reach ghcr.io; check the internet connection'] } } }],
  // Home's amber button at work, its image coming down, and one that failed (the owner, Dec 22).
  ...[['downloading', { actionDelay: 60000 }, '.fixdo:has-text("Downloading…")'], ['one that didn’t work', { actionError: 'open /Volumes/Media/Books/metadata.db: operation not permitted' }, '.bad']].map(([state, more, there]) =>
    [`Apply new settings, ${state}`, 'status', async (page) => { await page.evaluate(() => localStorage.removeItem('homelab.dismissed')); await page.click('#statusApps .statebtn', { timeout: 5000 }); await page.click('.statepop button:text-is("Apply")', { timeout: 5000 }); await page.waitForSelector(`#cliPanel .fixrows ${there}`, { timeout: 8000 }); },
      { mock: { ...more, actionLog: { restart: [' Image example/app:latest Pulling'] }, status: { ...status, missing: 0, apps: status.apps.map((a) => ({ ...a, state: 'running', health: 'healthy', notAnswering: '', settingsChanged: a.id === 'navidrome' })) } } }]),
  ['Update from an app’s page', 'app:vikunja', async (page) => { await page.click('#appUpdates button:has-text("Check for an update")', { timeout: 5000 }); await page.waitForSelector('#cliApps .updnews pre', { timeout: 5000 }); }, { mock: { appUpdatePlan: { vikunja: { id: 'vikunja', name: 'Vikunja', news: 'new', image: 'ready', running: 'v0.24.4', newest: 'v0.24.6', releases: 1, page: 'https://github.com/go-vikunja/vikunja/releases' } }, releaseNotes: { vikunja: { app: 'vikunja', repo: 'go-vikunja/vikunja', running: 'v0.24.4', placed: true, page: 'https://github.com/go-vikunja/vikunja/releases', releases: [{ tag: 'v0.24.6', when: '2026-10-12T09:00:00Z', url: 'https://github.com/go-vikunja/vikunja/releases/tag/v0.24.6', notes: '- Reminders are sent once again' }] } } } }],
  ['Update from an app’s page, not checked', 'app:vikunja', async (page) => { await page.click('#appUpdates button:has-text("Check for an update")', { timeout: 5000 }); await page.waitForSelector('#cliApps .updrows', { timeout: 5000 }); }, { mock: { appUpdatePlan: { vikunja: { id: 'vikunja', name: 'Vikunja', news: '' } } } }],
  ['Update apps, nothing newer known', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.waitForSelector('#cliPanel .updclear', { timeout: 5000 }); }, { mock: { updatePlan: { apps: [{ id: 'vikunja', name: 'Vikunja', news: 'current' }, { id: 'tailscale', name: 'Tailscale', news: 'newer', newest: 'v1.106.7' }], held: [] } } }],
  ['Update apps, every app on its newest release', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.waitForSelector('#cliPanel .updclear', { timeout: 5000 }); }, { mock: { updatePlan: { apps: [{ id: 'vikunja', name: 'Vikunja', news: 'current' }], held: [] } } }],
  ['Update apps, with nightly updates an update turned off', 'status', async (page) => { await page.click('#updateAll', { timeout: 5000 }); await page.waitForSelector('#cliPanel .updoff li', { timeout: 5000 }); }, { mock: { updatePlan: { ...layoutUpdatePlan, held: [{ id: 'sonarr', name: 'Sonarr' }, { id: 'radarr', name: 'Radarr', byUpdate: true }, { id: 'vikunja', name: 'Vikunja', byUpdate: true }] } } }],
  // Connect apps as a sheet (the owner, Dec 18): what needs attention by app, what connected folded below it.
  ['Connect apps, two apps need attention', 'status', async (page) => { await page.click('#statusMore', { timeout: 5000 }); await page.click('#connect'); await page.waitForSelector('#connectAgain:not([disabled])', { timeout: 8000 }); await page.click('#connectSheet .trouble[data-app="droppedneedle"] .connectmore'); },
    { mock: { wireLinks: wiredLinks } }],
  ['Connect apps, Connected open', 'status', async (page) => { await page.click('#statusMore', { timeout: 5000 }); await page.click('#connect'); await page.waitForSelector('#connectAgain:not([disabled])', { timeout: 8000 }); await page.click('#connectSheet .connectfold'); await page.click('#connectSheet .connectrow[data-app="sonarr"] button.connectmain'); },
    { mock: { wireLinks: wiredLinks } }],
  // Home's number clicked with something no job puts right (status/clearNumbers.tsx).
  ['What a number is about, still to do', 'status', async (page) => { await page.click('#statusCount', { timeout: 8000 }); await page.waitForSelector('#numbersSheet:not([hidden]) li', { timeout: 8000 }); },
    { mock: { watchdog: numbersWatchdog } }],
  ['What a number is about, full disks', 'status', async (page) => { await page.click('#statusCount', { timeout: 8000 }); await page.waitForSelector('#numbersSheet:not([hidden]) li:has-text("Hobbies")', { timeout: 8000 }); },
    { mock: { status: proxied, watchdog: fullDisks } }],
  ['What a number is about, a new Cloudflare token asked for', 'status', async (page) => { await page.click('#statusCount', { timeout: 8000 }); await page.click('#numbersSheet button:text-is("Renew")', { timeout: 8000 }); await page.waitForSelector('#numbersSheet .needstoken', { timeout: 8000 }); },
    { mock: { status: proxied, watchdog: needsWatchdog, homelabFails: { 'domain-renew': 'the Cloudflare API token doesn’t work (code 9109)' } } }],
  ['Install Sonarr, asking what you watch on', 'status', async (page) => { await pick(page, 'sonarr'); await page.waitForSelector('#inputs .choices', { timeout: 5000 }); }],
  ['All apps, installed', 'status', async (page) => { await findApp(page, ''); await page.click('.catbar .seg button:text-is("Installed")', { timeout: 5000 }); }],
  ['All apps, not installed', 'status', async (page) => { await findApp(page, ''); await page.click('.catbar .seg button:text-is("Not installed")', { timeout: 5000 }); }],
  ['Install slskd, asking for a Soulseek login', 'status', async (page) => { await pick(page, 'slskd'); await page.click('#inputs button.info', { timeout: 5000 }); await page.waitForSelector('#inputs .walk', { timeout: 5000 }); }],
  // A finished install (the owner, Dec 21): the card is the app ready, Open it and Done; several, a row each.
  ['Installed qBittorrent, ready to open', 'status', async (page) => { await pick(page, 'qbittorrent'); await page.fill('#inputs input', 'wg-key-test'); await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 }); await page.click('#installBtn'); await page.waitForSelector('#started .readyhead', { timeout: 10000 }); }],
  ['Installed a set, several ready', 'status', async (page) => { await findApp(page, ''); await openSet(page, 'files'); await page.waitForSelector('#installBtn:not([disabled])', { timeout: 5000 }); await page.click('#installBtn'); await page.waitForSelector('#started .readyapps li', { timeout: 10000 }); }],
  ['Install DroppedNeedle', 'status', async (page) => { await pick(page, 'droppedneedle'); await page.waitForSelector('#installBtn', { timeout: 5000 }); }],
  ['Install ReadMeABook', 'status', async (page) => { await pick(page, 'readmeabook'); await page.waitForSelector('#installBtn', { timeout: 5000 }); }],
  ['Install SeerrNG, asking for a Hardcover key', 'status', async (page) => { await pick(page, 'seerrng'); await page.click('#inputs button.info', { timeout: 5000 }); await page.waitForSelector('#inputs .walk', { timeout: 5000 }); }],
  ['Install Kapowarr, asking for a Comic Vine key', 'status', async (page) => { await pick(page, 'kapowarr'); await page.click('#inputs button.info', { timeout: 5000 }); await page.waitForSelector('#inputs .walk', { timeout: 5000 }); }],
  ['Install ROMarrNG', 'status', async (page) => { await pick(page, 'romarrng'); await page.waitForSelector('#installBtn', { timeout: 5000 }); }],
  ['All apps, its stacks', 'status', toStacks, { mock: withOwnStack }],
  ['New stack', 'status', async (page) => { await newStack(page); await page.fill('#stackName', 'Cloud'); for (const id of ['nextcloud', 'vaultwarden']) await page.check(`#stackSheet input[data-app="${id}"]`); }],
  ['New stack, a compose file read', 'status', async (page) => {
    await newStack(page); await page.fill('#stackName', 'Docs'); await page.click('#stackSheet .stackpaste summary');
    await page.fill('#stackCompose', 'services:\n  portainer:\n    image: portainer/portainer-ce:2.21\n'); await page.click('#stackRead');
    await page.waitForSelector('#stackSheet .stackleft li', { timeout: 3000 });
  }, { mock: { pasted: pastedRead } }],
  ['A stack you made', 'status', (page) => stackPage(page, 'cloud'), { mock: withOwnStack }],
  ['Edit stack', 'status', async (page) => { await stackPage(page, 'cloud'); await page.click('#stackEdit'); await page.waitForSelector('#stackSheet:not([hidden]) #stackRemove', { timeout: 3000 }); }, { mock: withOwnStack }],
  ["The proxy's page, what CrowdSec stopped", 'app:nginx-proxy-manager', async (page) => { await page.locator('#appStopped li').first().waitFor({ timeout: 5000 }); await page.locator('#appStopped').scrollIntoViewIfNeeded(); }],
  ["The proxy's page, everything CrowdSec stopped", 'app:nginx-proxy-manager', async (page) => { await page.click('#stoppedMore', { timeout: 5000 }); await page.waitForSelector('#stoppedSheet:not([hidden])', { timeout: 3000 }); }],
  ['An error, with its ×', 'setup', async (page) => { await page.click('#checklist button:has-text("Set up backups")', { timeout: 5000 }); await page.waitForSelector('#error:not([hidden])', { timeout: 5000 }); await page.hover('#errorText'); }, { mock: {
    setup: [{ id: 'backups', title: 'Back up to a drive', why: 'A copy of everything on a drive of its own.', state: 'todo', run: [['backup', 'setup', '--apply']], runLabel: 'Set up backups' }],
    runFails: { backups: 'the backup drive /Volumes/Backup is not plugged in' } } }],
  ['Open a homelab', 'setup', async (page) => { await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 }); }, { mock: noHomelab }],
  ['Open a homelab, none found', 'setup', async (page) => { await page.click('#openMirror', { timeout: 5000 }); await page.waitForSelector('#mirrorNone button', { timeout: 5000 }); await page.click('#mirrorAddress'); }, { mock: { ...noHomelab, mirrorFound: [] } }],
  ['Open a homelab, the code', 'setup', async (page) => { await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 }); await page.click('#mirrorFound .mirrorrow[data-via="wifi"] button'); await page.fill('#mirrorCode', 'ABCD2345'); }, { mock: noHomelab }],
  ['Open a homelab, a code refused', 'setup', async (page) => { await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 }); await page.click('#mirrorFound .mirrorrow[data-via="wifi"] button'); await page.fill('#mirrorCode', 'ABCD2345'); await page.click('#mirrorConnect'); await page.waitForSelector('#mirrorError', { timeout: 3000 }); },
    { mock: { ...noHomelab, pairError: 'that code is not one the computer made, or it ran out' } }],
  ['The mirror › Home', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); await page.waitForSelector('#footMirror .dot.ok', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['The mirror › Settings › General', 'settings', async (page) => { await settingsPage(page, 'General'); await page.waitForSelector('#genMirror', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['The mirror › Settings › This Mac', 'settings', async (page) => { await settingsPage(page, 'This Mac'); await page.waitForSelector('#uninstallHostOnly', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['The mirror › Home › Backups, moving', 'status', async (page) => { await toStatusPart(page, 'backups'); await page.click('#moveCard summary', { timeout: 5000 }); await page.waitForSelector('#moveHostOnly', { timeout: 5000 }); }, { mock: mirrorMock }],
  ['The mirror › Library', 'tidy', async (page) => { await page.waitForSelector('#tidyNeeds li', { timeout: 5000 }); }, { mock: mirrorMock }],
  ['The mirror › Library › Music', 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.waitForSelector('#tidyTodo h3:text-is("Only on the Mac")', { timeout: 5000 }); }, { mock: mirrorMock }],
  ['The mirror › Library › History', 'tidy', async (page) => { await tidyHistory(page); await page.waitForSelector('#tidyDone .hostonly', { timeout: 5000 }); }, { mock: mirrorMock }],
  ['Library, the drive nearly full and what grew', 'tidy', async (page) => { await page.click('#tidyDrive button.tidyfull', { timeout: 5000 }); await page.waitForSelector('.tidygrew', { timeout: 5000 }); }, { mock: { tidy: { ...tidy, drive: { ...tidy.drive, fullOn: new Date(Date.now() + 20 * 864e5).toISOString().slice(0, 10), grew: 'TV +212 GB, Movies +88 GB, Music +3.1 GB' } } } }],
  ['Library › Needs a look, downloads Radarr or Sonarr read otherwise', 'tidy', async (page) => { await page.waitForSelector('#tidy .tidyneedslook li:has-text("Sonarr says")', { timeout: 5000 }); }, { mock: { tidy: arrNeeds } }],
  ['The web page › Library › Needs a look, downloads Radarr or Sonarr read otherwise', 'tidy', async (page) => { await page.waitForSelector('#tidy .tidyneedslook li:has-text("Sonarr says")', { timeout: 5000 }); }, { mock: { tidy: arrNeeds }, phone: ['companion', 'can-change'] }],
  ['The mirror › Library, with what is Mac-only in its lists', 'tidy', async (page) => { await page.waitForSelector('#tidy .tidyneedslook li', { timeout: 5000 }); }, { mock: mirrorTidyBusy }],
  ['The mirror › Library › Books, applied', 'tidy', async (page) => { await tidyTab(page, 'Books'); await page.waitForSelector('#tidyReview .hostonly', { timeout: 5000 }); }, { mock: mirrorTidyBusy }],
  ['The mirror › Library › Folders and when', 'tidy', async (page) => { await page.waitForSelector('#tidyRoot .tidyneeds li', { timeout: 5000 }); await page.click('#tidy .tidyfoldersbtn'); await page.waitForSelector('#tidy .tidyinbox .seg', { timeout: 3000 }); }, { mock: mirrorMock }],
  ['Home › Overview, disks getting full', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusMac .statemark.warn', { timeout: 5000 }); }, { mock: { host: { ...host, disks: fillingDisks } } }],
  ["Home › Overview, a card's mark open", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.click('#statusBackups .statebtn', { timeout: 8000 }); await page.waitForSelector('.statepop li', { timeout: 5000 }); }],
  // The web page on a laptop's browser: Finances as the desktop app draws it (its menu in the sidebar).
  ...['Dashboard', 'Transactions', 'Net worth'].map((t) => [`The web page › Finances › ${t}`, 'finances', async (page) => { await finTab(page, t, { timeout: 5000 }); await page.waitForTimeout(300); }, { phone: ['companion', 'finances', 'can-change'] }]),
  // Library on the web page (the owner, Dec 10), as the desktop app draws it, with Only on the Mac in place of what removes media.
  ...['Overview', 'Music', 'Inbox'].map((t) => [`The web page › Library › ${t}`, 'tidy', async (page) => { if (t !== 'Overview') await tidyTab(page, t); await page.waitForSelector('#tidy.active :is(.card, .setgroup)', { timeout: 5000 }); await page.waitForTimeout(300); }, { phone: ['companion', 'can-change'] }]),
  // Home on the web page, as the desktop app draws it: Pause updates in More… only.
  ['The web page › Home', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); }, { phone: ['companion', 'can-change'] }],
  ["The web page › Home, a card's mark open", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.click('#statusMachine .statebtn', { timeout: 8000 }); await page.waitForSelector('.statepop', { timeout: 5000 }); }, { phone: ['companion', 'can-change'] }],
  ['Settings › Storage', 'settings', async (page) => { await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 }); await page.waitForSelector('#setting-DISK_CLEANUP', { state: 'visible', timeout: 5000 }); }],
  ['Settings › Storage › emptying Library’s trash', 'settings', async (page) => { await settingsPage(page, 'Storage'); await page.click('#storageDisks .heldlist button', { timeout: 5000 }); await page.waitForSelector('#trashSheet:not([hidden])', { timeout: 5000 }); }],
  // Every page of Settings (the owner, Dec 2: said little, as System Settings does).
  // Settings › Apps (the Settings handoff, PR 1): the installed apps, then those not installed.
  ['Settings › Duplicati', 'settings', async (page) => { await settingsPage(page, 'Duplicati'); await page.waitForSelector('#setting-DUPLICATI_PORT', { state: 'visible', timeout: 5000 }); }],
  ['Settings › Duplicati, saved', 'settings', async (page) => { await settingsPage(page, 'Duplicati'); await page.fill('#setting-DUPLICATI_PORT input', '8201'); await page.click('#saveSettings'); await page.waitForSelector('#settingsRestart:not([hidden])', { timeout: 3000 }); }],
  ['Settings › Apps', 'settings', async (page) => { await settingsPage(page, 'Apps'); await page.waitForSelector('#appsListCard .boxrow.open', { timeout: 5000 }); }],
  ['Settings › Apps, not installed', 'settings', async (page) => { await settingsPage(page, 'Apps'); await page.click('#appsListCard .seg button:text-is("Not installed")'); await page.waitForSelector('#appsListCard .boxname:text-is("Actual Budget")'); }],
  // The sidebar scrolled to its end in Settings: the search stays put over the list.
  ['Settings, the list scrolled', 'settings', async (page) => { await page.waitForSelector('#settingsNav .pagebtn', { timeout: 5000 }); await page.evaluate(() => { const b = document.querySelector('nav .navbody'); b.scrollTop = b.scrollHeight; }); }],
  // The sidebar's list part way down in a short window: a soft edge above and below, no row sliced.
  ['Home, the sidebar scrolled', 'status', async (page) => { await page.setViewportSize({ width: 1024, height: 560 }); await page.waitForSelector('#statusSide .sidefoldhead', { timeout: 8000 }); await page.evaluate(() => { document.querySelector('nav .navbody').scrollTop = 40; }); await page.waitForSelector('nav .navbody[data-more="above below"]', { timeout: 3000 }); }],
  // The sidebar being customized, and on the right (parts/SideEdit.tsx).
  ...[['Home', 'status', '#statusSide'], ['Library', 'tidy', '#tidyMenu'], ['Finances', 'finances', '#finMenu'], ['Settings', 'settings', '#settingsNav']].map(([name, screen, menu]) => [`${name}, the sidebar customized`, screen, async (page) => { await page.waitForSelector(`${menu} button`, { timeout: 8000 }); await page.hover(`${menu} button`); await page.click('.sideeditbtn'); await page.waitForSelector('#sideEdit .siderow'); }]),
  ['Home, the sidebar on the right', 'status', async (page) => { await page.waitForSelector('#statusSide button', { timeout: 8000 }); await page.hover('#statusSide button'); await page.click('.sideeditbtn'); await page.click('#sideEditFoot [role=radio]:has-text("Right")'); await page.click('.sidedone'); }],
  ...['Automatic care', 'Alerts', 'Access', 'This Mac', 'Appearance', 'People', 'Devices', 'Connections', 'Library', 'Vaultwarden', 'Immich', 'Other apps'].map((name) => [`Settings › ${name}`, 'settings', async (page) => { await settingsPage(page, name); }]),
  ["Home's list, a domain about to run out", 'status', async (page) => { await page.click('#statusCount', { timeout: 8000 }); await page.waitForSelector('#numbersSheet li:has-text("Runs out Mar 3")', { timeout: 8000 }); }, { mock: { status: proxied, watchdog: domainNear } }],
  ...[['a year off', 400], ['near', 12], ['past', -2]].map(([when, days]) => [`Settings › Access, the domain's end ${when}`, 'settings', async (page) => { await settingsPage(page, 'Access'); await page.waitForSelector('#setting-HOMELAB_DOMAIN .test:not([hidden])', { timeout: 5000 }); }, { mock: { settings: domainEnds(days) } }]),
  // The household: a row each, and a person's sheet, just added with their phone's code, and with only some apps.
  ['Settings › People, a household', 'settings', async (page) => { await settingsPage(page, 'People'); await page.waitForSelector('#household', { timeout: 5000 }); }, { mock: household }],
  ["Settings › People, a person's sheet", 'settings', async (page) => { await settingsPage(page, 'People'); await page.click('#household .boxrow:has-text("Anna")', { timeout: 5000 }); await page.waitForSelector('#personSheet'); }, { mock: household }],
  ["Settings › People, a phone's code", 'settings', async (page) => { await settingsPage(page, 'People'); await page.click('#household .boxrow:has-text("Sam")', { timeout: 5000 }); await page.click('#personPair'); await page.waitForSelector('#personSheet .paircode img'); }, { mock: household }],
  // Every Library setting: Komga's and Kavita's optional keys beside Comic Vine's.
  ['Settings › Library, every setting', 'settings', async (page) => { await settingsPage(page, 'Library'); await page.click('#settingsAll'); await page.waitForSelector('#setting-KAVITA_API_KEY', { state: 'visible', timeout: 5000 }); await page.waitForSelector('#setting-KOMGA_API_KEY', { state: 'visible', timeout: 3000 }); }],
  // A disk getting full (the Settings handoff, PR 2): the same yellow on Storage's bars as on Setup's tile and Home.
  ['Settings › Alerts, a crash and many updates opened', 'settings', async (page) => { await settingsPage(page, 'Alerts'); await page.locator('#alertHistoryCard li').nth(7).waitFor({ timeout: 5000 }); for (const d of await page.$$('#alertHistoryCard details')) await d.evaluate((e) => { e.open = true; }); }, { mock: { alertLog: alertLogRich } }],
  ['Settings › Storage, a disk getting full', 'settings', async (page) => { await settingsPage(page, 'Storage'); await page.waitForSelector('#storageDisks .disk.warn', { timeout: 5000 }); }, { mock: { host: { ...host, disks: fillingDisks } } }],
  ['Settings › Appearance, the tray icon in its own color', 'settings', async (page) => { await settingsPage(page, 'Appearance'); await page.click('#trayLookBox .seg button:text-is("Color")'); }],
  ['Settings › This Mac, a version to roll back to', 'settings', async (page) => { await settingsPage(page, 'This Mac'); await page.waitForSelector('#upgradeBack', { timeout: 5000 }); await page.click('#upgradeBack'); }, { mock: { upgrade: { ...upgrade, previous: { commit: 'abc1234', version: '0.13.0', when: new Date(Date.now() - 864e5).toISOString() } } } }],
  ['Settings › Devices, pairing', 'settings', async (page) => { await settingsPage(page, 'Devices'); await page.click('#pairPhone'); await page.waitForSelector('#pairing img', { timeout: 5000 }); }],
  ['Settings, searching', 'settings', async (page) => { await page.waitForSelector('#settingsNav', { timeout: 5000 }); await page.fill('#settingsSearch', 'backup'); await page.waitForTimeout(200); }],
  ['Home › Overview', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 5000 }); }],
  ["Home › Overview, the apps can't be read", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps .antfig:text-is("Can’t read")', { timeout: 8000 }); },
    { mock: { statusError: 'the container runtime is not running' } }],
  ["Home › Overview, backups can't be read", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusBackups .antfig:text-is("Can’t read")', { timeout: 8000 }); },
    { mock: { backupsError: 'open ledger.json: permission denied' } }],
  // Check now's icon beside Find an app, with the warning across the top; then while it runs.
  ["Home › Overview, the DNS warning", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusDNS', { timeout: 8000 }); },
    { mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } } }],
  ['Home › Overview, checks couldn’t run', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); await page.click('#checkNow'); await page.waitForSelector('#checkNow.failed', { timeout: 5000 }); await page.mouse.move(0, 0); },
    { mock: { checkNowError: 'Docker isn’t answering', checkNowMs: 100 } }],
  ['Home › Overview, checking now', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusDNS', { timeout: 8000 }); await page.click('#checkNow'); await page.waitForSelector('#checkNow.checking', { timeout: 2000 }); },
    { mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] }, checkNowMs: 60000 } }],
  ['Home › Subscriptions', 'status', async (page) => { await toStatusPart(page, 'subscriptions'); await page.waitForSelector('#subNow .subrow', { timeout: 5000 }); }],
  ['Home › Your own apps, none yet', 'status', async (page) => { await toStatusPart(page, 'own'); await page.waitForSelector('#statusPart [data-page="addown"]', { timeout: 5000 }); }],
  ['Home › Subscriptions, Free software', 'status', async (page) => { await toStatusPart(page, 'subscriptions'); await page.click('#subTabFree', { timeout: 5000 }); await page.waitForSelector('#subNow .subfree', { timeout: 5000 }); }],
  ['Home › Subscriptions, Could replace by the month', 'status', async (page) => { await toStatusPart(page, 'subscriptions'); await page.waitForSelector('#subNow .subrow', { timeout: 5000 }); await page.click('#subPeriod button:has-text("Monthly")'); await page.click('#subTabCould'); await page.waitForSelector('#subNow .subrow.could'); }],
  // The owner's picture, Nov 29: The last minute's charts ran past their card, and the page scrolled sideways.
  ['Home › Analytics', 'status', async (page) => {
    // A minute of readings first (Home samples every 10 seconds), so The last minute draws its charts.
    await page.clock.install();
    await page.reload();
    await toStatusPart(page, 'analytics');
    await page.waitForSelector('#antMem', { timeout: 5000 });
    await page.clock.runFor(65000);
    await page.waitForSelector('#statusPart .antimeline.cpu svg', { timeout: 5000 });
    // The chart and its marks inside their card, whatever the engine makes of the SVG's own width.
    const out = await page.$$eval('#statusPart .antimeline', (fs) => fs.map((f) => { const c = f.closest('.card').getBoundingClientRect(), r = f.querySelector('.antplot').getBoundingClientRect(), m = f.querySelector('.antmarks').getBoundingClientRect(); return r.right > c.right + 2 || m.right > c.right + 2 ? `${Math.round(r.right)}/${Math.round(m.right)} past ${Math.round(c.right)}` : ''; }).filter(Boolean));
    if (out.length) throw new Error('The last minute runs past its card: ' + out.join(', '));
  }, { mock: { usageSeries } }],
  ['Library › Inbox', 'tidy', async (page) => { await tidyTab(page, 'Inbox'); }],
  ['Library › Movies, Tdarr not answering', 'tidy', async (page) => { await tidyTab(page, 'Movies'); await page.waitForSelector('#tidy .tidyshrink .warn', { timeout: 5000 }); }, { mock: { tidy: tidyAway } }],
  ...['Music', 'Movies', 'TV', 'Books', 'Audiobooks', 'Comics', 'Games', 'Podcasts'].map((t) => [`Library › ${t}`, 'tidy', async (page) => { await tidyTab(page, t); }]),
  ...[['on its way', best], ['nothing missing', bestQuiet], ['off', { ...best, on: false }], ['no TorBox key', bestNoKey]].map(([w, b]) => [`Library › Movies, Best versions, ${w}`, 'tidy',
    async (page) => { await tidyTab(page, 'Movies'); await page.click('#tidyBest button', { timeout: 5000 }); await page.waitForSelector('#bestSheet:not([hidden])', { timeout: 5000 });
      for (const id of ['#bestLooking', '#bestUnreleased', '#bestDone']) if (await page.locator(id + ' [aria-expanded="false"]').count()) await page.click(id + ' button'); }, { mock: bestMock(b) }]),
  ...[['to free', space], ['running', spaceRunning], ['no recycle bin', { ...spaceRunning, why: 'no-bin' }], ['done', spaceDone], ['shared recycle bin', { ...spaceDone, bin: { ...spaceDone.bin, shared: 'Radarr' } }]].map(([w, s]) => [`Library › TV, Free up space, ${w}`, 'tidy',
    async (page) => { await tidyTab(page, 'TV'); await page.waitForSelector(s.running ? '#tidySpace' : '#tidyTodo li:has-text("' + (s.shows.length ? 'TV on your drive' : 'recycle bin') + '")', { timeout: 5000 }); }, { mock: { folded: false, ...withSpace(s) } }]),
  ['Library › TV, Free up space, its shows', 'tidy', async (page) => { await tidyTab(page, 'TV'); await page.click('#tidyTodo button:text-is("Free up…")', { timeout: 5000 }); await page.waitForSelector('#tidySheet:not([hidden]) .tidyplangroups', { timeout: 5000 }); }, { mock: { folded: false, ...withSpace(space) } }],
  // Requests: everything in it with a row open, a search, nothing yet, and Seerr stopped.
  ...[['a row open', { requests: usual }, async (page) => { await page.click('#reqLooking li:nth-child(2) > button', { timeout: 5000 }); await page.waitForSelector('.reqmore', { timeout: 5000 }); }],
    ['a search', { requests: usual, requestHits }, async (page) => { await page.fill('#requests input', 'fargo', { timeout: 5000 }); await page.waitForSelector('#reqFound li', { timeout: 5000 }); }],
    ['names loading', { requests: nameless }, async (page) => { await page.waitForSelector('#requests .reqname', { timeout: 5000 }); }],
    ['nothing yet', { requests: { rows: [] } }, async (page) => { await page.waitForSelector('.reqsay', { timeout: 5000 }); }],
    ['a list running', { requests: running }, async (page) => { await page.waitForSelector('.reqrun', { timeout: 5000 }); }],
    ['Add a list', { requests: usual, requestTop }, async (page) => { await page.click('#reqAdd', { timeout: 5000 }); await page.waitForSelector('#reqList li', { timeout: 5000 }); }],
    ['stopping a list', { requests: running }, async (page) => { await page.click('.reqrun button:text-is("Stop…")', { timeout: 5000 }); await page.waitForSelector('#reqStopSheet:not([hidden])', { timeout: 5000 }); }],
    ['Best versions off', bestOff, async (page) => { await page.waitForSelector('#reqMissing button', { timeout: 5000 }); }],
    ['missing episodes', { ...bestMock(best), requests: gaps }, async (page) => { await page.click('#reqMissing li:nth-child(3) > button', { timeout: 5000 }); await page.waitForSelector('#reqMissing .reqmore', { timeout: 5000 }); }],
    ['coming up', { ...bestMock(best), requests: ahead }, async (page) => { await page.click('#reqUpcoming button:text-is("Show all 9")', { timeout: 5000 }); await page.waitForSelector('#reqUpcoming li:nth-child(9)', { timeout: 5000 }); }],
    ['Seerr stopped', { requests: { ...usual, trouble: 'stopped' } }, async (page) => { await page.waitForSelector('#reqTrouble', { timeout: 5000 }); }],
  ].flatMap(([w, mock, then]) => ['', 'The web page › '].map((on) => [`${on}Library › Requests, ${w}`, 'tidy', async (page) => { await tidyTab(page, 'requests'); await then(page); }, { mock, ...(on ? { phone: ['companion', 'can-change'] } : {}) }])),
  ['Library › TV, Best versions’ line', 'tidy', async (page) => { await tidyTab(page, 'TV'); await page.waitForSelector('#tidyBest', { timeout: 5000 }); }, { mock: bestMock(best) }],
  ['The web page › Library › Movies, Best versions', 'tidy', async (page) => {
    await tidyTab(page, 'Movies'); await page.click('#tidyBest button', { timeout: 5000 }); await page.waitForSelector('#bestSheet:not([hidden]) #bestComing', { timeout: 5000 });
    await page.click('#bestLooking button'); await page.waitForSelector('#bestAgain', { timeout: 5000 }); }, { mock: bestMock(best), phone: ['companion', 'can-change'] }],
  ...[['not looked for', undefined], ['none', []], ['some', clean]].map(([w, c]) => [`Library › Music, clean albums, ${w}`, 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.waitForSelector('#tidyTodo li:has-text("lean albums")', { timeout: 5000 }); }, { mock: { folded: false, tidy: explicitTidy(c) } }]),
  ...[['copies', 'Remove…'], ['artists', 'Rename…'], ['out of place', 'Tidy…'], ['missing songs', 'Show'], ['songs to name', 'Name…'], ['without a name', 'Show']].map(([w, b]) => [`Library › Music cleanup, ${w}`, 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.click(`#tidyTodo button:text-is("${b}")`, { timeout: 5000 }); await page.waitForSelector('#tidySheet:not([hidden]) .tidyplangroups', { timeout: 5000 }); }, { mock: { tidy: cleanupTidy(cleanupFound) } }]),
  ['Library › Music cleanup, album names', 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.click('#tidyTodo li:has-text("album names to tidy") button', { timeout: 5000 }); await page.waitForSelector('#tidySheet:not([hidden]) .tidyplangroups', { timeout: 5000 }); }, { mock: { tidy: cleanupTidy(cleanupFound) } }],
  ['Library › Music, swapping clean albums', 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.click('#tidyTodo button:text-is("Swap…")', { timeout: 5000 }); await page.waitForSelector('#tidySheet:not([hidden]) .tidyplangroups', { timeout: 5000 }); }, { mock: { folded: false, tidy: explicitTidy(clean) } }],
  ['Library › Books, a book to send', 'tidy', async (page) => { await tidyTab(page, 'Books'); await page.locator('#tidySendBook input[type=file]').setInputFiles({ name: 'The Left Hand of Darkness - Ursula K. Le Guin.epub', mimeType: 'application/epub+zip', buffer: Buffer.alloc(3 << 20, 'b') }); await page.waitForSelector('#tidySendBook select', { timeout: 5000 }); }],
  // A library hidden: Show under the shelf; and Games with its drive away (Drive not plugged in, never Not set up).
  // Folded, as a first visit draws them: Needs you, Today, Undo and Recently done on the front page; To do on Music.
  ['Library, found in every library', 'tidy', async (page) => { await page.fill('#tidyLibraries input[aria-label="Find in every library"]', 'e', { timeout: 5000 }); await page.waitForSelector('#tidy .tidyfound[aria-busy="false"] section', { timeout: 5000 }); }],
  ['Finances › Reports, any days', 'finances', async (page) => { await finTab(page, 'Reports'); await page.click('.fx-reportsum [role=radio]:text-is("Dates")', { timeout: 5000 }); await page.waitForSelector('.fx-reportdates', { timeout: 5000 }); }],
  ['Finances › Reports, naming one to save', 'finances', async (page) => { await finTab(page, 'Reports'); await page.click('.fx-reportsum [role=radio]:text-is("This year")', { timeout: 5000 }); await page.click('.fx-savedreports button:text-is("Save report")', { timeout: 5000 }); await page.waitForSelector('.fx-savereport input', { timeout: 5000 }); }],
  ['Finances › Budgets, covering one gone over', 'finances', async (page) => { await finTab(page, 'Budgets'); await page.click('.fx-cover button', { timeout: 5000 }); await page.waitForSelector('.fx-cover .menu', { timeout: 5000 }); }],
  // Fix all: its card on the front page, and its sheet as found, part-way, and done (with what needs a person first).
  ...[['not looked yet', fixUnlooked], ['found', fixFound], ['done', fixDone]].map(([w, f]) => [`Library, Fix all’s card, ${w}`, 'tidy', async (page) => { await page.waitForSelector('#tidyFix', { timeout: 5000 }); }, { mock: fixMock(f) }]),
  ...[['found', fixFound], ['partly checked', fixPartly], ['done', fixDone]].map(([w, f]) => [`Library, Fix all’s sheet, ${w}`, 'tidy', openFix, { mock: fixMock(f) }]),
  ['Library, Fix all’s sheet, a line opened with Try one', 'tidy', async (page) => { await openFix(page); await page.click('#fixSheet [data-part="films-twice"]'); await page.waitForSelector('#fixSheet .fixtry', { timeout: 3000 }); }, { mock: tryMock() }],
  ['Library, Fix all’s sheet, one tried', 'tidy', openFix, { mock: { ...tryMock(), ...fixMock(triedOne()) } }],
  ['Library, Fix all’s sheet, running', 'tidy', startFix, { mock: { ...fixMock(fixFound), tidyHold: true } }],
  ['Library, folded', 'tidy', async (page) => { await page.waitForSelector('#tidyNeeds .tidyfoldhead[aria-expanded="false"]', { timeout: 5000 }); }, { mock: { folded: true } }],
  ['Library › Movies, folded', 'tidy', async (page) => { await tidyTab(page, 'Movies'); await page.waitForSelector('#tidy .tidygenre', { timeout: 5000 }); }, { mock: { folded: true } }],
  ['Library › Movies, one genre', 'tidy', async (page) => { await tidyTab(page, 'Movies'); await page.selectOption('#tidy .tidygenre', 'genre:Drama', { timeout: 5000 }); await page.waitForTimeout(200); }],
  ['Library › a show with episodes missing, opened', 'tidy', async (page) => { await tidyTab(page, 'TV'); await page.locator('#tidy .tidytvtable .tidyopen').first().click({ timeout: 5000 }); await page.locator('#tidyItem .tidyseasons summary:has(.warn)').first().click({ timeout: 5000 }); await page.waitForSelector('#tidyItem .tidyseasons details[open] li.gone', { timeout: 5000 }); }],
  ['Library › an album, opened', 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.locator('#tidy .tidymusictable .tidyopen').first().click({ timeout: 5000 }); await page.waitForSelector('#tidyItem .tidyitemfiles li', { timeout: 5000 }); }],
  // A TV scan done (the owner, Dec 21): one line, the figures behind ⓘ (open), no log.
  ['Library › TV, a scan done, its figures open', 'tidy', async (page) => { await tidyTab(page, 'TV'); await page.click('#tidy .tidymore > button', { timeout: 5000 }); await page.click('[role=menuitem]:text-is("Scan again")', { timeout: 3000 }); await page.waitForSelector('#tidyJob.done .jobhead', { timeout: 8000 }); await page.click('#tidyJob .jobmore'); await page.waitForSelector('#tidyJob .jobfigs li', { timeout: 3000 }); }, { mock: { folded: true, tidyEvents: { 'tv scan': [{ type: 'ok', text: 'Reading: 495 done' }, { type: 'result', action: 'scan', ok: true, media: 'tv', files: 495, bytes: 87.2e9, bloated: 18, saving: 41.3e9, unreadable: 0, reasons: { 'video is H264': 18 }, duplicates: 2, missing: 670, missing_shows: 10, missing_list: [] }] } } }],
  ['Library › TV, shrinks cut short', 'tidy', async (page) => { await tidyTab(page, 'TV'); await page.waitForSelector('#tidy .tidyneeds li:has-text("unfinished shrink")', { timeout: 5000 }); }, { mock: { folded: false, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'tv' ? { ...l, last: { ...l.last, scan: { at: Date.now() / 1000 - 3600, ok: true, result: { action: 'scan', ok: true, media: 'tv', files: 495, bloated: 0, leftovers: 18, leftover_bytes: 21e9, leftovers_alone: 1, leftover_list: [{ copy: '/Volumes/Hobbies/tv/South Park/Season 20/South Park S20E10.tidy-new.mkv', original: '/Volumes/Hobbies/tv/South Park/Season 20/South Park S20E10.mp4', bytes: 1.2e9 }] } } } } : l)) } } }],
  ['Library › TV, folded', 'tidy', async (page) => { await tidyTab(page, 'TV'); await page.waitForSelector('#tidy .tidytvtable .tidytr[title]', { timeout: 5000 }); }, { mock: { folded: true } }],
  ['Library › Audiobooks, folded', 'tidy', async (page) => { await tidyTab(page, 'Audiobooks'); await page.waitForSelector('#tidy .tidyaudiobooktable .tidytr[title]', { timeout: 5000 }); }, { mock: { folded: true, tidy: absMatched } }],
  ['Library › Comics, folded', 'tidy', async (page) => { await tidyTab(page, 'Comics'); await page.waitForSelector('#tidy .tidycomictable .tidytr[title]', { timeout: 5000 }); }, { mock: { folded: true, tidy: comicsChecked } }],
  ['Library › Music, folded', 'tidy', async (page) => { await tidyTab(page, 'Music'); await page.waitForSelector('#tidyTodo .tidyfoldhead[aria-expanded="false"]', { timeout: 5000 }); }, { mock: { folded: true } }],
  ['Library, a library hidden', 'tidy', async (page) => { await page.waitForSelector('#tidy .tidyhidden', { timeout: 5000 }); },
    { mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'comics' ? { ...l, hidden: true } : l)) } } }],
  ['Library › Games, its platforms open', 'tidy', async (page) => { await tidyTab(page, 'Games'); await page.click('#tidyPlatforms .tidyfoldhead'); await page.waitForSelector('#tidyPlatforms .tidyfoldrows li', { timeout: 3000 }); }],
  ...[['games to file', gamesToFile, 'to file'], ['games filed', gamesFiled, 'filed']].map(([state, t, w]) => [`Library › Games, ${state}`, 'tidy',
    async (page) => { await tidyTab(page, 'Games'); await page.waitForSelector(`#tidyGamesFiling :text("${w}")`, { timeout: 5000 }); }, { mock: { folded: true, tidy: t } }]),
  ['Library › Games, RomM not connected', 'tidy', async (page) => { await tidyTab(page, 'Games'); await page.waitForSelector('#tidyRomm button', { timeout: 5000 }); }, { mock: { folded: true, tidy: gamesUnseen } }],
  ['Library › Games, its consoles’ BIOS', 'tidy', async (page) => { await tidyTab(page, 'Games'); await page.click('#tidyPlatforms .tidyfoldhead'); await page.waitForSelector('#tidyPlatforms .tidybiosadd', { timeout: 3000 }); }, { mock: { folded: true, tidy: gamesBiosTidy } }],
  ['Library › Games, what filing would do', 'tidy', async (page) => { await tidyTab(page, 'Games'); await page.click('#tidyGamesFiling button', { timeout: 5000 }); await page.waitForSelector('#tidySheet:not([hidden]) .tidyplangroups', { timeout: 3000 }); }, { mock: { folded: true, tidy: gamesToFile } }],
  ['Library › Games, drive not plugged in', 'tidy', async (page) => { await tidyTab(page, 'Games'); await page.waitForSelector('#tidy .tidystanding', { timeout: 5000 }); },
    { mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)), games: { ...tidy.games, found: false, platforms: [], games: 0 } } } }],
  // Comics (L4): each step, its one row in place; Comic Vine's link back once a check matched something.
  ...[['no Comic Vine key', comicsNoKey, 'Add a Comic Vine key'], ['not checked yet', comicsUnchecked, 'Check your comics against Comic Vine'],
    ['checked', comicsChecked, 'File 196 comics'], ['some left for the next hour', comicsLeft, '60 comics left to check'],
    ['ComicTagger missing', comicsNoTagger, 'File 196 comics'], ['collected editions wait', comicsBooks, '48 comics need a look'], ['filed', comicsFiled, 'Comics filed']].map(([state, t, row]) => [`Library › Comics, ${state}`, 'tidy',
    async (page) => { await tidyTab(page, 'Comics'); await page.waitForSelector(`#tidy li:has-text("${row}")`, { timeout: 5000 }); }, { mock: { tidy: t } }]),
  ['The mirror › Library › Comics, checked', 'tidy', async (page) => { await tidyTab(page, 'Comics'); await page.waitForSelector('#tidyTodoRows .tidygroup:has(h3:text-is("Only on the Mac")) ~ li:has-text("File 196 comics")', { timeout: 5000 }); },
    { mock: { ...mirrorMock, tidy: comicsChecked } }],
  ...[['all keeping up', podsUp, '#tidyDone'], ['two behind', podsBehind, '#tidyTodo li'], ['Audiobookshelf stopped', podsDown, '#tidyTodo li']].map(([state, t, sel]) => [`Library › Podcasts, ${state}`, 'tidy',
    async (page) => { await tidyTab(page, 'Podcasts'); await page.waitForSelector(sel, { timeout: 5000 }); await page.waitForSelector('#tidy .tidypodcasttable .tidytr[title]', { timeout: 5000 }); }, { mock: { tidy: t } }]),
  // What was done, behind the clock: alone, with downloads still waiting and what was filed today, and with nothing.
  ['Library › History', 'tidy', async (page) => { await tidyHistory(page); await page.waitForSelector('#tidyDone li', { timeout: 5000 }); }],
  ['Library › History, all it can list', 'tidy', async (page) => { await tidyHistory(page); await page.waitForSelector('#tidyToday li', { timeout: 5000 }); }, { mock: { tidy: { ...tidy, today: [{ id: 'a1', kind: 'movies', title: 'Heat (1995)', where: 'Movies › Heat (1995)', did: [], from: '/Users/you/Downloads/Heat.1995.mkv', undo: true, at: new Date().toISOString() }], needs: [{ path: '/Users/you/Downloads/half.mkv', name: 'half.mkv', kind: 'movies', why: 'Still downloading', waiting: true }] } } }],
  ['The web page › Library › History', 'tidy', async (page) => { await tidyHistory(page); await page.waitForSelector('#tidyDone li', { timeout: 5000 }); }, { phone: ['companion', 'can-change'] }],
  ['Library › History, nothing yet', 'tidy', async (page) => { await tidyHistory(page); }, { mock: { tidy: { ...tidy, activity: [], today: [], needs: [] } } }],
  ['Library › Podcasts, drive not plugged in', 'tidy', async (page) => { await tidyTab(page, 'Podcasts'); await page.waitForSelector('#tidy .tidystanding', { timeout: 5000 }); },
    { mock: { tidy: { ...tidy, checks: tidy.checks.map((c) => (c.id === 'drive' ? { ...c, ok: false, note: "/Volumes/Hobbies isn't there" } : c)), podcastsFolder: { ...tidy.podcastsFolder, found: false, podcasts: 0, episodes: 0, size: 0 } } } }],
  ...[['match offered', absTidy(null), 'Match titles'], ['books need a look', absMatched, 'need a look']].map(([state, t, row]) => [`Library › Audiobooks, ${state}`, 'tidy',
    async (page) => { await tidyTab(page, 'Audiobooks'); await page.waitForSelector(`#tidy .tidyneeds li:has-text("${row}")`, { timeout: 5000 }); }, { mock: { tidy: t } }]),
  ['Finances › Dashboard, three cards picked a third wide', 'finances', async (page) => {
    // Kept before the page loads: a reload of a file:// page can start with empty storage on a busy machine.
    await page.addInitScript(() => localStorage.setItem('homelab.finances.layout', JSON.stringify({ order: ['now', 'networth', 'latest', 'cashflow'], hidden: [], widths: { networth: 'third', latest: 'third', cashflow: 'third' } })));
    await page.reload();
    await page.waitForSelector('#finRoot .fx-board.arranged .fx-slot[data-card="cashflow"] .card', { timeout: 5000 });
  }],
  ['Finances › Dashboard, being arranged', 'finances', async (page) => {
    await page.click('#finRoot button[aria-label="Arrange the Dashboard"]', { timeout: 5000 });
    await page.waitForSelector('#finRoot .fx-slotmenu', { timeout: 5000 });
    await page.waitForTimeout(300); // the cards glide
  }],
  ['Home, Move apps in', 'status', async (page) => { await page.click('#statusMore', { timeout: 5000 }); await page.evaluate(() => { document.getElementById('moveApps').hidden = false; }); await page.click('#moveApps'); await page.waitForSelector('#cliApps .moverows li', { timeout: 5000 }); },
    { mock: { moveIn: { others: ['my-bot'], apps: [{ id: 'vaultwarden', name: 'Vaultwarden', from: ['vaultwarden'], ready: true }, { id: 'sonarr', name: 'Sonarr', from: ['sonarr'], ready: false, why: ['its /tv is /mnt/shows, but Settings says /srv/media/tv'] }] } } }],
  ['Home, Remove old containers', 'status', async (page) => { await page.click('#statusMore', { timeout: 5000 }); await page.click('#cleanup'); await page.waitForSelector('#cliApps .cleanrows li', { timeout: 5000 }); }],
  ['Finances › Dashboard', 'finances', async (page) => { await page.waitForSelector('#finRoot .fx-card, #finRoot .card', { timeout: 5000 }); }],
  ...['Transactions', 'Budgets', 'Recurring', 'Pay', 'Calendar', 'Accounts', 'Net worth', 'Investments', 'Goals', 'Reports'].map((t) => [`Finances › ${t}`, 'finances', async (page) => { await finTab(page, t); await page.waitForTimeout(300); }]),
  // F13: Everything else opened, a budget rolling over; Budgets' form after From what was spent.
  ['Finances › Budgets, everything else open', 'finances', async (page) => { await finTab(page, 'Budgets'); await page.click('.fx-budgets li:has(.grow > strong:text-is("Everything else")) button', { timeout: 5000 }); await page.waitForSelector('.fx-budgets .fx-restlead', { timeout: 5000 }); },
    { mock: { finances: { ...finances, unbudgeted: { start: '2026-10-01', last: '2026-10-31', spent: 152.4, categories: [{ category: 'Utilities', spent: 95 }, { category: 'Shopping', spent: 44.9 }, { category: '', spent: 12.5 }] }, budgets: finances.budgets.map((b) => (b.category === 'Food' ? { ...b, amount: 640, rolled: 40, left: 490.15 } : b)) } } }],
  ['Finances › Budgets, made from what was spent', 'finances', async (page) => { await finTab(page, 'Budgets'); await page.click('.fx-budgets button:text-is("Edit budgets")', { timeout: 5000 }); await page.click('#finSheet button:text-is("From what was spent")', { timeout: 5000 }); },
    { mock: { finances: { ...finances, budgetIdeas: [{ category: 'Shopping', amount: 120 }, { category: 'Utilities', amount: 100 }, { category: 'Health', amount: 40 }] } } }],
  // A raise ahead: listed under the take-home on Pay, and its rows in the paycheck's form.
  ['Finances › Update balances, two off and why', 'finances', async (page) => { await finAdd(page, 'Update balances', { timeout: 5000 }); await page.fill('#finSheet #bal-chk', '2560.60'); await page.fill('#finSheet #bal-visa', '1300'); await page.waitForSelector('#finSheet .balwhy >> nth=1', { timeout: 5000 }); }, { mock: { ledger: ledgerData } }],
  ['Finances › Pay, by month, every account', 'finances', async (page) => { await finTab(page, 'Pay'); await page.click('.fx-forecast [role=radio]:text-is("By month")', { timeout: 5000 }); await page.click('.fx-forecast button:text-is("Investments and loans")', { timeout: 5000 }); }],
  ['Finances › Pay, its settings and months open', 'finances', async (page) => { await finTab(page, 'Pay › More'); await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 }); await page.$$eval('.fx-paymonth', (ms) => ms.forEach((m) => { m.open = true; })); }],
  ['Finances › Pay, a raise ahead', 'finances', async (page) => { await finTab(page, 'Pay › Income'); await page.waitForSelector('.fx-paychanges li', { timeout: 5000 }); }, { mock: { finances: { ...finances, plan: { ...finances.plan, people: finances.plan.people.map((e) => (e.id === 'jordan' ? { ...e, changes: [{ from: '2026-12-01', net: 2500, gross: 3300 }, { from: '2027-01-01', net: 2650 }] } : e)) } } } }],
  ["Finances › Pay › Jordan's form, pay changes", 'finances', async (page) => { await finTab(page, 'Pay › Income'); await page.click(`.fx-person:has-text("Jordan") button[aria-label="Edit Jordan's pay"]`, { timeout: 5000 }); await page.waitForSelector('#finSheet .chgrow', { timeout: 5000 }); }, { mock: { finances: { ...finances, plan: { ...finances.plan, people: finances.plan.people.map((e) => (e.id === 'jordan' ? { ...e, changes: [{ from: '2026-12-01', net: 2500, gross: 3300 }, { from: '2027-01-01', net: 2650 }] } : e)) } } } }],
  // Bank sync (SimpleFIN, opt-in): connecting, and an account read from the bank.
  ['Finances › From the bank, connecting', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.click('.fx-transactions #fromBank', { timeout: 5000 }); await page.waitForSelector('#finSheet .fx-linkfacts', { timeout: 5000 }); }],
  ['Finances › From the bank', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.click('.fx-transactions #fromBank', { timeout: 5000 }); await page.waitForSelector('#finSheet .importlist li', { timeout: 5000 }); }, { mock: { bankOn: true } }],
  ['Finances › Pay › Try a change, a new bill', 'finances', async (page) => { await finTab(page, 'Pay'); await page.click('.fx-forecast button:text-is("Try a change")', { timeout: 5000 }); await page.click('#finSheet .finway [role=radio]:text-is("A new bill")'); await page.fill('#finSheet label:has-text("Name") input', 'Gym'); await page.fill('#finSheet label:has-text("Amount") input', '100'); await page.waitForSelector('#finSheet .fx-whatiftable tbody tr', { timeout: 5000 }); }],
  ['Finances › Dashboard, worth a look', 'finances', async (page) => { await page.waitForSelector('.fx-insights li', { timeout: 5000 }); }, { mock: { ledger: insightLedger } }],
  ['Finances › Dashboard, to review', 'finances', async (page) => { await page.waitForSelector('.fx-dash .fx-review li', { timeout: 5000 }); }, { mock: { ledger: reviewLedger } }],
  ['Finances › Dashboard, to review, a category\'s menu', 'finances', async (page) => { await page.click('.fx-dash .fx-review li:has-text("Venmo Sam") .fx-cattagbtn', { timeout: 5000 }); await page.waitForSelector('.fx-catmenu .fx-catalways', { timeout: 5000 }); }, { mock: { ledger: reviewLedger } }],
  ['Finances › Accounts, one person\'s', 'finances', async (page) => { await finTab(page, 'Accounts'); await page.click('.fx-whose [role=radio]:nth-of-type(2)', { timeout: 5000 }); }, { mock: { finances: financesTwo } }],
  ['Finances › Net worth, shared', 'finances', async (page) => { await finTab(page, 'Net worth'); await page.click('.fx-whose [role=radio]:text-is("Shared")', { timeout: 5000 }); }, { mock: { finances: financesTwo } }],
  ['Finances › Pay, shared bills', 'finances', async (page) => { await finTab(page, 'Pay › More'); await page.locator('.fx-fair').scrollIntoViewIfNeeded({ timeout: 5000 }); }, { mock: { finances: financesTwo } }],
  ['Finances › Transactions, pending', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.waitForSelector('.fx-txpending li', { timeout: 5000 }); }, { mock: { finances: financesPending } }],
  ['Finances › Transactions, filtered', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.fill('.fx-txsearch', 'groceries'); await page.selectOption('.fx-txfilters select[aria-label="In or out"]', 'out'); await page.waitForSelector('.fx-txchip', { timeout: 5000 }); }],
  ['Finances › Transactions, a transfer to check', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.click('.fx-tocheck button:text-is("Review")', { timeout: 5000 }); await page.waitForSelector('.fx-pairs li', { timeout: 5000 }); }, { mock: { ledger: { ...ledgerData, transactions: [...ledgerData.transactions,
    { id: 'o1', date: '2026-10-28', account: 'chk', amount: -500, payee: 'TRANSFER TO SAVINGS' }, { id: 'i1', date: '2026-10-29', account: 'sav', amount: 500, payee: 'TRANSFER FROM CHECKING' }] } } }],
  ['Finances › Transactions, to review', 'finances', async (page) => { await finTab(page, 'Transactions'); await page.waitForSelector('.fx-review li', { timeout: 5000 }); await page.click('.fx-review li:has-text("Corner Bakery") .fx-cattagbtn'); await page.click('.fx-catmenu .fx-catopt:text-is("Groceries")'); await page.waitForSelector('.fx-review .fx-reviewed', { timeout: 5000 }); }, { mock: { ledger: reviewLedger } }],
  ...['Chase Checking', 'Chase Freedom'].map((name) => [`Finances › Accounts › ${name}`, 'finances', async (page) => { await finTab(page, 'Accounts'); await page.click(`#finRoot .fx-accounts li:has(strong:text-is("${name}")) .rowopen`, { timeout: 5000 }); await page.waitForSelector('#finRoot .fx-register', { timeout: 5000 }); }]),
  ['Settings', 'settings', async (page) => { await page.waitForSelector('#settingsNav', { timeout: 5000 }); }],
  // The owner, Dec 1: × beside each yellow pill on Home, and Apply with × on an app's page.
  ['Home › Your own apps, other containers', 'status', async (page) => { await toStatusPart(page, 'own'); await page.waitForSelector('#otherContainers .boxrow', { timeout: 5000 }); }, { mock: { status: { ...status, unmatched: 2, others: [otherContainers[0], { ...otherContainers[1], watched: true }, { name: 'old-notes', state: 'gone', wrong: 'its container is gone', watched: true }] } } }],
  ["Home › Your own apps, bringing over Uptime Kuma's list", 'status', async (page) => { await toStatusPart(page, 'own'); await page.click('#ownAddresses [data-page="from-uptime-kuma"]', { timeout: 5000 }); await page.waitForSelector('#bringOver button:text-is("Add 3")', { timeout: 5000 }); await page.locator('#bringOver').scrollIntoViewIfNeeded(); }, { mock: { status: { ...status, others: ownAddresses, apps: status.apps.map((a) => (a.id === 'uptime-kuma' ? { ...a, state: 'running' } : a)) }, kuma: { found: [{ name: 'NAS', address: 'nas.local:445' }, { name: 'The allotment society’s website', address: 'https://allotments.example.org/members/welcome' }, { name: 'Printer', address: '192.168.1.60' }], apps: 14, already: 1, left: ['Nightly script', 'DNS'] } } }],
  ['Home › Your own apps, watching an address', 'status', async (page) => { await toStatusPart(page, 'own'); await page.click('#ownAddresses [data-page="addaddress"]', { timeout: 5000 }); await page.fill('#addressName', 'My NAS'); await page.fill('#addressAt', 'nas'); await page.evaluate(() => { window.__MOCK.addressError = 'type a site (https://example.com), a device and port (nas.local:445), or a device alone (192.168.1.1)'; }); await page.press('#addressAt', 'Enter'); await page.waitForSelector('#ownAddresses [role=alert]', { timeout: 5000 }); }, { mock: { status: { ...status, others: ownAddresses } } }],
  ['Home › Overview, a watched container stopped', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusPanel [data-key="own"]', { timeout: 5000 }); }, { mock: { status: { ...status, unmatched: 1, others: [{ ...otherContainers[0], state: 'stopped', since: undefined, wrong: 'stopped (exit code 1)', watched: true }, otherContainers[1]] } } }],
  ['Home › Overview, a yellow warning', 'status', async (page) => { await page.evaluate(() => localStorage.removeItem('homelab.dismissed')); await toStatusPart(page, 'overview'); await page.waitForSelector('#statusPanelCard .ovfix .pillx', { timeout: 5000 }); },
    { mock: { statusOpen: '', status: { ...status, missing: 0, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering).map((a, i) => (i < 3 ? { ...a, settingsChanged: true } : a)) } } }],
  ["An app's page, its problems", 'app:nginx-proxy-manager', async (page) => { await page.waitForSelector('#appLog .problems li', { timeout: 5000 }); await page.locator('#appLog').scrollIntoViewIfNeeded(); }, { mock: { logProblems: { 'nginx-proxy-manager': logTrouble } } }],
  ["An app's page, new settings", 'app:vikunja', async (page) => { await page.evaluate(() => localStorage.removeItem('homelab.dismissed')); await page.waitForSelector('.pagehead .pillact', { timeout: 5000 }); },
    { mock: { status: { ...status, apps: status.apps.map((a) => (a.id === 'vikunja' ? { ...a, state: 'running', health: 'healthy', notAnswering: '', settingsChanged: true } : a)) } } }],
  // The owner, Dec 1, "way less words": Set up your devices… is the way; the per-device list and the router line went.
  ["AdGuard Home's page, the house reaches it", 'app:adguard-home', async (page) => {
    await page.waitForSelector('#appDNS .dnsip', { timeout: 5000 });
    if (await page.locator('#appDNS .dnshow, #appDNS :text("Set it as your router")').count()) throw new Error('the per-device steps are still on the card beside Set up your devices…');
  }, { mock: { homeDNS: dnsReached } }],
  ["AdGuard Home's page on a Mac, Use Tailscale", 'app:adguard-home', async (page) => { await page.waitForSelector('#appDNS button:text-is("Use Tailscale")', { timeout: 5000 }); }, { mock: { homeDNS: dnsOnMac } }],
  ["Home › Overview, the DNS warning on a Mac", 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusDNS', { timeout: 8000 }); },
    { mock: { homeDNS: dnsOnMac, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsOnMac.problem }] } } }],
  ["AdGuard Home's page, the relay answering", 'app:adguard-home', async (page) => { await page.waitForSelector('#appDNS input.switch:checked', { timeout: 5000 }); }, { mock: { homeDNS: { ...dnsReached, relayOn: true } } }],
  ...[['paused', { on: false, until: '2099-01-01T15:42:00Z' }], ['off', { on: false }], ['not answering', { on: false, problem: 'silent' }], ['the sign-in refused', { on: false, problem: 'signin' }]].map(([state, ads]) =>
    [`AdGuard Home's page, ad blocking ${state}`, 'app:adguard-home', async (page) => { await page.waitForSelector('#appAds button', { timeout: 5000 }); }, { mock: { homeDNS: dnsReached, ads } }]),
  ["AdGuard Home's page, setting up the devices", 'app:adguard-home', async (page) => { await page.click('#appDNS button:text-is("Set up your devices…")'); await page.click('#appDNS .dnsnav button:text-is("Next")'); await page.waitForSelector('#appDNS .dnssteps li.now:nth-child(2)', { timeout: 5000 }); }, { mock: { homeDNS: { ...dnsReached, relayOn: true } } }],
  ["AdGuard Home's page, the house can't reach it", 'app:adguard-home', async (page) => { await page.waitForSelector('#appDNS .dnsstate.bad', { timeout: 5000 }); }, { mock: { homeDNS: dnsUnreached } }],
  // Decypharr's Links card: four rows in every state, each a count, yellow when it wants a look; why on hover.
  ["Decypharr's page, Links", 'app:decypharr', async (page) => {
    await page.waitForSelector('#appLinks .linksrows', { timeout: 5000 });
    const rows = await page.locator('#appLinks .linksrows strong').allTextContents();
    if (rows.join('|') !== 'Playing|Broken|On their way|Last checked') throw new Error('the rows read ' + rows.join(', '));
    if (await page.locator('#appLinks .linksword.warn').count()) throw new Error('a word is yellow with all playing');
    if (await page.locator('#appLinks button').count()) throw new Error('a button with nothing to fix');
    if (!(await page.locator('#appLinks :text("1,104")').count())) throw new Error('1104 is not written 1,104');
  }, { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksPlaying } }],
  ["Decypharr's page, Links, some broken", 'app:decypharr', async (page) => {
    await page.waitForSelector('#appLinks .linksword.warn', { timeout: 5000 });
    const rows = await page.locator('#appLinks .linksrows strong').allTextContents();
    if (rows.length !== 4) throw new Error('the card has ' + rows.length + ' rows with some broken, not the same four');
    if ((await page.locator('#appLinks li:has-text("Broken") button:text-is("Fix")').count()) !== 1 || (await page.locator('#appLinks button').count()) !== 1) throw new Error('no one Fix beside Broken');
  }, { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksBroken } }],
  ["Decypharr's page, Links, check held", 'app:decypharr', async (page) => {
    await page.waitForSelector('#appLinks .linksword.warn:text-is("Held")', { timeout: 5000 });
    if (await page.locator('#appLinks :text("1,104")').count()) throw new Error("a held check's outage counts show as broken links");
  },
    { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksHeld } }],
  ["Decypharr's page, Links, not checked", 'app:decypharr', async (page) => { await page.waitForSelector('#appLinks .linksword.warn:text-is("Off")', { timeout: 5000 }); },
    { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksUnchecked } }],
  ["Decypharr's page, Links, protection off", 'app:decypharr', async (page) => { await page.waitForSelector('#appLinks li:has-text("Link protection")', { timeout: 5000 }); },
    { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksUnprotected } }],
  ...[['on', playerOn, '1,462 links'], ['not answering', playerDown, 'Not answering'], ['with links it can’t play', playerLost, '3 don’t play']].map(([state, links, says]) =>
    [`Decypharr's page, the homelab's own player ${state}`, 'app:decypharr', async (page) => { await page.waitForSelector(`#appLinks li:has-text("Play without Decypharr") :text-is("${says}")`, { timeout: 5000 }); },
      { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links } }]),
  ...[['opened', '', films, 'No films tried yet'], ['found', 'a', films, 'Heat (1995)'], ['not found', 'zzz', films, 'Not found'], ['the library away', '', undefined, 'The library can’t be read right now.']].map(([state, words, list, says]) =>
    [`Decypharr's page, Try one film, ${state}`, 'app:decypharr', async (page) => {
      await page.click('#filmsOpen', { timeout: 5000 });
      if (words) { await page.fill('#filmsSheet input', words); await page.keyboard.press('Enter'); }
      await page.locator('#filmsSheet').getByText(says, { exact: true }).waitFor({ timeout: 5000 });
    }, { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: playerNew, films: list } }]),
  ["Decypharr's page, Links, none yet", 'app:decypharr', async (page) => { await page.waitForSelector('#appLinks .linksword:text-is("Not yet")', { timeout: 5000 }); },
    { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksNone } }],
  ["Decypharr's page, Links, not answering", 'app:decypharr', async (page) => {
    await page.waitForSelector('#appLinks .linksword.warn:text-is("Not answering")', { timeout: 5000 });
    if ((await page.locator('#appLinks .linksrows strong').count()) !== 4) throw new Error('the card lost its four rows when Decypharr did not answer');
    if ((await page.locator('#appLinks .linksword:text-is("—")').count()) !== 3) throw new Error('counts show for a Decypharr that did not answer');
  }, { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksDown } }],
  ["Decypharr's page, Links reading", 'app:decypharr', async (page) => { await page.waitForSelector('#appLinks :text("Reading…")', { timeout: 5000 }); },
    { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksPlaying, linksMs: 60000 } }],
  ["Decypharr's page, Links can't be read", 'app:decypharr', async (page) => { await page.waitForSelector('#linksError', { timeout: 5000 }); },
    { mock: { status: runningToo('decypharr', 'sonarr', 'radarr') } }],
  // Only Decypharr's page has it.
  ["Sonarr's page has no Links", 'app:sonarr', async (page) => {
    await page.waitForSelector('#appPage .pagehead', { timeout: 5000 });
    if (await page.locator('#appLinks').count()) throw new Error("the Links card shows on Sonarr's page");
  }, { mock: { status: runningToo('decypharr', 'sonarr', 'radarr'), links: linksPlaying } }],
  // Syncthing's and CouchDB's Notes card: each vault's word, yellow when something needs a look; the ID a click away.
  ["Syncthing's page, Notes", 'app:syncthing', async (page) => {
    await page.waitForSelector('#appNotes .notesvaults', { timeout: 5000 });
    const words = await page.locator('#appNotes .notesword').allTextContents();
    if (words.join('|') !== 'Up to date|iPhone offline|2 conflicts') throw new Error('the vaults read ' + words.join(', '));
    if (await page.locator('#appNotes .notesword.warn').count() !== 2) throw new Error('the offline and conflicts words are not yellow');
    if (await page.locator('#appNotes .notesvaults :text-is("Notes"), #appNotes .notesvaults :text-is("Ideas")').count()) throw new Error("LiveSync's vaults show on Syncthing's page");
    if (await page.locator('#appNotes .notesqr').count()) throw new Error("this computer's ID shows before a click");
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView } }],
  ["Syncthing's page, Notes, a device asks to join", 'app:syncthing', async (page) => { await page.waitForSelector('#appNotes .notespending button:text-is("Accept")', { timeout: 5000 }); },
    { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesAsked } }],
  ["Syncthing's page, Notes, this computer's ID", 'app:syncthing', async (page) => {
    await page.click('#appNotes .notesid button:text-is("Show")');
    await page.waitForSelector('#appNotes .notesqr img', { timeout: 5000 });
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView } }],
  ["Syncthing's page, no vaults", 'app:syncthing', async (page) => { await page.waitForSelector('#notesEmpty', { timeout: 5000 }); },
    { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesNone } }],
  ["Syncthing's page, Notes reading", 'app:syncthing', async (page) => { await page.waitForSelector('#appNotes :text("Reading…")', { timeout: 5000 }); },
    { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView, notesMs: 60000 } }],
  ["Syncthing's page, Notes can't be read", 'app:syncthing', async (page) => { await page.waitForSelector('#notesError', { timeout: 5000 }); },
    { mock: { status: runningToo('syncthing', 'couchdb') } }],
  // Add a vault: the name typed in, Add and Cancel at the end; on CouchDB's page, the Terminal command for the iPad after.
  ["Syncthing's page, Notes, adding a vault", 'app:syncthing', async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    await page.fill('#appNotes .notesname input', 'Garden');
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView } }],
  ["Syncthing's page, no vaults, adding one", 'app:syncthing', async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    await page.fill('#appNotes .notesname input', 'Journal');
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesNone } }],
  ["CouchDB's page, Notes, a name taken", 'app:couchdb', async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    await page.fill('#appNotes .notesname input', 'ideas');
    await page.waitForSelector('#appNotes :text("There is one by that name")', { timeout: 3000 });
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView } }],
  ["CouchDB's page, Notes, a vault added", 'app:couchdb', async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    await page.fill('#appNotes .notesname input', 'Work notes');
    await page.click('#appNotes .notesadd button:text-is("Add")');
    await page.waitForSelector('#appNotes :text("Work notes on the iPad")', { timeout: 5000 });
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView } }],
  ["CouchDB's page, Notes", 'app:couchdb', async (page) => {
    await page.waitForSelector('#appNotes .notesvaults', { timeout: 5000 });
    if (await page.locator('#appNotes .notesaddr').count()) throw new Error("CouchDB's address shows on the card as well as the page's head");
    const words = await page.locator('#appNotes .notesword').allTextContents();
    if (words.join('|') !== 'Up to date|Syncing') throw new Error('the vaults read ' + words.join(', '));
    if (await page.locator('#appNotes .notesid, #appNotes .notespending').count()) throw new Error("Syncthing's ID or Accept shows on CouchDB's page");
  }, { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesView } }],
  // The restore test's outcomes (the owner, Dec 20): Not ready yet and Failed, each with its card.
  ['Home › Backups › restore test not ready', 'backups', async (page) => { await page.click('#restoreTest', { timeout: 5000 }); await page.waitForSelector('#backupTitle:text-is("Not ready yet")', { timeout: 5000 }); }, { mock: { restoreSkip: 'Homelab Stack Data: too few settled files yet' } }],
  ['Home › Backups › restore test failed', 'backups', async (page) => { await page.click('#restoreTest', { timeout: 5000 }); await page.waitForSelector('#restoreTile .value.bad', { timeout: 5000 }); }, { mock: { homelabFails: { 'restore-test': 'Duplicati is not answering' } } }],
  ['Home › Backups › what roll backs set aside', 'backups', async (page) => { await page.click('#asides summary', { timeout: 5000 }); await page.locator('#asides').scrollIntoViewIfNeeded(); }, { mock: { backups: { ...backups, asides } } }],
  ['Home › Backups › deleting what a roll back set aside', 'backups', async (page) => { await page.click('#asides summary', { timeout: 5000 }); await page.click('#asides li:has-text("Memos") button'); await page.waitForSelector('#asideSheet:not([hidden])', { timeout: 5000 }); }, { mock: { backups: { ...backups, asides } } }],
  ...[['not set up', copyOff], ['made', copyOn], ['being made', copyDoing], ['waiting for an answer', copyHeld], ['its drive away', { ...copyOn, connected: false }]].map(([how, secondCopy]) =>
    [`Home › Backups › second copy, ${how}`, 'backups', async (page) => { await page.locator('#secondCopy').scrollIntoViewIfNeeded({ timeout: 5000 }); }, { mock: { secondCopy } }]),
  ['Home › Backups › setting up the second copy', 'backups', async (page) => { await page.click('#secondCopy button:text-is("Set up…")', { timeout: 5000 }); await page.waitForSelector('#copySheet:not([hidden])', { timeout: 5000 }); }, { mock: { secondCopy: copyOff } }],
  ['Home › Backups › a move in that lacks folders', 'backups', async (page) => { await page.waitForSelector('#moveLeft #moveOn', { timeout: 5000 }); await page.locator('#moveOn').scrollIntoViewIfNeeded(); }, { mock: { moveLeft: { from: 'the old Mac', missing: [{ key: 'MEDIA_ROOT', what: 'the media drive', path: '/Volumes/Media' }, { key: 'KIWIX_ZIM_ROOT', what: "Kiwix's library", path: '/Volumes/Archive/Offline library/Kiwix' }] } } }],
  // Test everything (the owner, Dec 27): what passed by kind, and what needs you.
  ['Home › More › Test everything', 'status', async (page) => { await page.click('#statusMore', { timeout: 5000 }); await page.click('#testAll'); await page.waitForSelector('#testSheet .testkind', { timeout: 5000 }); await page.click('#testSheet .testkind >> nth=0'); },
    { mock: { checkNow: { lastRun: new Date().toISOString(), checks: 4, names: ['vikunja', 'paperless', 'disk space (Hobbies)', 'website certificate'], failing: [{ name: 'website certificate', problem: 'it runs out in 5 days', since: new Date().toISOString(), found: true }], pending: 0, week: {} } } }],
  // An app's Store page (the owner, Dec 20: Open WebUI's head and facts stacked over each other).
  ['Store › Open WebUI', 'status', async (page) => { await findApp(page, 'Open WebUI'); await installSheet(page, 'open-webui'); await page.waitForSelector('#storeNotes .storeworks', { timeout: 5000 }); },
    { mock: { status: { ...status, apps: status.apps.filter((a) => a.id !== 'open-webui') }, guides: { 'open-webui': storeGuide } } }],
  ['Store › Open WebUI, installed', 'status', async (page) => { await findApp(page, 'Open WebUI'); await installSheet(page, 'open-webui'); await page.waitForSelector('#storeNotes .storeworks', { timeout: 5000 }); await page.click('#installBtn:not([disabled])', { timeout: 5000 }); await page.waitForSelector('#installClose', { timeout: 8000 }); },
    { mock: { status: { ...status, apps: status.apps.filter((a) => a.id !== 'open-webui') }, guides: { 'open-webui': storeGuide } } }],
];
// The system's screens in the app's smallest window too (app/window.go's minWidth and minHeight).
const smallest = (screen) => (['tidy', 'finances'].includes(screen) ? [] : [[860, 560]]);
const layoutSmokes = layoutScreens.flatMap(([label, screen, go, extra]) => [[1280, 800], [1024, 720], ...smallest(screen)].map(([w, h]) => ({
  name: `Layout: ${label} at ${w}×${h}`, screen, ...(extra || {}), run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await go(page);
    await page.waitForTimeout(250);
    await assertCleanLayout(page, layoutAllow[label] || {});
    // The whole screen in the picture a pull request shows (SMOKE_SHOTS): the window made tall enough to hold it.
    if (process.env.SMOKE_SHOTS) await page.setViewportSize({ width: w, height: Math.max(h, await page.evaluate(() => document.querySelector('main').scrollHeight + 60)) });
  } })));
// Where a screen may break a rule on purpose, and why.
// The menu floats over what is under it, past the card's end when its row is the last but one.
const layoutAllow = { 'Finances › Budgets, covering one gone over': { allow: ['.fx-cover .menu'] } };
const webLayoutScreens = [
  ['All apps, its stacks', 'status', toStacks, { mock: withOwnStack }],
  ['New stack', 'status', async (page) => { await newStack(page); await page.fill('#stackName', 'Cloud'); await page.check('#stackSheet input[data-app="nextcloud"]'); }],
  ['A stack you made', 'status', (page) => stackPage(page, 'cloud'), { mock: withOwnStack }],
  ['An app to add, with its notes', 'status', async (page) => { await toStatusPart(page, 'network'); await page.click('.cattile.toadd[data-app="tailscale"]', { timeout: 5000 }); await page.locator('.storeabout').waitFor({ timeout: 5000 }); },
    { mock: { guides: { ...guides, tailscale: guides.kopia } } }],
  ["The proxy's page, what CrowdSec stopped", 'app:nginx-proxy-manager', async (page) => { await page.locator('#appStopped li').first().waitFor({ timeout: 5000 }); await page.locator('#appStopped').scrollIntoViewIfNeeded(); }],
  ['Home', 'status', async (page) => { await toStatusPart(page, 'overview'); await page.waitForSelector('#statusApps', { timeout: 8000 }); }],
  ['Backups', 'backups', async (page) => { await page.waitForSelector('#backupRows tr.copy.stale', { timeout: 5000 }); }],
  ['Backups, three that failed and everything open', 'backups', async (page) => { await page.click('tr.copygroup.fresh .foldbtn', { timeout: 5000 }); await page.click('#dupCard .jobsfold summary'); }, { mock: { duplicatiJobs: duplicatiJobs.map((j) => (/AppData|Databases|Photos/.test(j.name) ? { ...j, state: 'failed', why: "Couldn't read a backup file", fix: 'Back up now fetches it again first. If it fails again, open Proton Drive on the Mac and let it finish syncing.' } : j)) } }],
  ['Subscriptions', 'status', async (page) => { await toStatusPart(page, 'subscriptions'); await page.waitForSelector('#subNow .subtab', { timeout: 5000 }); }],
  // Every password still to save, in one list (the owner's iPad, Dec 25).
  ['Save your passwords', 'status', async (page) => { await page.click('#worthDoingCard button:text-is("Save them")', { timeout: 8000 }); await page.waitForSelector('.tosave li', { timeout: 5000 }); }, { mock: { setup: [
    { id: 'password-manager', title: "3 passwords aren't in your password manager yet", why: 'x', state: 'todo', stage: 3, home: true, keep: [
      { app: 'duplicati', key: 'DUPLICATI_PASSPHRASE', label: 'Duplicati: passphrase', recovery: true }, { app: 'sonarr', key: 'app:sonarr', label: 'Sonarr: its API key', recovery: false }, { app: 'vaultwarden', key: 'VAULTWARDEN_ADMIN_TOKEN', label: 'Vaultwarden: admin page password', recovery: false }] }] } }],
  ['Setup', 'setup', async (page) => { await page.waitForSelector('#checklist li.grouphead[data-stage]', { timeout: 5000 }); }],
  ["What's new, the last update", 'settings', async (page) => { await webSettingsPage(page, 'This Mac'); await page.click('#showWhatsNew', { timeout: 5000 }); await page.waitForSelector('#whatsNewSheet .newsgroup.fixed', { timeout: 3000 }); }, { mock: { wizard: { ready: false, last: lastUpdate } } }],
  ["Home's list, a domain about to run out", 'status', async (page) => { await page.click('#statusCount', { timeout: 8000 }); await page.waitForSelector('#numbersSheet li:has-text("Runs out Mar 3")', { timeout: 8000 }); }, { mock: { status: proxied, watchdog: domainNear } }],
  ['Settings › This Mac, an update waiting', 'settings', async (page) => { await webSettingsPage(page, 'This Mac'); await page.waitForSelector('#updateWizard', { timeout: 5000 }); }, { mock: { wizard: { ready: true, version: '0.72.0' } } }],
  ['Add files, a photo and a paper waiting', 'status', async (page) => {
    await page.evaluate(() => dispatchEvent(new Event('homelab:drop')));
    await page.setInputFiles('.dropbox input[type=file]', [{ name: 'IMG_20271224_a_long_name_from_a_camera.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('x') }, { name: 'Lease.pdf', mimeType: 'application/pdf', buffer: Buffer.from('x') }], { timeout: 5000 });
    await page.waitForSelector('.droplist li:nth-child(2)', { timeout: 5000 });
  }, { mock: { addPlaces: { 'IMG_20271224_a_long_name_from_a_camera.jpg': { to: ['immich-server', 'paperless'], wants: '' }, 'Lease.pdf': { to: [], wants: 'Paperless-ngx' } } } }],
  ["Syncthing's page, the Obsidian vaults", 'app:syncthing', async (page) => { await page.click('#appNotes .notesid button:text-is("Show")', { timeout: 5000 }); await page.waitForSelector('#appNotes .notesqr', { timeout: 5000 }); },
    { mock: { status: runningToo('syncthing', 'couchdb'), notes: notesAsked } }],
  ["AdGuard Home's page", 'app:adguard-home', async (page) => { await page.locator('#appDNS .dnsip').scrollIntoViewIfNeeded({ timeout: 5000 }); }, { mock: { homeDNS: dnsReached } }],
  ['Home, after a crash', 'status', async (page) => { await page.waitForSelector('#crashNote:not([hidden])', { timeout: 8000 }); }, { mock: { crash: { who: 'the app', when: hoursAgo(20) } } }],
  ['Home, the DNS warning', 'status', async (page) => { await page.waitForSelector('#statusDNS', { timeout: 8000 }); },
    { mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } } }],
  ...['analytics', 'subscriptions', 'backups', 'network'].map((part) => [`Home › ${part}`, 'status', async (page) => { await toStatusPart(page, part); await page.waitForTimeout(500); }]),
  ["An app's page", 'app:vikunja', async (page) => { await page.waitForSelector('.pagehead', { timeout: 5000 }); }],
  ["Settings › People, a person's sheet", 'settings', async (page) => { await webSettingsPage(page, 'People'); await page.click('#household .boxrow:has-text("Anna")', { timeout: 5000 }); await page.waitForSelector('#personSheet'); }, { mock: household }],
  ...['General', 'This Mac', 'Storage', 'Devices', 'Alerts'].map((name) => [`Settings › ${name}`, 'settings', async (page) => { await webSettingsPage(page, name); }]),
  ...['Overview', 'Music', 'Inbox'].map((t) => [`Library › ${t}`, 'tidy', async (page) => { if (t !== 'Overview') await tidyTab(page, t); await page.waitForSelector('#tidy.active :is(.card, .setgroup)', { timeout: 5000 }); await page.waitForTimeout(300); }]),
  ['Library › Needs a look, downloads Radarr or Sonarr read otherwise', 'tidy', async (page) => { await page.waitForSelector('#tidy .tidyneedslook li:has-text("Sonarr says")', { timeout: 5000 }); }, { mock: { tidy: arrNeeds } }],
  ['Library, Fix all’s card', 'tidy', async (page) => { await page.waitForSelector('#tidyFix', { timeout: 5000 }); }, { mock: fixMock(fixFound) }],
  ...[['found', fixFound, openFix], ['done', fixDone, openFix], ['running', fixFound, startFix]].map(([w, f, go]) => [`Library, Fix all’s sheet, ${w}`, 'tidy', go, { mock: { ...fixMock(f), tidyHold: w === 'running' } }]),
  // F12: Goals joined Plan, Investments Net worth; four in each row of the phone's tabs.
  // An iPad or a laptop draws Finances as the desktop app does (its menu in the sidebar); a phone keeps the tabs.
  ...['Dashboard', 'Transactions'].map((t) => [`Finances › ${t}`, 'finances', async (page) => { await finTab(page, t, { timeout: 5000 }); await page.waitForTimeout(300); }, { phone: ['companion', 'finances', 'can-change'] }]),
  ...['Goals', 'Investments', 'Calendar'].map((t) => [`Finances › ${t}`, 'finances', async (page) => { await finTab(page, t, { timeout: 5000 }); await page.waitForTimeout(300); }, { phone: ['companion', 'finances'] }]),
  // A household member's own Homelab (web/src/phone/mine).
  ["A member's Home, an app not working", 'status', async (page) => { await page.waitForSelector('#mineHome .mineapp.stuck', { timeout: 5000 }); }, { phone: ['companion', 'finances'], mock: { person: 'anna', mineApps: ['immich-server', 'jellyfin', 'mealie', 'vaultwarden', 'seerr'], stuck: ['mealie'] } }],
  ["A member's Edit", 'status', async (page) => { await page.click('#mineHome button:has-text("Edit")', { timeout: 5000 }); await page.waitForSelector('#mineEditSheet .minerow'); }, { phone: ['companion', 'finances'], mock: { person: 'anna', mineApps: ['immich-server', 'jellyfin', 'mealie'] } }],
  ["A member's Library", 'tidy', async (page) => { await page.waitForSelector('#mineLibrary .minecovers li', { timeout: 5000 }); }, { phone: ['companion', 'finances'], mock: { person: 'anna', mineApps: ['jellyfin'] } }],
  ...[['to free', space], ['running', spaceRunning], ['done', spaceDone]].map(([w, x]) => [`Library › TV, Free up space, ${w}`, 'tidy', async (page) => {
    await tidyTab(page, 'TV'); await page.waitForSelector(x.running ? '#tidySpace' : '#tidyTodo', { timeout: 5000 }); }, { mock: { folded: false, ...withSpace(x) } }]),
];
// Safari's page on an iPhone Duo with its controls showing (WebKit, Safari 27.1): closed, closed and turned, open,
// open and turned. A half of the open screen (385×571) is the closed one within 9 px.
const duo = [[382, 580], [594, 368], [669, 867], [951, 585]];
const webLayoutSmokes = webLayoutScreens.flatMap(([label, screen, go, extra]) => [[390, 844], [768, 1024], [820, 1180], [1180, 820], ...duo].map(([w, h]) => ({
  name: `Layout: the web page's ${label} at ${w}×${h}`, screen, phone: ['companion', 'can-change'], ...(extra || {}), run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await go(page);
    await page.waitForTimeout(250);
    await assertCleanLayout(page, {});
    // On a phone a pop-up is as wide as the screen and stands on its bottom edge.
    const off = w > 700 ? [] : await page.evaluate(() => [...document.querySelectorAll('.panel.sheet:not([hidden])')].filter((s) => s.checkVisibility()).map((s) => [s.id, s.getBoundingClientRect()])
      .filter(([, r]) => r.left > 0.5 || r.right < innerWidth - 0.5 || r.bottom < innerHeight - 0.5).map(([id, r]) => `${id}: ${Math.round(r.left)}–${Math.round(r.right)} of ${innerWidth}, ends at ${Math.round(r.bottom)} of ${innerHeight}`));
    if (off.length) throw new Error('a pop-up short of an edge: ' + off.join('; '));
    if (process.env.SMOKE_SHOTS) await page.setViewportSize({ width: w, height: Math.max(h, await page.evaluate(() => document.querySelector('main').scrollHeight + 60)) });
  } })));

export { assertCleanLayout, layoutAllow, layoutScreens, layoutSmokes, popupsWhole, safariBars, webLayoutScreens, webLayoutSmokes };
