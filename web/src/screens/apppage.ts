import { inTurn } from '../job/queue';
import { mountAppPage } from '../page/AppPage';
import type { AppPageActions, Day } from '../page/types';
import { stateOf } from '../status/AppList';
import { icons, readIcon } from '../status/appIcons';
import { stoppedNext } from '../status/stopFor';
import { appActions, appsBusyNow, cliFlow, dnsRelayer, pageOpener, pendingOf, pickStatusPart, statusById, statusCrumb, statusData, unkept, unkeptChanged, watchRows } from './status';
import { backupsData } from './backups';
import { renewCertificate } from '../status/clearNumbers';
import { moveInFlow, showWayIn } from '../status/commandSheet';
import { catalog, connectApps } from './choose';
import { usedByPeople } from '../settings/household';
import { showSettings, showSettingsPage } from './settings';
import { navigate, show } from '../app';
import { $, $1, go, mayChange, minute, remote, showError, thisMachine } from '../core';
import { dayText } from '../format';
import { mirrored } from '../mirror';

// The app shown, and what was read for it.
let id = '';
let usage: docker.Stat | null | undefined;
let disk: number | undefined;
let watch: health.Summary | null = null;
let household: people.Person[] | null = null;
let explainer = '';
// The proxy's and CrowdSec's pages say what CrowdSec stopped today.
const guards = new Set(['nginx-proxy-manager', 'crowdsec']);
let stopped: crowdsec.Protection | null | 'reading' = 'reading';
// qBittorrent's page says whether its downloads leave only through the VPN
// (on this computer: the phone has no such call).
let privacy: wiring.Privacy | null | 'reading' = 'reading';
const privateApp = 'qbittorrent';
// AdGuard Home's page says which address to give the phones and computers, and whether the house reaches it
// (the owner, Nov 30: "make it easy for me to locate the DNS"). On this computer: the phone has no such call.
let homeDNS: dnsguard.Devices | null | 'reading' = 'reading';
const dnsApp = 'adguard-home';
// Its page says whether ads are blocked, too, and pauses it for a while.
let ads: core.Blocking | null | 'reading' = 'reading';
// Jellyfin's, Navidrome's and Decypharr's pages say how many play something from it, and ask before a Restart.
let playing = 0;
const players = new Set(['jellyfin', 'navidrome', 'decypharr']);
const playingNow = async () => {
  const of = id;
  if (!players.has(of)) return;
  let n = 0;
  try { n = await go().Playing(of); } catch { /* it can't say: nothing is claimed */ }
  if (id !== of || n === playing) return;
  playing = n;
  draw();
};
// While its page is open and looked at: a film can begin after the page did.
setInterval(() => { if (shown() && !document.hidden) void playingNow(); }, 30000);
const adsNow = async () => {
  try { ads = await go().AdBlocking(); } catch { ads = null; }
  if (id === dnsApp) draw();
};
// Syncthing's and CouchDB's pages list the Obsidian vaults that sync through each (homelab notes status). The
// web page reads them too; the phone has no such call.
let notesView: companion.NotesView | null | 'reading' = 'reading';
const notesApps = new Set(['syncthing', 'couchdb']);
const notesNow = async () => {
  try { notesView = await go().Notes(); } catch { notesView = null; }
  if (notesApps.has(id)) draw();
};
// Decypharr's page says how its links stand (homelab links). On this computer: the phone has no such call.
let linksView: app.LinksView | null | 'reading' = 'reading';
const linksApp = 'decypharr';
// The relay being switched, until the house's DNS settles: 'on' or 'off', '' when not.
let relaySwitching: '' | 'on' | 'off' = '';
const homeDNSNow = async () => {
  try { homeDNS = await go().HomeDNS(); } catch { homeDNS = null; }
  if (id === dnsApp) draw();
};
/** AdGuard Home's switch, and Home's button: the house's DNS answered by this computer itself (homelab adguard relay
 * on|off). It shows Turning on… and asks again every 2 seconds until the house's DNS answers, the relay says why it
 * can't, or 40 seconds pass. */
export async function setRelay(on: boolean) {
  relaySwitching = on ? 'on' : 'off';
  draw();
  try {
    await inTurn(on ? 'Answering the house’s DNS' : 'Stopping the DNS relay', () => go().Homelab(on ? 'dns-relay-on' : 'dns-relay-off', '', false));
    for (let i = 0; i < 20; i++) {
      await new Promise((r) => setTimeout(r, 2000));
      await homeDNSNow();
      const d = homeDNS;
      if (d && d !== 'reading' && (on ? d.relayOn && (d.lanAnswers || !!d.relayProblem) : !d.relayOn)) break;
    }
  } catch (e) { showError(e); }
  relaySwitching = '';
  await homeDNSNow();
}
/** Home's button: AdGuard Home's page, with the relay turning on in front of you. */
export function answerHouse() {
  openApp(dnsApp);
  void setRelay(true);
}
// Its settings switched since the click, by app, until Status says so.
const switching: Record<string, Record<string, boolean>> = {};
async function setSetting(appId: string, setting: string, on: boolean) {
  switching[appId] = { ...switching[appId], [setting]: on };
  draw();
  try { await inTurn(`${statusById[appId]?.name || appId}: ${setting}`, () => go().SetAppSetting(appId, setting, on)); } catch (e) { showError(e); }
  await statusData.load().catch(() => {});
  const { [setting]: _, ...rest } = switching[appId] || {};
  switching[appId] = rest;
  draw();
}

// Each app's icon as last read; the Go side keeps them and asks the app once a week.

const shown = () => !!id && $('app').classList.contains('active');

/** The app whose page this is (Back and Forward keep it with the page). */
export const openedApp = () => id;

/** Opens an app's page, from its row or the app's --screen app:<id>. */
export function openApp(appId: string) {
  if (appId !== id) { usage = undefined; disk = undefined; household = null; playing = 0; stopped = 'reading'; privacy = 'reading'; homeDNS = 'reading'; ads = 'reading'; notesView = 'reading'; linksView = 'reading'; }
  id = appId;
  navigate('app');
  const h1 = $1('#app h1');
  if (h1) { h1.tabIndex = -1; h1.focus({ preventScroll: true }); }
  $('app').scrollIntoView?.({ block: 'start' });
}
pageOpener.open = openApp;
dnsRelayer.answer = answerHouse;

/** Reads what the page shows again (picking it, ⌘R). */
export function refreshApp() {
  if (!id) return show('status');
  draw();
  readIconOf(id);
  readUsage();
  readRest();
  if (id === dnsApp) void adsNow();
  void playingNow();
  backupsData.fresh(minute);
}

// The week's bars: the last seven days, oldest first, from the watchdog's
// runs per day.
function week(): Day[] {
  const runs = watch?.days?.[id] || {};
  const out: Day[] = [];
  for (let i = 6; i >= 0; i--) {
    const d = new Date();
    d.setDate(d.getDate() - i);
    const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    const [ok, all] = runs[key] || [0, 0];
    out.push({ letter: dayText(d, { weekday: 'narrow' }), name: dayText(d, { weekday: 'long', day: 'numeric', month: 'short' }), weekday: dayText(d, { weekday: 'long' }), ok, all, today: i === 0, date: d });
  }
  return out;
}

async function readUsage() {
  const at = id;
  let stats: docker.Stat[] = [];
  try { stats = (await go().Usage()) || []; } catch { /* the runtime is down: none */ }
  if (at !== id) return;
  usage = stats.find((s) => s.name === id) || null;
  draw();
}
// docker stats measures over a second or two: every 10 seconds while the page shows.
setInterval(() => { if (!document.hidden && shown()) readUsage(); }, 10000);

async function readIconOf(of: string) {
  if ((await readIcon(of)) && of === id) draw();
}

async function readRest() {
  const at = id;
  const [w, st, ppl, ex, pr, pv, dn, nt, lk] = await Promise.allSettled([go().Watchdog(), go().Storage(), go().People(), go().Explainer(), guards.has(at) ? go().Protection() : Promise.resolve(null),
    at === privateApp ? go().DownloadsPrivate() : Promise.resolve(null), at === dnsApp ? go().HomeDNS() : Promise.resolve(null),
    notesApps.has(at) ? go().Notes() : Promise.resolve(null),
    at === linksApp ? go().Links() : Promise.resolve(null)]);
  if (at !== id) return;
  stopped = pr.status === 'fulfilled' ? pr.value : null;
  privacy = pv.status === 'fulfilled' ? pv.value : null;
  homeDNS = dn.status === 'fulfilled' ? dn.value : null;
  notesView = nt.status === 'fulfilled' ? nt.value : null;
  linksView = lk.status === 'fulfilled' ? lk.value : null;
  watch = w.status === 'fulfilled' ? w.value : null;
  disk = st.status === 'fulfilled' ? st.value?.apps?.find((x) => x.app === id)?.bytes : undefined;
  household = ppl.status === 'fulfilled' ? (ppl.value || []).filter((p) => never(p.removed) && (!p.apps?.length || p.apps.includes(id))) : null;
  explainer = ex.status === 'fulfilled' ? ex.value || '' : '';
  draw();
}
const never = (t?: string) => !t || t.startsWith('0001-');
const onCompanion = () => document.documentElement.classList.contains('companion');
// The dot on its ⚙ follows a Saved tick in its sign-in details.
unkeptChanged.add(() => draw());

/** Where a known problem's button goes (internal/logwatch, Fix). */
function fixes(a: api.AppStatus, to: string): ReturnType<AppPageActions['fix']> {
  const [what, of] = to.split(':');
  switch (what) {
    case 'setting': return () => showSettings([of]);
    case 'page': return () => { navigate('settings'); showSettingsPage(of); };
    case 'app': return statusById[of] && of !== a.id ? () => pageOpener.open(of) : undefined;
    case 'connect': return remote() ? 'host' : () => { void connectApps(); };
    case 'renew': return mayChange() ? () => renewCertificate() : undefined;
    case 'setup': return remote() ? 'host' : () => navigate('setup');
    case 'backups': return () => navigate('backups');
    case 'restart': return () => appActions.act(a, 'restart');
  }
  return undefined;
}

/** One film to the homelab's own player, or back (Try one film); the card's count after. Why it failed is the sheet's to say. */
async function filmTo(title: string, action: string, f: links.Film) {
  const at = id;
  await inTurn(title, () => go().Homelab(action, f.path, true));
  try { const read = await go().Links(); if (at === id) { linksView = read; draw(); } } catch { /* the film went; the count waits for the next look */ }
}

function draw() {
  if (!id) return;
  const a = statusById[id];
  if (!a) {
    // Not in the last Status (removed, or the runtime is down): back to Status.
    if (shown() && statusData.value) { mountAppPage($('appPage'), null); show('status'); }
    return;
  }
  const entry = catalog?.apps.find((c) => c.id === id);
  const companion = document.documentElement.classList.contains('companion');
  mountAppPage($('appPage'), {
    a, entry, unkept: unkept?.[id] || 0, state: stateOf(a, new Set(statusData.value?.batteryPaused || []), statusData.value?.stopped || {}), pending: pendingOf(id), busy: appsBusyNow(),
    next: stoppedNext(a, statusData.value?.stopped?.[id], (statusData.value?.batteryPaused || []).includes(id)),
    usage: a.state === 'running' ? usage : undefined, disk, days: week(), watching: !!watch && !never(watch.lastRun), outages: watch ? (watch.outages ? watch.outages[id] || [] : undefined) : undefined, switching: switching[id] || {},
    backup: backupsData.value || null,
    people: usedByPeople(a, entry) && household ? household : null,
    icon: icons[id] || '', explainer, playing: a.state === 'running' ? playing : 0,
    machine: thisMachine.replace(/^This/, 'this'), companion,
    stopped: guards.has(id) ? stopped : undefined,
    privacy: id === privateApp ? privacy : undefined,
    // On the web page once it's read: over plain http, or on a wall screen, the server doesn't say who is in the house.
    dns: id === dnsApp && (!companion || homeDNS) && !(companion && homeDNS === 'reading') ? homeDNS : undefined,
    // As the DNS, and only while AdGuard Home runs.
    ads: id === dnsApp && a.state === 'running' && !(ads !== 'reading' && ads?.problem === 'stopped') && !(companion && (!ads || ads === 'reading')) ? ads : undefined,
    // As the DNS: on the web page once it's read. Accept and Add stay in this window (companion.OnlyOnHost).
    notes: notesApps.has(id) && (!companion || notesView) && !(companion && notesView === 'reading') ? notesView : undefined,
    links: id === linksApp ? linksView : undefined,
    relaySwitching,
    on: {
      back: () => navigate('status'),
      // Clear on the proxy's and CrowdSec's pages: the homelab keeps when, so every screen starts again from it. Not on a
      // device that only looks.
      clearStopped: companion && !document.documentElement.classList.contains('can-change') ? undefined : async () => {
        try { stopped = await go().ClearStopped(); } catch (e) { showError(e); }
        draw();
      },
      from: statusCrumb(),
      overview: () => { navigate('status'); pickStatusPart('overview'); },
      addApp: (appId: string) => { navigate('status'); pickStatusPart('add:' + appId); },
      relay: companion ? undefined : (on: boolean) => { void setRelay(on); },
      namesTailnet: companion ? undefined : async () => {
        try { await inTurn('Names on Tailscale', () => go().Homelab('dns-names-tailnet', '', false)); } catch (e) { showError(e); }
        await homeDNSNow();
      },
      checkLinks: !mayChange() ? undefined : async () => {
        const at = id;
        try { await inTurn('Checking the links', () => go().Homelab('links-check', '', true)); } catch (e) { showError(e); }
        let read: typeof linksView = null;
        try { read = await go().Links(); } catch { /* the card says it can't be read */ }
        if (at === id) { linksView = read; draw(); }
      },
      // At the homelab's own computer alone: it stops a job there.
      playerOff: remote() ? undefined : async () => {
        const at = id;
        try { await inTurn('Turning off the player', () => go().Homelab('player-off', '', true)); } catch (e) { showError(e); }
        let read: typeof linksView = null;
        try { read = await go().Links(); } catch { /* the card says it can't be read */ }
        if (at === id) { linksView = read; draw(); }
      },
      // Each is undone by the other, so a phone that may make changes has both.
      films: !mayChange() ? undefined : {
        find: (words) => go().PlayerFilms(words),
        move: (f) => filmTo('Trying a film', 'player-move', f),
        back: (f) => filmTo('Taking a film back', 'player-back', f),
      },
      checkDNS: () => { void homeDNSNow(); },
      readAds: () => { void adsNow(); },
      pauseAds: !mayChange() ? undefined : async (minutes: number) => {
        try { ads = await go().PauseAdBlocking(minutes); } catch (e) { await adsNow(); throw e; }
        draw();
      },
      // Accept only in this window: on the web page a device that asked is shown, and joins at the computer (rule 6's spirit).
      acceptNotes: companion || mirrored() ? undefined : async (device: string) => {
        try { await inTurn('Accepting a device', () => go().AcceptNotesDevice(device)); } catch (e) { showError(e); }
        await notesNow();
      },
      addNotes: companion || mirrored() ? undefined : async (name: string, via: string) => {
        let made = false;
        try { await inTurn('Adding a vault', () => go().AddNotesVault(name, via)); made = true; } catch (e) { showError(e); }
        await notesNow();
        return made;
      },
      act: (action) => appActions.act(a, action),
      stopFor: (until) => appActions.stopFor(a, until),
      update: () => appActions.update(a),
      open: (url) => go().Open(url),
      phone: () => appActions.phone(a),
      signIn: () => appActions.signIn(a),
      wayIn: a.id === 'pocket-id' && !companion && !mirrored() ? () => showWayIn(a) : undefined,
      // The app's clipboard, or the browser's on a phone.
      copy: async (text) => {
        if (window.runtime.ClipboardSetText) await window.runtime.ClipboardSetText(text); else await navigator.clipboard.writeText(text);
        return 'Copied';
      },
      problems: () => go().LogProblems(id),
      fix: (to) => (mayChange() ? fixes(a, to) : undefined),
      done: () => go().History(id, '', 0),
      allDone: (search) => go().History('', search, 0),
      explain: () => go().ExplainLogs(id),
      // Backups runs it, in its own panel with its progress.
      backupNow: () => { navigate('backups'); $('backupNow').click(); },
      openBackups: () => navigate('backups'),
      moveIn: () => { void moveInFlow(); },
      setting: (setting, on) => setSetting(a.id, setting, on),
      remove: () => cliFlow(`Remove ${a.name}`, 'Its data is backed up first, and stays on disk.', 'remove', a.id, 'Back up and remove'),
      // Connect apps ties qBittorrent to the VPN's tunnel; then the page asks again.
      connect: async () => {
        try { await inTurn('Connect apps', () => go().Wire()); } catch (e) { showError(e); }
        readRest();
      },
      // Sonarr and Radarr sign in to it too: they get the same one.
      givePassword: async () => {
        try { await inTurn('Fix password', async () => { await go().FixQbitPassword(); await go().Wire(); }); } catch (e) { showError(e); }
        readRest();
      },
      openPeople: () => { navigate('settings'); showSettingsPage('People'); $('peopleCard')?.scrollIntoView({ block: 'start' }); },
    },
  });
}
statusData.watch(() => { if (shown()) draw(); });
backupsData.watch(() => { if (shown()) draw(); });
watchRows(() => { if (shown()) draw(); });
