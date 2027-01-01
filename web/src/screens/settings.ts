// Settings: .env as a form in pages, with Appearance, People, and Phones
// beside it.
import { inTurn, waitWords } from '../job/queue';
import { type FormActions, formProblem, type FormProps, mountForm, type Page as FormPage, shown as shownSettings, type View as FormView } from '../settings/Form';
import { mountGeneral } from '../settings/General';
import { mountAlertHistory } from '../settings/AlertHistory';
import { mountAlerts } from '../settings/Alerts';
import { mountOwn } from '../settings/Own';
import { mountUninstall, type UninstallActions } from '../settings/Uninstall';
import { store } from '../store';
import { setSections } from '../sections';
import { appsPage, mountFront, mountNav, mountPagePicker, type NavGroup } from '../settings/Nav';
import { type AppsListPage, mountAppsList } from '../settings/AppsList';
import { turnOnLoginItem } from '../status/loginItem';
import { spaceOnDrives } from './tidy';
import { hostData, lastSteps, renderAppearance, setTrayAtLogin, stepsData } from './setup';
import { signIn } from '../setup/Host';
import { systemOfHost, trayNote } from '../differs';
import { loadPeople, loadPhones, loadTailnet } from '../settings/household';
import { settingsPages } from '../settings/pages';
import { everyday, keyApp, settingBox, settingChoice, settingLabel, settingUnit } from '../settings/words';
import { catalog } from './choose';
import { keepsTabs, tabChanged } from '../tabs';
import { connections } from '../settings/connections';
import { appActions, loadStatus, pageOpener, statusById } from './status';
import { show } from '../app';
import { $, $1, compact, errorText, go, mayChange, narrowScreen, onPhone, remote, showError, thisMachine } from '../core';
import { mirrorHost, mirrored } from '../mirror';

export const changed: Record<string, string> = {};
let testable: Set<string> | null = null;

// Settings › General (settings/General.tsx): the app-wide basics; drawn again when the machine is read (setup.ts).
export function renderGeneral() {
  const el = document.getElementById('generalCard');
  if (!el) return;
  const searching = !!($('settingsSearch') as HTMLInputElement).value.trim();
  const showing = !searching && settingsPage === 'General';
  el.classList.toggle('offpage', !showing);
  const values = Object.fromEntries((settingsData.value || []).map((x) => [x.key, x.value]));
  const h = hostData.value, os = h?.i.os || '';
  mountGeneral(el, showing ? {
    values, appearance: !onPhone(), atLogin: onPhone() ? null : h?.atLogin ?? null,
    signIn: signIn(os), tray: os.startsWith('macOS') ? 'menu bar item' : 'tray icon', trayNote: trayNote(systemOfHost(os), h?.i.desktop || ''),
    mirror: mirrored() ? { host: mirrorHost(), forget: () => { go().MirrorForget().catch(showError); } } : null, readOnly: onPhone() && !document.documentElement.classList.contains('can-change'),
    open: (page) => pickSettingsPage(page),
    set: async (key, value) => { try { await go().SaveSettings({ [key]: value }); } catch (e) { showError(e); } settingsData.load(); },
    setAtLogin: (on) => setTrayAtLogin(on),
    loginItem: h?.itemOff && !onPhone() ? async () => { try { await turnOnLoginItem(); } catch (e) { showError(e); } await hostData.load(); } : undefined,
    section: async (which, on) => { try { await setSections({ [which]: on }); } catch (e) { showError(e); } settingsData.load(); },
  } : null);
}

// Settings › Alerts' own rows (settings/Alerts.tsx): what is told of, where and when, each change kept at once.
const alertKeys = ['DESKTOP_ALERTS', 'READY_ALERTS', 'QUIET_HOURS'];
function drawAlerts(on: boolean) {
  $('alertsCard').classList.toggle('offpage', !on);
  mountAlerts($('alertsCard'), on ? {
    phone: onPhone(),
    apps: Object.values(statusById || {}).filter((a) => a.state !== 'missing').map(({ id, name, quiet }) => ({ id, name, quiet })).sort((a, b) => a.name.localeCompare(b.name)),
    setApp: (id, want) => { void (async () => { try { await inTurn(`${statusById[id]?.name || id}'s alerts`, () => go().SetAppSetting(id, 'alerts', want)); } catch (e) { showError(e); } await loadStatus(); filterSettings(); })(); },
  } : null);
}

// Alerts sent (Alerts' page): every alert the computer kept, with Snooze… on one whose check still fails, by
// the watchdog's last run. Read when the page opens, and again after a snooze.
let alertsRead = 0;
async function loadAlertHistory(force = false) {
  if (settingsPage !== 'Alerts' || (!force && Date.now() - alertsRead < 30000)) return;
  alertsRead = Date.now();
  const card = $('alertHistoryCard');
  const [log, watch] = await Promise.all([
    Promise.resolve(go().AlertLog()).then((a) => ({ a: a || [], err: '' }), (e) => ({ a: null, err: String(e?.message || e) })),
    Promise.resolve(go().Watchdog()).catch(() => null),
  ]);
  mountAlertHistory(card, {
    alerts: log.a, problem: log.err, watch,
    snooze: async (check, hours) => { try { await go().SnoozeCheck(check, hours); } catch (e) { showError(e); } loadAlertHistory(true); },
    name: (id) => (catalog?.apps || []).find((a) => a.id === id)?.name || '',
    page: (id) => pageOpener.open(id),
  });
}

// This machine › Take the homelab off this machine (homelab uninstall).
const uninstallActions: UninstallActions = {
  plan: async (o) => { try { return await go().UninstallPlan(o); } catch (e) { showError(e); throw e; } },
  run: async (o, onLine) => {
    try {
      await inTurn('Taking the homelab off this machine', async () => {
        const off = window.runtime.EventsOn('cli:log', onLine);
        try { await go().Uninstall(o); } finally { if (typeof off === 'function') off(); }
      }, (behind) => onLine(`~${waitWords(behind)}`));
    } catch (e) { showError(e); throw e; }
  },
};
// On the computer only: a phone or the web page never takes the homelab off, nor deletes its data or backups
// (the owner, Nov 27, 2026), and the web page has no such method to call.
if (!onPhone()) {
  $('uninstallGroup').hidden = false;
  mountUninstall($('uninstallCard'), { machine: thisMachine, on: uninstallActions, hostOnly: mirrored() });
}

// Settings as last read (store.ts), with Phones and People beside them.
// The settings marked (focus) are a Setup step's, asked for from there.
let settingsFocus: string[] = [];
export const settingsData = store(async () => {
  if (onPhone()) {
    loadPhones();
    loadTailnet();
    loadPeople();
    const tests = testable ? null : go().SettingTests().catch(() => []);
    const r = (await go().Settings()) as unknown as { settings?: settings.Setting[]; computerOnly?: string[] } | settings.Setting[];
    if (tests) testable = new Set(await tests);
    return phoneSettings(r);
  }
  loadPhones();
  loadTailnet();
  loadPeople();
  // Which settings have a Test, asked once, beside the settings.
  const tests = testable ? null : go().SettingTests().catch(() => []);
  const list = await go().Settings();
  if (tests) testable = new Set(await tests);
  return list;
});
settingsData.watch(() => {
  if (settingsData.error) { form = null; formProblem($('settingsForm'), String(settingsData.error)); return; }
  drawSettings(true, true);
});
// An app's own settings (.env.example's last two parts): on its page under Settings › Apps.
const appSection = /^App (ports|settings)/;
/** The ones the web page only shows: changed at the computer. */
let atComputer = new Set<string>();
/** What a phone's page lists: no secret, and none the computer keeps to itself but an app's own, shown as they are,
 * so that Apps lists every installed app as the computer does (the owner, Dec 23: "Only two apps show up"). */
export function phoneSettings(r: { settings?: settings.Setting[]; computerOnly?: string[] } | settings.Setting[]): settings.Setting[] {
  const list = Array.isArray(r) ? r : r.settings || [];
  const keep = new Set(Array.isArray(r) ? [] : r.computerOnly || []);
  const out = list.filter((s) => !s.secret && (!keep.has(s.key) || appSection.test(s.section)));
  atComputer = new Set(out.filter((s) => keep.has(s.key)).map((s) => s.key));
  return out;
}

export function loadSettings(focus: string[] = []) {
  settingsFocus = focus;
  return settingsData.load();
}

export function drawSettings(afresh: boolean, scroll: boolean) {
  renderAppearance();
  const list = settingsData.value!, focus = settingsFocus;
  if (afresh) {
    for (const k of Object.keys(changed)) delete changed[k];
    markChanged();
    formVersion++;
  }
  const checks: Record<string, setup.Step> = {};
  for (const s of lastSteps) for (const k of s.settings || []) checks[k] = s;
  const pages: FormPage[] = settingsPages(list);
  // What an app's install asks for is up front; a key Library can do without (Connected apps) only once its app is in.
  const here = (id: string) => (statusById?.[id]?.state || 'missing') !== 'missing';
  const asked = (catalog?.apps || []).flatMap((a) => (a.inputs || []).filter((k) => settingBox(k) !== 'Connected apps' || here(a.id)));
  const wanted = new Set([...everyday, ...asked, ...Object.keys(checks), ...focus]);
  everydayCount = list.filter((s) => wanted.has(s.key)).length;
  moreCount = list.length - everydayCount;
  if (focus.length) settingsPage = pages.find((pg) => pg.items.some((s) => s.key === focus[0]))?.name || settingsPage;
  if (!settingsPage) settingsPage = settingsFront;
  if (settingsPage !== settingsFront && !pages.some((pg) => pg.name === settingsPage) && !extraPages.includes(settingsPage) && settingsPage !== appsPage) settingsPage = pages[0]?.name || '';
  form = { pages, wanted, focus, checks, testable: testable!, label: settingLabel, unit: settingUnit, choices: settingChoice, box: (key) => (atComputer.has(key) ? `Set on the ${thisMachine.replace('This ', '')}` : settingBox(key)), fixed: atComputer, view: settingsView(), on: formActions,
    phone: remote(), readOnly: onPhone() && !document.documentElement.classList.contains('can-change') };
  renderSettingsNav(pages);
  filterSettings();
  if (scroll && focus.length) document.getElementById('setting-' + focus[0])?.scrollIntoView({ block: 'center' });
}

// The other settings each test reads (setup.Tester).
const testReads: Record<string, string[]> = {
  CLOUDFLARE_API_TOKEN: ['HOMELAB_DOMAIN'],
  TUNNEL_TOKEN: ['CLOUDFLARE_API_TOKEN'],
  ADGUARD_USER: ['ADGUARD_PASSWORD'], ADGUARD_PASSWORD: ['ADGUARD_USER'],
  NPM_API_EMAIL: ['NPM_API_PASSWORD'], NPM_API_PASSWORD: ['NPM_API_EMAIL'],
};

// The form as last read, and its version: a new one drops what was typed.
export let form: FormProps | null = null;
let formVersion = 0;
const settingsView = (): FormView => ({ query: $('settingsSearch').value, page: settingsPage, showAll: settingsShowAll });
const isSecret = (key: string) => !!form?.pages.some((pg) => pg.items.some((s) => s.key === key && s.secret));
const formActions: FormActions = {
  edited: (edits) => {
    for (const k of Object.keys(changed)) delete changed[k];
    Object.assign(changed, edits);
    markChanged();
  },
  // The test checks the saved values, so a value just typed is saved
  // first, with the ones its test reads too (the Domain for the token).
  test: async (key, pending) => {
    let used = false;
    const save = {};
    for (const k of testReads[key] || []) if (k in changed && !(isSecret(k) && changed[k] === '')) save[k] = changed[k];
    if (pending !== undefined) {
      if (!(isSecret(key) && pending === '')) save[key] = pending;
      used = true;
    }
    if (Object.keys(save).length) {
      try { await go().SaveSettings(save); } catch (e) { return { result: { tone: 'bad', text: errorText(e) }, used: false }; }
    }
    try {
      const r = await go().TestSetting(key);
      return { result: { tone: r.ok ? 'ok' : 'bad', text: r.message }, used };
    } catch (e) {
      return { result: { tone: 'bad', text: errorText(e) }, used };
    }
  },
  copy: async (key) => {
    try {
      await go().CopySetting(key);
      return { tone: 'ok', text: 'Copied' };
    } catch (e) {
      return { tone: 'bad', text: errorText(e) };
    }
  },
  choose: async (key) => { try { return (await go().ChooseFolder(key)) || ''; } catch (e) { showError(e); return ''; } },
};

// The page Settings shows; People and Phones are pages of their own.
let settingsPage = '';
/** On a phone, Settings opens on the list of its pages, as the iPhone's own does (the owner, Dec 23: worse than on the iPad). */
export const settingsFront = 'Settings';
const extraPages = ['General', 'Appearance', 'People', 'Devices', 'Connections', ...(onPhone() ? ['Storage'] : [])];

const pageGroups: [string, string[]][] = [
  ['', ['Setup', 'General', 'People', 'Devices', 'Connections', 'Automatic care', 'Alerts', 'Access']],
  // Machine, not the machine's own name again over its page (the Settings handoff).
  ['Machine', [thisMachine, 'Storage', 'Appearance', 'Library']],
];
// Every app's own page, under the one Apps row: installed first, then the rest, Other apps last.
let appNavPages: AppsListPage[] = [];
let navGroups: NavGroup[] = [];
function renderSettingsNav(pages) {
  const installed = (name) => Object.values(statusById || {}).some((a) => a.name === name && a.state !== 'missing');
  // Appearance is the computer's own window: on the web page, People and Phones.
  const general = [...pages.filter((p) => p.kind === 'general').map((p) => p.name), ...((setupListed && (!onPhone() || mayChange())) || onSetup() ? [setupPage] : []), ...(onPhone() ? ['General', 'People', 'Devices', 'Connections', 'Storage'] : extraPages)].filter((n) => n !== 'Connections' || connections.may());
  const apps = pages.filter((p) => p.kind === 'app');
  const known = Object.keys(statusById || {}).length > 0;
  const mine = known ? apps.filter((p) => installed(p.name) || p.name === 'Other apps') : apps;
  const others = known ? apps.filter((p) => !mine.includes(p)) : [];
  const groups: NavGroup[] = pageGroups.map(([head, names]) => ({ head, items: names.filter((n) => general.includes(n)) }));
  const named = new Set(pageGroups.flatMap(([, names]) => names));
  groups[1].items.push(...general.filter((n) => !named.has(n)));
  // Each app's page goes under Apps (the Settings handoff, PR 1): one row, its page a list to filter, the apps not
  // installed a switch away; Search settings still finds every app's settings, their matches counted on that row.
  const idOf = (name) => (catalog?.apps || []).find((a) => a.kind !== 'helper' && (name === a.name || name.startsWith(a.name + ' ')))?.id;
  const byName = (a, b) => Number(a.name === 'Other apps') - Number(b.name === 'Other apps') || a.name.localeCompare(b.name);
  appNavPages = [...mine.sort(byName).map((p) => ({ name: p.name, id: idOf(p.name), installed: true })),
    ...others.sort(byName).map((p) => ({ name: p.name, id: idOf(p.name), installed: false }))];
  navGroups = [...groups, ...(apps.length ? [{ head: '', items: [appsPage] }] : [])];
}
// Setup is a page of Settings on the computer (the owner, Nov 28): its own screen still, with Settings lit in the
// sidebar and Setup in Settings' list while it shows, as Backups is part of Home.
const setupPage = 'Setup';
// Setup listed in Settings while its first two stages have steps left, or while it shows (DEV-12). On the web page
// only once its steps are read, and only where they can be done.
let setupListed = !onPhone();
export function setSetupListed(on: boolean) { if (setupListed !== on) { setupListed = on; settingsNavChanged(); } }
const onSetup = () => !!$('setup')?.classList.contains('active');
function pickSettingsPage(name) {
  if (name === setupPage) { show('setup'); return; }
  if (onSetup()) show('settings');
  settingsPage = name;
  if (savedOn !== null && savedOn !== name) hideSaved();
  $('settingsSearch').value = '';
  filterSettings();
  document.querySelector('main').scrollTo({ top: 0 });
  tabChanged();
}
// No page to go back to (Settings left before it was read once) keeps the one it has: an empty one showed nothing.
// Phones was renamed Devices (the owner, Dec 3): a page kept under the old name opens the new one.
// Reaching the apps was renamed Access (the Settings handoff, PR 1).
keepsTabs('settings', () => settingsPage, (page) => { if (!page) return; settingsPage = ({ Phones: 'Devices', 'Reaching the apps': 'Access' } as Record<string, string>)[page] || page; $('settingsSearch').value = ''; filterSettings(); });
// A page in a folded category has no button until its fold opens: picked
// directly, its fold opens with it.
export function showSettingsPage(name) {
  pickSettingsPage(name);
}

let everydayCount = 0;
let moreCount = 0;
let settingsShowAll = false;
$('settingsAll').onclick = () => { settingsShowAll = !settingsShowAll; filterSettings(); };

// The Save button appears, with a count, once something changed.
function markChanged() {
  const n = Object.keys(changed).length;
  $('saveSettings').hidden = n === 0;
  $('saveSettings').textContent = n === 1 ? 'Save 1 change' : `Save ${n} changes`;
  if (n) hideSaved();
}

// Saved, said where Save was. An app running with what changed is offered Restart: it reads its settings
// when it starts, so until then it runs with the old ones. Both go at the next change or on another page.
let savedOn: string | null = null;
function hideSaved() {
  savedOn = null;
  $('settingsSaved').hidden = true;
  $('settingsRestart').hidden = true;
}
function saySaved(keys: string[]) {
  const ids = [...new Set(keys.map((k) => keyApp(k)?.[2]).filter((id): id is string => !!id))];
  const apps = ids.map((id) => statusById?.[id]).filter((a): a is api.AppStatus => !!a && a.state === 'running');
  savedOn = settingsPage;
  $('settingsSaved').hidden = false;
  const restart = $('settingsRestart') as HTMLButtonElement;
  restart.hidden = !apps.length;
  restart.textContent = apps.length === 1 ? `Restart ${apps[0].name}` : `Restart ${apps.length} apps`;
  restart.onclick = () => { hideSaved(); for (const a of apps) appActions.act(a, 'restart'); };
}

function filterSettings() {
  if (!form) return;
  const phoneSized = compact(), front = phoneSized && settingsPage === settingsFront;
  if (settingsPage === settingsFront && !front) settingsPage = 'General'; // the list is beside the page
  form = { ...form, view: settingsView() };
  const searching = !!form.view.query.trim();
  $('settings').classList.toggle('listed', phoneSized);
  $('settings').classList.toggle('front', front);
  // General draws its own rows (General.tsx); a search still finds them, as form rows.
  const board = !searching && settingsPage === 'General';
  // Alerts' own rows too (Alerts.tsx): each kept as it's changed, with no Save.
  const ownRows = (pg: FormPage) => (pg.name === 'Alerts' ? { ...pg, items: pg.items.filter((s) => !alertKeys.includes(s.key)) } : pg);
  mountForm($('settingsForm'), searching ? form : { ...form, pages: form.pages.map((pg) => (board && pg.name === 'General' ? { ...pg, items: [] } : ownRows(pg))) }, formVersion);
  const sh = shownSettings(form.pages, form.view, form.wanted, form.label, form.checks);
  // Apps' list on its page; an app's own page has its logo and name over its settings.
  const appShown = appNavPages.find((p) => p.name === settingsPage) || null;
  $('appsListCard').classList.toggle('offpage', searching || (settingsPage !== appsPage && !appShown));
  mountAppsList($('appsListCard'), { pages: settingsPage === appsPage ? appNavPages : [], pick: pickSettingsPage, app: appShown });
  for (const [id, name] of [['thisMacCard', thisMachine], ['uninstallGroup', thisMachine], ['storageDisks', 'Storage'], ['appearanceCard', 'Appearance'], ['peopleCard', 'People'], ['phonesCard', 'Devices'], ['tailnetCard', 'Devices'], ['alertHistoryCard', 'Alerts'], ['connectionsCard', 'Connections']]) $(id).classList.toggle('offpage', searching || settingsPage !== name);
  if (!remote() && !searching && settingsPage === 'Storage' && $('settings').classList.contains('active')) spaceOnDrives.look();
  connections.show(!searching && settingsPage === 'Connections');
  const own = onPhone() && !searching && (settingsPage === 'Alerts' || settingsPage === 'Devices') ? settingsPage : '';
  $('ownCard').classList.toggle('offpage', !own);
  mountOwn($('ownCard'), own); // this device's own alerts and lock: the web page's alone
  drawAlerts(!searching && settingsPage === 'Alerts');
  loadAlertHistory();
  if ($('settingsNav').parentElement !== $('settingsSide')) $('settingsSide').appendChild($('settingsNav'));
  renderSettingsNav(form.pages); // Setup in the list or not (DEV-12), as Setup shows now
  const nav = { groups: navGroups, active: onSetup() ? setupPage : settingsPage, counts: searching ? sh.counts : null, pick: pickSettingsPage, apps: appNavPages.map((p) => p.name) };
  mountNav($('settingsNav'), nav);
  if (phoneSized) mountFront($('settingsPick'), { ...nav, front, searching, app: !!appShown, open: pickSettingsPage, home: settingsFront });
  else mountPagePicker($('settingsPick'), nav);
  placeSearch();
  renderGeneral();
  $('settingsForm').classList.toggle('searching', searching);
  $('settingsNone').hidden = sh.keys.size > 0 || !searching;
  $('settingsAll').hidden = searching || !sh.pageMore;
  $('settingsAll').textContent = settingsShowAll ? 'Hide advanced settings' : 'Advanced settings';
  $('settingsAll').setAttribute('aria-expanded', String(settingsShowAll));
  // Each page says its name, as Home's and Backups' do (it was in the bar over the page, which is gone since Dec 18). An
  // app's own page has its logo and name; where the pages are a drop-down, that says it.
  $('settingsTitle').textContent = searching && !front ? 'Search results' : settingsPage;
  $('settingsTitle').hidden = !searching && !!appShown;
}
$('settingsSearch').oninput = filterSettings;
// The search sits at the top of the list on the left, as System Settings' does; over the page where the list is
// folded away (a narrow window, the phone's page), so it is always there.
// The search over Settings' list, in a row of the sidebar of its own (#sideSearch) that stays put while the list scrolls
// under it (the Settings handoff, PR 1); over the page when the list isn't in the sidebar (a narrow window, the web page).
function placeSearch() {
  // The web page's sidebar is its own (an iPad, a browser): the search at the top of the list, as it was.
  const search = $('settingsSearch'), side = $('settingsSide'), row = onPhone() ? side : $('sideSearch');
  if (!$('settings').classList.contains('active') && !onSetup()) return;
  // Customize sidebar hides the list only while it's edited: the search stays with it, not over the page's first card.
  const inList = document.documentElement.classList.contains('side-editing') || getComputedStyle(side).display !== 'none';
  if (inList && search.parentElement !== row) row.insertBefore(search, row.firstChild);
  else if (!inList && search.parentElement === row) $('settingsTools').insertBefore(search, $('saveSettings'));
}
new ResizeObserver(() => placeSearch()).observe(document.body);
narrowScreen.addEventListener('change', () => filterSettings());
new MutationObserver(() => placeSearch()).observe($('settings'), { attributes: true, attributeFilter: ['class'] });
/** Settings' list in the sidebar again: Setup shown or left, or its steps changed. */
export function settingsNavChanged() { if (form) filterSettings(); }
connections.changed = settingsNavChanged;

// A Setup step's settings: Settings opens at the first of them, each
// marked, keeping what was typed (read first if never read).
export function showSettings(keys) {
  settingsFocus = keys;
  const kept = settingsData.at > 0;
  show('settings');
  if (kept) drawSettings(false, true);
}

$('saveSettings').onclick = async () => {
  const values: Record<string, string> = {};
  for (const [k, v] of Object.entries(changed)) {
    if (isSecret(k) && v === '') continue; // keep the stored secret
    values[k] = v;
  }
  try {
    await go().SaveSettings(values);
    if (!onPhone()) stepsData.set(await go().Setup()); // check the new values (Setup is the computer's)
    await loadSettings(); // "Saved" says it; the Setup-step outline is only for a step's own settings (the owner, Dec 20)
    saySaved(Object.keys(values));
  } catch (e) { showError(e); }
};
