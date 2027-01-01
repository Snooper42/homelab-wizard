// Home's menu in the sidebar (parts/SideMenu) and the page it shows: Overview, then each category, your own apps
// last; a pick shows that category's page (status/CategoryPage), Analytics, Subscriptions or All apps in place of the
// overview. Its state shared with the rest of Home is status/state.ts's.
import { $, go, mayChange, onPhone, remote, showError, thisMachine } from '../core';
import { theHost } from '../mirror';
import { inTurn } from '../job/queue';
import { focusScreen, navigate } from '../app';
import { suggested } from '../choose/Choose';
import { shippedLogo } from '../parts/AppMark';
import { shellNavChanged } from '../parts/Crumbs';
import { goToPart, mountSideDropdown, mountSideMenu, sideIcons } from '../parts/SideMenu';
import { catalog, leaveStore, openCustom, openInstall, openStack, showStore } from '../screens/choose';
import { drawPanel, loadStatus, pageOpener } from '../screens/status';
import { totals } from './appUsage';
import { keepsTabs, tabChanged } from '../tabs';
import { mountAnalytics } from './Analytics';
import { partNames, type PartKey } from './AnalyticsPart';
import { mountMonth } from './MonthPage';
import { icons, wantIcons } from './appIcons';
import { mountCategoryPage } from './CategoryPage';
import { groupAct, pending } from './actions';
import { runAppAction } from './commandSheet';
import { machineNow } from './machine';
import { state, statusById } from './state';
import { mountSubscriptions } from './Subscriptions';
import { setFree, subscriptionsNow } from './subscriptionsData';

/** A category's page (or All apps) drawn again with the apps' latest: an icon arrived, a button's action, memory. */
export function redrawApps() {
  if (state.statusHere === 'find' || onAnalytics() || state.statusParts.some((p) => p.id === state.statusHere)) drawStatusPart();
  else if (state.statusHere === 'overview') drawPanel();
}

/** What Backups counts (screens/backups.ts): copies gone stale for a reason of their own, on Backups' item in the menu. */
let backupProblems = 0;
export function setBackupProblems(n: number) { if (n !== backupProblems) { backupProblems = n; drawStatusSide(); } }
/** Draws Status' menu again as the screen changes (app.ts's show): Backups marked while it shows. */
export function statusSideChanged() { drawStatusSide(); }
/** Whether Home's categories are folded shut in the sidebar: this computer's own choice (localStorage), never .env. */
const foldKey = 'homelab.sideCategoriesShut';
let categoriesShut = (() => { try { return localStorage.getItem(foldKey) === '1'; } catch { return false; } })();
function toggleCategories() {
  categoriesShut = !categoriesShut;
  try { if (categoriesShut) localStorage.setItem(foldKey, '1'); else localStorage.removeItem(foldKey); } catch { /* this visit only */ }
  drawStatusSide();
}
/** Analytics' own screens by their place in Home's menu: under Analytics, folded shut until asked for (the owner, Dec 24). */
const antParts: Record<string, PartKey> = { 'analytics-cpu': 'cpu', 'analytics-mem': 'mem', 'analytics-disk': 'disk' };
const onMonth = () => state.statusHere === 'analytics-month';
const onAnalytics = () => state.statusHere === 'analytics' || state.statusHere in antParts;
const antKey = 'homelab.sideAnalyticsOpen';
let antOpen = (() => { try { return localStorage.getItem(antKey) === '1'; } catch { return false; } })();
function toggleAnalytics() {
  antOpen = !antOpen;
  try { if (antOpen) localStorage.setItem(antKey, '1'); else localStorage.removeItem(antKey); } catch { /* this visit only */ }
  drawStatusSide();
}
/** Analytics, or the screen of its own that shows, drawn again with the latest figures. */
export function redrawAnalytics() { if (onAnalytics()) drawStatusPart(); }
export function drawStatusSide() {
  const onBackups = $('backups').classList.contains('active');
  const items = [{ key: 'overview', label: 'Overview', icon: sideIcons.overview }, { key: 'find', label: 'All apps', icon: sideIcons.apps }, { key: 'analytics', label: 'Analytics', icon: sideIcons.analytics, under: { items: [{ key: 'analytics-month', label: 'This month', icon: sideIcons.month }, ...Object.entries(antParts).map(([key, p]) => ({ key, label: partNames[p], icon: sideIcons[p] }))], open: antOpen, toggle: toggleAnalytics } }, { key: 'subscriptions', label: 'Subscriptions', icon: sideIcons.finance },
    { key: 'backups', label: 'Backups', icon: sideIcons.backups, count: backupProblems || undefined }];
  const here = onBackups ? 'backups' : state.statusHere;
  // The sidebar's: the categories under a Categories heading that folds. On a phone's narrow page the same items, in
  // one list, as a row of chips atop Status (the tab bar has no room).
  mountSideMenu($('statusSide'), { label: 'Home', section: 'home', here, pick: pickStatusPart, items,
    fold: { label: 'Categories', items: state.statusSide, open: !categoriesShut, toggle: toggleCategories } });
  // Backups, a screen of its own, has the same one: it had no way to the others but the tab bar.
  const chips = (at: string) => (onPhone() ? { label: 'Home’s pages', here: at, pick: pickStatusPart, items: [...items, ...state.statusSide] } : null);
  mountSideDropdown($('statusChips'), chips(state.statusHere.startsWith('add:') ? '' : state.statusHere));
  mountSideDropdown($('backupChips'), chips('backups'));
}
/** Shows the overview, or the category picked, with the apps as last read. */
/** The Status page an app's page to add was opened from (a category, All apps), for its breadcrumbs and Back. */
let storeFrom = 'overview';
// Which kind of page #statusPart holds: cleared only when another kind takes its place. Clearing it on every draw
// rebuilt the page shown each time the apps changed, losing the focus and what was typed in its Find an app.
let partKind: '' | 'analytics' | 'month' | 'subscriptions' | 'category' = '';
function usePart(kind: typeof partKind) {
  if (partKind && partKind !== kind) {
    if (partKind === 'analytics') mountAnalytics($('statusPart'), null);
    else if (partKind === 'month') mountMonth($('statusPart'), null);
    else if (partKind === 'subscriptions') mountSubscriptions($('statusPart'), null);
    else mountCategoryPage($('statusPart'), null);
  }
  partKind = kind;
}
// Analytics' drives on a browser, split by what takes them as the app's are: read as it opens, then every 5 minutes.
let disksAt = 0;
function readDisks() {
  if (!remote() || Date.now() - disksAt < 5 * 60e3) return;
  disksAt = Date.now();
  void Promise.resolve(go().Disks()).then((l) => { if (l?.length) { state.phoneDisks = l; if (onAnalytics()) drawStatusPart(); } }).catch(() => { /* over plain http: the one drive's total stays */ });
}

export function drawStatusPart() {
  const section = $('status');
  if (state.statusHere.startsWith('add:')) {
    section.dataset.part = 'add';
    usePart('');
    const fromLabel = storeFrom === 'find' ? 'All apps' : state.statusParts.find((p) => p.id === storeFrom)?.label;
    const trail = [{ label: 'Home', go: () => pickStatusPart('overview') }, ...(fromLabel ? [{ label: fromLabel, go: () => pickStatusPart(storeFrom) }] : [])];
    showStore(state.statusHere.slice(4), trail);
    return;
  }
  leaveStore();
  if (onMonth()) {
    section.dataset.part = 'analytics';
    usePart('month');
    mountMonth($('statusPart'), { icons, nameOf: (id) => statusById[id]?.name || catalog?.apps.find((a) => a.id === id)?.name || id, open: (id) => { if (statusById[id] && statusById[id].state !== 'missing') pageOpener.open(id); else pickStatusPart('add:' + id); } });
    return;
  }
  if (onAnalytics()) {
    section.dataset.part = 'analytics';
    usePart('analytics');
    readDisks();
    const disks = (remote() ? state.phoneDisks : machineNow()?.i.disks) || undefined;
    const disk = disks?.[0] || (remote() ? state.phoneMachine : null);
    mountAnalytics($('statusPart'), {
      part: antParts[state.statusHere], open: (part) => pickStatusPart('analytics-' + part), disks,
      stats: state.lastStats, totals, // The homelab's own machine, on a browser too: never the phone's or iPad's cores.
      cores: state.phoneMachine?.cores || (remote() ? undefined : navigator.hardwareConcurrency) || undefined, ram: state.phoneMachine?.memory || undefined,
      memUsed: state.phoneMachine?.memoryUsed || undefined, homelab: state.phoneMachine?.homelab || undefined,
      cpuUsed: state.phoneMachine?.cpuUsed || undefined,
      disk: disk && disk.total ? { free: disk.free, total: disk.total, low: disk.low, filling: 'filling' in disk ? !!disk.filling : false, ...('parts' in disk ? { name: disk.name, parts: disk.parts } : {}) } : null, storage: state.lastStorage,
      apps: state.lastStatus?.apps || [], stopped: state.lastStatus?.stopped, catalog, icons, page: (a) => pageOpener.open(a.id),
      // Memory nearly full (the watchdog's): Stop on one of the biggest, as its row's Stop.
      pressure: state.lastWatch?.memory || null,
      sleep: mayChange() ? async (a, on) => { try { await inTurn(`${a.name}: sleep`, () => go().SetAppSetting(a.id, 'sleep', on)); } catch (e) { showError(e); } await loadStatus(); } : undefined,
      pending: { ...pending }, stopApps: mayChange() ? (apps) => { void groupAct(apps, 'stop', () => {}); } : undefined,
      stop: (id) => { const a = state.lastStatus?.apps.find((x) => x.id === id); if (a) void runAppAction(a, 'stop'); },
    });
    return;
  }
  if (state.statusHere === 'subscriptions') {
    section.dataset.part = 'subscriptions';
    usePart('subscriptions');
    const { offers, logos, free } = subscriptionsNow(() => state.statusHere === 'subscriptions', drawStatusPart);
    mountSubscriptions($('statusPart'), {
      offers, running: new Set((state.lastStatus?.apps || []).filter((a) => a.state === 'running').map((a) => a.id)), catalog, icons, history: state.savingsHistory,
      open: (id) => (statusById[id] && statusById[id].state !== 'missing' ? pageOpener.open(id) : pickStatusPart('add:' + id)),
      logos, free, link: (url) => { go().Open(url); },
      setFree: remote() && !document.documentElement.classList.contains('can-change') ? undefined : (replaces, used) => setFree(replaces, used, drawStatusPart),
    });
    return;
  }
  // Find an app (the overview's box, or no apps yet): every app here and every one to add, the sets first.
  if (state.statusHere === 'find' && state.appList && state.lastStatus) {
    section.dataset.part = 'find';
    usePart('category');
    const here = state.lastStatus.apps.filter((a) => a.state !== 'missing'), installed = new Set(here.map((a) => a.id));
    const sets = (catalog?.presets || []).filter((p) => !p.id.startsWith('stack:')).sort((x, y) => Number(!!y.starter) - Number(!!x.starter));
    mountCategoryPage($('statusPart'), {
      label: 'All apps', apps: here, add: (catalog?.apps || []).filter((x) => x.kind !== 'helper' && !installed.has(x.id)), list: state.appList,
      goes: catalog ? catalog.apps.filter((x) => x.kind !== 'helper' && suggested(x, { catalog, status: statusById }).length) : [],
      here: state.appList.companion ? `On ${theHost}` : 'On ' + thisMachine.replace(/^This/, 'this'), addLabel: 'Add apps', sets, find: findText,
      install: (id) => openInstall([id]), installSet: (id) => { const p = catalog?.presets.find((x) => x.id === id); if (p) openInstall(p.apps, { set: id }); },
      newStack: () => openStack(),
    });
    return;
  }
  const part = state.statusHere === 'overview' ? undefined : state.statusParts.find((p) => p.id === state.statusHere);
  if (part) section.dataset.part = part.id; else delete section.dataset.part;
  if (!part || !state.appList) { usePart(''); return; }
  wantIcons(part.apps.filter((a) => a.state !== 'missing' && !shippedLogo(a.id)).map((a) => a.id));
  usePart('category');
  mountCategoryPage($('statusPart'), {
    label: part.label, apps: part.apps, add: part.add, list: state.appList,
    here: state.appList.companion ? `On ${theHost}` : 'On ' + thisMachine.replace(/^This/, 'this'),
    install: (id) => openInstall([id]),
    addOwn: part.id === 'own' ? openCustom : undefined,
    ...(part.id === 'own' ? { others: state.lastStatus?.others || [], watch: async (name: string, on: boolean) => { await go().WatchContainer(name, on); await loadStatus(); },
      setAddress: async (name: string, address: string) => { await go().WatchAddress(name, address); await loadStatus(); },
      saveAddresses: async (list: outside.Address[]) => { await go().WatchAddresses(list); await loadStatus(); },
      from: [{ id: 'uptime-kuma', name: 'Uptime Kuma', read: () => go().UptimeKuma() }, { id: 'homepage', name: 'Homepage', read: () => go().HomepageLinks() }]
        .filter((f) => state.lastStatus?.apps.some((a) => a.id === f.id && a.state !== 'missing')) } : {}),
  });
}
/** What was typed in the overview's Find an app, for the page it opens. */
let findText = '';
/** Draws the page shown again (the catalog changed: a stack made or removed). */
export function redrawStatusPart() { drawStatusPart(); }
export function pickStatusPart(key: string, find = '') {
  // Backups is its own page, kept as it was (its panels and jobs), shown as one of Status'.
  if (key === 'backups') { navigate('backups'); focusScreen('backups'); return; }
  findText = find;
  if (!$('status').classList.contains('active')) navigate('status');
  if (key === state.statusHere && key !== 'find') { goToPart('status', null); return; }
  if (key.startsWith('add:') && !state.statusHere.startsWith('add:')) storeFrom = state.statusHere;
  state.statusHere = key;
  drawStatusSide();
  drawStatusPart();
  shellNavChanged();
  goToPart('status', null);
  tabChanged();
}
/** The Status page an app's page was opened from, for its breadcrumbs: its name and how to go back to it. */
export function statusCrumb(): { label: string; go: () => void } | null {
  if (state.statusHere === 'overview') return null;
  const label = state.statusHere === 'analytics' ? 'Analytics' : onMonth() ? 'This month' : state.statusHere in antParts ? partNames[antParts[state.statusHere]] : state.statusHere === 'find' ? 'All apps' : state.statusParts.find((p) => p.id === state.statusHere)?.label;
  return label ? { label, go: () => { navigate('status'); } } : null;
}

/** Its listeners: a letter typed going to a Find an app, the overview's Find an app, and Back and Forward through
 * its pages. Set up once, from screens/status.ts, where they were before. */
export function wireStatusSide() {
  // A letter typed on Home goes to its Find an app: the overview's (which opens All apps with it), or a page's own.
  document.addEventListener('keydown', (e) => {
    const status = document.getElementById('status');
    if (!status?.classList.contains('active') || e.defaultPrevented) return;
    const html = document.documentElement.classList;
    if (html.contains('sheet-open') || html.contains('kiosk')) return;
    if (e.metaKey || e.ctrlKey || e.altKey || e.key.length !== 1 || e.key === ' ' || e.key === '?') return;
    const t = e.target as Element;
    if (status.querySelector('.menu:not([hidden])') || t.closest?.('input, textarea, select, [contenteditable], [role=menu], dialog, .sheet')) return;
    const box = status.dataset.part ? status.querySelector<HTMLInputElement>('#statusPart .catfind input') : document.getElementById('statusFind') as HTMLInputElement | null;
    box?.focus();
  });
  // The overview's Find an app: what's typed opens All apps with it, the box there taking over.
  $('statusFind').addEventListener('input', (e) => {
    const box = e.currentTarget as HTMLInputElement, text = box.value;
    box.value = '';
    pickStatusPart('find', text);
    // The page's box takes the next letter at once: left on this one (hidden now, its focus not yet moved), a
    // letter typed fast would reopen the page with that letter alone, what came before it lost ("vk" for "vik").
    const page = document.querySelector<HTMLInputElement>('#statusPart .catfind input');
    if (page) { page.focus(); page.setSelectionRange(page.value.length, page.value.length); }
  });
  // Each of Status' pages (Overview, Analytics, a category, All apps) a step for Back and Forward, and the app's page
  // knows which one it was opened from (its breadcrumbs: Status › Media › Navidrome).
  keepsTabs('status', () => state.statusHere, (key) => { state.statusHere = key; drawStatusSide(); drawStatusPart(); shellNavChanged(); });
}
