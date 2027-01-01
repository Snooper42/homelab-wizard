import { demoDoor } from '../sections';
import { bankAgain } from '../finances/forms/Connect';
import { mountFinanceSheet, type What } from '../finances/Edit';
import { changedElsewhere, mergeLedger, mergePlan } from '../finances/merge';
import { mountFinMenu, mountFinances } from '../finances/Finances';
import { dayShort, isoDay, setHidden, todayISO } from '../finances/money';
import { mountBalances } from '../finances/widgets/Worth';
import type { SinceState } from '../finances/widgets/Ledger';
import type { InvestState } from '../finances/widgets/Investments';
import { store } from '../store';
import { type Running } from '../finances/homelab';
import { catalog } from './choose';
import { statusData } from './status';
import { $, compact, errorText, go as homelab, narrowScreen, onPhone, showError } from '../core';
import { navigate } from '../app';
import { mirrored } from '../mirror';
import { keepsTabs, tabChanged } from '../tabs';
import { connections } from '../settings/connections';
import { householdShared, installPrivate, isLocked, lock, privateState, watchPrivate } from '../finances/privacy';
import { type ConnectionsProps, mountConnections, type Service } from '../finances/Connections';
import { mountPrivate } from '../finances/Private';
import { mountShared } from '../finances/Shared';
import { logoAsks } from '../finances/logoService';
import { demoApp, demoOn, startDemo, stopDemo } from '../finances/demo';
import { sortable } from '../finances/guessCategory';
import { added, bareOf, hold, keepBare, left, named, placesLedger, readBare, sendable, setWaiting, waiting, withHeld } from '../finances/waiting';

installPrivate();

/** The homelab's calls; while the demo is on, the made-up household's (demo.ts). */
const go = () => (demoOn() ? demoApp(homelab()) : homelab());

export const financesData = store(() => go().Finances());
// Finances not read and home not answering: what this phone knows by name is enough to add a transaction with.
financesData.watch(() => {
  if (!holds() || financesData.value || !isAway(financesData.error) || away.on) return;
  const b = readBare();
  if (!b) return;
  away.on = true;
  home = placesLedger(b);
  ledgerData.set(withHeld(home, waiting()));
});
financesData.watch(draw);
// What actually happened, beside the plan: read with it, kept as it is.
export const ledgerData = store(async () => shown(await go().FinancesLedger()));
ledgerData.watch(draw);
// On a member's phone, what the household shares with her: read with hers, shown locked or not.
export const sharedData = store(() => householdShared());
sharedData.watch(draw);
// Which apps run (Status), for the payments the homelab does the job of: drawn again as it comes.
statusData.watch(() => { if (financesData.value) draw(); });
// Locked, opened, or made private: what was shown goes, and is read again (locked, the unlock card instead).
watchPrivate(() => {
  if (privateState() === 'locked') { financesData.forget(); ledgerData.forget(); close(); }
  draw();
  loadFinances();
});
// Another screen picked locks them.
new MutationObserver(() => { if (!$('finances').classList.contains('active')) lock(); }).observe($('finances'), { attributes: true, attributeFilter: ['class'] });

/** The apps running here, each with the paid services it stands in for (the catalog's, from docs/Savings.md). */
function runningApps(): Running[] {
  const up = new Set((statusData.value?.apps || []).filter((a) => a.state === 'running').map((a) => a.id));
  return (catalog?.apps || []).filter((a) => up.has(a.id) && a.replaces?.length).map((a) => ({ name: a.name, replaces: a.replaces! }));
}
const runs = (id: string) => (statusData.value?.apps || []).some((a) => a.id === id && (a.state === 'running' || a.state === 'elsewhere'));
const wallosRunning = () => runs('wallos');
/** The apps Update balances reads from on a click: those running, on the computer and the web page alike. */
/** Opens a document in the homelab's own Paperless, at its address for this device; nothing where it isn't here. */
function openPaperless() {
  const a = statusData.value?.apps?.find((x) => x.id === 'paperless');
  const url = a && a.state !== 'missing' && (a.address ? 'https://' + a.address : a.url);
  return url ? (id: number) => { Promise.resolve(go().Open(`${url.replace(/\/+$/, '')}/documents/${id}/details`)).catch(showError); } : undefined;
}

function fromApps() {
  const all = [
    { id: 'firefly-iii', name: 'Firefly III', read: () => go().FinancesFromFirefly() },
    { id: 'ghostfolio', name: 'Ghostfolio', read: () => go().FinancesFromGhostfolio() },
  ];
  return all.filter((a) => runs(a.id)).map(({ name, read }) => ({ name, read }));
}
let invest: InvestState = {};
let autoTried = '';
async function readInvestments() {
  invest = { busy: true };
  draw();
  try {
    const r = await go().FinancesReadInvestments();
    const held = (r.view.plan.accounts || []).filter((a) => a.holdings?.length);
    const count = held.reduce((t, a) => t + a.holdings!.length, 0);
    const time = new Date().toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
    const n = (k: number, one: string, many: string) => `${k} ${k === 1 ? one : many}`;
    // Signed in is said even with nothing in Ghostfolio yet, so the token is known to work.
    const said = !r.accounts ? `Signed in to Ghostfolio at ${time}: it has no accounts yet. Add yours there, named as they are here, then Sync now.`
      : !r.holdings ? `Signed in to Ghostfolio at ${time}: its ${n(r.accounts, 'account holds', 'accounts hold')} nothing yet. Add a buy for each holding there, then Sync now.`
      : `Read from Ghostfolio at ${time}: ${n(count, 'holding', 'holdings')} in ${n(held.length, 'account', 'accounts')}.`;
    invest = { said, unmatched: r.unmatched };
    financesData.set(r.view);
  } catch (e) {
    invest = { problem: `Could not read Ghostfolio: ${errorText(e)}` };
  }
  draw();
}
/** A buy or a sale typed on the card: into Ghostfolio, then read back. Throws why not, for the form to say. */
async function addInvestment(x: app.InvestmentAdd) {
  const r = await go().FinancesAddInvestment(x);
  const time = new Date().toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  invest = { said: `Added to Ghostfolio: ${x.sold ? 'sold' : 'bought'} ${x.shares} ${x.symbol}${x.newName ? `, in ${x.newName}` : ''}. Read again at ${time}.`, unmatched: r.unmatched };
  financesData.set(r.view);
}
/** A buy or a sale put right, or deleted, in Ghostfolio, then read back. Throws why not, for the card to say. */
const tradeOps = {
  list: (account: string, symbol: string) => go().FinancesInvestmentTrades(account, symbol),
  change: async (t: app.InvestmentTrade) => {
    const r = await go().FinancesChangeInvestment(t);
    const time = new Date().toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
    invest = { said: `Changed in Ghostfolio: the ${t.sold ? 'sale' : 'buy'} of ${t.symbol} on ${t.date}. Read again at ${time}.`, unmatched: r.unmatched };
    financesData.set(r.view);
  },
  remove: async (t: app.InvestmentTrade) => {
    const r = await go().FinancesDeleteInvestment(t.account, t.id);
    const time = new Date().toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
    invest = { said: `Deleted from Ghostfolio: the ${t.sold ? 'sale' : 'buy'} of ${t.symbol} on ${t.date}. Read again at ${time}.`, unmatched: r.unmatched };
    financesData.set(r.view);
  },
};
function readEachMorning(v: finance.View) {
  const at = new Date(v.plan.holdingsRead || '');
  if (demoOn() || phone || v.readOnly || v.plan.readByHand || isNaN(at.getTime()) || autoTried === v.today || invest.busy) return;
  if (!$('finances').classList.contains('active') || !runs('ghostfolio')) return;
  if (isoDay(at) >= v.today && Date.now() - at.getTime() < 12 * 3600000) return;
  autoTried = v.today;
  readInvestments();
}
export function loadFinances() { statusData.fresh(5 * 60000); return Promise.all([financesData.load(), ledgerData.load(), phone ? sharedData.load() : null]).then(() => {}); }

let tab = 'overview';
// The group of accounts Net worth opens on (a sidebar balance), "" for all of them.
let group = '';
// Back and Forward step through the tabs (and a Net worth group) as through screens.
keepsTabs('finances', () => tab + (group ? '|' + group : ''), (t) => { const [page, g] = t.split('|'); tab = page; group = g || ''; draw(); });
let sel: number | null = null;
let opened = 0;
// The form open in the sheet, drawn again over each plan read while it is.
// Why the open form's last save was refused, counted so the same words show again.
let refused = { n: 0, say: '' };
let editing: { what: What; id?: string; kind?: string; n: number } | null = null;
const phone = document.documentElement.classList.contains('companion');
/** Connecting a bank, wherever Finances may be changed: Plaid's own page opens beside this one, and only its address passes
 *  through here. A browser opens it as a window it can close again; the app, and a web app kept on a Home Screen, in the browser. */
const link = {
  state: () => go().FinancesBank(),
  signIn: (id: string) => go().FinancesPlaidSignIn(id),
  signedIn: () => go().FinancesPlaidCheck(),
  read: () => go().FinancesReadBank(),
  open: (url: string) => {
    if (!phone) { go().Open(url); return null; }
    if (matchMedia('(display-mode: standalone)').matches) { window.open(url, '_blank', 'noopener'); return null; }
    // Its way back to this page is cut before it goes there.
    const w = window.open('', '_blank', `popup,width=480,height=760,left=${Math.max(0, Math.round((screen.width - 480) / 2))},top=80`);
    if (w) { w.opener = null; w.location.href = url; }
    return w;
  },
};
/** What only the homelab's own computer does: a key or a setup code never passes through a page or a phone (companion.OnlyOnHost). */
const bank = phone || mirrored() ? undefined : {
  connect: (code: string) => go().FinancesConnectBank(code),
  turnOff: () => go().FinancesTurnOffBank(),
  plaidKeys: (client: string, secret: string) => go().FinancesPlaidKeys(client, secret),
  disconnect: (id: string) => go().FinancesPlaidDisconnect(id),
};

// Whether a bank connected stopped letting the homelab in: looked at (from what the daily read kept, asking no bank) as
// Finances is first shown, and as the bank's sheet closes.
let bankStopped = false, bankLooked = false, bankSeen = 0;
function lookAtBank() {
  bankLooked = true;
  if (bank) link.state().then((st) => { const now = bankAgain(st); if (now !== bankStopped) { bankStopped = now; draw(); } }, () => {});
}

// A browser turned or resized across a phone's width (an iPad in Split View) changes the layout: tabs, or the menu.
narrowScreen.addEventListener('change', () => { if (onPhone()) draw(); });

function draw() {
  // Her private Finances, locked: the card that unlocks them, nothing else.
  mountPrivate($('finPrivate'));
  mountShared($('finShared'), sharedData.value);
  const locked = privateState() === 'locked' || isLocked(financesData.error);
  $('finRoot').hidden = locked;
  // The plan is read for the sidebar on every screen: a failure is said on Finances only.
  if (financesData.error && !locked && !away.on && $('finances').classList.contains('active')) showError(financesData.error);
  const v = financesData.value || null;
  // Hide amounts, as the plan keeps it: every device that shows it follows.
  setHidden(!!v?.plan.hideAmounts);
  mountFinances($('finRoot'), {
    v, ledger: (!away.on && ledgerData.value) || null, tab, tryPlan: tryOn, sel: sel ?? (v && !v.periods[0]?.now ? 0 : 1),
    error: financesData.error ? errorText(financesData.error) : undefined,
    retry: () => { financesData.load(); },
    unread: !ledgerData.value && !away.on && ledgerData.error ? { why: errorText(ledgerData.error), again: () => ledgerData.load() } : undefined,
    setTab: (t) => { tab = t; group = ''; draw(); tabChanged(); },
    group,
    setGroup: (g) => { group = g; draw(); tabChanged(); },
    pick: (i) => { sel = i; draw(); },
    edit: open,
    setSince,
    saveSettings: (s) => save({ ...financesData.value!.plan, currency: s.currency, holidays: s.holidays, rates: s.rates, quiet: s.quiet?.length ? s.quiet : undefined, calendarKey: s.calendarKey, calendarAmounts: s.calendarKey ? s.calendarAmounts || undefined : undefined }),
    keep: save,
    exportFile,
    // A month's page: opened in the browser to print (it prints itself); on a phone, shared or downloaded.
    printMonth: async (name, html) => (phone ? exportFile(name, html) : `Opened ${await go().PrintFinances(name, html)} to print`),
    toggleHidden: v && !v.readOnly ? () => toggleHideAmounts(true) : undefined,
    readReceipt: receipts.read,
    readCardPicture: cardPictures.read,
    readCardPrices: () => go().FinancesCardPrices(),
    // Update prices (TCGdex, on this click): wherever Finances may be changed; the plan comes back with the prices in.
    updatePrices: !v || v.readOnly || demoOn() ? undefined : async () => { const r = await go().FinancesUpdatePrices(); financesData.set(await go().Finances()); return r; },
    saveLedger,
    running: runningApps(),
    calendar: demoOn() ? undefined : () => go().FinancesCalendar(),
    applePay: privateState() === 'none' && !demoOn(),
    // Wallos's subscriptions while Wallos runs, on the computer and the web page alike.
    fromWallos: demoOn() || !wallosRunning() ? undefined : () => go().FinancesFromWallos(),
    phone,
    waiting: demoOn() ? [] : waiting().items,
    demo: demoOn(),
    setDemo: v && !v.readOnly && !away.on && (privateState() === 'none' || privateState() === 'plain') ? setDemo : undefined,
    awayWith: !v && away.on ? readBare() : null,
    bankAgain: bankStopped,
    sync: bank || demoOn() ? undefined : syncBank,
    bankStands: demoOn() ? undefined : syncBank,
    bankSeen,
    compact: compact(),
    // Read now and Add a holding wherever Finances may be changed (the computer, a phone allowed to change it): never hidden
    // behind Status, which may not see the Ghostfolio that answers; when it does not answer, the card says so.
    investments: !v || v.readOnly || demoOn() ? undefined : { read: readInvestments, state: invest, add: addInvestment, find: (q: string) => go().FinancesFindSymbol(q), trades: tradeOps, follow: async (sym: app.AppSymbol) => { financesData.set(await go().FinancesFollow(sym)); } },
  });
  // Kept for adding one away from home; a phone that may only look, or whose Finances are private, keeps none.
  if (phone && v && ledgerData.value && !away.on && !demoOn()) keepBare(holds() && !v.readOnly ? bareOf(v, ledgerData.value) : null);
  if (v) readEachMorning(v);
  if (v && !away.on) { findLogos(); sortArrivals(); }
  if (v && !demoOn() && $('finances').classList.contains('active') && !bankLooked) lookAtBank();
  // A form left open keeps what is typed in; its Save then builds on this plan.
  if (editing && formView()) mountFinanceSheet($('finSheetBox'), sheetFor(formView()!));
  drawConnections();
  // Finances' own menu in the sidebar, while Finances shows (a narrow phone keeps its tabs).
  if (!compact()) mountFinMenu($('finMenu'), { tab, setTab: (t) => { tab = t; group = ''; navigate('finances'); draw(); tabChanged(); } });
  // The sidebar's balances, while Finances shows: a group opens Net worth on it (Investments its own screen), an account its
  // own page, Accounts the list.
  const toTab = (t: string) => { tab = t; group = ''; navigate('finances'); draw(); tabChanged(); };
  mountBalances($('finNav'), v, {
    group: (g) => { if (g === 'investments') return toTab('investments'); tab = 'worth'; group = g; navigate('finances'); draw(); $('finRoot').querySelector('.fx-groupcard')?.scrollIntoView({ block: 'start' }); },
    account: (id) => toTab('account:' + id),
    all: () => toTab('accounts'),
  });
  // The sidebar counts the paychecks that leave checking under the cushion.
  const low = v ? v.periods.filter((p) => p.left < (v.plan.cushion || 0)).length : 0;
  $('financesCount').textContent = low ? String(low) : '';
}

// The logo service (Logo.dev, opt-in by the household's key on the computer): what has no rich logo yet is asked of it
// once, a round at a time, and kept in the plan. Off (no key) or stopped (the key refused, or Logo.dev asking to wait),
// nothing more is asked until Finances is opened again; a round that kept nothing waits a minute before the next.
let logoService: 'unknown' | 'on' | 'off' | 'stopped' = 'unknown';
let logosBusy = false;
let logosIdle = 0;
async function findLogos() {
  const v = financesData.value;
  if (demoOn() || logosBusy || logoService === 'off' || logoService === 'stopped' || !v || v.readOnly || !ledgerData.value || privateState() !== 'none' || editing || Date.now() - logosIdle < 60000) return;
  const asks = logoAsks(v.plan, ledgerData.value);
  if (!asks.length) return;
  logosBusy = true;
  let r: app.FoundLogos | undefined;
  try { r = await go().FinancesFindLogos(asks); } catch { /* the homelab away, or the plan changed meanwhile: the next opening asks again */ }
  logosBusy = false;
  logoService = !r ? 'stopped' : !r.on ? 'off' : r.stopped ? 'stopped' : 'on';
  // Drawn with what was kept, which starts the next round of what is left.
  if (r?.view) financesData.set(r.view);
  else logosIdle = Date.now();
}

// What a bank brings in takes its category by itself: each still waiting under To review with none, that says what it is. Tried
// once for each, and quietly: one it can't keep waits there as it is.
const sortedOnce = new Set<string>();
let sorting = false;
async function sortArrivals() {
  const v = financesData.value, l = ledgerData.value;
  if (sorting || !v || v.readOnly || !l || editing || privateState() === 'locked') return;
  const found = sortable(l, v.plan, v.categories || [], (t) => !!t.review && !sortedOnce.has(t.id));
  if (!found.size) return;
  found.forEach((_, id) => sortedOnce.add(id));
  sorting = true;
  try {
    ledgerData.set(shown(await go().SaveFinancesLedger(sendable({ ...l, transactions: l.transactions.map((t) => (found.has(t.id) ? { ...t, category: found.get(t.id), review: t.tap && !t.unsure ? undefined : t.review } : t)) }))));
    financesData.load();
  } catch { ledgerData.load(); }
  sorting = false;
}

async function exportFile(name: string, text: string): Promise<string> {
  if (!phone) { const file = await go().ExportFinances(name, text); return file ? `Saved to ${file}` : ''; }
  const type = name.endsWith('.json') ? 'application/json' : name.endsWith('.html') ? 'text/html' : 'text/csv';
  const file = new File([text], name, { type });
  if (navigator.canShare?.({ files: [file] })) {
    try { await navigator.share({ files: [file], title: name }); } catch (e) { if ((e as Error)?.name === 'AbortError') return ''; throw e; }
    return `Shared ${name}`;
  }
  // The page's hidden link for a file to save (the phone's report uses it too).
  const a = $('reportDownload') as HTMLAnchorElement;
  a.href = URL.createObjectURL(file);
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60000);
  return `Downloaded ${name}`;
}

// Sync now, where the bank's own sheet isn't: the homelab reads its banks, and what came in is shown.
const syncBank = (read: boolean) => go().FinancesSync(read).then(async (q) => { if (read) await Promise.all([financesData.load(), ledgerData.load()]); return q; });

// Try a change: a plan read forward on the computer (a private one, on its own phone), kept nowhere.
const tryOn = (plan: finance.Plan) => go().TryFinances(plan);

/** The made-up household on or off. What waits on this phone is never sent into it, and what was typed in it goes with it. */
async function setDemo(on: boolean) {
  close();
  try {
    while (sending) await new Promise((r) => { setTimeout(r, 100); });
    if (on) await startDemo(); else stopDemo();
  } catch (e) { showError(e); return; }
  // Nothing of the one is left on the screen, or in a form, beside the other.
  financesData.forget();
  ledgerData.forget();
  tab = 'overview'; group = ''; sel = null;
  draw(); tabChanged();
  await loadFinances();
}

demoDoor.open = async () => {
  navigate('finances');
  if (!financesData.value) await loadFinances();
  const v = financesData.value;
  if (v?.readOnly) showError(new Error('This device only looks at Finances. Try the demo on one that may change them.'));
  if (v && !v.readOnly && !away.on && !demoOn() && (privateState() === 'none' || privateState() === 'plain')) await setDemo(true);
};

async function save(plan: finance.Plan): Promise<boolean> {
  const base = financesData.value?.plan;
  try {
    let kept: finance.View;
    try { kept = await go().SaveFinances(plan); } catch (e) {
      // Changed meanwhile somewhere else: this change goes in with that one, unless both are to the same thing.
      const both = base && changedElsewhere(e) ? mergePlan(base, plan, (await go().Finances()).plan) : null;
      if (!both) throw e;
      kept = await go().SaveFinances(both);
    }
    financesData.set(kept);
    return true;
  } catch (e) {
    notKept(isAway(e) ? new Error('Your homelab can’t be reached from here, so this wasn’t saved.') : e);
    financesData.load();
    return false;
  }
}

/** Why a save was refused: at the top, and beside an open form's Save, where a phone's keyboard can't have pushed it off the screen. */
function notKept(e: unknown) {
  showError(e);
  if (!editing) return;
  refused = { n: refused.n + 1, say: errorText(e) };
  const v = formView();
  if (v) mountFinanceSheet($('finSheetBox'), sheetFor(v));
}

/** Receipts, kept on the homelab as soon as one is picked; a transaction names its own. */
const receipts = { save: (dataURL: string) => go().SaveFinancesReceipt(dataURL), read: (name: string) => go().FinancesReceipt(name), words: (name: string) => go().ReadFinancesReceipt(name) };
/** What Apple Pay paid, sent by the iPhone's own Shortcut. */
const tapPay = (what: string) => go().FinancesTap(what);
const cardPictures = { save: (dataURL: string) => go().SaveFinancesCardPicture(dataURL), read: (name: string) => go().FinancesCardPicture(name) };
// A company's real logo from its website, asked by the computer (the desktop app); a phone has none to ask with.
const fetchLogo = (site: string) => go().FinancesFetchLogo(site);

/** The ledger as home last said it, without what waits on this phone; away from the start, the places it knows by name (away.on). */
let home: finance.Ledger | null = null;
const away = { on: false };
/** Finances a phone may keep an addition for: not private ones, which hold their own changes sealed (privacy.ts). */
const holds = () => phone && !demoOn() && (privateState() === 'none' || privateState() === 'plain');
const isAway = (e: unknown) => (e as Error | null)?.name === 'Away' || e instanceof TypeError;

/** Home's ledger, just read or saved, with what still waits on this phone shown in it. */
function shown(l: finance.Ledger): finance.Ledger {
  if (demoOn()) return l;
  home = l;
  away.on = false;
  if (!phone) return l;
  if (waiting().items.length || waiting().gone.length) setWaiting(left(waiting(), l));
  return withHeld(l, waiting());
}
const patience = 8000;
/** p, or away once home has been silent for so long. */
const soon = <T>(p: Promise<T>): Promise<T> => new Promise((yes, no) => {
  const t = setTimeout(() => no(Object.assign(new Error('The homelab can’t be reached from here.'), { name: 'Away' })), patience);
  p.then(yes, no).finally(() => clearTimeout(t));
});

/** Keeps the ledger; as with the plan, after a failure it is read again, the form kept open over it. */
async function saveLedger(l: finance.Ledger): Promise<boolean> {
  // On a phone, one only added can wait there: home silent for a few seconds is as good as away.
  if (phone) l = named(l);
  const plus = holds() && home ? added(home, l) : null;
  const wait = () => {
    if (!plus || !setWaiting(hold(waiting(), plus))) return false;
    ledgerData.set(withHeld(home!, waiting()));
    return true;
  };
  // Opened away from home: there is no ledger here to save, only what was added.
  if (!away.on && !ledgerData.value) {
    // Added before the ledger was read, or while it can't be: read now, and what was typed goes in with the rest, never over it.
    await ledgerData.load();
    const had = ledgerData.value as finance.Ledger | undefined;
    if (!had) { showError(new Error(`Your transactions can’t be read, so this wasn’t saved. ${errorText(ledgerData.error)}`)); return false; }
    l = { ...had, transactions: [...(had.transactions || []), ...(l.transactions || []).filter((t) => !t.id)] };
  }
  if (away.on) { if (wait()) { void sendWaiting(); return true; } showError(new Error('This phone could not keep it: its storage is full or turned off.')); return false; }
  try {
    const base = home, mine = sendable(l);
    // Changed meanwhile somewhere else: this goes in with that, unless both are to the same transaction.
    const kept = go().SaveFinancesLedger(mine).catch(async (e: unknown) => {
      const both = base && changedElsewhere(e) ? mergeLedger(base, mine, await go().FinancesLedger()) : null;
      if (!both) throw e;
      return go().SaveFinancesLedger(both);
    });
    ledgerData.set(shown(await (plus ? soon(kept) : kept)));
    // What happened moves the balances and pays planned payments: the plan is read forward again.
    financesData.load();
    return true;
  } catch (e) {
    if (isAway(e) && wait()) return true;
    notKept(isAway(e) ? new Error('Your homelab can’t be reached from here, so this wasn’t saved.') : e);
    ledgerData.load();
    return false;
  }
}

// Sends what waits once home answers: read first, so what got through already is not sent again. One home refuses (its account
// gone) is said on it and left for its own form; the others go.
let sending = false;
async function sendWaiting() {
  if (demoOn() || sending || editing || !phone || privateState() === 'locked') return;
  if (!waiting().gone.length && !waiting().items.some((i) => !i.why)) {
    // Nothing to send: Finances opened away from home are read once it answers.
    if (away.on && document.visibilityState === 'visible') { sending = true; await loadFinances(); sending = false; }
    return;
  }
  sending = true;
  const refused = (e: unknown) => !isAway(e) && !/changed on another device/.test(String((e as Error | null)?.message));
  const send = async (ids: Set<string>) => {
    const now = shown(await soon(go().FinancesLedger()));
    const some = { ...waiting(), items: waiting().items.filter((i) => ids.has(i.t.id)) };
    if (!some.items.length && !some.gone.length) return void ledgerData.set(now);
    const saved = await soon(go().SaveFinancesLedger(withHeld(home!, some)));
    // What changed on the phone meanwhile waits for the next try.
    const sent = new Set(some.items.map((i) => JSON.stringify(i.t)));
    setWaiting({ ...waiting(), items: waiting().items.filter((i) => !sent.has(JSON.stringify(i.t))), gone: waiting().gone.filter((id) => !some.gone.includes(id)) });
    ledgerData.set(shown(saved));
  };
  try {
    const ids = waiting().items.filter((i) => !i.why).map((i) => i.t.id);
    try { await send(new Set(ids)); } catch (e) {
      if (!refused(e)) throw e;
      for (const id of ids) {
        try { await send(new Set([id])); } catch (why) {
          if (!refused(why)) throw why;
          setWaiting({ ...waiting(), items: waiting().items.map((x) => (x.t.id === id ? { ...x, why: errorText(why) } : x)) });
        }
      }
      ledgerData.set(withHeld(home!, waiting()));
    }
    await financesData.load();
  } catch { /* still away: the next try */ }
  sending = false;
}
if (phone) {
  addEventListener('online', () => { void sendWaiting(); });
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') void sendWaiting(); });
  setInterval(() => { void sendWaiting(); }, 15000);
}

function putBack(was: finance.Transaction[], only = false) {
  const now = ledgerData.value, back = new Map(was.map((t) => [t.id, t]));
  if (now) saveLedger({ ...now, transactions: only ? was : now.transactions.map((t) => back.get(t.id) || t) });
}

function setSince(keys: string[], state: SinceState) {
  const v = financesData.value!;
  // What waits now, by its key (NotYet, the day's paychecks before, is one of them), and what the balances have.
  const waiting = new Set((v.since || []).filter((s) => s.waiting).map((s) => s.key));
  const held = new Set((v.since || []).filter((s) => s.inBalance).map((s) => s.key));
  for (const key of keys) {
    waiting.delete(key);
    held.delete(key);
    if (state === 'waiting') waiting.add(key);
    if (state === 'inBalance') held.add(key);
  }
  return save({ ...v.plan, waiting: [...waiting], inBalance: held.size ? [...held] : undefined, notYet: undefined });
}

// The menu's item and the window's own shortcut can both see one ⌘⇧H: a
// second toggle this soon after the first is the same press. The eye is only ever clicked, so each click counts.
let toggled = 0;
export function toggleHideAmounts(clicked = false) {
  const v = financesData.value;
  if (!v || v.readOnly || (!clicked && Date.now() - toggled < 400)) return;
  toggled = Date.now();
  const plan = { ...v.plan, hideAmounts: !v.plan.hideAmounts || undefined };
  financesData.set({ ...v, plan });
  save(plan);
}

/** What a form is opened on: the plan as it stands; opened away from home, the names this phone kept, to add a transaction with. */
function formView(): finance.View | undefined {
  const v = financesData.value;
  if (v) return v.readOnly ? undefined : v;
  const b = away.on ? readBare() : null;
  return b ? { plan: { accounts: b.accounts }, checking: b.checking, categories: b.categories, today: todayISO() } as unknown as finance.View : undefined;
}
const sheetFor = (v: finance.View) => ({ ...editing!, refused, plan: v.plan, checking: v.checking, start: v.start, dues: v.dues, since: v.since, todays: v.days?.[0]?.events, cardSpend: v.cardSpend, today: v.today, budgetsNow: v.budgets, budgetIdeas: v.budgetIdeas, months: v.months, tryPlan: tryOn, loans: v.loans, categories: v.categories, ledger: ledgerData.value, save, saveLedger, putBack, receipts: away.on ? undefined : receipts, openPaperless: openPaperless(), cardPictures, fetchLogo, fromApps: fromApps(), bank, link: away.on ? undefined : link, sync: syncBank, tap: tapPay, close });

/** Whether Settings lists what Finances reads from: to the household's own devices that may change Finances. */
const mayConnect = () => !demoOn() && !!financesData.value && !financesData.value.readOnly && privateState() === 'none';
let connectionsShown = false, couldConnect = false;
// Settings › Connections, drawn while it shows, and again as anything in it changes.
let planAsked = false;
connections.may = () => {
  // A phone reads the plan as Finances opens: Settings opened first asks for it once, and lists the page as it comes.
  if (phone && !planAsked && !financesData.value && document.documentElement.classList.contains('finances')) { planAsked = true; void financesData.load(); }
  return mayConnect();
};
connections.show = (on) => { connectionsShown = on; drawConnections(); };
function drawConnections() {
  if (mayConnect() !== couldConnect) { couldConnect = mayConnect(); connections.changed(); }
  const v = financesData.value;
  const to = (t: string) => () => { tab = t; group = ''; navigate('finances'); draw(); tabChanged(); };
  let props: ConnectionsProps | null = null;
  if (connectionsShown && mayConnect() && v) {
    // The newest an iPhone's Shortcut added, for its line.
    const tap = (ledgerData.value?.transactions || []).filter((t) => t.tap).reduce((d, t) => (t.date > d ? t.date : d), '');
    const services: (Service | false)[] = [
      runs('ghostfolio') && { id: 'ghostfolio', name: 'Ghostfolio', app: 'ghostfolio', what: 'Investments', last: v.plan.holdingsRead, label: v.plan.holdingsRead ? 'Open' : 'Connect', open: to('investments') },
      runs('firefly-iii') && { id: 'firefly-iii', name: 'Firefly III', app: 'firefly-iii', what: 'Balances, when you ask', label: 'Read', open: () => openFromSettings('balances', 'accounts') },
      wallosRunning() && { id: 'wallos', name: 'Wallos', app: 'wallos', what: 'Subscriptions, when you ask', label: 'Open', open: to('bills') },
      !!openPaperless() && { id: 'paperless', name: 'Paperless', app: 'paperless', what: 'Receipts you link', label: 'Open', open: to('transactions') },
      { id: 'applepay', name: 'Apple Pay', brand: 'applepay', what: tap ? `Last added ${dayShort(tap)}` : 'Adds what you tap to pay', label: tap ? 'Manage' : 'Connect', open: () => openFromSettings('applepay', 'transactions') },
    ];
    props = { banks: link.state, sync: syncBank, connect: () => openFromSettings('connect', 'accounts'), services: services.filter((s): s is Service => !!s), seen: bankSeen };
  }
  mountConnections($('connectionsCard'), props);
}

/** Opens a Finances form (Add a transaction, Update balances), as the screen's own buttons do; nothing on a phone that may only look. */
export function openFinanceForm(what: What, id?: string, kind?: string) { open(what, id, kind); }

function open(what: What, id?: string, kind?: string) {
  const v = formView();
  if (!v || (away.on && what !== 'transaction')) return;
  editing = { what, id, kind, n: ++opened };
  refused = { n: 0, say: '' };
  mountFinanceSheet($('finSheetBox'), sheetFor(v));
  $('finSheet').hidden = false;
}

function close() { const was = editing?.what, back = fromSettings; fromSettings = false; editing = null; $('finSheet').hidden = true; if (was === 'bank' || was === 'connect') { bankSeen++; lookAtBank(); draw(); } if (back) navigate('settings'); }
// The sheet is Finances' own: opened from Settings it shows over the page it belongs to, and closing it goes back there.
let fromSettings = false;
/** Opens Paychecks, where a paycheck under its cushion shows what comes out of it. */
export function showPaychecks() { tab = 'pay'; group = ''; navigate('finances'); draw(); tabChanged(); }
function openFromSettings(what: What, page: string) { tab = page; group = ''; navigate('finances'); draw(); open(what); fromSettings = true; }

// The sheet is drawn, closed, once at start.
mountFinanceSheet($('finSheetBox'), null);
draw();
