import { bankAgain } from '../finances/forms/Banks';
import { mountFinanceSheet, type What } from '../finances/Edit';
import { mountFinMenu, mountFinances } from '../finances/Finances';
import { isoDay, setHidden, todayISO } from '../finances/money';
import { mountBalances } from '../finances/widgets/Worth';
import type { SinceState } from '../finances/widgets/Ledger';
import type { InvestState } from '../finances/widgets/Investments';
import { store } from '../store';
import { type Running } from '../finances/homelab';
import { catalog } from './choose';
import { statusData } from './status';
import { $, compact, errorText, go, narrowScreen, onPhone, showError } from '../core';
import { navigate } from '../app';
import { mirrored } from '../mirror';
import { keepsTabs, tabChanged } from '../tabs';
import { householdShared, installPrivate, isLocked, lock, privateState, watchPrivate } from '../finances/privacy';
import { mountPrivate } from '../finances/Private';
import { mountShared } from '../finances/Shared';
import { logoAsks } from '../finances/logoService';
import { sortable } from '../finances/guessCategory';

installPrivate();

export const financesData = store(() => go().Finances());
financesData.watch(draw);
// What actually happened, beside the plan: read with it, kept as it is.
export const ledgerData = store(() => go().FinancesLedger());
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
  if (phone || v.readOnly || v.plan.readByHand || isNaN(at.getTime()) || autoTried === v.today || invest.busy) return;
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
let editing: { what: What; id?: string; kind?: string; n: number } | null = null;
const phone = document.documentElement.classList.contains('companion');
/** The bank through SimpleFIN Bridge (opt-in), on the computer only: the setup code and the access link never pass through a
 *  page or a phone (companion.OnlyOnHost). */
const bank = phone || mirrored() ? undefined : {
  state: () => go().FinancesBank(),
  connect: (code: string) => go().FinancesConnectBank(code),
  read: () => go().FinancesReadBank(),
  turnOff: () => go().FinancesTurnOffBank(),
  plaidKeys: (client: string, secret: string) => go().FinancesPlaidKeys(client, secret),
  signIn: (id: string) => go().FinancesPlaidSignIn(id),
  signedIn: () => go().FinancesPlaidCheck(),
  disconnect: (id: string) => go().FinancesPlaidDisconnect(id),
};

// Whether a bank connected stopped letting the homelab in: looked at (from what the daily read kept, asking no bank) as
// Finances is first shown, and as the bank's sheet closes.
let bankStopped = false, bankLooked = false;
function lookAtBank() {
  bankLooked = true;
  bank?.state().then((st) => { const now = bankAgain(st); if (now !== bankStopped) { bankStopped = now; draw(); } }, () => {});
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
  if (financesData.error && !locked && $('finances').classList.contains('active')) showError(financesData.error);
  const v = financesData.value || null;
  // Hide amounts, as the plan keeps it: every device that shows it follows.
  setHidden(!!v?.plan.hideAmounts);
  mountFinances($('finRoot'), {
    v, ledger: ledgerData.value || null, tab, sel: sel ?? (v && !v.periods[0]?.now ? 0 : 1),
    error: financesData.error ? errorText(financesData.error) : undefined,
    retry: () => { financesData.load(); },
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
    toggleHidden: v && !v.readOnly ? toggleHideAmounts : undefined,
    readReceipt: receipts.read,
    readCardPicture: cardPictures.read,
    readCardPrices: () => go().FinancesCardPrices(),
    // Update prices (TCGdex, on this click): wherever Finances may be changed; the plan comes back with the prices in.
    updatePrices: !v || v.readOnly ? undefined : async () => { const r = await go().FinancesUpdatePrices(); financesData.set(await go().Finances()); return r; },
    saveLedger,
    running: runningApps(),
    calendar: () => go().FinancesCalendar(),
    // Wallos's subscriptions while Wallos runs, on the computer and the web page alike.
    fromWallos: !wallosRunning() ? undefined : () => go().FinancesFromWallos(),
    phone,
    bankAgain: bankStopped,
    sync: bank ? undefined : syncBank,
    compact: compact(),
    // Read now and Add a holding wherever Finances may be changed (the computer, a phone allowed to change it): never hidden
    // behind Status, which may not see the Ghostfolio that answers; when it does not answer, the card says so.
    investments: !v || v.readOnly ? undefined : { read: readInvestments, state: invest, add: addInvestment, find: (q: string) => go().FinancesFindSymbol(q), trades: tradeOps, follow: async (sym: app.AppSymbol) => { financesData.set(await go().FinancesFollow(sym)); } },
  });
  if (v) readEachMorning(v);
  if (v) { findLogos(); sortArrivals(); }
  if (v && $('finances').classList.contains('active') && !bankLooked) lookAtBank();
  // A form left open keeps what is typed in; its Save then builds on this plan.
  if (editing && v && !v.readOnly) mountFinanceSheet($('finSheetBox'), { ...editing, plan: v.plan, checking: v.checking, start: v.start, dues: v.dues, cardSpend: v.cardSpend, today: v.today, budgetsNow: v.budgets, budgetIdeas: v.budgetIdeas, months: v.months, tryPlan: tryOn, loans: v.loans, categories: v.categories, ledger: ledgerData.value, save, saveLedger, putBack, receipts, openPaperless: openPaperless(), cardPictures, fetchLogo, fromApps: fromApps(), bank, close });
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
  if (logosBusy || logoService === 'off' || logoService === 'stopped' || !v || v.readOnly || !ledgerData.value || privateState() !== 'none' || editing || Date.now() - logosIdle < 60000) return;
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
    ledgerData.set(await go().SaveFinancesLedger({ ...l, transactions: l.transactions.map((t) => (found.has(t.id) ? { ...t, category: found.get(t.id) } : t)) }));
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

async function save(plan: finance.Plan): Promise<boolean> {
  try {
    financesData.set(await go().SaveFinances(plan));
    return true;
  } catch (e) {
    showError(e);
    financesData.load();
    return false;
  }
}

/** Keeps the ledger; as with the plan, after a failure it is read again, the form kept open over it. */
/** Receipts, kept on the homelab as soon as one is picked; a transaction names its own. */
const receipts = { save: (dataURL: string) => go().SaveFinancesReceipt(dataURL), read: (name: string) => go().FinancesReceipt(name) };
const cardPictures = { save: (dataURL: string) => go().SaveFinancesCardPicture(dataURL), read: (name: string) => go().FinancesCardPicture(name) };
// A company's real logo from its website, asked by the computer (the desktop app); a phone has none to ask with.
const fetchLogo = (site: string) => go().FinancesFetchLogo(site);

async function saveLedger(l: finance.Ledger): Promise<boolean> {
  try {
    ledgerData.set(await go().SaveFinancesLedger(l));
    // What happened moves the balances and pays planned payments: the plan is read forward again.
    financesData.load();
    return true;
  } catch (e) {
    showError(e);
    ledgerData.load();
    return false;
  }
}

function putBack(was: finance.Transaction[], only = false) {
  const now = ledgerData.value, back = new Map(was.map((t) => [t.id, t]));
  if (now) saveLedger({ ...now, transactions: only ? was : now.transactions.map((t) => back.get(t.id) || t) });
}

function setSince(key: string, state: SinceState) {
  const v = financesData.value!;
  // What waits now, by its key (NotYet, the day's paychecks before, is one of them), and what the balances have.
  const waiting = new Set((v.since || []).filter((s) => s.waiting).map((s) => s.key));
  const held = new Set((v.since || []).filter((s) => s.inBalance).map((s) => s.key));
  waiting.delete(key);
  held.delete(key);
  if (state === 'waiting') waiting.add(key);
  if (state === 'inBalance') held.add(key);
  return save({ ...v.plan, waiting: [...waiting], inBalance: held.size ? [...held] : undefined, notYet: undefined });
}

// The menu's item and the window's own shortcut can both see one ⌘⇧H: a
// second toggle this soon after the first is the same press.
let toggled = 0;
export function toggleHideAmounts() {
  const v = financesData.value;
  if (!v || v.readOnly || Date.now() - toggled < 400) return;
  toggled = Date.now();
  const plan = { ...v.plan, hideAmounts: !v.plan.hideAmounts || undefined };
  financesData.set({ ...v, plan });
  save(plan);
}

/** Opens a Finances form (Add a transaction, Update balances), as the screen's own buttons do; nothing on a phone that may only look. */
export function openFinanceForm(what: What, id?: string, kind?: string) { open(what, id, kind); }

function open(what: What, id?: string, kind?: string) {
  const v = financesData.value;
  if (!v || v.readOnly) return;
  editing = { what, id, kind, n: ++opened };
  mountFinanceSheet($('finSheetBox'), { ...editing, plan: v.plan, checking: v.checking, start: v.start, dues: v.dues, cardSpend: v.cardSpend, today: v.today, budgetsNow: v.budgets, budgetIdeas: v.budgetIdeas, months: v.months, tryPlan: tryOn, loans: v.loans, categories: v.categories, ledger: ledgerData.value, save, saveLedger, putBack, receipts, openPaperless: openPaperless(), cardPictures, fetchLogo, fromApps: fromApps(), bank, close });
  $('finSheet').hidden = false;
}

function close() { const was = editing?.what; editing = null; $('finSheet').hidden = true; if (was === 'bank') lookAtBank(); }

// The sheet is drawn, closed, once at start.
mountFinanceSheet($('finSheetBox'), null);
draw();
