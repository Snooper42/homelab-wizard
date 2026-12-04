import { render } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Segmented } from '../parts/Segmented';
import { Sheet } from '../parts/Sheet';
import { AcctMark, allBrands, brandName, brandOf, brandsFor, kindForBrand, Mark, ownKey, payeeBrand, subTypeName, subTypes, suggestType, Who } from './Mark';
import { allPayments, currencyCode, currencySign, dayLong as dayLongOf, dayShort, money, moneyIn, monthName, owed, parseAmount, parseDay, perMonth, signed as signedOf, signOf, todayISO } from './money';
import { papers } from './payoffPlan';
import { cleanPayee, withoutTown } from './payees';
import { siteFor } from './sites';
import { brands } from './logos';
import { guessFor, paysBill } from './guessCategory';
import { alike, already, chargesPlus, type Columns, csvRows, fromCsv, fromOfx, guessColumns, isOfx, paidDays, noted, plannedFor, type Planned, renameFixes, ruleFor, ruleMatches, wayOnly, wayOnlyFixes, renameMemory, withLearned } from './importData';
import { carFromPrice, groups, rateOf } from './model';
import { Dot } from './ui/Legend';
import { categoryHue } from './hues';
import { ReceiptView, TxMark } from './Transactions';

export type What = 'account' | 'person' | 'payment' | 'balances' | 'transaction' | 'categories' | 'budgets' | 'import' | 'bank' | 'goal' | 'logos' | 'rules' | 'card';

export interface EditProps {
  what: What;
  /** What is changed; none adds one. */
  id?: string;
  /** A new account of this kind, past the choice of kind ("Add your checking account"). */
  kind?: string;
  /** Counts the times the sheet opened, so each opening starts a fresh form. */
  n: number;
  plan: finance.Plan;
  /** The account paychecks land in. */
  checking: string;
  /** Each account today as expected, by ID (View.Start): what Update balances starts from. */
  start?: Record<string, number>;
  /** Each payment's days near today (View.Dues): what a bank's file's rows are matched to. */
  dues?: Record<string, string[]>;
  /** Each card paid off with each paycheck: what goes on it between paychecks, as the ledger says (View.CardSpend). */
  cardSpend?: Record<string, number>;
  /** Today (View.Today), each budget now (View.Budgets), and budgets made from what was spent (View.BudgetIdeas): Budgets' form. */
  today?: string;
  budgetsNow?: finance.BudgetNow[];
  budgetIdeas?: finance.Budget[];
  /** Keeps the plan; false when it failed (the screen says why). */
  save: (plan: finance.Plan) => Promise<boolean>;
  /** The categories a transaction is offered (the plan's, or the defaults). */
  categories?: finance.Category[];
  /** The ledger, and keeping it (a transaction's form); false when it failed. */
  ledger?: finance.Ledger | null;
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** The homelab's apps Update balances reads from on a click (Firefly III, Ghostfolio), those running; on the computer only. */
  fromApps?: { name: string; read: () => Promise<{ name: string; balance: number; currency?: string }[]> }[];
  /** Keeps a receipt (a data URL) and gives its name; reads one back by its name. */
  receipts?: { save: (dataURL: string) => Promise<string>; read: (name: string) => Promise<string> };
  /** Keeps a card's own photo (a data URL) and gives its name; reads one back by its name. */
  cardPictures?: { save: (dataURL: string) => Promise<string>; read: (name: string) => Promise<string> };
  /** Finds a company's real logo on its website (FinancesFetchLogo, internal/sitelogo), on the computer and the web page. */
  fetchLogo?: (site: string) => Promise<{ image: string; from: string }>;
  /** The bank through SimpleFIN Bridge (opt-in, the owner's own), on the computer only: whether it's connected, connecting with
   *  a setup code, reading it, and turning it off (app/financebank.go). */
  bank?: BankOps;
  close: () => void;
}

/** What an error says, for the form. */
const errorOf = (e: unknown) => String((e as Error)?.message || e);

export interface BankOps { on: () => Promise<boolean>; connect: (code: string) => Promise<boolean>; read: () => Promise<simplefin.Read>; turnOff: () => Promise<boolean> }

/** Which of the household's accounts a bank's account goes into: the one matched before, else one named alike, else none. */
export function bankInto(b: simplefin.Account, accounts: finance.Account[]): string {
  const linked = accounts.find((a) => a.simplefin === b.id);
  if (linked) return linked.id;
  const words = (s: string) => s.toLowerCase().replace(/[^a-z0-9 ]/g, ' ').split(/\s+/).filter((w) => w.length > 2);
  const theirs = new Set(words(b.name));
  const named = accounts.filter((a) => !a.simplefin && words(a.name).some((w) => theirs.has(w)));
  return named.length === 1 ? named[0].id : '';
}

/** An account as the bank says it is today: a card's or loan's balance is what it owes (SimpleFIN says that below zero). */
export function withBankBalance(a: finance.Account, b: simplefin.Account): finance.Account {
  if (!b.balanceDate) return { ...a, simplefin: b.id };
  return { ...a, simplefin: b.id, balance: owed(a.kind) ? Math.round(-b.balance * 100) / 100 : b.balance, updated: b.balanceDate };
}

/** The day the next new payment or transaction starts on (a calendar day's Add), taken once by the form that opens. */
let firstDay = '';
export const startOn = (day: string) => { firstDay = day; };
const takeDay = () => { const d = firstDay; firstDay = ''; return d; };

const num = (s: string) => { const n = parseAmount(s); return isNaN(n) ? 0 : n; };
const text = (n?: number) => (n ? String(n) : '');
/** An amount as a box starts with it: its cents in two places when it has any ($2512.40, not 2512.4), none when it has none. */
const cents = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(2));
const money2 = (n?: number) => (n ? cents(n) : '');
const input = (set: (s: string) => void) => (e: Event) => set((e.target as HTMLInputElement).value);

const everies: [string, string][] = [['month', 'Monthly'], ['2 weeks', 'Every 2 weeks'], ['week', 'Weekly'], ['twice a month', 'Twice a month'], ['3 months', 'Every 3 months'], ['year', 'Yearly'], ['once', 'Once']];
const categories: [string, string][] = [['home', 'Home'], ['utilities', 'Utilities'], ['car', 'Car'], ['subscriptions', 'Subscriptions'], ['loans', 'Loans'], ['cards', 'Cards'], ['spending', 'Spending'], ['savings', 'Saving'], ['other', 'Other']];
/** The kinds of account, as adding one lists them: in groups, each with what it is for. */
const kindGroups: { name: string; kinds: [string, string, string][] }[] = [
  { name: 'Cash', kinds: [['checking', 'Checking', 'Where paychecks land and bills come out'], ['savings', 'Savings', 'Kept apart, earning interest']] },
  { name: 'Credit', kinds: [['card', 'Credit card', 'What it owes, and what is pending'], ['loan', 'Loan', 'A mortgage, a car loan, a student loan']] },
  { name: 'Investing', kinds: [['investment', 'Investment', 'A brokerage account, crypto'], ['retirement', 'Retirement', 'A 401(k), an IRA']] },
  { name: 'What you own', kinds: [['home', 'Home', 'What it is worth, and the loan against it'], ['car', 'Car', 'Picked by its make'], ['collectible', 'Collectibles', 'Trading cards, jewelry, art'], ['other', 'Something else', 'A boat, a share in a business']] },
];
/** "Add a checking account", "Add collectibles". */
const adding: Record<string, string> = { checking: 'a checking account', savings: 'a savings account', card: 'a credit card', loan: 'a loan', investment: 'an investment account', retirement: 'a retirement account', home: 'a home', car: 'a car', collectible: 'collectibles', other: 'something else' };
/** The name an account takes from its bank when none is typed: "Fidelity brokerage". */
const named = (kind: string, b: string) => ({ checking: `${b} Checking`, savings: `${b} Savings`, investment: `${b} brokerage`, retirement: `${b} retirement`, loan: `${b} loan` }[kind] || b);
/** Worth what is typed in, and nothing is paid out of them or into them. */
const held = (kind: string) => kind === 'home' || kind === 'car' || kind === 'collectible';

function Actions({ busy, exists, remove, close, problem, touched, uses, removeAll }: { busy: boolean; exists: boolean; remove: () => void; close: () => void; problem?: string; touched: boolean; uses?: string; removeAll?: () => void }) {
  const [sure, setSure] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const cancel = () => { if (touched && !leaving) setLeaving(true); else close(); };
  const asking = sure && !!uses && !!removeAll;
  const said = leaving && touched ? 'Nothing here is saved yet. Cancel again to drop it, or Save.'
    : asking ? `${uses} it. Delete them with it, or keep them: one out of it then comes out of checking, one into it goes nowhere, and a paycheck lands in checking.` : problem;
  return (
    <>
    {said && <p class={'formerr ' + (leaving || asking ? 'warn' : 'bad')} role="alert">{said}</p>}
    <div class="actions finactions">
      {exists && (asking ? <>
        <button type="button" class="small danger" disabled={busy} onClick={removeAll}>Delete it and them</button>
        <button type="button" class="small danger" disabled={busy} onClick={remove}>Delete it, keep them</button>
      </> : <button type="button" class="small danger" disabled={busy} onClick={() => { if (sure) remove(); else setSure(true); }}>{sure ? 'Click again to delete' : 'Delete'}</button>)}
      <span class="grow" />
      <button type="button" class="small" onClick={cancel} disabled={busy}>Cancel</button>
      {/* Save (a click, or Enter in a box) ends a Cancel or Delete asked about, so what stops the save is what shows. */}
      <button type="submit" class="primary small" disabled={busy} onClick={() => { setLeaving(false); setSure(false); }}>Save</button>
    </div>
    </>
  );
}

/** A form that saves the plan it makes, and closes once it is kept; touched once anything in it changes. */
function useSaving(props: EditProps) {
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  // Typing, a pick, or a row added or removed: what Cancel asks about.
  const watch = {
    onInput: (e: Event) => { if (!(e.target as Element).matches('.brandsearch')) setTouched(true); },
    onChange: (e: Event) => { if (!(e.target as Element).matches('.brandsearch')) setTouched(true); },
    onClickCapture: (e: MouseEvent) => { if ((e.target as Element).closest('.brandgrid button, .kindswap button, .dedrow button, button.addded, .ownlogo button, .catlist button, .receipt button')) setTouched(true); },
  };
  const keep = async (plan: finance.Plan) => {
    setBusy(true);
    const ok = await props.save(plan);
    setBusy(false);
    if (ok) props.close();
  };
  return { busy, keep, touched, watch };
}

async function shrink(f: File): Promise<string> {
  const bmp = await createImageBitmap(f);
  const n = 96, scale = Math.min(n / bmp.width, n / bmp.height, 1);
  const w = Math.max(1, Math.round(bmp.width * scale)), h = Math.max(1, Math.round(bmp.height * scale));
  const c = new OffscreenCanvas(n, n);
  c.getContext('2d')!.drawImage(bmp, (n - w) / 2, (n - h) / 2, w, h);
  const url = (b: Blob) => new Promise<string>((ok, bad) => { const r = new FileReader(); r.onload = () => ok(String(r.result)); r.onerror = () => bad(r.error); r.readAsDataURL(b); });
  const png = await url(await c.convertToBlob({ type: 'image/png' }));
  return png.length < 60000 ? png : url(await c.convertToBlob({ type: 'image/webp', quality: 0.85 }));
}

async function shrinkPhoto(f: File): Promise<string> {
  const bmp = await createImageBitmap(f);
  const scale = Math.min(800 / bmp.width, 800 / bmp.height, 1);
  const w = Math.max(1, Math.round(bmp.width * scale)), h = Math.max(1, Math.round(bmp.height * scale));
  const c = new OffscreenCanvas(w, h);
  c.getContext('2d')!.drawImage(bmp, 0, 0, w, h);
  return asDataURL(await c.convertToBlob({ type: 'image/jpeg', quality: 0.85 }));
}

/** A file as a data URL. */
const asDataURL = (b: Blob) => new Promise<string>((ok, bad) => { const r = new FileReader(); r.onload = () => ok(String(r.result)); r.onerror = () => bad(r.error); r.readAsDataURL(b); });

/** The least a website's icon may be (pixels on its longer side) to be kept: anything smaller only blurs. */
const minLogo = 48;

async function keptLogo(src: string): Promise<string> {
  const img = new Image();
  img.src = src;
  try { await img.decode(); } catch { throw new Error('The website gave an image this can\'t read: use your own image instead.'); }
  // A site's tiny icon (a 16 px favicon) would only be blown up into a blur: refused, so your own image can go in its place.
  if (img.naturalWidth && img.naturalHeight && Math.max(img.naturalWidth, img.naturalHeight) < minLogo) throw new Error('The website\'s icon is too small to look sharp: use your own image instead.');
  const n = 96, w0 = img.naturalWidth || n, h0 = img.naturalHeight || n, scale = Math.min(n / w0, n / h0);
  const w = Math.max(1, Math.round(w0 * scale)), h = Math.max(1, Math.round(h0 * scale));
  const c = new OffscreenCanvas(n, n);
  c.getContext('2d')!.drawImage(img, (n - w) / 2, (n - h) / 2, w, h);
  const png = await asDataURL(await c.convertToBlob({ type: 'image/png' }));
  return png.length < 60000 ? png : asDataURL(await c.convertToBlob({ type: 'image/webp', quality: 0.85 }));
}

/** The website a logo is asked of, shown as its name (fpl.com). */
const hostOf = (u: string) => { try { return new URL(u).hostname.replace(/^www\./, ''); } catch { return u; } };

/** The most a receipt may hold (internal/finance's MaxReceipt). */
const maxReceipt = 2 << 20;

async function receiptOf(f: File): Promise<string> {
  if (f.type === 'application/pdf') {
    if (f.size > maxReceipt) throw new Error('That PDF is over 2 MB: keep the page with the receipt on it.');
    return asDataURL(f);
  }
  let bmp: ImageBitmap;
  try { bmp = await createImageBitmap(f); } catch { throw new Error('That file is not a picture this can read: try a photo, a PNG, or a PDF.'); }
  const scale = Math.min(1600 / Math.max(bmp.width, bmp.height), 1);
  const c = new OffscreenCanvas(Math.max(1, Math.round(bmp.width * scale)), Math.max(1, Math.round(bmp.height * scale)));
  c.getContext('2d')!.drawImage(bmp, 0, 0, c.width, c.height);
  for (const quality of [0.82, 0.6, 0.4]) {
    const b = await c.convertToBlob({ type: 'image/jpeg', quality });
    if (b.size <= maxReceipt) return asDataURL(b);
  }
  throw new Error('That picture is too large even made smaller.');
}

function Receipt({ name, set, receipts }: { name?: string; set: (name: string | undefined) => void; receipts: NonNullable<EditProps['receipts']> }) {
  const file = useRef<HTMLInputElement>(null);
  const [shown, setShown] = useState<{ name: string; url: string } | null>(null);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!name || shown?.name === name) return;
    let live = true;
    receipts.read(name).then((url) => { if (live) setShown({ name, url }); }, (e) => { if (live) setProblem(String(e?.message || e)); });
    return () => { live = false; };
  }, [name]);
  const pick = async (f?: File) => {
    if (!f) return;
    setBusy(true);
    setProblem('');
    try {
      const url = await receiptOf(f);
      const kept = await receipts.save(url);
      setShown({ name: kept, url });
      set(kept);
    } catch (e) { setProblem(String((e as Error)?.message || e)); }
    setBusy(false);
  };
  const url = shown && shown.name === name ? shown.url : '';
  return (
    <div class="receipt">
      <input ref={file} type="file" accept="image/*,application/pdf" hidden aria-label="A receipt: a photo or a PDF" onChange={(e) => { pick(e.currentTarget.files?.[0]); e.currentTarget.value = ''; }} />
      {name && url && <ReceiptView url={url} />}
      <div class="receiptbuttons">
        <button type="button" class="small" disabled={busy} onClick={() => file.current?.click()}>{busy ? 'Keeping the receipt…' : name ? 'Use another receipt' : 'Add a receipt'}</button>
        {name && <button type="button" class="small" disabled={busy} onClick={() => { set(undefined); setProblem(''); }}>Remove the receipt</button>}
      </div>
      {problem && <span class="formerr bad" role="alert">{problem}</span>}
    </div>
  );
}

function OwnLogo({ value, set, what, fetchLogo, guess }: { value?: string; set: (img: string | undefined) => void; what: string; fetchLogo?: EditProps['fetchLogo']; guess?: string }) {
  const file = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState('');
  const [site, setSite] = useState<string | null>(null);
  const [getting, setGetting] = useState(false);
  const [from, setFrom] = useState('');
  const read = async (f?: File) => {
    if (!f) return;
    try { set(await shrink(f)); setProblem(''); setFrom(''); } catch { setProblem('That file is not a picture this can read: try a PNG or a JPEG.'); }
  };
  const typed = site ?? guess ?? '';
  const get = async () => {
    if (!fetchLogo || getting) return;
    setGetting(true);
    setProblem('');
    try {
      const l = await fetchLogo(typed);
      set(await keptLogo(l.image));
      setFrom(hostOf(l.from));
    } catch (e) { setProblem(String((e as Error)?.message || e)); }
    setGetting(false);
  };
  return (
    <div class="ownlogo">
      <input ref={file} type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden aria-label={`Your own image for ${what}`} onChange={(e) => { read(e.currentTarget.files?.[0]); e.currentTarget.value = ''; }} />
      {fetchLogo && <span class="getlogo">
        <input value={typed} onInput={(e) => setSite((e.target as HTMLInputElement).value)} placeholder="company.com" aria-label={`${what}'s website, for its real logo`} spellcheck={false} autocapitalize="off"
          onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); get(); } }} />
        <button type="button" class="small" disabled={getting || !typed.trim()} onClick={get}>{getting ? 'Getting the logo…' : 'Get the real logo'}</button>
      </span>}
      <button type="button" class="small" onClick={() => file.current?.click()}>{value ? 'Use another image' : `Use your own image for ${what}`}</button>
      {value && <button type="button" class="small" onClick={() => { set(undefined); setFrom(''); }}>Remove your image</button>}
      {from && <span class="muted getlogofrom" role="status">From {from}</span>}
      {problem && <span class="formerr bad" role="alert">{problem}</span>}
    </div>
  );
}

/** The plan's own logos once a form is saved: its image under its key, or the one it opened with gone when removed. */
function withLogo(plan: finance.Plan, key: string, img: string | undefined, opened: string, had: string | undefined): Record<string, string> | undefined {
  const logos = { ...(plan.logos || {}) };
  if (img) logos[key] = img;
  else if (had) delete logos[opened];
  return Object.keys(logos).length ? logos : undefined;
}

const tick = (set: (on: boolean) => void) => (e: MouseEvent) => set((e.currentTarget as HTMLInputElement).checked);

function Field({ label, children, wide }: { label: string; children: any; wide?: boolean }) {
  return <label class={'field' + (wide ? ' wide' : '')}>{label}{children}</label>;
}

function MoneyField({ label, value, set, hint, sign }: { label: string; value: string; set: (s: string) => void; hint?: string; sign?: string }) {
  return <Field label={label}><span class="moneyfield"><span aria-hidden="true">{sign || currencySign()}</span><input inputmode="decimal" value={value} placeholder={hint || '0.00'} onInput={input(set)} /></span></Field>;
}

function AccountSelect({ label, value, set, accounts, none }: { label: string; value: string; set: (s: string) => void; accounts: finance.Account[]; none?: string }) {
  return (
    <Field label={label}>
      <select value={value} onChange={input(set)}>
        {none !== undefined && <option value="">{none}</option>}
        {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
      </select>
    </Field>
  );
}

/** How often, from when; a payment can also come with each of someone's paychecks (people), on their paydays. */
function ScheduleFields({ every, setEvery, start, setStart, day2, setDay2, startLabel, people, person, setPerson, until, setUntil }: { every: string; setEvery: (s: string) => void; start: string; setStart: (s: string) => void; day2: string; setDay2: (s: string) => void; startLabel: string; people?: finance.Earner[]; person?: string; setPerson?: (s: string) => void; until?: string; setUntil?: (s: string) => void }) {
  const pick = (v: string) => { if (v.startsWith('paycheck:')) { setEvery('paycheck'); setPerson?.(v.slice(9)); } else setEvery(v); };
  return <>
    <Field label="How often"><select value={every === 'paycheck' ? 'paycheck:' + person : every} onChange={input(pick)}>
      {everies.map(([v, t]) => <option key={v} value={v}>{t}</option>)}
      {!!people?.length && <option value="paycheck:">With each paycheck, whoever is paid</option>}
      {(people || []).map((e) => <option key={e.id} value={'paycheck:' + e.id}>With each of {e.name}'s paychecks</option>)}
    </select></Field>
    {every !== 'paycheck' && <Field label={startLabel}><input type="date" name="start" value={start} onInput={input(setStart)} required /></Field>}
    {every === 'twice a month' && <Field label="And on day"><input type="number" min="1" max="31" value={day2} onInput={input(setDay2)} /></Field>}
    {/* One that ends (a lease, a loan's last payment): none after it. Empty, it goes on. */}
    {setUntil && every !== 'once' && <Field label="Ends (if it does)"><input type="date" name="until" value={until || ''} onInput={input(setUntil)} /></Field>}
  </>;
}

function PaymentForm(props: EditProps) {
  const { plan, id, checking } = props;
  const x = (plan.payments || []).find((p) => p.id === id);
  const [name, setName] = useState(x?.name || '');
  // The logo: the one picked, else the brand in its name ("Claude Pro"), until one is picked by hand.
  const [brand, setBrand] = useState(brandOf(x?.institution, x?.name) || '');
  const picked = useRef(!!x?.institution);
  // A new payment's category follows its logo (Netflix a subscription) until one is picked by hand.
  const kindPicked = useRef(!!x);
  const follow = (b: string) => { const k = kindForBrand(b); if (k && !kindPicked.current) setKind(k); };
  const rename = (n: string) => { setName(n); if (!picked.current) { const b = brandOf(undefined, n) || ''; setBrand(b); follow(b); } };
  const [amount, setAmount] = useState(money2(x?.amount));
  const [estimate, setEstimate] = useState(!!x?.estimate);
  const [every, setEvery] = useState(x?.schedule.every || 'month');
  const [person, setPerson] = useState(x?.schedule.person || '');
  const [start, setStart] = useState(() => x?.schedule.start || takeDay() || todayISO());
  const [day2, setDay2] = useState(String(x?.schedule.day2 || 15));
  const [until, setUntil] = useState(x?.schedule.until || '');
  const [kind, setKind] = useState(x?.kind || 'home');
  const [from, setFrom] = useState(x?.from || checking || '');
  const [to, setTo] = useState(x?.to || '');
  const [card, setCard] = useState(x?.card || '');
  // Money that goes out of the household's accounts, or comes in from someone outside it (who sends it).
  const [way, setWay] = useState(x?.payer ? 'in' : 'out');
  const [payer, setPayer] = useState(x?.payer || '');
  const comesIn = way === 'in';
  // A subscription's type: the one picked, or "" for the one suggested from its logo or name as they change.
  const [type, setType] = useState(x?.type || '');
  // The household's own image for its logo, as it opened (its brand's, or its name's).
  const opened = ownKey(brandOf(x?.institution, x?.name), x?.name);
  const had = plan.logos?.[opened];
  const [img, setImg] = useState(had);
  const suggested = suggestType(brand, name);
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  const accounts = plan.accounts || [];
  const submit = (e: Event) => {
    e.preventDefault();
    const wrong = !name.trim() ? 'Give it a name.' : comesIn && !payer.trim() ? 'Say who sends it.' : (comesIn || !card) && num(amount) <= 0 ? 'Type how much it is.' : !comesIn && card && card === from ? 'A card can\'t pay itself off: pick the account it comes out of.' : every === 'twice a month' && !(num(day2) >= 1 && num(day2) <= 31) ? 'The second day is 1 to 31.' : every === 'twice a month' && num(day2) === parseDay(start).getDate() ? 'The second day is the first one again: pick another.'
      : until && every !== 'once' && every !== 'paycheck' && until < start ? 'It ends before it starts: pick a later end, or none.' : '';
    setProblem(wrong);
    if (wrong) return;
    const p: finance.Payment = { id: x?.id || '', name: name.trim(), amount: num(amount), estimate, kind, institution: brand || undefined,
      schedule: { every, start, day2: every === 'twice a month' ? num(day2) : undefined, person: every === 'paycheck' ? person : undefined, until: until && every !== 'once' ? until : undefined },
      // From someone outside: out of none of the household's accounts, into checking unless another is picked.
      ...(comesIn ? { payer: payer.trim(), to: to && to !== checking ? to : undefined } : { from: from === checking ? undefined : from || undefined, to: to || undefined, card: card || undefined }),
      type: kind === 'subscriptions' && type ? type : undefined };
    const list = (plan.payments || []).slice();
    const at = list.findIndex((q) => q.id === x?.id);
    if (at >= 0) list[at] = p; else list.push(p);
    keep({ ...plan, payments: list, logos: withLogo(plan, ownKey(brand, p.name), img, opened, had) });
  };
  const remove = () => keep({ ...plan, payments: (plan.payments || []).filter((q) => q.id !== x?.id) });
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><Mark brand={brand === 'none' ? '' : brand} kind={kind} name={name || 'Payment'} type={kind === 'subscriptions' ? type || suggested : undefined} img={img} size="lg" /><h2 id="finSheetTitle">{x ? x.name : 'Add a payment'}</h2></div>
      {/* Name and Amount first: the logo follows the name as it is typed, and its grid comes after (usability task 15, item 3). */}
      <div class="finway"><Segmented label="Which way the money goes" value={way} pick={setWay} options={[['out', 'Goes out'], ['in', 'Comes in from someone']]} /></div>
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(rename)} placeholder={comesIn ? 'Mortgage share' : 'Mortgage'} required /></Field>
        {comesIn && <Field label="From"><input value={payer} onInput={input(setPayer)} placeholder="Who sends it" /></Field>}
        <MoneyField label={!comesIn && card ? 'Other spending on it each time (each pays the balance)' : 'Amount'} value={amount} set={setAmount} />
      </div>
      <BrandPick kind={kind} value={brand === 'none' ? '' : brand} set={(k) => { picked.current = true; setBrand(k || 'none'); follow(k); if (k && !name.trim()) setName(brandName(k)); }} payment />
      <OwnLogo value={img} set={setImg} what={brand && brand !== 'none' ? brandName(brand) : name.trim() || 'this payment'} fetchLogo={props.fetchLogo} guess={siteFor(brand || brandOf(undefined, name, kind), name)} />
      <div class="formgrid">
        <Field label="Category"><select value={kind} onChange={input((k) => { kindPicked.current = true; setKind(k); })}>{categories.map(([v, t]) => <option key={v} value={v}>{t}</option>)}</select></Field>
        {kind === 'subscriptions' && <Field label="Type"><select value={type} onChange={input(setType)}>
          <option value="">{suggested ? `${subTypeName(suggested)} (from its ${brand && brand !== 'none' ? 'logo' : 'name'})` : 'Other (pick one)'}</option>
          {subTypes.map(([v, t]) => <option key={v} value={v}>{t}</option>)}
        </select></Field>}
        <ScheduleFields every={every} setEvery={setEvery} start={start} setStart={setStart} day2={day2} setDay2={setDay2} startLabel={x ? 'Starting' : 'Next on'} people={plan.people} person={person} setPerson={setPerson} until={until} setUntil={setUntil} />
        {comesIn
          ? <AccountSelect label="Comes into" value={to || checking} set={setTo} accounts={accounts.filter((a) => !owed(a.kind) && !held(a.kind))} none={accounts.length ? undefined : 'Checking'} />
          : <>
            <AccountSelect label="Comes out of, or is charged to" value={from} set={setFrom} accounts={accounts.filter((a) => (a.kind === 'card' || !owed(a.kind)) && !held(a.kind))} none={accounts.length ? undefined : 'Checking'} />
            <AccountSelect label="Goes into" value={to} set={setTo} accounts={accounts.filter((a) => a.id !== from && !held(a.kind))} none="Nowhere (a bill)" />
            <AccountSelect label="Pays off a card" value={card} set={setCard} accounts={accounts.filter((a) => a.kind === 'card')} none="No" />
          </>}
        <label class="fcheckbox wide"><input type="checkbox" checked={estimate} onClick={tick(setEstimate)} /> The amount changes each time (an estimate)</label>
      </div>
      {x && <PaidLately x={x} ledger={props.ledger} />}
      <Actions busy={busy} exists={!!x} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

function BrandPick({ kind, value, set, payment }: { kind: string; value: string; set: (k: string) => void; payment?: boolean }) {
  const [q, setQ] = useState('');
  const grid = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (!value) return undefined;
    const id = requestAnimationFrame(() => {
      const g = grid.current, on = g?.querySelector('.on');
      if (!g || !on) return;
      const top = on.getBoundingClientRect().top - g.getBoundingClientRect().top, bottom = top + on.getBoundingClientRect().height;
      if (top < 0 || bottom > g.clientHeight) g.scrollTop += top - 4;
    });
    return () => cancelAnimationFrame(id);
  }, [value]);
  const all = payment ? allBrands() : brandsFor(kind);
  const want = q.trim().toLowerCase();
  const shown = want ? all.filter((k) => brandName(k).toLowerCase().includes(want)) : all;
  const broker = kind === 'investment' || kind === 'retirement';
  const label = payment || kind === 'home' ? 'Logo' : kind === 'car' ? 'Make' : broker ? 'Broker' : 'Bank';
  const none = payment || kind === 'home' ? 'None' : kind === 'car' ? 'Another make' : broker ? 'Another broker' : 'Another bank';
  const what = payment ? 'logos' : kind === 'car' ? 'makes' : 'banks and brokers';
  // One Tab stop for the whole grid (337 logos were 337 stops): the picked tile, and the arrow keys
  // move between tiles (up and down by a row as it is laid out), Home and End to the ends.
  const keys = (e: KeyboardEvent) => {
    const tiles = Array.from(grid.current?.querySelectorAll<HTMLButtonElement>('button') || []);
    const at = tiles.indexOf(document.activeElement as HTMLButtonElement);
    if (at < 0) return;
    const row = tiles.filter((t) => t.offsetTop === tiles[0].offsetTop).length || 1;
    const to = ({ ArrowRight: at + 1, ArrowLeft: at - 1, ArrowDown: at + row, ArrowUp: at - row, Home: 0, End: tiles.length - 1 } as Record<string, number>)[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const t = tiles[Math.max(0, Math.min(tiles.length - 1, to))];
    t.focus();
    t.scrollIntoView({ block: 'nearest' });
  };
  const list = value && !shown.includes(value) ? [value, ...shown] : shown;
  // The stop: the picked tile, else (searched away) the first.
  const stop = list.includes(value) || !value ? value : list[0] ?? '';
  return (
    <div class="brandpick">
      <div class="brandhead">
        <span>{label}</span>
        {all.length > 9 && <input type="search" class="brandsearch" value={q} onInput={input(setQ)} placeholder={`Search ${all.length} ${what}`} aria-label={`Search ${what}`} />}
      </div>
      <div class="brandgrid" ref={grid} role="radiogroup" aria-label={label} onKeyDown={keys}>
        {list.map((k) => (
          <button key={k} type="button" role="radio" aria-checked={value === k} tabIndex={stop === k ? 0 : -1} class={value === k ? 'on' : ''} onClick={() => set(k)}><Mark brand={k} name={brandName(k)} size="sm" /><span>{brandName(k)}</span></button>
        ))}
        <button type="button" role="radio" aria-checked={!value} tabIndex={stop === '' ? 0 : -1} class={!value ? 'on' : ''} onClick={() => set('')}><Mark kind={kind} name={none} size="sm" /><span>{none}</span></button>
      </div>
      {!shown.length && <p class="muted brandnone">None by that name: pick {none}, and type its name below.</p>}
    </div>
  );
}

function AccountForm(props: EditProps) {
  const { plan, id } = props;
  const a = (plan.accounts || []).find((q) => q.id === id);
  const [kind, setKind] = useState(a?.kind || props.kind || 'checking');
  // A new account starts at its kind, unless the screen named it; one that exists, at its form.
  const [step, setStep] = useState<'kind' | 'form'>(a || props.kind ? 'form' : 'kind');
  const form = useRef<HTMLFormElement>(null);
  const moved = useRef(false);
  // Past the kind, the cursor in the form's first field (the sheet put it there only as it opened).
  useLayoutEffect(() => {
    if (!moved.current) { moved.current = true; return; }
    form.current?.querySelector<HTMLElement>(step === 'kind' ? 'button.kindrow' : 'input, select')?.focus();
  }, [step]);
  const [name, setName] = useState(a?.name || '');
  // The logo: the one picked (None too, kept as "none"), else the brand in its name as it is typed
  // ("Chase Checking" is Chase; a car's model, "CX-5", its make).
  const [brand, setBrand] = useState(brandOf(a?.institution, a?.name, a?.kind || props.kind) || '');
  const picked = useRef(!!a?.institution);
  const rename = (n: string) => { setName(n); if (!picked.current) setBrand(brandOf(undefined, n, kind) || ''); };
  const pickBrand = (k: string) => { picked.current = true; setBrand(k || 'none'); };
  const opened = ownKey(brandOf(a?.institution, a?.name, a?.kind), a?.name);
  const had = plan.logos?.[opened];
  const [img, setImg] = useState(had);
  // "none" is a None picked by hand: no logo, and no bank to name it after.
  const real = brand === 'none' ? '' : brand;
  const [balance, setBalance] = useState(money2(a?.balance));
  const [pending, setPending] = useState(text(a?.pending));
  const [rate, setRate] = useState(text(a?.rate));
  const [original, setOriginal] = useState(money2(a?.original));
  // A loan's papers: with its first payment day, what it owes is read from them each day.
  const [firstDue, setFirstDue] = useState(a?.firstDue || '');
  const [payment, setPayment] = useState(money2(a?.payment));
  const [term, setTerm] = useState(text(a?.term));
  const [charge, setCharge] = useState(money2(a?.charge));
  // With no payment of its own, what the plan pays into it a month.
  const planMonthly = Math.round((plan.payments || []).filter((x) => a && x.to === a.id).reduce((t, x) => t + x.amount * perMonth(x.schedule, plan.people, props.checking), 0) * 100) / 100;
  const read = kind === 'loan' && firstDue ? papers({ original: num(original), rate: num(rate), firstDue, term: Math.round(num(term)), charge: num(charge) }, num(payment) || planMonthly, todayISO()) : null;
  const [loan, setLoan] = useState(a?.loan || '');
  const [detail, setDetail] = useState(a?.detail || '');
  const [paidEach, setPaidEach] = useState(!!a?.paidEach);
  const [spend, setSpend] = useState(text(a?.spend));
  const worked = (a && props.cardSpend?.[a.id]) || 0;
  // A car's purchase: what it cost, when, and how it holds its value; Finances reads its worth from them.
  const [bought, setBought] = useState(text(a?.bought));
  const [boughtOn, setBoughtOn] = useState(a?.boughtOn || '');
  const [holds, setHolds] = useState(a?.holds || '');
  const fromPrice = kind === 'car' ? carFromPrice({ bought: num(bought), boughtOn, holds }, todayISO()) : undefined;
  // Kept in another currency than the plan's: its code, and how much of the plan's one of it is.
  const home = currencyCode();
  const [currency, setCurrency] = useState(a?.currency || '');
  const code = currency.trim().toUpperCase();
  const foreign = !!code && code !== home;
  const [xrate, setXrate] = useState(text(plan.rates?.[code]));
  const typeCurrency = (c: string) => { setCurrency(c); const k = c.trim().toUpperCase(); if (plan.rates?.[k]) setXrate(text(plan.rates[k])); };
  const sign = foreign && /^[A-Z]{3}$/.test(code) ? signOf(code) : undefined;
  // A payment that pays this card off already: paid off with each paycheck too would pay it twice.
  const payer = (plan.payments || []).find((x) => a && x.card === a.id);
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  const loans = (plan.accounts || []).filter((q) => q.kind === 'loan');
  const submit = (e: Event) => {
    e.preventDefault();
    const wrong = !name.trim() && !real ? 'Give it a name, or pick its bank.' : num(balance) < 0 && (owed(kind) || held(kind)) ? 'Type it without a minus.'
      : kind === 'card' && paidEach && payer ? `“${payer.name}” pays it off already: delete that payment, or leave this off.` : kind === 'card' && paidEach && num(spend) < 0 ? 'Type the spending without a minus.'
      : kind === 'loan' && firstDue && !(num(original) > 0) ? 'Type what was borrowed, or leave the first payment day empty.'
      : kind === 'loan' && firstDue && !(num(payment) > 0) && !(planMonthly > 0) ? 'Type each payment, or leave the first payment day empty.'
      : kind === 'loan' && (num(term) < 0 || num(term) !== Math.round(num(term))) ? 'The number of payments is a whole number, as 36.'
      : kind === 'loan' && (num(payment) < 0 || num(charge) < 0) ? 'Type the payment and the charge without a minus.'
      : kind === 'car' && num(bought) < 0 ? 'Type what it cost without a minus.' : kind === 'car' && num(bought) > 0 && !boughtOn ? 'Pick the day it was bought, or leave what it cost empty.'
      : foreign && !/^[A-Z]{3}$/.test(code) ? 'A currency is its three letters, as EUR.' : foreign && !(num(xrate) > 0) ? `Type how many ${home} one ${code} is.` : '';
    setProblem(wrong);
    if (wrong) return;
    // A balance (or a card's pending) typed in again is today's; a new name alone leaves its day.
    // A loan read from its papers owes what they say today.
    const owesNow = read ? read.owed : num(balance);
    const retyped = !a || owesNow !== a.balance || (kind === 'card' && num(pending) !== (a.pending || 0));
    const next: finance.Account = { id: a?.id || '', kind, name: name.trim() || (real ? named(kind, brandName(real)) : ''), institution: brand || undefined, balance: owesNow, detail: detail.trim() || undefined, updated: retyped ? todayISO() : a?.updated,
      pending: kind === 'card' ? num(pending) : undefined, rate: kind === 'savings' || kind === 'loan' || kind === 'card' ? num(rate) || undefined : undefined, original: kind === 'loan' ? num(original) : undefined,
      firstDue: kind === 'loan' && firstDue ? firstDue : undefined, payment: kind === 'loan' && num(payment) > 0 ? num(payment) : undefined,
      term: kind === 'loan' && num(term) > 0 ? Math.round(num(term)) : undefined, charge: kind === 'loan' && num(charge) > 0 ? num(charge) : undefined,
      loan: kind === 'home' || kind === 'car' ? loan || undefined : undefined,
      paidEach: kind === 'card' && paidEach ? true : undefined, spend: kind === 'card' && paidEach ? num(spend) || undefined : undefined, currency: foreign ? code : undefined,
      bought: kind === 'car' && num(bought) > 0 ? num(bought) : undefined, boughtOn: kind === 'car' && num(bought) > 0 ? boughtOn : undefined, holds: kind === 'car' && num(bought) > 0 ? holds || undefined : undefined };
    const list = (plan.accounts || []).slice();
    const at = list.findIndex((q) => q.id === a?.id);
    if (at >= 0) list[at] = next; else list.push(next);
    keep({ ...plan, accounts: list, logos: withLogo(plan, ownKey(brand, next.name), img, opened, had), rates: foreign ? { ...(plan.rates || {}), [code]: num(xrate) } : plan.rates });
  };
  // What uses it: payments out of it, into it, or paying it off, and paychecks into it.
  const usesIt = (x: finance.Payment) => !!a && [x.from, x.to, x.card].includes(a.id);
  const users = [...(plan.payments || []).filter(usesIt).map((x) => `“${x.name}”`),
    ...(plan.people || []).filter((e) => a && (e.account === a.id || (e.deductions || []).some((d) => d.account === a.id))).map((e) => `${e.name}'s paycheck`)];
  const uses = users.length ? (users.length > 3 ? `${users.slice(0, 3).join(', ')} and ${users.length - 3} more use` : users.length === 1 ? `${users[0]} uses` : `${users.slice(0, -1).join(', ')} and ${users.at(-1)} use`) : undefined;
  // Removing an account takes what points at it along: its payments, when
  // the household says so, or else what they say about it.
  const without = (drop: boolean) => keep({
    ...plan,
    accounts: (plan.accounts || []).filter((q) => q.id !== a?.id).map((q) => (q.loan === a?.id ? { ...q, loan: undefined } : q)),
    payments: (plan.payments || []).filter((x) => !drop || !usesIt(x)).map((x) => ({ ...x, from: x.from === a?.id ? undefined : x.from, to: x.to === a?.id ? undefined : x.to, card: x.card === a?.id ? undefined : x.card })),
    people: (plan.people || []).map((e) => ({ ...e, account: e.account === a?.id ? undefined : e.account, deductions: (e.deductions || []).map((d) => ({ ...d, account: d.account === a?.id ? undefined : d.account })) })),
  });
  const remove = () => without(false);
  const owes = owed(kind), property = kind === 'home' || kind === 'car';
  const pick = (k: string) => { setKind(k); setBrand(''); picked.current = false; setStep('form'); };
  if (step === 'kind') {
    return (
      <form class="finform" ref={form} onSubmit={(e) => e.preventDefault()}>
        <div class="formhead"><h2 id="finSheetTitle">Add an account</h2></div>
        <p class="formsub muted">What are you adding?</p>
        <div class="kindlist">
          {kindGroups.map((g) => (
            <section key={g.name} class="kindgroup" aria-label={g.name}>
              <h3>{g.name}</h3>
              {g.kinds.map(([k, t, hint]) => (
                <button key={k} type="button" class="kindrow" onClick={() => pick(k)}>
                  <Mark kind={k} name={t} />
                  <span class="grow"><strong>{t}</strong><small>{hint}</small></span>
                  <svg class="chev" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
                </button>
              ))}
            </section>
          ))}
        </div>
        <div class="actions finactions"><span class="grow" /><button type="button" class="small" onClick={props.close}>Cancel</button></div>
      </form>
    );
  }
  const said = name.trim() || (real ? named(kind, brandName(real)) : '');
  return (
    <form class="finform" ref={form} onSubmit={submit} {...watch}>
      {/* What it will be: its mark, its name, and its amount, as typed. */}
      <div class="formhead">
        <Mark brand={real} kind={kind} name={said || 'Account'} img={img} size="lg" />
        <div class="grow">
          <h2 id="finSheetTitle">{a ? a.name : `Add ${adding[kind] || 'an account'}`}</h2>
          {!a && <div class="formsays muted">{said || 'Its name, below'}{balance.trim() && ` · ${owes ? 'owes ' : ''}${moneyIn(num(balance), sign ? code : undefined)}`}</div>}
        </div>
        {!a && !props.kind && <button type="button" class="small" onClick={() => setStep('kind')}>Change</button>}
      </div>
      {/* An account's kind is picked when it is added; other things and collectibles can trade places later
          (jewelry typed in as Other before there were collectibles). */}
      {a && (a.kind === 'other' || a.kind === 'collectible') && <div class="kindswap"><Segmented label="Kind" value={kind} pick={setKind} options={[['collectible', 'Collectibles'], ['other', 'Something else']]} /></div>}
      {kind !== 'other' && kind !== 'collectible' && <BrandPick kind={kind} value={real} set={pickBrand} />}
      <OwnLogo value={img} set={setImg} what={real ? brandName(real) : said || 'this account'} fetchLogo={props.fetchLogo} guess={siteFor(real || brandOf(undefined, name, kind), name)} />
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(rename)} placeholder={real ? named(kind, brandName(brand)) : { checking: 'Chase Checking', savings: 'Savings', card: 'Chase Freedom', investment: 'Brokerage', retirement: '401(k)', loan: 'Car loan', home: 'Home', car: '2022 RAV4', collectible: 'Trading cards, jewelry', other: 'A boat' }[kind]} required={!brand} /></Field>
        {!read && <MoneyField label={owes ? 'Owed' : held(kind) ? 'Worth' : 'Balance'} value={balance} set={setBalance} sign={sign} />}
        {kind === 'card' && <MoneyField label="Pending" value={pending} set={setPending} sign={sign} />}
        {kind === 'card' && <label class="fcheckbox wide"><input type="checkbox" checked={paidEach} onClick={tick(setPaidEach)} /> I pay it off in full with each paycheck</label>}
        {kind === 'card' && paidEach && <MoneyField label="Spending on it between paychecks, about" value={spend} set={setSpend} hint={worked ? cents(worked) : '400.00'} sign={sign} />}
        {/* What the ledger says goes on it: each payoff after the first pays that while nothing is typed in. */}
        {kind === 'card' && paidEach && !!worked && <p class="formsub muted wide">From the last 3 months of its transactions, about {moneyIn(worked, sign ? code : undefined)} goes on it between paychecks.{num(spend) > 0 ? ' Clear the box to use that.' : ' Each payoff after the next one counts that, unless you type an amount.'}</p>}
        {kind === 'savings' && <Field label="Interest, % a year"><input inputmode="decimal" value={rate} onInput={input(setRate)} placeholder="3.2" /></Field>}
        {(kind === 'loan' || kind === 'card') && <Field label={kind === 'card' ? 'Interest (APR), % a year, if it carries a balance' : 'Interest (APR), % a year'}><input inputmode="decimal" value={rate} onInput={input(setRate)} placeholder={kind === 'card' ? '24.99' : '6.5'} /></Field>}
        {kind === 'loan' && <MoneyField label="Borrowed at the start" value={original} set={setOriginal} sign={sign} />}
        {kind === 'loan' && <Field label="First payment due"><input type="date" value={firstDue} onInput={input(setFirstDue)} /></Field>}
        {kind === 'loan' && <MoneyField label="Each payment" value={payment} set={setPayment} hint={planMonthly > 0 ? cents(planMonthly) : '221.28'} sign={sign} />}
        {kind === 'loan' && <Field label="Number of payments (optional)"><input inputmode="numeric" value={term} onInput={input(setTerm)} placeholder="36" /></Field>}
        {kind === 'loan' && <MoneyField label="Finance charge (optional)" value={charge} set={setCharge} hint="968.39" sign={sign} />}
        {kind === 'loan' && <p class="formsub muted wide" role="status">{!firstDue ? 'With the day its first payment was due, Finances works out what it owes from its papers each day: no balance to type.'
          : read ? <>Owes {moneyIn(read.owed, sign ? code : undefined)} today, after {read.made} of {read.rows.length} payments; paid off {monthName(read.rows[read.rows.length - 1].date).slice(0, 3)} {read.rows[read.rows.length - 1].date.slice(0, 4)}.{num(term) > 0 && Math.round(num(term)) !== read.rows.length ? ` The papers say ${Math.round(num(term))}: check the payment and the rate.` : ''} Finances takes each payment off on the day after it is due.</>
          : num(original) > 0 && (num(payment) || planMonthly) > 0 ? 'At that payment it is never paid off: check the payment and the rate.' : 'Type what was borrowed and each payment to read it from its papers.'}</p>}
        {property && <AccountSelect label="Loan against it" value={loan} set={setLoan} accounts={loans} none="None" />}
        {kind === 'car' && <MoneyField label="Bought for (optional)" value={bought} set={setBought} hint="32000" sign={sign} />}
        {kind === 'car' && <Field label="Bought on"><input type="date" value={boughtOn} onInput={input(setBoughtOn)} /></Field>}
        {kind === 'car' && <Field label="How it holds its value"><select value={holds} onChange={input(setHolds)}>
          <option value="">Like most cars</option>
          <option value="holds">Well (a truck, or a make that keeps its value)</option>
          <option value="fast">Fast (a luxury or electric car)</option>
        </select></Field>}
        {fromPrice !== undefined && <p class="formsub muted wide">At its age it is worth about {moneyIn(fromPrice, sign ? code : undefined)}, falling a little each month. What you type as its worth counts instead, and falls from the day you type it.</p>}
        <Field label={{ home: 'Address', car: 'Year and model', card: 'Last 4 digits', checking: 'Last 4 digits', savings: 'Last 4 digits' }[kind] || 'Note'}><input value={detail} onInput={input(setDetail)} /></Field>
        <Field label={`Currency, if not ${home}`}><input value={currency} onInput={input(typeCurrency)} list="finCurrencies" maxLength={3} placeholder={home} autocapitalize="characters" /></Field>
        {foreign && <Field label={`1 ${code} is, in ${home}`}><input inputmode="decimal" value={xrate} onInput={input(setXrate)} placeholder="1.08" /></Field>}
        {foreign && sign && num(xrate) > 0 && num(balance) !== 0 && <p class="formsub muted wide">{moneyIn(num(balance), code)} is about {money(num(balance) * num(xrate))} at this rate, typed in by you: Finances never looks a rate up.</p>}
        <datalist id="finCurrencies">{['USD', 'EUR', 'GBP', 'CAD', 'AUD', 'NZD', 'JPY', 'CHF', 'SEK', 'NOK', 'DKK', 'MXN', 'INR'].filter((c) => c !== home).map((c) => <option key={c} value={c} />)}</datalist>
      </div>
      {a && <BalancesLately a={a} />}
      <Actions busy={busy} exists={!!a} remove={remove} close={props.close} problem={problem} touched={touched} uses={uses} removeAll={() => without(true)} />
    </form>
  );
}

function PersonForm(props: EditProps) {
  const { plan, id, checking } = props;
  const e = (plan.people || []).find((q) => q.id === id);
  const [name, setName] = useState(e?.name || '');
  const [net, setNet] = useState(money2(e?.net));
  const [gross, setGross] = useState(money2(e?.gross));
  const [every, setEvery] = useState(e?.schedule.every || '2 weeks');
  const [start, setStart] = useState(e?.schedule.start || todayISO());
  const [day2, setDay2] = useState(String(e?.schedule.day2 || 15));
  const [account, setAccount] = useState(e?.account || checking || '');
  const [deds, setDeds] = useState((e?.deductions || []).map((d) => ({ name: d.name, amount: money2(d.amount), account: d.account || '' })));
  const { busy, keep, touched, watch } = useSaving(props);
  const accounts = (plan.accounts || []).filter((a) => !owed(a.kind) && !held(a.kind));
  const [problem, setProblem] = useState('');
  const setDed = (i: number, k: string, v: string) => setDeds(deds.map((d, j) => (j === i ? { ...d, [k]: v } : d)));
  const submit = (ev: Event) => {
    ev.preventDefault();
    const wrong = !name.trim() ? 'Give their name.' : num(net) <= 0 ? 'Type the take-home pay on each check.' : every === 'twice a month' && !(num(day2) >= 1 && num(day2) <= 31) ? 'The second day is 1 to 31.' : every === 'twice a month' && num(day2) === parseDay(start).getDate() ? 'The second day is the first one again: pick another.' : '';
    setProblem(wrong);
    if (wrong) return;
    const p: finance.Earner = { id: e?.id || '', name: name.trim(), net: num(net), gross: num(gross) || undefined, account: account === checking ? undefined : account || undefined,
      schedule: { every, start, day2: every === 'twice a month' ? num(day2) : undefined },
      deductions: deds.filter((d) => d.name.trim()).map((d) => ({ name: d.name.trim(), amount: num(d.amount), account: d.account || undefined })) };
    const list = (plan.people || []).slice();
    const at = list.findIndex((q) => q.id === e?.id);
    if (at >= 0) list[at] = p; else list.push(p);
    keep({ ...plan, people: list });
  };
  const remove = () => keep({ ...plan, people: (plan.people || []).filter((q) => q.id !== e?.id) });
  const taken = deds.reduce((t, d) => t + num(d.amount), 0);
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><Who name={name || '?'} n={Math.max(0, (plan.people || []).findIndex((q) => q.id === e?.id)) + (e ? 0 : (plan.people || []).length)} size="lg" /><h2 id="finSheetTitle">{e ? e.name : 'Add someone who gets paid'}</h2></div>
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(setName)} required /></Field>
        <MoneyField label="Take-home per check" value={net} set={setNet} />
        <ScheduleFields every={every} setEvery={setEvery} start={start} setStart={setStart} day2={day2} setDay2={setDay2} startLabel={e ? 'A payday' : 'Next payday'} />
        <AccountSelect label="Lands in" value={account} set={setAccount} accounts={accounts} none={accounts.length ? undefined : 'Checking'} />
        <MoneyField label="Gross per check (optional)" value={gross} set={setGross} />
      </div>
      <h3 class="formsub">Deductions <span class="muted">{gross && taken ? `${money(num(gross) - taken)} left of gross` : ''}</span></h3>
      {deds.map((d, i) => (
        <div class="dedrow" key={i}>
          <input aria-label="Deduction" value={d.name} placeholder="401(k)" onInput={(ev) => setDed(i, 'name', (ev.target as HTMLInputElement).value)} />
          <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label={`${d.name || 'Deduction'} amount`} inputmode="decimal" value={d.amount} onInput={(ev) => setDed(i, 'amount', (ev.target as HTMLInputElement).value)} /></span>
          <select aria-label={`${d.name || 'Deduction'} goes into`} value={d.account} onChange={(ev) => setDed(i, 'account', (ev.target as HTMLSelectElement).value)}>
            <option value="">Nowhere (tax, insurance)</option>
            {(plan.accounts || []).filter((a) => a.kind === 'retirement' || a.kind === 'savings' || a.kind === 'investment').map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </select>
          <button type="button" class="small" aria-label={`Remove ${d.name || 'deduction'}`} onClick={() => setDeds(deds.filter((_, j) => j !== i))}>Remove</button>
        </div>
      ))}
      <p><button type="button" class="small addded" onClick={() => setDeds([...deds, { name: '', amount: '', account: '' }])}>Add a deduction</button></p>
      <Actions busy={busy} exists={!!e} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

function PaidLately({ x, ledger }: { x: finance.Payment; ledger?: finance.Ledger | null }) {
  const paid = (ledger?.transactions || []).filter((t) => t.payment === x.id).sort((a, b) => b.date.localeCompare(a.date));
  if (!paid.length) return null;
  const shown = paid.slice(0, 6);
  const avg = shown.reduce((n, t) => n + Math.abs(t.amount), 0) / shown.length;
  const differs = shown.some((t) => Math.abs(Math.abs(t.amount) - x.amount) >= 0.005);
  return (
    <section class="paidlately" aria-label="Paid lately">
      <h3>Paid lately{differs && shown.length > 1 && <span class="muted">, {money(avg)} on average</span>}</h3>
      <ul>
        {shown.map((t) => {
          const off = Math.abs(t.amount) - x.amount;
          return <li key={t.id}><span>{dayLongOf(t.date)}</span><span class="grow muted">{t.payee || ''}</span>
            {Math.abs(off) >= 0.005 && x.amount > 0 && <span class={off > 0 ? 'bad' : 'ok'}>{off > 0 ? `${money(off)} more` : `${money(-off)} less`}</span>}
            <strong>{money(Math.abs(t.amount))}</strong></li>;
        })}
      </ul>
      {paid.length > shown.length && <p class="muted">And {paid.length - shown.length} before, on Transactions.</p>}
    </section>
  );
}

function BalancesLately({ a }: { a: finance.Account }) {
  const points = (a.history || []).slice(-7);
  if (points.length < 2) return null;
  const rows = points.slice(1).map((p, i) => ({ ...p, moved: p.amount - points[i].amount })).reverse();
  return (
    <section class="paidlately" aria-label="Balances lately">
      <h3>Balances lately</h3>
      <ul>
        {rows.map((p) => {
          const good = owed(a.kind) ? p.moved < 0 : p.moved > 0;
          return <li key={p.date}><span class="grow">{dayLongOf(p.date)}</span>
            {Math.abs(p.moved) >= 0.005 && <span class={good ? 'ok' : 'bad'}>{(p.moved < 0 ? '−' : '+') + moneyIn(Math.abs(p.moved), a.currency)}</span>}
            <strong>{moneyIn(p.amount, a.currency)}</strong></li>;
        })}
      </ul>
    </section>
  );
}

function BalancesForm(props: EditProps) {
  const { plan, start } = props;
  const accounts = plan.accounts || [];
  // What each is expected to hold (what a card or loan owes, less a card's pending), and its pending: in
  // its own currency, as it is typed (the view's figures are the plan's, at the account's rate).
  const now = (a: finance.Account) => (start?.[a.id] !== undefined ? Math.round((start[a.id] / rateOf(plan, a)) * 100) / 100 : undefined);
  const est = (a: finance.Account) => (owed(a.kind) ? Math.max(0, Math.round(((now(a) ?? a.balance + (a.pending || 0)) - (a.pending || 0)) * 100) / 100) : now(a) ?? a.balance);
  const [typed, setTyped] = useState<Record<string, string>>(() => ({ cushion: String(plan.cushion || 0), ...Object.fromEntries(accounts.flatMap((a) => [[a.id, cents(est(a))], ...(a.kind === 'card' ? [[a.id + ':p', cents(a.pending || 0)]] : [])])) }));
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  const first = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => { first.current?.focus(); first.current?.select(); }, []);
  // The first box shown takes the cursor: the first account of the first group with any.
  // A loan read from its papers is worked out, not typed: no box for it.
  const papered = (a: finance.Account) => a.kind === 'loan' && !!a.firstDue && (a.original || 0) > 0;
  const firstShown = groups.flatMap((g) => accounts.filter((a) => g.kinds.includes(a.kind) && !papered(a)))[0]?.id;
  const read = (key: string, was: number) => { const n = parseAmount(typed[key] ?? ''); return typed[key]?.trim() && !isNaN(n) ? n : was; };
  const submit = (e: Event) => {
    e.preventDefault();
    const bad = accounts.find((a) => (owed(a.kind) || held(a.kind)) && read(a.id, est(a)) < 0);
    const wrong = bad ? `${bad.name}: type it without a minus.` : '';
    setProblem(wrong);
    if (wrong) return;
    const today = todayISO();
    keep({ ...plan, updated: today, cushion: Math.max(0, read('cushion', plan.cushion || 0)), accounts: accounts.map((a) => ({ ...a, balance: read(a.id, est(a)), pending: a.kind === 'card' ? read(a.id + ':p', a.pending || 0) : a.pending, updated: today })) });
  };
  const type = (key: string) => (e: Event) => setTyped({ ...typed, [key]: (e.target as HTMLInputElement).value });
  // From an app on the homelab (Firefly III, Ghostfolio): each account found by its name (the same, or one in the other) and its currency, its box filled.
  const [pulled, setPulled] = useState<{ busy?: string; said?: string; problem?: string }>({});
  const fromApp = async (app: { name: string; read: () => Promise<{ name: string; balance: number; currency?: string }[]> }) => {
    setPulled({ busy: app.name });
    try {
      const found = await app.read();
      const name = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
      const next = { ...typed };
      const filled: string[] = [], left: string[] = [];
      for (const f of found) {
        const n = name(f.name);
        const a = accounts.find((q) => name(q.name) === n) || accounts.find((q) => n && (name(q.name).includes(n) || n.includes(name(q.name))));
        const code = (a?.currency || currencyCode()).toUpperCase();
        if (a && (!f.currency || f.currency === code)) { next[a.id] = cents(f.balance); filled.push(a.name); } else left.push(f.name);
      }
      setTyped(next);
      setPulled({ said: `${filled.length ? `Filled from ${app.name}: ${filled.join(', ')}.` : `Nothing in ${app.name} matched these accounts.`}${left.length ? ` Not matched: ${left.join(', ')}.` : ''} Check them, then Save.` });
    } catch (e) { setPulled({ problem: String((e as Error)?.message || e) }); }
  };
  return (
    <form class="finform finbalances" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Update balances</h2></div>
      <p class="formsub muted">Type what your bank shows.</p>
      {!!props.fromApps?.length && <div class="fromapp">
        {props.fromApps.map((app) => <button key={app.name} type="button" class="small" disabled={!!pulled.busy} onClick={() => fromApp(app)}>{pulled.busy === app.name ? `Reading ${app.name}…` : `From ${app.name}`}</button>)}
        {pulled.said && <span class="muted" role="status">{pulled.said}</span>}
        {pulled.problem && <span class="formerr bad" role="alert">{pulled.problem}</span>}
      </div>}
      {/* Under each group's heading, in its colour (Cash, Credit cards, Investments, Home & Car, Loans), as the sidebar has them. */}
      {groups.map((g) => ({ g, list: accounts.filter((a) => g.kinds.includes(a.kind)) })).filter((x) => x.list.length).map(({ g, list }) => (
      <section key={g.key} class="balgroup" aria-labelledby={'balg-' + g.key}>
      <h3 id={'balg-' + g.key} class="balgrouphead"><Dot color={g.color} />{g.name}</h3>
      <ul class={'balancelist' + (accounts.some((a) => a.kind === 'card') ? ' cards' : '')}>
        {list.map((a) => {
          const d = read(a.id, est(a)) - est(a);
          const i = a.id === firstShown ? 0 : 1;
          return (
            <li key={a.id}>
              <AcctMark a={a} size="sm" />
              <label class="grow" for={papered(a) ? undefined : 'bal-' + a.id}><strong>{a.name}</strong>
                <small>{owed(a.kind) ? 'owed' : held(a.kind) ? 'worth' : 'today'} · expected {moneyIn(est(a), a.currency)}{Math.abs(d) >= 0.005 && <>, <span class={d < 0 === !owed(a.kind) ? 'bad' : 'ok'}>{(d < 0 ? '−' : '+') + moneyIn(Math.abs(d), a.currency)}</span></>}</small>
              </label>
              {papered(a) ? <span class="balpapers muted">From its papers</span>
                : <span class="moneyfield"><span aria-hidden="true">{signOf(a.currency)}</span><input id={'bal-' + a.id} ref={i === 0 ? first : undefined} inputmode="decimal" value={typed[a.id]} onInput={type(a.id)} /></span>}
              {a.kind === 'card' && <label class="pendingfield"><span class="moneyfield"><span aria-hidden="true">{signOf(a.currency)}</span><input aria-label={`${a.name} pending`} inputmode="decimal" value={typed[a.id + ':p']} onInput={type(a.id + ':p')} /></span><small aria-hidden="true">pending</small></label>}
            </li>
          );
        })}
      </ul>
      </section>))}
      {!accounts.length && <p class="muted">No accounts yet: add one first.</p>}
      {(() => {
        // What Save changes in all: how many differ from what was expected, and net worth by how much (in the plan's currency;
        // a card owes its balance and its pending together).
        const off = accounts.map((a) => {
          const d = read(a.id, est(a)) - est(a), p = a.kind === 'card' ? read(a.id + ':p', a.pending || 0) - (a.pending || 0) : 0;
          return { moved: Math.abs(d) >= 0.005 || Math.abs(p) >= 0.005, worth: (owed(a.kind) ? -(d + p) : d) * rateOf(plan, a) };
        }).filter((x) => x.moved);
        if (!off.length) return null;
        const worth = off.reduce((t, x) => t + x.worth, 0);
        return <p class="muted balsum" role="status">{off.length === 1 ? '1 balance differs' : `${off.length} balances differ`} from what was expected{Math.abs(worth) >= 0.005 ? <>: net worth <span class={worth < 0 ? 'bad' : 'ok'}>{(worth < 0 ? '−' : '+') + money(Math.abs(worth))}</span></> : ', net worth the same'}.</p>;
      })()}
      <label class="field cushion">Flag checking under <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input inputmode="decimal" value={typed.cushion} onInput={type('cushion')} /></span></label>
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

/** +$487.60, −$12.00. */

function TransactionForm(props: EditProps) {
  const { plan, checking, ledger } = props;
  const t = (ledger?.transactions || []).find((q) => q.id === props.id);
  const accounts = (plan.accounts || []).filter((a) => !held(a.kind));
  const payments = allPayments(plan);
  const [way, setWay] = useState(t?.to ? 'move' : t && t.amount > 0 ? 'in' : 'out');
  const [payee, setPayee] = useState(t?.payee || '');
  const [amount, setAmount] = useState(t ? cents(Math.abs(t.amount)) : '');
  const [date, setDate] = useState(() => t?.date || takeDay() || todayISO());
  const [account, setAccount] = useState(t?.account || checking || accounts[0]?.id || '');
  // Quick add (the owner, Dec 3: "less cumbersome adding new transactions"): a new one asks only who and how much, with what
  // it guessed on one line and the rest a click away (More details). Editing one shows it all.
  const [more, setMore] = useState(!!t);
  const acctPicked = useRef(!!t);
  const [to, setTo] = useState(t?.to || '');
  const [category, setCategory] = useState(t?.category || '');
  const [payment, setPayment] = useState(t?.payment || '');
  // Picked by hand (None too); until then, the planned payment it plainly pays, as it is typed.
  const [paymentPicked, setPaymentPicked] = useState(!!t?.payment || !!t?.notPlanned);
  const [note, setNote] = useState(t?.note || '');
  // Parts across categories, as typed (amounts without a sign: the whole's way), and tags, comma between.
  const [parts, setParts] = useState((t?.splits || []).map((sp) => ({ category: sp.category, amount: money2(Math.abs(sp.amount)), note: sp.note || '' })));
  const [tagText, setTagText] = useState((t?.tags || []).join(', '));
  const [receipt, setReceipt] = useState(t?.receipt);
  const setPart = (i: number, k: string, val: string) => setParts(parts.map((sp, j) => (j === i ? { ...sp, [k]: val } : sp)));
  const placed = parts.reduce((sum, sp) => sum + num(sp.amount), 0);
  const split = () => setParts(parts.length ? [...parts, { category: '', amount: '', note: '' }] : [{ category: category.trim(), amount: amount.trim(), note: '' }, { category: '', amount: '', note: '' }]);
  const { busy, touched, watch } = useSaving(props);
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState('');
  // What was typed before: payees and categories to pick from as they are typed.
  const past = (f: (q: finance.Transaction) => string | undefined) => [...new Set((ledger?.transactions || []).map(f).filter(Boolean) as string[])].sort();
  // The household's categories first (each under its group's name), then any typed before that is not one of them.
  const named = (props.categories || []).map((c) => c.name);
  const categoryList = [...named, ...past((q) => q.category).filter((c) => !named.some((n) => n.toLowerCase() === c.toLowerCase()))];
  // A new one's category is what its payee had last, until one is typed.
  const catTyped = useRef(!!t);
  const lastFor = (who: string) => [...(ledger?.transactions || [])].reverse().find((q) => q.payee && q.payee.toLowerCase() === who.trim().toLowerCase() && q.category)?.category;
  // Its logo: picked by hand ("none" for none), else the one its payee had last, else found in its name.
  const logoFor = (who: string) => [...(ledger?.transactions || [])].reverse().find((q) => q.institution && q.payee && q.payee.toLowerCase() === who.trim().toLowerCase())?.institution;
  const [logo, setLogo] = useState(t?.institution || '');
  const logoPicked = useRef(!!t?.institution);
  const [picking, setPicking] = useState(false);
  // The payee's own image (a file, or its real logo from its website): kept in the plan, under its brand or its name.
  const imgKey = () => ownKey(logo && logo !== 'none' ? logo : payeeBrand(undefined, payee.trim()), payee.trim());
  const openedKey = useRef(ownKey(t?.institution && t.institution !== 'none' ? t.institution : payeeBrand(undefined, t?.payee), t?.payee || ''));
  const hadImg = plan.logos?.[openedKey.current];
  const [img, setImg] = useState(hadImg);
  // The account its payee was paid from last time, until one is picked: Costco on the card, the rent from checking.
  const acctFor = (who: string) => [...(ledger?.transactions || [])].reverse().find((q) => !q.to && q.payee && q.payee.toLowerCase() === who.trim().toLowerCase() && accounts.some((a) => a.id === q.account))?.account;
  const typePayee = (who: string) => {
    setPayee(who);
    if (!catTyped.current) setCategory(lastFor(who) || '');
    if (!logoPicked.current) setLogo(logoFor(who) || '');
    if (!acctPicked.current) setAccount(acctFor(who) || checking || accounts[0]?.id || '');
  };
  // A payee renamed (Sunset Palms Eas Sunset Pal to HOA): every other transaction by the old name takes the new one too, unless unticked,
  // and an import of the same bank wording later comes in by it (importData's renameMemory).
  const oldPayee = (t?.payee || '').trim();
  const byOld = (q: finance.Transaction) => !q.to && q.id !== t?.id && !!q.payee && q.payee.trim().toLowerCase() === oldPayee.toLowerCase();
  const renamesToo = oldPayee && payee.trim() && payee.trim().toLowerCase() !== oldPayee.toLowerCase() ? (ledger?.transactions || []).filter(byOld).length : 0;
  const [renameAll, setRenameAll] = useState(true);
  // Always do this for its name as it came in: a rule (Plan.Rules) its next imports follow, and its other transactions
  // take the name, and the category where they had none. Offered once it is renamed or given a category.
  const [always, setAlways] = useState(false);
  const canAlways = !!t && !!oldPayee && way !== 'move' && !parts.length && (payee.trim().toLowerCase() !== oldPayee.toLowerCase() || !!category.trim());
  // For that name only, or every name starting with some words: starting with the new name when it starts the old one
  // (Pine Pest Control 80 renamed Pine Pest Control), until picked.
  const startsOld = (n: string) => !!n && oldPayee.toLowerCase().startsWith(n.toLowerCase() + ' ');
  const [scope, setScope] = useState<'' | 'only' | 'start'>('');
  const [start, setStart] = useState<string | null>(null);
  const scopeNow = scope || (startsOld(payee.trim()) ? 'start' : 'only');
  const startNow = start ?? (startsOld(payee.trim()) ? payee.trim() : oldPayee);
  const ruleNow = { match: scopeNow === 'start' ? startNow.trim() : oldPayee, prefix: scopeNow === 'start' || undefined };
  // The ones already in that it is for, changed too unless unticked: the name, and the category, whatever it was.
  const [applyIn, setApplyIn] = useState(true);
  const ruled = (q: finance.Transaction) => !q.to && q.id !== t?.id && !!q.payee && ruleMatches(ruleNow, q.payee);
  const inCount = always && canAlways ? (ledger?.transactions || []).filter(ruled).length : 0;
  // What it looks like it pays: payee, amount, day and account as typed, a day the ledger has not paid already.
  const others = (ledger?.transactions || []).filter((q) => q.id !== t?.id);
  const guess = !paymentPicked && way !== 'move' && num(amount) > 0
    ? plannedFor({ date, amount: way === 'in' ? num(amount) : -num(amount), payee: payee.trim() }, account, payments.filter((x) => !x.card), props.dues || {}, checking, paidDays(others, props.dues || {}), withLearned(paysBill, others)) : undefined;
  const linked = paymentPicked ? payment : guess?.payment || '';
  const guessed = guess && payments.find((x) => x.id === guess.payment);
  const choose = (id: string) => {
    setPaymentPicked(true);
    setPayment(id);
    const x = payments.find((q) => q.id === id);
    if (!x) return;
    if (!payee.trim()) setPayee(x.name);
    if (!amount.trim() && x.amount) setAmount(cents(x.amount));
    if (!category.trim()) setCategory(categories.find(([k]) => k === x.kind)?.[1] || '');
    if (x.card && way !== 'move') setWay('out');
  };
  const keepLedger = async (list: finance.Transaction[], rules?: finance.Rule[]) => {
    setSaving(true);
    // An image picked or got for the payee, and a rule, go into the plan first; the transaction is kept only once it is.
    let next = rules ? { ...plan, rules } : plan;
    if (img !== hadImg && way !== 'move' && payee.trim()) next = { ...next, logos: withLogo(next, imgKey(), img, openedKey.current, hadImg) };
    if (next !== plan && !(await props.save(next))) { setSaving(false); return; }
    const ok = await props.saveLedger!({ ...(ledger || { transactions: [] }), transactions: list });
    setSaving(false);
    if (ok) props.close();
  };
  const submit = (e: Event) => {
    e.preventDefault();
    const n = num(amount);
    const used = way === 'move' ? [] : parts.filter((sp) => sp.category.trim() || num(sp.amount));
    const wrong = !(n > 0) ? 'Type how much it was.' : way === 'move' && !to ? 'Pick the account it went into.' : way === 'move' && to === account ? 'It went into another account: pick that one.' : way !== 'move' && !payee.trim() ? 'Who was paid, or who paid?' : !date ? 'Pick the day.'
      : used.some((sp) => !sp.category.trim()) ? 'Give each part a category.' : used.length && Math.abs(used.reduce((sum, sp) => sum + num(sp.amount), 0) - n) >= 0.005 ? `The parts come to ${money(used.reduce((sum, sp) => sum + num(sp.amount), 0))}, not ${money(n)}.` : '';
    setProblem(wrong);
    if (wrong) return;
    const next: finance.Transaction = { ...(t || {}), review: undefined, id: t?.id || '', date, account, amount: way === 'in' ? n : -n, payee: payee.trim() || undefined, category: category.trim() || undefined,
      note: note.trim() || undefined, payment: linked || undefined, notPlanned: paymentPicked && !payment && (!!t?.notPlanned || !!plannedFor({ date, amount: way === 'in' ? n : -n, payee: payee.trim() }, account, payments.filter((x) => !x.card), props.dues || {}, checking, paidDays(others, props.dues || {}), withLearned(paysBill, others))) || undefined, to: way === 'move' ? to : undefined, institution: way === 'move' ? undefined : logo || undefined,
      splits: used.length > 1 ? used.map((sp) => ({ category: sp.category.trim(), amount: way === 'in' ? num(sp.amount) : -num(sp.amount), note: sp.note.trim() || undefined })) : undefined,
      tags: tagText.split(',').map((x) => x.trim().toLowerCase()).filter((x, i, all) => x && all.indexOf(x) === i), receipt };
    // One part alone is the whole: its category is the transaction's. Split, the categories are the parts'.
    if (used.length === 1) next.category = used[0].category.trim();
    if (used.length > 1) next.category = undefined;
    if (!next.tags!.length) next.tags = undefined;
    // A logo picked by hand is its payee's: every transaction to it takes it, past and to come.
    const same = (q: finance.Transaction) => !q.to && !!q.payee && q.payee.toLowerCase() === (next.payee || '').toLowerCase();
    if (always && canAlways && !ruleNow.match) { setProblem('Type the words the names start with.'); return; }
    const rule: finance.Rule | undefined = always && canAlways ? { ...ruleNow, payee: next.payee && next.payee.toLowerCase() !== oldPayee.toLowerCase() ? next.payee : undefined, category: next.category || undefined } : undefined;
    if (rule && !rule.prefix) delete rule.prefix;
    const list = (ledger?.transactions || [])
      .map((q) => (rule && applyIn && ruled(q) ? { ...q, payee: rule.payee || q.payee, category: q.splits?.length ? q.category : rule.category || q.category } : q))
      .map((q) => (!(rule && applyIn) && renameAll && renamesToo && next.payee && byOld(q) ? { ...q, payee: next.payee } : q))
      .map((q) => (logoPicked.current && next.payee && same(q) ? { ...q, institution: next.institution } : q));
    const at = list.findIndex((q) => q.id === t?.id);
    if (at >= 0) list[at] = next; else list.push(next);
    const kind = (r: finance.Rule) => r.match.trim().toLowerCase() + (r.prefix ? ' …' : '');
    keepLedger(list, rule ? [...(plan.rules || []).filter((r) => kind(r) !== kind(rule)), rule] : undefined);
  };
  const remove = () => keepLedger((ledger?.transactions || []).filter((q) => q.id !== t?.id));
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead">{img && way !== 'move' ? <Mark brand={logo && logo !== 'none' ? logo : payeeBrand(undefined, payee)} name={payee || '?'} img={img} size="lg" /> : <TxMark t={{ id: '', date, account, amount: 0, payee, institution: logo || undefined, category, to: way === 'move' ? to || 'x' : undefined }} categories={props.categories} size="lg" />}<h2 id="finSheetTitle">{t ? (t.payee || 'Transfer') : 'Add a transaction'}</h2></div>
      <div class="kindswap"><Segmented label="What it was" value={way} pick={setWay} options={[['out', 'Money out'], ['in', 'Money in'], ['move', 'Between my accounts']]} /></div>
      <div class="formgrid">
        <Field label={way === 'in' ? 'From' : way === 'move' ? 'What for (optional)' : 'Paid to'}><input value={payee} onInput={input(typePayee)} autoFocus={!t} list="finPayees" placeholder={way === 'in' ? 'Alex\'s paycheck' : way === 'move' ? 'Emergency fund' : 'Costco'} /></Field>
        <MoneyField label="Amount" value={amount} set={setAmount} sign={(() => { const c = accounts.find((q) => q.id === account)?.currency; return c ? signOf(c) : undefined; })()} />
        {!more && <p class="wide fx-quickline">
          <span>{[way !== 'move' && (category.trim() || 'No category'), accounts.find((a) => a.id === account)?.name, date === todayISO() ? 'Today' : dayShort(date)].filter(Boolean).join(' · ')}</span>
          {guessed && <span class="muted"> · pays {guessed.name}</span>}
          <button type="button" class="small" aria-expanded="false" onClick={() => setMore(true)}>More details</button>
        </p>}
        {more && <>
        <Field label="Day"><input type="date" value={date} onInput={input(setDate)} required /></Field>
        <AccountSelect label={way === 'in' ? 'Into' : way === 'move' ? 'Out of' : 'Out of, or charged to'} value={account} set={(a) => { acctPicked.current = true; setAccount(a); }} accounts={accounts} />
        {way === 'move' && <AccountSelect label="Into" value={to} set={setTo} accounts={accounts.filter((a) => a.id !== account)} none="Pick one" />}
        {way !== 'move' && !parts.length && <Field label="Category"><input value={category} onInput={input((c) => { catTyped.current = true; setCategory(c); })} list="finCategories" placeholder="Groceries" /></Field>}
        <Field label="Pays a planned payment"><select value={linked} onChange={input(choose)}>
          <option value="">None</option>
          {payments.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
        </select>{guessed && <small class="muted fx-looks">Looks like {guessed.name}, planned {money(guessed.amount)}</small>}</Field>
        <Field label="Note" wide><input value={note} onInput={input(setNote)} /></Field>
        <Field label="Tags (a comma between)" wide><input value={tagText} onInput={input(setTagText)} placeholder="vacation, tax-deductible" /></Field>
        </>}
      </div>
      {canAlways && <label class="fcheckbox always"><input type="checkbox" checked={always} onClick={tick(setAlways)} /> Always do this for “{oldPayee}”, and for every import from now on</label>}
      {canAlways && always && <div class="ruleopts wide">
        <label class="fcheckbox"><input type="radio" name="rulescope" checked={scopeNow === 'only'} onClick={() => setScope('only')} /> Only “{oldPayee}”</label>
        <label class="fcheckbox"><input type="radio" name="rulescope" checked={scopeNow === 'start'} onClick={() => setScope('start')} /> Any name starting with</label>
        <input aria-label="Names starting with" value={startNow} disabled={scopeNow !== 'start'} onInput={(e) => { setStart((e.target as HTMLInputElement).value); setScope('start'); }} />
        {inCount > 0 && <label class="fcheckbox"><input type="checkbox" checked={applyIn} onClick={tick(setApplyIn)} /> Also change the {inCount === 1 ? 'one' : inCount} already in</label>}
      </div>}
      {renamesToo > 0 && !(always && canAlways) && <label class="fcheckbox renameall"><input type="checkbox" checked={renameAll} onClick={tick(setRenameAll)} /> Rename {renamesToo === 1 ? 'the other transaction' : `the ${renamesToo} other transactions`} from “{oldPayee}” too, and ones imported later</label>}
      {more && way !== 'move' && <div class="txlogo">
        <button type="button" class="small" aria-expanded={picking} onClick={() => setPicking(!picking)}>{picking ? 'Done with the logo' : 'Change logo'}</button>
        {!picking && logoPicked.current && payee.trim() && <span class="muted">Every transaction to {payee.trim()} shows it.</span>}
        {picking && <BrandPick kind="" value={logo === 'none' ? '' : logo} set={(k) => { logoPicked.current = true; setLogo(k || 'none'); }} payment />}
        {picking && payee.trim() && <OwnLogo value={img} set={setImg} what={payee.trim()} fetchLogo={props.fetchLogo} guess={siteFor(logo && logo !== 'none' ? logo : payeeBrand(undefined, payee.trim()), payee.trim())} />}
      </div>}
      {more && way !== 'move' && <>
        <h3 class="formsub">Split across categories <span class="muted">{parts.length ? (Math.abs(placed - num(amount)) < 0.005 ? 'all of it placed' : `${money(num(amount) - placed)} left to place`) : ''}</span></h3>
        {parts.map((sp, i) => (
          <div class="dedrow" key={i}>
            <input aria-label={`Part ${i + 1} category`} value={sp.category} placeholder="Groceries" list="finCategories" onInput={(ev) => setPart(i, 'category', (ev.target as HTMLInputElement).value)} />
            <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label={`Part ${i + 1} amount`} inputmode="decimal" value={sp.amount} onInput={(ev) => setPart(i, 'amount', (ev.target as HTMLInputElement).value)} /></span>
            <input aria-label={`Part ${i + 1} note`} value={sp.note} placeholder="Note" onInput={(ev) => setPart(i, 'note', (ev.target as HTMLInputElement).value)} />
            <button type="button" class="small" aria-label={`Remove part ${i + 1}`} onClick={() => setParts(parts.filter((_, j) => j !== i))}>Remove</button>
          </div>
        ))}
        <p><button type="button" class="small addded" onClick={split}>{parts.length ? 'Add a part' : 'Split it'}</button></p>
      </>}
      {more && props.receipts && <>
        <h3 class="formsub">Receipt</h3>
        <Receipt name={receipt} set={setReceipt} receipts={props.receipts} />
      </>}
      <datalist id="finPayees">{past((q) => q.payee).map((x) => <option key={x} value={x} />)}</datalist>
      <datalist id="finCategories">{categoryList.map((x) => <option key={x} value={x} />)}</datalist>
      <Actions busy={busy || saving} exists={!!t} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

function LogosForm(props: EditProps) {
  const { plan, ledger, fetchLogo } = props;
  const { busy, keep, touched, watch } = useSaving(props);
  type Who = { key: string; name: string; brand?: string; site: string };
  const rows: Who[] = (() => {
    const seen = new Map<string, Who>();
    const add = (brand: string | undefined, name: string, always: boolean) => {
      const k = ownKey(brand, name), b = brand ? brands[brand] : undefined;
      if (!name.trim() || seen.has(k) || plan.logos?.[k] || (b && !b.letters) || (!b && !always)) return;
      seen.set(k, { key: k, name: b ? b.name : name.trim(), brand: b ? brand : undefined, site: siteFor(brand, name) });
    };
    // Accounts at a bank or a broker (their kind's icon until then), payments of a brand, and every payee.
    for (const a of plan.accounts || []) if (!['home', 'car', 'collectible', 'other'].includes(a.kind)) add(brandOf(a.institution, a.name, a.kind), a.name, true);
    for (const x of allPayments(plan)) add(brandOf(x.institution, x.name, x.kind), x.name, false);
    for (const q of ledger?.transactions || []) if (!q.to && q.payee && q.institution !== 'none') add(payeeBrand(q.institution, q.payee), q.payee, true);
    return [...seen.values()].sort((a, b) => (!a.site === !b.site ? a.name.localeCompare(b.name) : a.site ? -1 : 1));
  })();
  const [sites, setSites] = useState<Record<string, string>>({});
  const [got, setGot] = useState<Record<string, { img: string; from: string }>>({});
  const [wrong, setWrong] = useState<Record<string, string>>({});
  const [getting, setGetting] = useState<string[]>([]);
  const siteOf = (r: Who) => sites[r.key] ?? r.site;
  const get = async (r: Who) => {
    if (!fetchLogo || !siteOf(r).trim()) return;
    setGetting((g) => [...g, r.key]);
    try {
      const l = await fetchLogo(siteOf(r));
      const img = await keptLogo(l.image);
      setGot((g) => ({ ...g, [r.key]: { img, from: hostOf(l.from) } }));
      setWrong(({ [r.key]: _, ...rest }) => rest);
    } catch (e) { setWrong((w) => ({ ...w, [r.key]: String((e as Error)?.message || e) })); }
    setGetting((g) => g.filter((k) => k !== r.key));
  };
  // All at once: one website after another, each said as it comes.
  const getAll = async () => { for (const r of rows) if (siteOf(r).trim() && !got[r.key]) await get(r); };
  const ready = rows.filter((r) => siteOf(r).trim() && !got[r.key]).length;
  const submit = (e: Event) => {
    e.preventDefault();
    const add = Object.fromEntries(Object.entries(got).map(([k, v]) => [k, v.img]));
    if (!Object.keys(add).length) { props.close(); return; }
    keep({ ...plan, logos: { ...(plan.logos || {}), ...add } });
  };
  return (
    <form class="finform finlogos" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Logos</h2></div>
      <p class="formsub muted"><strong>Get the real logo</strong> asks that company's website for its icon, only when you click.</p>
      {fetchLogo && ready > 1 && <p><button type="button" class="small" disabled={getting.length > 0} onClick={getAll}>{getting.length ? 'Getting the logos…' : `Get them all (${ready})`}</button></p>}
      <ul class="logolist">
        {rows.map((r) => {
          const g = got[r.key], busyRow = getting.includes(r.key);
          return <li key={r.key}>
            <Mark brand={r.brand} name={r.name} img={g?.img} auto={!r.brand} />
            <span class="grow"><strong>{r.name}</strong>
              {g ? <small class="muted">From {g.from}</small> : wrong[r.key] ? <small class="bad">{wrong[r.key]}</small> : !siteOf(r).trim() ? <small class="muted">Type its website to get its logo</small> : null}</span>
            {fetchLogo && <input value={siteOf(r)} onInput={(e) => setSites((s) => ({ ...s, [r.key]: (e.target as HTMLInputElement).value }))} placeholder="company.com" aria-label={`${r.name}'s website`} spellcheck={false} autocapitalize="off" />}
            {fetchLogo && (g
              ? <button type="button" class="small" onClick={() => setGot(({ [r.key]: _, ...rest }) => rest)}>Undo</button>
              : <button type="button" class="small" disabled={busyRow || !siteOf(r).trim()} aria-label={`Get ${r.name}'s real logo`} onClick={() => get(r)}>{busyRow ? 'Getting…' : 'Get'}</button>)}
          </li>;
        })}
      </ul>
      {!rows.length && <p class="muted">Every payee and account has a logo already.</p>}
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} touched={touched || Object.keys(got).length > 0} />
    </form>
  );
}

function RulesForm(props: EditProps) {
  const { plan } = props;
  const { busy, keep, touched, watch } = useSaving(props);
  const [rules, setRulesState] = useState<finance.Rule[]>(plan.rules || []);
  // The rules as last typed: Save reads them here, so a Save pressed straight after typing keeps the last change, drawn
  // or not.
  const latest = useRef(rules);
  const setRules = (next: finance.Rule[]) => { latest.current = next; setRulesState(next); };
  const [problem, setProblem] = useState('');
  const set = (i: number, change: Partial<finance.Rule>) => setRules(latest.current.map((r, j) => (j === i ? { ...r, ...change } : r)));
  const named = (props.categories || []).map((c) => c.name);
  const submit = (e: Event) => {
    e.preventDefault();
    const kept = latest.current.map((r) => ({ match: r.match.trim(), prefix: r.prefix || undefined, payee: (r.payee || '').trim() || undefined, category: (r.category || '').trim() || undefined }));
    const bad = kept.find((r) => !r.match || (!r.payee && !r.category));
    if (bad) { setProblem(bad.match ? `The rule for ${bad.match} does nothing: give it a name or a category.` : 'Each rule needs the name it is for.'); return; }
    keep({ ...plan, rules: kept.length ? kept : undefined });
  };
  return (
    <form class="finform finrules" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Rules</h2></div>
      <datalist id="finRuleCategories">{named.map((n) => <option key={n} value={n} />)}</datalist>
      <ul class="rulelist">
        {rules.map((r, i) => <li key={i}>
          <span class="grow rulefields">
            <input aria-label={`Name to match for ${r.match}`} value={r.match} onInput={(e) => set(i, { match: (e.target as HTMLInputElement).value })} />
            <label class="fcheckbox"><input type="checkbox" checked={!!r.prefix} onClick={(e) => set(i, { prefix: (e.target as HTMLInputElement).checked || undefined })} /> and names starting so</label>
            <input aria-label={`Name to give for ${r.match}`} value={r.payee || ''} placeholder="Its name as it comes in" onInput={(e) => set(i, { payee: (e.target as HTMLInputElement).value })} />
            <input aria-label={`Category for ${r.match}`} value={r.category || ''} placeholder="No category" list="finRuleCategories" onInput={(e) => set(i, { category: (e.target as HTMLInputElement).value })} />
          </span>
          <button type="button" class="small" aria-label={`Remove the rule for ${r.match}`} onClick={() => setRules(latest.current.filter((_, j) => j !== i))}>Remove</button>
        </li>)}
      </ul>
      {!rules.length && <p class="muted">No rules yet.</p>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} touched={touched || JSON.stringify(rules) !== JSON.stringify(plan.rules || [])} />
    </form>
  );
}

/** The icons a category can take (Mark.tsx's glyphs), as people would say them. */
const categoryIcons: [string, string][] = [['', 'None'], ['home', 'Home'], ['utilities', 'Power'], ['water', 'Water'], ['internet', 'Internet'], ['phone', 'Phone'], ['heat', 'Gas or heat'],
  ['food', 'Food'], ['spending', 'Shopping cart'], ['car', 'Car'], ['insurance', 'Insurance'], ['subscriptions', 'Repeat'], ['streaming', 'TV'], ['music', 'Music'], ['software', 'Software'],
  ['cloud', 'Cloud'], ['gaming', 'Games'], ['news', 'News'], ['fitness', 'Fitness'], ['health', 'Health'], ['school', 'School'], ['savings', 'Money in'], ['trash', 'Trash'], ['other', 'Box']];

function CategoriesForm(props: EditProps) {
  const { plan, ledger } = props;
  const [rows, setRows] = useState(() => (props.categories || []).map((c) => ({ was: c.name, name: c.name, parent: c.parent || '', icon: c.icon || '', income: !!c.income })));
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  const [problem, setProblem] = useState('');
  const set = (i: number, k: 'name' | 'parent' | 'icon', val: string) => { setTouched(true); setRows(rows.map((r, j) => (j === i ? { ...r, [k]: val } : r))); };
  // A group is one with no group of its own: two levels, no more.
  const groups = rows.filter((r) => !r.parent && r.name.trim());
  const ordered = groups.flatMap((g) => [g, ...rows.filter((r) => r.parent === g.name)]).concat(rows.filter((r) => (r.parent && !groups.some((g) => g.name === r.parent)) || (!r.parent && !r.name.trim())));
  const submit = async (e: Event) => {
    e.preventDefault();
    const names = rows.map((r) => r.name.trim().toLowerCase());
    const twice = names.find((n, i) => n && names.indexOf(n) !== i);
    const wrong = names.some((n) => !n) ? 'Give each category a name, or delete it.' : twice ? `Two categories are called “${rows.find((r) => r.name.trim().toLowerCase() === twice)!.name.trim()}”.` : '';
    setProblem(wrong);
    if (wrong) return;
    // What each old name is now: renamed, or (deleted) its group's new name, or none.
    const renamed = new Map(rows.filter((r) => r.was).map((r) => [r.was, r.name.trim()]));
    const now = (old?: string): string | undefined => {
      if (!old) return old;
      if (renamed.has(old)) return renamed.get(old);
      const gone = (props.categories || []).find((c) => c.name === old);
      if (!gone) return old; // typed on a transaction, never one of the list
      return gone.parent ? now(gone.parent) : undefined;
    };
    const categories = rows.map((r) => ({ name: r.name.trim(), parent: (r.parent && renamed.get(r.parent)) || r.parent || undefined, icon: r.icon || undefined, income: r.income || undefined }));
    let changed = false;
    const transactions = (ledger?.transactions || []).map((t) => {
      const cat = now(t.category), splits = t.splits?.map((sp) => ({ ...sp, category: now(sp.category) || 'Other' }));
      if (cat === t.category && JSON.stringify(splits) === JSON.stringify(t.splits)) return t;
      changed = true;
      return { ...t, category: cat, splits };
    });
    setBusy(true);
    let ok = await props.save({ ...plan, categories });
    if (ok && changed && props.saveLedger) ok = await props.saveLedger({ ...(ledger || { transactions: [] }), transactions });
    setBusy(false);
    if (ok) props.close();
  };
  const add = () => { setTouched(true); setRows([...rows, { was: '', name: '', parent: '', icon: '', income: false }]); };
  return (
    <form class="finform fincats" onSubmit={submit}>
      <div class="formhead"><h2 id="finSheetTitle">Categories</h2></div>
      <p class="formsub muted">Renaming changes every transaction.</p>
      <ul class="catlist">
        {ordered.map((r) => {
          const i = rows.indexOf(r);
          return (
            <li key={i} class={r.parent ? 'sub' : ''} data-was={r.was || undefined}>
              {/* With no icon of its own, its group's, as its transactions show. */}
              <Mark kind={r.icon || rows.find((g) => g.name === r.parent)?.icon || undefined} type={r.icon || rows.find((g) => g.name === r.parent)?.icon || undefined} name={r.name || '?'} size="sm"
                hue={r.income ? undefined : categoryHue(r.parent || r.name, rows.map((q) => ({ name: q.name, parent: q.parent || undefined, income: q.income })))} />
              <input aria-label="Name" value={r.name} onInput={(ev) => set(i, 'name', (ev.target as HTMLInputElement).value)} />
              <select aria-label={`${r.name || 'Category'}'s group`} value={r.parent} onChange={(ev) => set(i, 'parent', (ev.target as HTMLSelectElement).value)}>
                <option value="">No group</option>
                {groups.filter((g) => g !== r && !rows.some((c) => c.parent === r.name && r.name)).map((g) => <option key={g.name} value={g.name}>Under {g.name}</option>)}
              </select>
              <select aria-label={`${r.name || 'Category'}'s icon`} value={r.icon} onChange={(ev) => set(i, 'icon', (ev.target as HTMLSelectElement).value)}>
                {categoryIcons.map(([k, label]) => <option key={k} value={k}>{label}</option>)}
              </select>
              <button type="button" class="small" aria-label={`Delete ${r.name || 'this category'}`} onClick={() => { setTouched(true); setRows(rows.filter((_, j) => j !== i).map((c) => (c.parent === r.name ? { ...c, parent: r.parent } : c))); }}>Delete</button>
            </li>
          );
        })}
      </ul>
      <p><button type="button" class="small addded" onClick={add}>Add a category</button></p>
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

function BudgetsForm(props: EditProps) {
  const { plan } = props;
  const names = (props.categories || []).map((c) => c.name);
  const groupOf = (name: string) => (props.categories || []).find((c) => c.name.toLowerCase() === name.toLowerCase())?.parent?.toLowerCase() || '';
  type BudgetRow = { category: string; amount: string; per: string; rollover: boolean; since: string };
  const [rows, setRows] = useState<BudgetRow[]>(() => (plan.budgets || []).map((b) => ({ category: b.category, amount: money2(b.amount), per: b.per || 'month', rollover: !!b.rollover, since: b.since || '' })));
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  // A row given another category forgets the day the old one began rolling over.
  const set = (i: number, k: string, val: string | boolean) => setRows(rows.map((r, j) => (j === i ? { ...r, [k]: val, ...(k === 'category' ? { since: '' } : {}) } : r)));
  // Budgets made from what was spent: a spending group's typical month, for each not yet budgeted, nor any of its own.
  const ideas = (props.budgetIdeas || []).filter((b) => !rows.some((r) => r.category && (r.category.toLowerCase() === b.category.toLowerCase() || groupOf(r.category) === b.category.toLowerCase())));
  // Rolling over adds up from when it was turned on: a budget ticked now from this month or pay period on; one that
  // rolled before that day was kept, from the time before this one, so last time's still rolls.
  const sinceOf = (r: BudgetRow) => {
    if (!r.rollover) return undefined;
    if (r.since) return r.since;
    const before = (plan.budgets || []).find((b) => b.rollover && b.category.toLowerCase() === r.category.toLowerCase());
    const now = before && (props.budgetsNow || []).find((b) => b.category.toLowerCase() === r.category.toLowerCase());
    return now ? dayBefore(now.start) : props.today || todayISO();
  };
  const submit = (e: Event) => {
    e.preventDefault();
    const used = rows.filter((r) => r.category || r.amount.trim());
    const cats = used.map((r) => r.category.toLowerCase());
    const twice = cats.find((c, i) => cats.indexOf(c) !== i);
    const wrong = used.some((r) => !r.category) ? 'Pick each budget\'s category.' : used.some((r) => !(num(r.amount) > 0)) ? 'Type how much each budget may take.' : twice ? `${used.find((r) => r.category.toLowerCase() === twice)!.category} has two budgets.` : '';
    setProblem(wrong);
    if (wrong) return;
    keep({ ...plan, budgets: used.length ? used.map((r) => ({ category: r.category, amount: num(r.amount), per: r.per === 'paycheck' ? 'paycheck' : undefined, rollover: r.rollover || undefined, since: sinceOf(r) })) : undefined });
  };
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Budgets</h2></div>
      <ul class="catlist budgetlist">
        {rows.map((r, i) => (
          <li key={i}>
            <select aria-label={`Budget ${i + 1} category`} value={r.category} onChange={(ev) => set(i, 'category', (ev.target as HTMLSelectElement).value)}>
              <option value="">Pick a category</option>
              {[...new Set([...names, r.category].filter(Boolean))].map((n) => <option key={n} value={n}>{n}</option>)}
            </select>
            <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label={`Budget ${i + 1} amount`} inputmode="decimal" value={r.amount} onInput={(ev) => set(i, 'amount', (ev.target as HTMLInputElement).value)} /></span>
            <select aria-label={`Budget ${i + 1} per`} value={r.per} onChange={(ev) => set(i, 'per', (ev.target as HTMLSelectElement).value)}>
              <option value="month">A month</option>
              <option value="paycheck">Each paycheck</option>
            </select>
            <label class="fcheckbox"><input type="checkbox" checked={r.rollover} onClick={(ev) => set(i, 'rollover', (ev.currentTarget as HTMLInputElement).checked)} /> Rolls over</label>
            <button type="button" class="small" aria-label={`Remove budget ${i + 1}`} onClick={() => setRows(rows.filter((_, j) => j !== i))}>Remove</button>
          </li>
        ))}
      </ul>
      <p class="budgetadd">
        <button type="button" class="small addded" onClick={() => setRows([...rows, { category: '', amount: '', per: 'month', rollover: false, since: '' }])}>Add a budget</button>
        {!!ideas.length && <button type="button" class="small" title={ideas.map((b) => `${b.category}: ${money(b.amount)}`).join('\n')}
          onClick={() => setRows([...rows.filter((r) => r.category || r.amount.trim()), ...ideas.map((b) => ({ category: b.category, amount: money2(b.amount), per: 'month', rollover: false, since: '' }))])}>From what was spent</button>}
      </p>
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

/** The day before a day (YYYY-MM-DD). */
const dayBefore = (d: string) => { const t = new Date(d + 'T12:00:00'); t.setDate(t.getDate() - 1); return `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, '0')}-${String(t.getDate()).padStart(2, '0')}`; };

function ImportForm(props: EditProps) {
  const { plan, checking, ledger } = props;
  const accounts = (plan.accounts || []).filter((a) => !held(a.kind));
  const file = useRef<HTMLInputElement>(null);
  const [name, setName] = useState('');
  const [text, setText] = useState('');
  const [account, setAccount] = useState(checking || accounts[0]?.id || '');
  const [cols, setCols] = useState<Columns | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [picked, setPicked] = useState<Record<number, string>>({});
  // A card's file with its charges as plus amounts (American Express): read the other way round, guessed from the file, changeable.
  const [flip, setFlip] = useState<boolean | null>(null);
  // From the bank (SimpleFIN): whether it's connected (null while asked), what it read, the bank account shown, those brought in.
  const fromBank = props.what === 'bank' && !!props.bank;
  const [bankOn, setBankOn] = useState<boolean | null>(null);
  const [bankRead, setBankRead] = useState<simplefin.Read | null>(null);
  const [src, setSrc] = useState('');
  const [done, setDone] = useState<string[]>([]);
  const [code, setCode] = useState('');
  const pickSrc = (id: string, read = bankRead) => {
    const b = read?.accounts.find((x) => x.id === id);
    setSrc(id); setPicked({}); setProblem('');
    if (b) setAccount(bankInto(b, accounts) || account);
  };
  const readBank = async () => {
    setBusy(true); setProblem('');
    try {
      const r = await props.bank!.read();
      setBankRead(r);
      const first = r.accounts.find((b) => !done.includes(b.id)) || r.accounts[0];
      if (first) pickSrc(first.id, r);
    } catch (e) { setProblem(errorOf(e)); }
    setBusy(false);
  };
  useEffect(() => {
    if (!fromBank) return;
    props.bank!.on().then((on) => { setBankOn(on); if (on) readBank(); }, () => setBankOn(false));
  }, []);
  const bankAcc = bankRead?.accounts.find((b) => b.id === src);
  const ofx = !!text && isOfx(text);
  const rows = text && !ofx ? csvRows(text) : [];
  const header = rows[0] || [];
  const read = async (f?: File) => {
    if (!f) return;
    const t = await f.text();
    setName(f.name); setText(t); setProblem(''); setPicked({}); setFlip(null);
    const all = isOfx(t) ? [] : csvRows(t);
    setCols(isOfx(t) ? null : guessColumns(all[0] || [], all.slice(1)));
  };
  // Each payee as a person would write it ("NETFLIX.COM" is Netflix); the bank's own wording goes in the note.
  const asRead = fromBank ? (bankAcc?.transactions || []).map((t) => ({ date: t.date, amount: t.amount, payee: t.payee, memo: t.memo, id: t.id })) : !text ? [] : ofx ? fromOfx(text) : cols && cols.date >= 0 && (cols.amount >= 0 || cols.debit >= 0 || cols.credit >= 0) ? fromCsv(rows, cols) : [];
  const card = accounts.find((a) => a.id === account)?.kind === 'card';
  const signed = !ofx && !!cols && cols.amount >= 0;
  const guessFlip = signed && card && chargesPlus(asRead);
  const flipped = signed && (flip ?? guessFlip);
  const read_ = flipped ? asRead.map((t) => ({ ...t, amount: -t.amount })) : asRead;
  const cards = accounts.filter((a) => a.kind === 'card');
  const amexCards = cards.filter((a) => brandOf(a.institution, a.name) === 'americanexpress');
  const toCard = amexCards.length === 1 ? amexCards[0] : cards.length === 1 ? cards[0] : undefined;
  // Read as money in though most rows are: on a card (its box unticked), or an account that is American Express but not
  // set up as a card, they'd lower what it owes; so Read them as charges. On another account (checking), the card.
  const plusRead = signed && !flipped && chargesPlus(asRead);
  const here = accounts.find((a) => a.id === account);
  const cardHere = card || (!!here && brandOf(here.institution, here.name) === 'americanexpress');
  // The bank's wording is kept only when it says more than the clean name in other capitals. A payee renamed by hand
  // before (HOA for SUNSET PALMS EAS SUNSET PAL) comes in by that name.
  const have = ledger?.transactions || [];
  const memory = renameMemory(have, cleanPayee);
  const found = read_.map((t) => {
    const said = t.payee.replace(/\s+/g, ' ').trim();
    const payee = cleanPayee(withoutTown(t.payee, t.town)), raw = said && said.toLowerCase() !== payee.toLowerCase() ? said : undefined;
    // A rule for its name (Always do this for <payee>) first: its name and its category.
    const rule = ruleFor(plan.rules, payee);
    return { ...t, payee: rule?.payee || (raw && memory.get(payee.toLowerCase())) || payee, raw, ruled: rule?.category };
  });
  const fixes = wayOnlyFixes(found, account, have);
  const renames = renameFixes(found, account, have, fixes);
  const fixed = new Set(fixes.values()), others = have.filter((q) => !fixed.has(q.id));
  // Already in: by its bank ID, day, amount, and a payee alike; or by the bank's wording in its note, however it was renamed since.
  const fresh = found.filter((t, i) => !fixes.has(i) && !renames.has(i) && !already(t, account, others) && !(t.raw && already({ ...t, payee: t.raw }, account, others)) && !noted(t, account, others));
  const lastCat = (payee: string) => [...have].reverse().find((q) => q.payee && q.category && q.payee.toLowerCase() === payee.toLowerCase())?.category;
  // A logo picked for a payee before goes on with it.
  const lastLogo = (payee: string) => [...have].reverse().find((q) => q.payee && q.institution && q.payee.toLowerCase() === payee.toLowerCase())?.institution;
  // What each fresh row plainly pays, in the file's order, no planned day paid twice; then what was picked instead (picked, by row).
  const payments = (plan.payments || []).filter((x) => !x.card);
  const guessed: (Planned | undefined)[] = (() => {
    const taken = paidDays(have, props.dues || {});
    // A payee linked to a payment before links to it again (learnedLinks).
    const same = withLearned(paysBill, have);
    return fresh.map((t) => { const g = plannedFor(t, account, payments, props.dues || {}, checking, taken, same); if (g) taken.add(g.payment + ' ' + g.due); return g; });
  })();
  const linkOf = (i: number) => (i in picked ? picked[i] : guessed[i]?.payment || '');
  // What each fresh row is for: a category, or a move to or from another of the household's accounts (guessCategory.ts).
  const cats = props.categories || [];
  const guesses = fresh.map((t, i) => guessFor(t, account, plan, cats, t.ruled || (t.payee ? lastCat(t.payee) : undefined), payments.find((q) => q.id === linkOf(i))));
  // Rows brought in before with no category take one now: the one this row is, matched by its wording or a payee alike.
  const named = (i: number) => (renames.has(i) ? found[i].payee : undefined);
  const recat = new Map<string, string>();
  found.forEach((t, i) => {
    if (fresh.includes(t) || fixes.has(i)) return;
    const q = have.find((q) => !recat.has(q.id) && q.account === account && !q.to && !q.category && !q.splits?.length && q.date === t.date && Math.abs(q.amount - t.amount) < 0.005
      && ((t.raw && (q.note || '').includes(t.raw)) || (!!q.payee && !!t.payee && alike(q.payee, t.payee))));
    if (!q) return;
    const g = guessFor({ payee: named(i) || q.payee, amount: q.amount, kind: t.kind }, account, plan, cats, (named(i) || q.payee) ? lastCat(named(i) || q.payee!) : undefined, payments.find((x) => x.id === q.payment));
    if (g.category) recat.set(q.id, g.category);
  });
  const nameOf = (id: string) => (plan.accounts || []).find((a) => a.id === id)?.name || 'another account';
  const bring = async (e: Event) => {
    e.preventDefault();
    if (!fresh.length && !fixes.size && !renames.size && !recat.size) { setProblem(found.length ? 'All of them are in already.' : 'Nothing in this file reads as a transaction: check the columns.'); return; }
    // Each CREDIT or DEBIT row takes its payee, the bank's wording as a note, and the payee's last category and logo where it has none.
    const fix = new Map([...fixes].map(([i, id]) => [id, found[i]]));
    // A payee that was the bank's own words takes the clearer name; its category, logo, and note stay.
    const rename = new Map([...renames].map(([i, id]) => [id, found[i].payee!]));
    const kept = have.map((q) => {
      if (rename.has(q.id) || recat.has(q.id)) return { ...q, payee: rename.get(q.id) || q.payee, category: q.category || recat.get(q.id) };
      const t = fix.get(q.id);
      return t ? { ...q, payee: t.payee || q.payee, note: q.note || (t.raw ? (t.memo ? `${t.memo} (${t.raw})` : t.raw) : t.memo) || undefined, category: q.category || (t.payee && lastCat(t.payee)) || undefined, institution: q.institution || (t.payee && lastLogo(t.payee)) || undefined, bank: q.bank || t.id } : q;
    });
    const added: finance.Transaction[] = fresh.map((t, i) => {
      const g = guesses[i];
      const x: finance.Transaction = { id: '', date: t.date, account, amount: t.amount, payee: t.payee || undefined, category: g.category, institution: (t.payee && lastLogo(t.payee)) || undefined, note: t.raw ? (t.memo ? `${t.memo} (${t.raw})` : t.raw) : t.memo || undefined, bank: t.id, payment: linkOf(i) || undefined, review: true };
      // A move between the household's own accounts: out of this one to it, or out of it into this one (its leaving half kept).
      if (!g.account) return x;
      return t.amount < 0 ? { ...x, to: g.account, category: undefined, payment: undefined } : { ...x, account: g.account, to: account, amount: -t.amount, bank: undefined, toBank: t.id, category: undefined, payment: undefined };
    });
    setBusy(true);
    const ok = await props.saveLedger!({ ...(ledger || { transactions: [] }), transactions: [...kept, ...added] });
    if (ok && fromBank && bankAcc) {
      // The bank's account is matched to this one from now on, and its balance is the bank's, on the bank's day.
      const saved = await props.save({ ...plan, accounts: (plan.accounts || []).map((a) => a.id === account ? withBankBalance(a, bankAcc) : a.simplefin === bankAcc.id ? { ...a, simplefin: undefined } : a) });
      setBusy(false);
      if (!saved) return;
      const left = (bankRead?.accounts || []).filter((b) => b.id !== bankAcc.id && !done.includes(b.id));
      setDone([...done, bankAcc.id]);
      if (left.length) { pickSrc(left[0].id); return; }
      props.close();
      return;
    }
    setBusy(false);
    if (ok) props.close();
  };
  const connect = async (e: Event) => {
    e.preventDefault();
    setBusy(true); setProblem('');
    try {
      if (await props.bank!.connect(code.trim())) { setCode(''); setBankOn(true); setBusy(false); await readBank(); return; }
    } catch (err) { setProblem(errorOf(err)); }
    setBusy(false);
  };
  const turnOff = async () => {
    setBusy(true);
    try { await props.bank!.turnOff(); props.close(); } catch (err) { setProblem(errorOf(err)); setBusy(false); }
  };
  if (fromBank && bankOn === false) return (
    <form class="finform finimport" onSubmit={connect}>
      <div class="formhead"><h2 id="finSheetTitle">Connect your bank</h2></div>
      <p class="formsub muted">Through SimpleFIN Bridge, read-only. Transactions pass through SimpleFIN and MX on the way here.</p>
      <div class="formgrid">
        <Field label="Setup code" wide><input id="bankCode" value={code} onInput={input(setCode)} autocomplete="off" spellcheck={false} placeholder="From simplefin.org" /></Field>
      </div>
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions"><span class="grow" />
        <button type="button" class="small" onClick={props.close} disabled={busy}>Cancel</button>
        <button type="submit" class="primary small" disabled={busy || !code.trim()}>{busy ? 'Connecting…' : 'Connect'}</button>
      </div>
    </form>
  );
  const colPick = (label: string, k: keyof Columns) => (
    <Field label={label}><select value={cols?.[k] ?? -1} onChange={(e) => setCols({ ...cols!, [k]: Number((e.target as HTMLSelectElement).value) })}>
      <option value={-1}>None</option>
      {header.map((h, i) => <option key={i} value={i}>{h || `Column ${i + 1}`}</option>)}
    </select></Field>
  );
  return (
    <form class="finform finimport" onSubmit={bring}>
      <div class="formhead"><h2 id="finSheetTitle">{fromBank ? 'From the bank' : "Import a bank's file"}</h2></div>
      {!fromBank && <p class="formsub muted">A CSV or OFX/QFX file from your bank. Read on this device only.</p>}
      {fromBank && !bankRead && <p class="formsub muted" role="status">{busy || bankOn === null ? 'Reading…' : ''}</p>}
      {fromBank && bankRead && !bankRead.accounts.length && <p class="formsub muted">No accounts at SimpleFIN yet.</p>}
      {fromBank && !!bankRead?.problems?.length && <p class="formsub muted importnote" title={bankRead.problems.join('\n')}>{bankRead.problems.length === 1 ? 'A bank needs a look at simplefin.org' : `${bankRead.problems.length} banks need a look at simplefin.org`}</p>}
      {fromBank && bankRead && !!bankRead.accounts.length && <div class="formgrid">
        <Field label="From"><select id="bankFrom" value={src} onChange={(e) => pickSrc((e.target as HTMLSelectElement).value)}>
          {bankRead.accounts.map((b) => <option key={b.id} value={b.id}>{done.includes(b.id) ? '✓ ' : ''}{b.name}{b.bank ? ` · ${b.bank}` : ''}</option>)}
        </select></Field>
        <AccountSelect label="Into" value={account} set={(a) => { setAccount(a); setPicked({}); }} accounts={accounts} none="Pick an account" />
        {bankAcc?.balanceDate && account && <p class="muted wide importnote">Balance {money(owed(accounts.find((a) => a.id === account)?.kind || '') ? -bankAcc.balance : bankAcc.balance)} on {dayLongOf(bankAcc.balanceDate)}</p>}
      </div>}
      {!fromBank && <div class="formgrid">
        <Field label="File"><span class="importfile">
          <input ref={file} type="file" accept=".csv,.ofx,.qfx,text/csv" hidden onChange={(e) => read(e.currentTarget.files?.[0])} />
          <button type="button" class="small" onClick={() => file.current?.click()}>{name ? 'Pick another file' : 'Pick a file'}</button>
          {name && <span class="muted">{name}</span>}
        </span></Field>
        <AccountSelect label="Into the ledger of" value={account} set={(a) => { setAccount(a); setPicked({}); setFlip(null); }} accounts={accounts} />
        {cols && <>
          {colPick('Day', 'date')}
          {colPick('Amount', 'amount')}
          {cols.amount < 0 && colPick('Money out', 'debit')}
          {cols.amount < 0 && colPick('Money in', 'credit')}
          {colPick('Payee', 'payee')}
          {signed && <label class="fcheckbox wide"><input type="checkbox" checked={flipped} onClick={tick(setFlip)} /> Charges are plus amounts in this file (American Express writes them so)</label>}
          {signed && flip === null && guessFlip && <p class="formsub muted wide importnote">Most rows in this card's file are plus amounts, so they're read as charges and its minus amounts as payments to it.</p>}
        </>}
      </div>}
      {(fromBank ? !!bankAcc && !!account : !!text) && <>
        <h3 class="formsub">{found.length ? `${fresh.length} to bring in` : 'Nothing found yet'} <span class="muted">{[fixes.size ? `${fixes.size} brought in before as CREDIT or DEBIT, given their payee` : '', renames.size ? `${renames.size} brought in before, given clearer names` : '', recat.size ? `${recat.size} brought in before, given a category` : '', found.length - fresh.length - fixes.size - renames.size ? `${found.length - fresh.length - fixes.size - renames.size} already in, skipped` : ''].filter(Boolean).join(' · ')}</span></h3>
        {!ofx && found.length > 1 && found.every((t) => !t.payee || wayOnly(t.payee)) && <p class="formerr bad importnote" role="alert">No payee here is a name, only {found.find((t) => t.payee)?.payee ? `“${found.find((t) => t.payee)!.payee}”` : 'empty'}: pick the column with the names under Payee.</p>}
        {plusRead && cardHere && <p class="importnote importwarn" role="alert">Most of these rows are read as money coming in, which on {here?.name || 'this card'} lowers what it owes. A card's file writes its charges as plus amounts (American Express does).{' '}
          <button type="button" class="small" onClick={() => setFlip(true)}>Read them as charges</button></p>}
        {plusRead && !cardHere && <p class="importnote importwarn" role="alert">Most of these rows are money coming in, which is how a card's file writes its charges (American Express does).{' '}
          {toCard ? <button type="button" class="small" onClick={() => { setAccount(toCard.id); setPicked({}); setFlip(null); }}>Bring it into {toCard.name}</button> : "If it's a card's file, pick the card above."}</p>}
        {fresh.length > 0 && (() => {
          // What comes in, before Bring in: how many go out and in, and how much.
          const out = fresh.filter((t) => t.amount < 0), inn = fresh.filter((t) => t.amount > 0);
          const sum = (l: typeof fresh) => money(Math.round(l.reduce((a, t) => a + Math.abs(t.amount), 0) * 100) / 100);
          return <p class="muted importnote importsum">{out.length} out, {sum(out)} · {inn.length} in, {sum(inn)}</p>;
        })()}
        {guessed.some(Boolean) && <p class="muted importnote">Rows that match a planned payment pay it. Change any below.</p>}
        <ul class="importlist">
          {found.slice(0, 60).map((t, i) => {
            const k = fresh.indexOf(t), fixing = fixes.has(i), renaming = renames.has(i), dup = k < 0 && !fixing && !renaming;
            const g = k < 0 ? undefined : guessed[k], link = k < 0 ? '' : linkOf(k), x = payments.find((q) => q.id === link);
            return <li key={i} class={dup ? 'dup' : ''}>
              <Mark brand={payeeBrand(t.payee ? lastLogo(t.payee) : undefined, t.payee)} name={t.payee || '?'} size="sm" auto={!!t.payee} />
              <span class="grow"><strong>{t.payee || 'No payee'}</strong><small>{t.raw ? `${t.raw} · ` : ''}{dayLongOf(t.date)}{fixing ? ' · gives the CREDIT or DEBIT row its payee' : renaming ? ' · gives the one brought in before this name' : dup ? ' · already in' : guesses[k]?.account ? ` · moves ${t.amount < 0 ? 'to' : 'from'} ${nameOf(guesses[k].account!)}` : guesses[k]?.category ? ` · ${guesses[k].category}` : ''}</small>
                {g && <span class="importlink"><small>{!x ? 'Not a planned payment' : k in picked ? `Pays ${x.name}` : `Looks like ${x.name}, planned ${money(x.amount)}`}</small>
                  <select aria-label={`What ${t.payee} on ${dayLongOf(t.date)} pays`} value={link} onChange={(e) => setPicked({ ...picked, [k]: (e.target as HTMLSelectElement).value })}>
                    <option value="">Nothing planned</option>
                    {payments.map((q) => <option key={q.id} value={q.id}>{q.name}</option>)}
                  </select></span>}
              </span>
              <span class={t.amount > 0 ? 'fx-in' : ''}>{signedOf(t.amount)}</span>
            </li>;
          })}
        </ul>
        {found.length > 60 && <p class="muted">And {found.length - 60} more.</p>}
      </>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions">{fromBank && bankOn && <button type="button" id="bankOff" class="small" onClick={turnOff} disabled={busy}>Turn off</button>}<span class="grow" />
        <button type="button" class="small" onClick={props.close} disabled={busy}>{fromBank && done.length ? 'Done' : 'Cancel'}</button>
        <button type="submit" class="primary small" disabled={busy || (fromBank && !account) || (!fresh.length && !fixes.size && !renames.size && !recat.size)}>{[fresh.length ? `Bring in ${fresh.length}` : '', fixes.size + new Set([...renames.values(), ...recat.keys()]).size ? `${fresh.length ? 'fix' : 'Fix'} ${fixes.size + new Set([...renames.values(), ...recat.keys()]).size}` : ''].filter(Boolean).join(', ') || 'Bring in'}</button>
      </div>
    </form>
  );
}

/** The accounts a goal can count: those that hold money (internal/finance's goalKinds). */
const goalKinds = ['checking', 'savings', 'investment', 'retirement', 'other'];

function GoalForm(props: EditProps) {
  const { plan, id } = props;
  const g = (plan.goals || []).find((q) => q.id === id);
  const others = (plan.goals || []).filter((q) => q.id !== g?.id);
  const accounts = (plan.accounts || []).filter((a) => goalKinds.includes(a.kind));
  const taken = (acct: string) => others.reduce((t, q) => t + (q.shares || []).filter((s) => s.account === acct).reduce((u, s) => u + s.percent, 0), 0);
  const [name, setName] = useState(g?.name || '');
  const [target, setTarget] = useState(money2(g?.target));
  const [date, setDate] = useState(g?.date || '');
  const [shares, setShares] = useState<Record<string, string>>(() => Object.fromEntries((g?.shares || []).map((s) => [s.account, String(s.percent)])));
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  const toggle = (acct: string) => (on: boolean) => setShares((s) => { const next = { ...s }; if (on) next[acct] = String(Math.max(0, Math.min(100, 100 - taken(acct)))); else delete next[acct]; return next; });
  const submit = (e: Event) => {
    e.preventDefault();
    const list = Object.entries(shares).map(([account, pct]) => ({ account, percent: num(pct) }));
    const over = list.find((s) => s.percent + taken(s.account) > 100.0001);
    const wrong = !name.trim() ? 'Give it a name.' : !(num(target) > 0) ? 'Type how much it needs.'
      : list.some((s) => !(s.percent > 0) || s.percent > 100) ? 'Each share is more than nothing and at most 100%.'
      : over ? `${accounts.find((a) => a.id === over.account)?.name}: the other goals have ${taken(over.account)}% of it, so this one can have ${Math.max(0, 100 - taken(over.account))}% at most.` : '';
    setProblem(wrong);
    if (wrong) return;
    const next: finance.Goal = { id: g?.id || '', name: name.trim(), target: num(target), date: date || undefined, shares: list.length ? list : undefined };
    const goals = (plan.goals || []).slice();
    const at = goals.findIndex((q) => q.id === g?.id);
    if (at >= 0) goals[at] = next; else goals.push(next);
    keep({ ...plan, goals });
  };
  const remove = () => keep({ ...plan, goals: (plan.goals || []).filter((q) => q.id !== g?.id) });
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{g ? g.name : 'Add a goal'}</h2></div>
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(setName)} placeholder="Emergency fund" /></Field>
        <MoneyField label="How much it needs" value={target} set={setTarget} hint="10000" />
        <Field label="Wanted by (optional)"><input type="date" value={date} onInput={input(setDate)} /></Field>
      </div>
      <h3 class="formsub">What counts toward it</h3>
      {accounts.length ? <ul class="goalshares">
        {accounts.map((a) => {
          const on = a.id in shares, rest = taken(a.id);
          return (
            <li key={a.id}>
              <label class="fcheckbox"><input type="checkbox" checked={on} onClick={tick(toggle(a.id))} /> <AcctMark a={a} size="sm" /> {a.name}</label>
              {on && <span class="pctfield"><input aria-label={`Share of ${a.name}, %`} inputmode="decimal" value={shares[a.id]} onInput={(e) => setShares({ ...shares, [a.id]: (e.target as HTMLInputElement).value })} /><span aria-hidden="true">%</span></span>}
              {rest > 0 && <small class="muted">{rest}% for other goals</small>}
            </li>
          );
        })}
      </ul> : <p class="muted">No account holds money yet: add a savings account first.</p>}
      <Actions busy={busy} exists={!!g} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

/** The account a new collection starts in, when no account holds cards yet. */
const cardsAccount = (plan: finance.Plan): finance.Account => {
  const taken = new Set((plan.accounts || []).map((a) => a.id));
  let id = 'pokemon-cards';
  for (let i = 2; taken.has(id); i++) id = `pokemon-cards-${i}`;
  return { id, name: 'Pokémon cards', kind: 'collectible', balance: 0 };
};

function CardForm(props: EditProps) {
  const { plan, id } = props;
  const c = (plan.collection || []).find((x) => x.id === id);
  const holding = (plan.accounts || []).filter((a) => a.kind === 'collectible' && (plan.collection || []).some((x) => x.account === a.id));
  const [name, setName] = useState(c?.name || '');
  const [set, setSet] = useState(c?.set || '');
  const [number, setNumber] = useState(c?.number || '');
  const [grade, setGrade] = useState(c?.grade || '');
  const [count, setCount] = useState(String(c?.count || 1));
  const [paid, setPaid] = useState(money2(c?.paid));
  const [paidOn, setPaidOn] = useState(c?.paidOn || (c ? '' : todayISO()));
  const [price, setPrice] = useState(money2(c?.price));
  const [typed, setTyped] = useState(!!c?.typed);
  const [account, setAccount] = useState(c?.account || holding[0]?.id || '');
  const [picture, setPicture] = useState(c?.picture || '');
  const [shown, setShown] = useState('');
  const [reading, setReading] = useState('');
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  useEffect(() => {
    if (!picture || !props.cardPictures) { setShown(''); return; }
    let live = true;
    props.cardPictures.read(picture).then((u) => { if (live) setShown(u); }, () => {});
    return () => { live = false; };
  }, [picture]);
  // A photo picked here: made small on this device, then kept by the computer, which gives its name.
  const pickPhoto = async (e: Event) => {
    const f = (e.target as HTMLInputElement).files?.[0];
    if (!f || !props.cardPictures) return;
    setReading('Keeping the photo…');
    try { setPicture(await props.cardPictures.save(await shrinkPhoto(f))); setReading(''); } catch (err) { setReading(`The photo wasn't kept: ${(err as Error)?.message || err}`); }
  };
  const submit = (e: Event) => {
    e.preventDefault();
    const n = Math.round(num(count));
    const wrong = !name.trim() ? 'Give it a name: what is on the card.' : !(n >= 1) ? 'How many: 1 or more.' : num(paid) < 0 || num(price) < 0 ? 'A price is nothing or more.' : '';
    setProblem(wrong);
    if (wrong) return;
    const fresh = !account ? cardsAccount(plan) : null;
    const worth = num(price);
    const next: finance.Collected = {
      ...(c || { id: '' }), account: fresh?.id || account, name: name.trim(), set: set.trim() || undefined, number: number.trim() || undefined, grade: grade.trim() || undefined,
      count: n > 1 ? n : undefined, paid: num(paid) || undefined, paidOn: paidOn || undefined, price: worth || undefined, typed: typed || undefined, picture: picture || undefined,
      // A price changed here is set today.
      priceOn: worth !== (c?.price || 0) ? todayISO() : c?.priceOn || (worth ? todayISO() : undefined),
    };
    const collection = (plan.collection || []).slice();
    const at = collection.findIndex((x) => x.id === c?.id);
    if (at >= 0) collection[at] = next; else collection.push(next);
    keep({ ...plan, accounts: fresh ? [...(plan.accounts || []), fresh] : plan.accounts, collection });
  };
  const remove = () => keep({ ...plan, collection: (plan.collection || []).filter((x) => x.id !== c?.id) });
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{c ? c.name : 'Add a card'}</h2></div>
      <p class="formsub muted">{holding.length ? 'Its worth counts in your net worth, in the account it is kept in.' : 'Your cards are kept in a new account, Pokémon cards, worth what they are: it counts in your net worth.'}</p>
      <div class="formgrid">
        <Field label="Name" wide><input value={name} onInput={input(setName)} placeholder="As it says on the card" /></Field>
        <Field label="Set (optional)"><input value={set} onInput={input(setSet)} placeholder="Base Set" /></Field>
        <Field label="Number (optional)"><input value={number} onInput={input(setNumber)} placeholder="4/102" /></Field>
        <Field label="Condition or grade (optional)"><input value={grade} onInput={input(setGrade)} placeholder="Near mint, or Graded 9" /></Field>
        <Field label="How many"><input inputmode="numeric" value={count} onInput={input(setCount)} /></Field>
        <MoneyField label="Paid, each (optional)" value={paid} set={setPaid} hint="45.00" />
        <Field label="Paid on (optional)"><input type="date" value={paidOn} onInput={input(setPaidOn)} /></Field>
        <MoneyField label="Worth now, each" value={price} set={setPrice} hint="182.40" />
        {holding.length > 1 && <Field label="Kept in"><select value={account} onChange={(e) => setAccount((e.target as HTMLSelectElement).value)}>{holding.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}</select></Field>}
      </div>
      <label class="fcheckbox"><input type="checkbox" checked={typed} onClick={tick(setTyped)} /> Keep this price: never look it up (a graded card the price service doesn't list)</label>
      {props.cardPictures && <div class="fx-cardphoto">
        {shown ? <img class="fx-cardpic" src={shown} alt="" /> : <span class="fx-cardpic" aria-hidden="true"><svg viewBox="0 0 24 24"><rect x="4" y="3" width="16" height="18" rx="2" /><circle cx="12" cy="11" r="3.5" /></svg></span>}
        <label class="btn">{picture ? 'Another photo' : 'Use my own photo'}<input type="file" accept="image/*" class="sr" onChange={pickPhoto} /></label>
        {picture && <button type="button" class="small" onClick={() => setPicture('')}>No photo</button>}
        {reading && <span class="muted" role="status">{reading}</span>}
      </div>}
      <Actions busy={busy} exists={!!c} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}

function FinanceSheet({ edit }: { edit: EditProps | null }) {
  return (
    <Sheet id="finSheet" titleId="finSheetTitle">
      {edit?.what === 'payment' && <PaymentForm key={'p' + edit.n} {...edit} />}
      {edit?.what === 'account' && <AccountForm key={'a' + edit.n} {...edit} />}
      {edit?.what === 'person' && <PersonForm key={'e' + edit.n} {...edit} />}
      {edit?.what === 'balances' && <BalancesForm key={'b' + edit.n} {...edit} />}
      {edit?.what === 'transaction' && <TransactionForm key={'t' + edit.n} {...edit} />}
      {edit?.what === 'categories' && <CategoriesForm key={'c' + edit.n} {...edit} />}
      {edit?.what === 'budgets' && <BudgetsForm key={'g' + edit.n} {...edit} />}
      {(edit?.what === 'import' || edit?.what === 'bank') && <ImportForm key={'i' + edit.n} {...edit} />}
      {edit?.what === 'logos' && <LogosForm key={'l' + edit.n} {...edit} />}
      {edit?.what === 'rules' && <RulesForm key={'r' + edit.n} {...edit} />}
      {edit?.what === 'goal' && <GoalForm key={'o' + edit.n} {...edit} />}
      {edit?.what === 'card' && <CardForm key={'k' + edit.n} {...edit} />}
      {!edit && <h2 id="finSheetTitle">Finances</h2>}
    </Sheet>
  );
}

/** Draws the sheet with a form in it (closed, or for null, empty). */
export function mountFinanceSheet(el: Element, edit: EditProps | null) { render(<FinanceSheet edit={edit} />, el); }
