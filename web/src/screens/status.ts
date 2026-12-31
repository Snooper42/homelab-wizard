import { ago, bytes } from '../format';
import { hostData, healthData } from './setup';
import { attention, mountTiles, troubled } from '../status/Tiles';
import { othersWrong } from '../status/Others';
import { forgetMended, onDismiss } from '../status/dismissed';
import { machineNow, onMachine } from '../status/machine';
import { mountWallCard } from '../status/WallCard';
import { sayChanges, stateOf } from '../status/AppList';
import { mountCategoryPanel } from '../status/CategoryPanel';
import { store } from '../store';
import { icons, onIcon, wantIcons } from '../status/appIcons';
import { shippedLogo } from '../parts/AppMark';
import { sideIcons } from '../parts/SideMenu';
import { mountStatusNote } from '../parts/Notes';
import { mountSheets } from '../sheets/Sheet';
import { mountCrashNote } from '../status/CrashNote';
import { watchDisks, wireCheckNow } from '../status/checkNow';
import { closeMenu, wireMoreMenu } from '../status/moreMenu';
import { parseMem } from '../status/memory';
import { showSettingsPage } from './settings';
import { catalog, catalogRead, renderApps } from './choose';
import { navigate } from '../app';
import { onHealthCount, setHealthApps, setHealthChecks } from '../status/healthCount';
import { backupsData, redrawBackups } from './backups';
import { loadSeen, saveSeen } from '../status/changed';
import { cleanupFlow, cliFlow, fixFlow, mendFlow, moveInFlow, updateFlow } from '../status/commandSheet';
// cliFlow is the command sheet's (status/commandSheet.ts); the other screens take it from here, as before.
export { cliFlow };
import { $, go, mayChange, onPhone, osName, remote, showError, thisMachine, sectionOn } from '../core';
import { makeReport } from '../status/sendReport';
import { setStatusById, state, statusById } from '../status/state';
// The latest status is Home's state's (status/state.ts); the other screens take it from here, as before.
export { statusById };
import { drawStatusPart, drawStatusSide, pickStatusPart, redrawAnalytics, redrawApps, wireStatusSide } from '../status/side';
// Home's menu (status/side.ts): the other screens take these from here, as before.
export { pickStatusPart, redrawStatusPart, setBackupProblems, statusCrumb, statusSideChanged } from '../status/side';
import { readStatus, wireBoard } from '../status/board';
import { wireUsage } from '../status/appUsage';
import { wireWake } from '../status/wake';
import { onBusyChange, steady } from '../job/busy';
import { appActions, appListActions, appsBusy, dnsRelayer, groupAct, pageOpener, pending } from '../status/actions';
import { testEverything } from '../status/TestSheet';
// The rows' actions (status/actions.ts): the other screens take these from here, as before.
export { appActions, appsBusyNow, batteryPausedNow, dnsRelayer, heldNow, offerUndo, pageOpener, pending, pendingOf, rowActions, setPending, undoNow, watchRows } from '../status/actions';

// Each app's share of the watchdog's passing checks this week (0 to 1).
let weekUp = {};
let outages: Record<string, health.Outage[]> = {};
let backupsAsked = 0;
// The Backups and This Mac cards redraw as their reads come in.
backupsData.watch(redrawTiles);
// A warning closed with ×: the card, the rows and Fix's count drop it at once.
onDismiss(() => { if (state.lastStatus) { renderTiles(state.lastStatus); renderAppList(state.lastStatus); } });
onMachine(redrawTiles);
/** Last night's copies for the Backups card: how many are fresh of those not waiting for a drive, when, and which were skipped. */
function lastNight() {
  const o = backupsData.value;
  if (!o && backupsData.error) throw asError(backupsData.error);
  if (!o) return null;
  const copies = o.copies || [];
  const counted = copies.filter((c) => c.state !== 'paused');
  const at = o.lastRun && !o.lastRun.startsWith('0001') ? new Date(o.lastRun) : null;
  return {
    copied: counted.filter((c) => c.state === 'fresh').length, of: counted.length,
    skipped: counted.filter((c) => c.state === 'stale').map((c) => c.name),
    // Not copied yet (an app added since): in the count, so named too (it read "11 of 12" with nobody named).
    notYet: counted.filter((c) => c.state === 'none').map((c) => c.name),
    at: at ? `Last run ${at.toLocaleDateString('en-US', { weekday: 'short' })} ${at.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}` : 'Not run yet',
  };
}
// Each app as you last saw it on Status, for the dots on what changed since (status/changed.ts).
let seen = loadSeen();

let lastAttention = -1;
// The same count on the Dock icon (the Mac), as Mail shows unread mail; a phone has no Dock.
onHealthCount((n) => {
  if (n === lastAttention || document.documentElement.classList.contains('companion')) return;
  lastAttention = n;
  Promise.resolve(go().SetAttention(n)).catch(() => {});
});
/** The last days as the watchdog saw them, for the Apps card's hover: two weeks' records, else this week's outages. */
function lastDays(): { days: string[] } | null {
  if (!state.lastWatch) return null;
  const daily = state.lastWatch.daily || [];
  if (daily.length) {
    const downNow = (state.lastWatch.failing || []).length > 0;
    return { days: daily.map((d, i) => (!d.failed ? (d.runs ? 'ok' : 'none') : i === daily.length - 1 && downNow ? 'bad' : 'warn')) };
  }
  const all = Object.values(state.lastWatch.outages || {}).flat();
  const days = Array.from({ length: 7 }, (_, i) => {
    const start = new Date(); start.setHours(0, 0, 0, 0); start.setDate(start.getDate() - (6 - i));
    const end = new Date(start); end.setDate(end.getDate() + 1);
    const hit = all.filter((o) => new Date(o.from) < end && (!o.to || new Date(o.to) >= start));
    return !hit.length ? 'ok' : i === 6 && hit.some((o) => !o.to) ? 'bad' : 'warn';
  });
  return { days };
}
/** Home's three cards: from the apps' reading, or, while they can't be read, saying so in the Apps card (failed) with the
 * other two as they are. Always through Preact: the box emptied by hand kept every later card out of the page until the
 * app restarted (the owner, Dec 21: the three cards went, nothing in their place). */
function drawTiles(st: api.Status | null, failed = '') {
  mountTiles($('tiles'), {
    status: st, failed,
    onChoose: () => pickStatusPart('find'),
    words: (a) => stateOf(a, state.batteryPaused, state.held)[1],
    start: (a) => appActions.act(a, 'start'),
    open: (a) => pageOpener.open(a.id),
    backups: lastNight,
    week: lastDays,
    startAll: (apps) => { groupAct(apps.filter((a) => a.state === 'stopped'), 'start', () => {}); },
    fix: fixGroup,
    seeAll: document.documentElement.classList.contains('kiosk') ? undefined : () => pickStatusPart('find'),
    seeOthers: () => pickStatusPart('own'),
    // On a wall screen the card's title is its name, not a button (the wall shows none).
    openBackups: document.documentElement.classList.contains('kiosk') ? undefined : () => navigate('backups'),
    openStorage: document.documentElement.classList.contains('kiosk') ? undefined : () => { navigate('settings'); showSettingsPage('Storage'); },
    does: {
      backUp: () => { navigate('backups'); $('backupNow').click(); },
      keepAwake: () => saved(go().SaveSettings({ KEEP_AWAKE: 'true' })),
      resumeUpdates: () => saved(go().SetUpdatesPaused(false)),
      memory: () => pickStatusPart('analytics-mem'),
    },
    mac: remote() ? undefined : thisMac,
    machine: () => (remote() || state.phoneMachine?.memory ? state.phoneMachine : null),
    appsMemory: () => state.lastStats.reduce((n, x) => n + parseMem(x.mem), 0),
    dns: dnsTrouble,
    // On this computer only: a phone can't switch the relay, and AdGuard Home's page has no DNS card there.
    dnsActions: remote() ? undefined : { answer: () => dnsRelayer.answer(), open: () => pageOpener.open('adguard-home') },
  });
  // The Backups card's numbers: Backups' own read, asked from here at most once a minute (and kept ten minutes).
  if (!backupsData.value && Date.now() - backupsAsked > 60000) { backupsAsked = Date.now(); backupsData.fresh(10 * 60000); }
}
/** A switch turned from a card: what it says is read again, or why it could not. */
async function saved(change: Promise<unknown>) {
  try { await change; } catch (e) { showError(e); }
  await Promise.all([healthData.load(), loadStatus()].map((p) => Promise.resolve(p).catch(() => {})));
}
/** The cards again, as their own figures change. */
function redrawTiles() {
  if (state.lastStatus) renderTiles(state.lastStatus);
  else if (statusData.error) drawTiles(null, errorWords(statusData.error));
}
function errorWords(e: any) { return String((e && e.message) || e); }
const asError = (e: unknown) => (e instanceof Error ? e : new Error(String(e)));
/** This Mac as Setup read it; when that read failed, the machine's own few facts, and with neither the card says so. */
function thisMac() {
  const m = machineNow(), e = hostData.error || healthData.error;
  if (!m && e && !state.phoneMachine?.memory) throw asError(e);
  return m;
}
export function renderTiles(st: api.Status) {
  drawTiles(st);
  const trouble = st.apps.filter((a) => troubled(a, st.stopped));
  // Home's count in the sidebar: these, in their rows' words, on hover (status/healthCount.ts).
  setHealthApps(trouble.map((a) => {
    const words = stateOf(a, state.batteryPaused, state.held)[1];
    return { id: a.id, name: a.name, words, mark: a.state === 'stopped' ? `stopped:${a.stoppedAt || ''}` : words };
  }));
  // Fix it for what it can repair: baseline apps down, or unwell ones
  // (a stopped optional app was stopped on purpose).
  // It says how many, and names them on hover (the owner, Nov 28: a bare "Fix it" said nothing of what it fixes).
  labelPause(st);
  // Less the warnings closed with × (status/dismissed.ts): the app's page still offers its repair.
  const fixable = st.apps.filter(attention);
  const fixN = Math.max(fixable.length, st.missing || 0);
  $('fixIt').hidden = !fixN;
  $('fixIt').textContent = fixN === 1 ? 'Fix 1 app' : `Fix ${fixN} apps`;
  $('fixIt').title = fixable.map((a) => `${a.name}: ${a.settingsChanged && a.state === 'running' && a.health !== 'unhealthy' && !a.notAnswering ? 'its settings changed' : a.state === 'missing' ? 'not installed' : a.notAnswering ? 'not answering' : 'unwell'}`).join('\n');
}

// A household member's own Homelab, on their phone: after every screen is there, as it draws in Home's and Library's places.
if (onPhone()) void import('../phone/mine');

// Before the first reading (a first run, with no last reading to show): said, not a blank page (Home audit F6).
mountStatusNote($('statusNote'), { text: 'Reading the apps…' });

/** The catalog's category of the apps between Seerr and Jellyfin, and what its folded line says. */
const automation = 'media-automation';
const automationSummary = 'Finds and downloads what you ask for in Seerr';
// Each category's line on Home, in the household's words, as Media automation's is: what it does, not its apps' names
// (the owner, Nov 29: "Nginx Proxy Manager +3" beside "Finds and downloads what you ask for"). The names are on its page.
const summaries: Record<string, string> = {
  network: 'Ad blocking and reaching your apps',
  security: 'Passwords, alerts, and sign-in protection',
  system: 'Backups, health checks, and updates',
  cloud: 'Your files, synced and shared',
  documents: 'Paperwork, scanned and searchable',
  finance: 'Your budget and bills',
  media: 'Films, shows, music, and books',
  household: 'Recipes, lists, and the home',
  [automation]: automationSummary,
};
function renderAppList(st: api.Status) {
  $('moveApps').hidden = !st.apps.some((a) => a.state === 'elsewhere') || (onPhone() && !document.documentElement.classList.contains('can-change'));
  if (!catalog) return; // no category is known yet: every app would be one of Your own
  const trouble = (a) => a.health === 'unhealthy' || a.health === 'restarting' || a.state === 'missing';
  const catOf = Object.fromEntries((catalog?.apps || []).map((x) => [x.id, x.category]));
  if (catOf.seerr === automation) catOf.seerr = 'media';
  const byId = Object.fromEntries(st.apps.map((a) => [a.id, a]));
  // Pinned apps are a page of the sidebar's (the owner, Dec 4): the overview lists the categories alone, a pinned app in
  // its own, and no Pinned group under them.
  const pinned = (st.pinned || []).map((id) => byId[id]).filter(Boolean);
  const rest = (a: api.AppStatus) => !trouble(a);
  const groups: { label: string; id: string; apps: api.AppStatus[]; alert?: boolean; pinned?: boolean; summary?: string }[] = [{ label: 'Needs a look', id: 'attention', apps: st.apps.filter(trouble), alert: true },
    ...[...(catalog?.categories || [])].sort((x, y) => Number(x.id === automation) - Number(y.id === automation))
      .map((c) => ({ label: c.id === automation ? 'Media automation' : c.label, id: c.id, apps: st.apps.filter((a) => rest(a) && catOf[a.id] === c.id), summary: summaries[c.id] })),
    { label: 'Other', id: 'other', apps: st.apps.filter((a) => rest(a) && !(catalog?.categories || []).some((c) => c.id === catOf[a.id])) }].filter((g) => g.apps.length);
  state.appList = { groups, pending, catalog, weekUp, outages, seen, batteryPaused: state.batteryPaused, held: state.held, busy: appsBusy, companion: document.documentElement.classList.contains('companion'), os: osName, on: appListActions, memory: state.memory, unkept, icons };
  // The first three of each category's icons, each read once while the app is open (the list redraws as they arrive).
  wantIcons(groups.flatMap((g) => g.apps.slice(0, 3).filter((x) => x.state !== 'missing' && !shippedLogo(x.id)).map((x) => x.id)));
  sayChanges(state.appList);
  if (!unkept) refreshUnkept();
  const cats = [...(catalog?.categories || [])].sort((x, y) => Number(x.id === automation) - Number(y.id === automation));
  const own = st.apps.filter((a) => !cats.some((c) => c.id === catOf[a.id]));
  // One with no container isn't here: it's on the shelf to add, and Home's Needs you has it if it went by itself.
  const here = st.apps.filter((a) => a.state !== 'missing'), installed = new Set(here.map((a) => a.id));
  const pinnedHere = pinned.filter((a) => installed.has(a.id));
  state.statusParts = [
    ...(pinnedHere.length ? [{ id: 'pinned', label: 'Pinned', apps: pinnedHere, add: [] as api.App[] }] : []),
    ...cats.map((c) => ({ id: c.id, label: c.id === automation ? 'Media automation' : c.label, apps: here.filter((a) => catOf[a.id] === c.id),
      add: (catalog?.apps || []).filter((x) => x.category === c.id && x.kind !== 'helper' && !installed.has(x.id) && !(c.id === automation && x.id === 'seerr')) })),
    { id: 'own', label: 'Your own apps', apps: own, add: [], others: (st.others || []).filter((o) => o.watched) },
  ];
  // Seerr sits in Media (above): its shelf too.
  const seerr = (catalog?.apps || []).find((x) => x.id === 'seerr');
  const media = state.statusParts.find((p) => p.id === 'media');
  if (seerr && media && !installed.has('seerr') && !media.add.includes(seerr)) media.add.push(seerr);
  state.statusSide = state.statusParts.map((p) => ({ key: p.id, label: p.label, icon: sideIcons[p.id] || sideIcons.other, total: p.apps.length + (p.others?.length || 0),
    dot: p.apps.some((a) => troubled(a, st.stopped)) || othersWrong(p.others).length > 0 }));
  drawStatusSide();
  drawStatusPart();
  drawPanel();
}

// The overview's apps: its categories, one row each (the owner, Dec 4: no list of every app under them).
export function drawPanel() {
  const rows = state.statusParts.filter((p) => p.id !== 'pinned' && p.apps.length + (p.others?.length || 0) > 0);
  $('statusAppsHead').hidden = !rows.length;
  mountCategoryPanel($('statusPanel'), !rows.length ? null : {
    rows: rows.map((p) => ({ id: p.id, label: p.label, apps: p.apps, others: p.others, stopped: p.apps.filter((a) => state.lastStatus && troubled(a, state.lastStatus.stopped)).map((a) => a.name), summary: summaries[p.id] })),
    icons, open: (id) => pickStatusPart(id), fix: fixGroup, still: document.documentElement.classList.contains('kiosk'),
  });
}

// A wall screen (kiosk, switched on or off by companion.js's #kiosk) draws the rows and titles as words: the cards again as it changes.
let wasKiosk = document.documentElement.classList.contains('kiosk');
new MutationObserver(() => {
  const now = document.documentElement.classList.contains('kiosk');
  if (now !== wasKiosk) { wasKiosk = now; if (state.lastStatus) { renderTiles(state.lastStatus); drawPanel(); } }
}).observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });

// The yellow's action (the owner, Dec 1): restart the apps it names, which applies new settings and is the fix for
// one unwell or not answering; start one missing. One at a time, in a sheet with a row for each (mendFlow).
function fixGroup(apps: api.AppStatus[]) { void mendFlow(apps); }

// Home's menu in the sidebar and the page it shows (status/side.ts).
wireStatusSide();
wireWake();

// The passwords and keys of each app not ticked Saved yet: a dot on its ⚙
// (Sign-in details), read once Status shows and again after each tick.
onIcon(() => { if (state.appList) { state.appList = { ...state.appList, icons: { ...icons } }; redrawApps(); } });
export let unkept: Record<string, number> | undefined;
export async function refreshUnkept() {
  try { unkept = (await go().Unkept()) || {}; } catch { unkept = {}; }
  if (state.appList) { state.appList = { ...state.appList, unkept }; redrawApps(); }
  unkeptChanged.forEach((f) => f());
}
/** Called when the dots change (an app's page redraws its own). */
export const unkeptChanged = new Set<() => void>();

async function answerPages(st: api.Status) {
  let why: Record<string, string>;
  try { why = await go().Answers(); } catch { return; }
  applyAnswers(st, why);
}
export function applyAnswers(st: api.Status, why: Record<string, string>) {
  if (state.lastStatus !== st) return;
  let changed = false;
  for (const a of st.apps) {
    if (!(a.id in why) || (a.notAnswering || '') === why[a.id]) continue;
    a.notAnswering = why[a.id] || undefined;
    changed = true;
  }
  st.checking = false;
  if (!changed) return;
  renderTiles(st);
  renderAppList(st);
}

// A crash of the app, the menu bar item, or the agent since it was last
// waved away: a note at the top of Status, whose button makes the report.
async function loadCrash() {
  let c: crash.Crash | null = null;
  try { c = await go().LastCrash(); } catch { /* an older backend */ }
  showCrash(c);
}
export function showCrash(c: crash.Crash | null) {
  const seen = () => go().CrashSeen().catch(() => {}).then(loadCrash);
  mountCrashNote($('crashNote'), {
    crash: c,
    send: onPhone() ? () => { seen(); makeReport(); } : () => { seen(); navigate('settings'); showSettingsPage(thisMachine); $('report').click(); },
    hide: seen,
  });
}

// Status as last read (store.ts), with the cards beside it read alongside.
export const statusData = store(() => readStatus());
// The agent's last reading, drawn at once when the window opens (marked
// with its age) while Status reads a fresh one; none once that is in.
let remembered: api.Reading | null = null;
export async function drawRemembered(last: Promise<api.Reading | null>) {
  let r: api.Reading | null = null;
  try { r = await last; } catch { return; } // an older agent or phone companion
  if (!r || statusData.value || statusData.error) return; // none, or the fresh one came first
  remembered = r;
  statusData.set(r.status);
  statusData.stale(); // read when Status shows
}
statusData.watch(drawStatus);
catalogRead.add(() => { if (statusData.value) drawStatus(); });
// An app's update ending, or its settling time over: its tile says how it is now, read afresh.
onBusyChange(() => { if (statusData.value) void statusData.load(); });
// Backups says why a stale copy is stale from its app's state: drawn again as it changes.
statusData.watch(() => redrawBackups());
export function loadStatus() { return statusData.load(); }

// Status and the cards beside it, read as one board (status/board.ts).
wireBoard();

// Starts the container runtime from Home's note, then reads the apps again until it answers (a minute and a half at
// most: Docker Desktop can take that long). Its error, if it can't be opened, is the note's to show.
async function startRuntime() {
  await go().StartRuntime();
  for (let i = 0; i < 45 && statusData.error; i++) {
    await new Promise((r) => setTimeout(r, 2000));
    await statusData.load();
  }
}

function drawStatus() {
  const kept = !statusData.error && statusData.value === remembered?.status;
  $('statusAge').hidden = !kept;
  if (kept) $('statusAge').textContent = `As it was ${Date.now() - new Date(remembered!.at).getTime() < 60000 ? 'a few seconds ago' : ago(remembered!.at)}; checking now…`;
  if (statusData.error) {
    // Most often the container runtime is not running: say so plainly.
    setStatusById({});
    if (catalog) renderApps();
    state.appList = state.lastStatus = null;
    mountCategoryPanel($('statusPanel'), null);
    $('statusAppsHead').hidden = true;
    drawTiles(null, errorWords(statusData.error));
    mountStatusNote($('statusNote'), { text: '', down: errorWords(statusData.error), runtime: hostData.value?.i.runtime, start: mayChange() ? startRuntime : undefined });
    return;
  }
  // An app a running job is updating counts as running on Home (job/busy.ts): its restart doesn't flash stopped.
  const st = steady(statusData.value!);
  setStatusById(Object.fromEntries(st.apps.map((a) => [a.id, a])));
  if (catalog) renderApps(); // Choose apps ticks what runs
  state.batteryPaused = new Set(st.batteryPaused || []);
  state.held = st.stopped || {};
  forgetMended(st.apps);
  renderTiles(st);
  showWall();
  state.lastStatus = st;
  renderAppList(st);
  if (st.checking && !kept) {
    if (st !== state.boardStatus) answerPages(st);
    else if (state.boardAnswers) applyAnswers(st, state.boardAnswers);
  }
  const waiting = [...new Set(st.apps.filter((a) => a.state === 'stopped' && a.waitingFor).map((a) => a.waitingFor.replace(/^\/Volumes\//, '')))];
  mountStatusNote($('statusNote'), { text: [waiting.length ? `Plug in ${waiting.join(' and ')}: the apps waiting for ${waiting.length === 1 ? 'it' : 'them'} start within 15 minutes of ${waiting.length === 1 ? 'it' : 'them'} appearing.` : '',
    state.batteryPaused.size ? `On battery: ${state.batteryPaused.size} app${state.batteryPaused.size === 1 ? '' : 's'} paused until this computer is plugged in (Settings › Battery saver).` : '',
    ].filter(Boolean).join(' ') });
  // Containers no catalog app knows: a link on the right, not a sentence (the owner, Dec 18), to Your own apps, where
  // each has Watch. Those watched are in its row, so the link counts the rest, and goes when none are left.
  $('statusOthers').onclick = () => pickStatusPart('own');
  const loose = st.others ? st.others.filter((o) => !o.watched).length : st.unmatched;
  $('statusOthers').hidden = !loose;
  $('statusOthers').textContent = loose === 1 ? '1 other container ›' : `${loose} other containers ›`;
}

let wallAt = 0;
async function showWall() {
  const el = $('wallCard');
  if (!document.documentElement.classList.contains('wallcard') || !sectionOn('finances')) { el.hidden = true; return; }
  if (!el.hidden && Date.now() - wallAt < 5 * 60000) return;
  wallAt = Date.now();
  try {
    mountWallCard(el, await go().FinancesWall());
    el.hidden = false;
  } catch {
    el.hidden = true; // not allowed it after all, or the computer is away
  }
}
setInterval(() => { if (!$('wallCard').hidden) { wallAt = 0; showWall(); } }, 60000);

// The watchdog's check of how the household's devices reach AdGuard Home's DNS (cmd/homelab/dnsguard.go): its words
// go across Home's top, as they say what changed and how to fix it for good.
const homeDNSCheck = 'home dns';
let dnsTrouble = '';
export function showWatchdog(w: health.Summary | null) {
  state.lastWatch = w;
  const apps = new Set((catalog?.apps || []).map((a) => a.id));
  setHealthChecks((w?.failing || []).filter((f) => !apps.has(f.name)).map((f) => ({ name: f.name === homeDNSCheck ? "the devices' DNS" : f.name, problem: f.problem, shown: f.shown })), !!w);
  const dns = (w?.failing || []).find((f) => f.name === homeDNSCheck)?.problem || '';
  if (dns !== dnsTrouble) { dnsTrouble = dns; if (state.lastStatus) renderTiles(state.lastStatus); }
  if (!w) return;
  weekUp = w.week || {};
  outages = w.outages || {};
  if (state.appList && state.lastStatus) renderAppList(state.lastStatus); // the week on the rows
  redrawAnalytics(); // Memory nearly full
}

// The apps' processor and memory (status/appUsage.ts).
wireUsage();


export function leftStatus() {
  if (!state.lastStatus) return;
  saveSeen(state.lastStatus.apps);
  seen = loadSeen();
  renderAppList(state.lastStatus);
}

mountSheets($('sheets'), () => { if (missed) refreshStatus(); });
$('moveApps').onclick = () => { closeMenu(); moveInFlow(); };
$('testAll').hidden = !mayChange();
$('testAll').onclick = () => { closeMenu(); void testEverything(); };
$('cleanup').onclick = () => { closeMenu(); cleanupFlow(); };
$('fixIt').onclick = () => fixFlow();
$('updateAll').onclick = $('updateAllMenu').onclick = () => updateFlow();
// Check now (status/checkNow.ts).
wireCheckNow();
// Pause updates, beside Update apps (in More…): it says what it will do, as the nightly updates stand now.
$('pauseUpdates').onclick = async () => {
  closeMenu();
  const paused = !!state.lastStatus?.updates?.paused;
  try { await go().SetUpdatesPaused(!paused); } catch (err) { showError(err); }
  await loadStatus();
};
function labelPause(st: api.Status) { $('pauseUpdates').textContent = st.updates?.paused ? 'Resume updates' : 'Pause updates'; }

// The More… menu (status/moreMenu.ts).
wireMoreMenu();
let missed = false; // a change came while a sheet was open
export function refreshStatus(c?: engine.Change) {
  const behind = document.documentElement.classList.contains('sheet-open');
  missed = behind;
  if (c?.status && !behind) { statusData.set(c.status); return; }
  if ($('status').classList.contains('active') && !behind) loadStatus(); else statusData.stale();
}
setInterval(refreshStatus, 60000);
// The disks again every 5 minutes while Home shows (status/checkNow.ts).
watchDisks();

