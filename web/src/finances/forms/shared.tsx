// What Finances' forms share: the props each is given, the fields and buttons they're made of, and saving.
import { isSum, workOut } from '../../parts/sum';
import { createContext } from 'preact';
import { useContext, useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { allBrands, brandName, brandsFor, Mark, ownLogo, searchBrands } from '../Mark';
import { currencySign, parseAmount } from '../money';

export type What = 'account' | 'person' | 'payment' | 'balances' | 'transaction' | 'categories' | 'budgets' | 'import' | 'bank' | 'connect' | 'goal' | 'logos' | 'rules' | 'applepay' | 'card' | 'score' | 'event' | 'whatif';

/** Why the open form's last save was refused, for Actions to say beside Save. */
export const Refused = createContext({ n: 0, say: '' });

export interface EditProps {
  refused?: { n: number; say: string };
  what: What;
  /** Starts a new transaction from one kept (Add again). */
  again?: (t: finance.Transaction) => void;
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
  /** What the plan took to have happened since the balances were typed in (View.Since): what one that is off is checked against. */
  since?: finance.Past[];
  /** Checking's paychecks and bills still counted today (View.Days' first): Update balances asks whether the balance has them. */
  todays?: finance.Event[];
  /** Each card paid off with each paycheck: what goes on it between paychecks, as the ledger says (View.CardSpend). */
  cardSpend?: Record<string, number>;
  /** Today (View.Today), each budget now (View.Budgets), and budgets made from what was spent (View.BudgetIdeas): Budgets' form. */
  today?: string;
  budgetsNow?: finance.BudgetNow[];
  budgetIdeas?: finance.Budget[];
  /** Keeps the plan; false when it failed (the screen says why). */
  save: (plan: finance.Plan) => Promise<boolean>;
  /** The year ahead as planned (View.Months), and a plan read forward without keeping it: Try a change. None on a phone. */
  months?: finance.MonthAhead[];
  tryPlan?: (plan: finance.Plan) => Promise<finance.View>;
  /** What is owed, each debt read to its end (Try a change's Extra on a debt). */
  loans?: finance.Payoff[];
  /** The categories a transaction is offered (the plan's, or the defaults). */
  categories?: finance.Category[];
  /** The ledger, and keeping it (a transaction's form); false when it failed. */
  ledger?: finance.Ledger | null;
  saveLedger?: (l: finance.Ledger) => Promise<boolean>;
  /** Puts these back into the ledger as it is now, as they were (with only, they are all it had): an Undo pressed once
   *  the sheet has closed. */
  putBack?: (was: finance.Transaction[], only?: boolean) => void;
  /** The homelab's apps Update balances reads from on a click (Firefly III, Ghostfolio), those running; on the computer only. */
  fromApps?: { name: string; read: () => Promise<{ name: string; balance: number; currency?: string }[]> }[];
  /** Keeps a receipt (a data URL) and gives its name; reads one back by its name; and what its photo says, read at home. */
  receipts?: { save: (dataURL: string) => Promise<string>; read: (name: string) => Promise<string>; words?: (name: string) => Promise<receiptread.Receipt> };
  /** The iPhone Shortcut that adds what Apple Pay paid: how it stands (''), a new key ('on'), or none ('off'). */
  tap?: (what: string) => Promise<tapadd.Link>;
  /** Opens a document in Paperless by its number; only where Paperless is here to open. */
  openPaperless?: (id: number) => void;
  /** Keeps a card's own photo (a data URL) and gives its name; reads one back by its name. */
  cardPictures?: { save: (dataURL: string) => Promise<string>; read: (name: string) => Promise<string> };
  /** Finds a company's real logo on its website (FinancesFetchLogo, internal/sitelogo), on the computer and the web page. */
  fetchLogo?: (site: string) => Promise<{ image: string; from: string }>;
  /** The bank through SimpleFIN Bridge (opt-in), on the computer only: whether it's connected, connecting with
   *  a setup code, reading it, and turning it off (app/financebank.go). */
  bank?: BankOps;
  /** Connecting a bank, anywhere Finances may be changed (Connect.tsx), and reading the banks now. */
  link?: LinkOps;
  sync?: (read: boolean) => Promise<banksync.Quick>;
  close: () => void;
}

/** Connecting a bank anywhere Finances may be changed: how the banks stand, Plaid's page to sign in on ('' when one signed in to before is
 *  picked up), over yet?, what they have, and a window for that page (null where a browser gives none back). */
export interface LinkOps {
  state: () => Promise<banksync.BankState>;
  signIn: (bank: string) => Promise<string>;
  signedIn: () => Promise<banksync.BankSignIn>;
  read: () => Promise<simplefin.Read>;
  open: (url: string) => Window | null;
}

/** What only the homelab's own computer does: SimpleFIN's setup code, Plaid's keys, a bank's end. */
export interface BankOps {
  connect: (code: string) => Promise<banksync.BankState>;
  turnOff: () => Promise<banksync.BankState>;
  plaidKeys: (client: string, secret: string) => Promise<banksync.BankState>;
  disconnect: (bank: string) => Promise<banksync.BankState>;
}

/** What an error says, for the form. */
export const errorOf = (e: unknown) => String((e as Error)?.message || e);

/** The day the next new payment or transaction starts on (a calendar day's Add), taken once by the form that opens. */
let firstDay = '';
export const startOn = (day: string) => { firstDay = day; };
export const takeDay = () => { const d = firstDay; firstDay = ''; return d; };

/** The account the next new transaction starts on (one added from that account's page), taken once by its form. */
let firstAccount = '';
export const startIn = (account: string) => { firstAccount = account; };
export const takeAccount = () => { const a = firstAccount; firstAccount = ''; return a; };

/** What the next new transaction starts filled in with (a recurring one, its amount to change first), taken once by its form. */
let firstDraft: finance.Transaction | undefined;
export const startWith = (t: finance.Transaction) => { firstDraft = t; };
export const takeDraft = () => { const t = firstDraft; firstDraft = undefined; return t; };

/** What an amount field holds; a sum typed in it (12.50+30) is worked out, to the cent. */
export const typedAmount = (s: string): number => (isSum(s) ? Math.round(workOut(s) * 100) / 100 : parseAmount(s));
export const num = (s: string) => { const n = typedAmount(s); return isNaN(n) ? 0 : n; };
export const text = (n?: number) => (n ? String(n) : '');
/** An amount as a box starts with it: its cents in two places when it has any ($2512.40, not 2512.4), none when it has none. */
export const cents = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(2));
export const money2 = (n?: number) => (n ? cents(n) : '');
export const input = (set: (s: string) => void) => (e: Event) => set((e.target as HTMLInputElement).value);

const everies: [string, string][] = [['month', 'Monthly'], ['2 weeks', 'Every 2 weeks'], ['week', 'Weekly'], ['twice a month', 'Twice a month'], ['2 months', 'Every 2 months'], ['3 months', 'Every 3 months'], ['4 months', 'Every 4 months'], ['6 months', 'Every 6 months'], ['year', 'Yearly'], ['2 years', 'Every 2 years'], ['once', 'Once']];
export { kindNames as categories } from '../model';
import { kindNames as categories } from '../model';
/** The name an account takes from its bank when none is typed: "Fidelity brokerage". */
export const named = (kind: string, b: string) => ({ checking: `${b} Checking`, savings: `${b} Savings`, investment: `${b} brokerage`, retirement: `${b} retirement`, loan: `${b} loan` }[kind] || b);
/** Worth what is typed in, and nothing is paid out of them or into them. */
export const held = (kind: string) => kind === 'home' || kind === 'car' || kind === 'collectible';

export function Actions({ busy, exists, remove, close, problem, touched, uses, removeAll }: { busy: boolean; exists: boolean; remove: () => void; close: () => void; problem?: string; touched: boolean; uses?: string; removeAll?: () => void }) {
  const [sure, setSure] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const refused = useContext(Refused), [seen, setSeen] = useState(refused.n);
  const no = refused.n > seen ? refused.say : '';
  const cancel = () => { if (touched && !leaving) setLeaving(true); else close(); };
  const asking = sure && !!uses && !!removeAll;
  const said = leaving && touched ? 'Nothing here is saved yet. Cancel again to drop it, or Save.'
    : asking ? `${uses} it. Delete them with it, or keep them: one out of it then comes out of checking, one into it goes nowhere, and a paycheck lands in checking.` : problem || no;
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
      <button type="submit" class="primary small" disabled={busy} onClick={() => { setLeaving(false); setSure(false); setSeen(refused.n); }}>Save</button>
    </div>
    </>
  );
}

/** A form that saves the plan it makes, and closes once it is kept; touched once anything in it changes. */
export function useSaving(props: EditProps) {
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  // Typing, a pick, or a row added or removed: what Cancel asks about.
  const watch = {
    onInput: (e: Event) => { if (!(e.target as Element).matches('.brandsearch')) setTouched(true); },
    onChange: (e: Event) => { if (!(e.target as Element).matches('.brandsearch')) setTouched(true); },
    onClickCapture: (e: MouseEvent) => { if ((e.target as Element).closest('.brandgrid button, .kindswap button, .dedrow button, button.addrow, .ownlogo button, .catlist button, .receipt button')) setTouched(true); },
  };
  const keep = async (plan: finance.Plan) => {
    setBusy(true);
    const ok = await props.save(plan);
    setBusy(false);
    if (ok) props.close();
  };
  return { busy, keep, touched, watch };
}

/** The side, in pixels, a logo is kept at: sharp at the largest it's drawn (42 points) on a phone's 3× screen. */
export const logoSide = 144;

async function shrink(f: File): Promise<string> {
  const bmp = await createImageBitmap(f);
  const n = logoSide, scale = Math.min(n / bmp.width, n / bmp.height, 1);
  const w = Math.max(1, Math.round(bmp.width * scale)), h = Math.max(1, Math.round(bmp.height * scale));
  const c = new OffscreenCanvas(n, n);
  c.getContext('2d')!.drawImage(bmp, (n - w) / 2, (n - h) / 2, w, h);
  const url = (b: Blob) => new Promise<string>((ok, bad) => { const r = new FileReader(); r.onload = () => ok(String(r.result)); r.onerror = () => bad(r.error); r.readAsDataURL(b); });
  const png = await url(await c.convertToBlob({ type: 'image/png' }));
  return png.length < 60000 ? png : url(await c.convertToBlob({ type: 'image/webp', quality: 0.85 }));
}

/** A file as a data URL. */
export const asDataURL = (b: Blob) => new Promise<string>((ok, bad) => { const r = new FileReader(); r.onload = () => ok(String(r.result)); r.onerror = () => bad(r.error); r.readAsDataURL(b); });

/** The least a website's icon may be (pixels on its longer side) to be kept: anything smaller only blurs. */
const minLogo = 48;

export async function keptLogo(src: string): Promise<string> {
  const img = new Image();
  img.src = src;
  try { await img.decode(); } catch { throw new Error('The website gave an image this can\'t read: use your own image instead.'); }
  // A site's tiny icon (a 16 px favicon) would only be blown up into a blur: refused, so your own image can go in its place.
  if (img.naturalWidth && img.naturalHeight && Math.max(img.naturalWidth, img.naturalHeight) < minLogo) throw new Error('The website\'s icon is too small to look sharp: use your own image instead.');
  const n = logoSide, w0 = img.naturalWidth || n, h0 = img.naturalHeight || n, scale = Math.min(n / w0, n / h0);
  const w = Math.max(1, Math.round(w0 * scale)), h = Math.max(1, Math.round(h0 * scale));
  const c = new OffscreenCanvas(n, n);
  c.getContext('2d')!.drawImage(img, (n - w) / 2, (n - h) / 2, w, h);
  const png = await asDataURL(await c.convertToBlob({ type: 'image/png' }));
  return png.length < 60000 ? png : asDataURL(await c.convertToBlob({ type: 'image/webp', quality: 0.85 }));
}

/** The website a logo is asked of, shown as its name (fpl.com). */
export const hostOf = (u: string) => { try { return new URL(u).hostname.replace(/^www\./, ''); } catch { return u; } };

export function OwnLogo({ value, set, what, fetchLogo, guess }: { value?: string; set: (img: string | undefined) => void; what: string; fetchLogo?: EditProps['fetchLogo']; guess?: string }) {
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

type Logos = Pick<finance.Plan, 'logos' | 'logosAsked' | 'logosTried' | 'logosPicked'>;

/** The image a form opens with: the one its logo shows (a picture the app's own drawing took the place of isn't there to remove). */
export const hadLogo = (plan: finance.Plan, key: string) => ownLogo(key, plan.logos, new Set(plan.logosPicked || []));

/** The plan's logos with ones picked by hand: the household's from then on, so the logo service's list lets go of their
 *  keys (logosAsked says whose image it is) and never asks for them again (logosTried). */
export function chosen(plan: finance.Plan, add: Record<string, string>): Logos {
  const logos = { ...(plan.logos || {}), ...add };
  return { logos: Object.keys(logos).length ? logos : undefined, ...settled(plan, Object.keys(add)), logosPicked: [...new Set([...(plan.logosPicked || []), ...Object.keys(add)])] };
}
const settled = (plan: finance.Plan, keys: string[]): Logos => ({
  logosAsked: (plan.logosAsked || []).filter((k) => !keys.includes(k)),
  logosTried: [...new Set([...(plan.logosTried || []), ...keys])],
});

/** The plan's logos once a form is saved: its image under its key, or the one it opened with gone when removed. */
export function withLogo(plan: finance.Plan, key: string, img: string | undefined, opened: string, had: string | undefined): Logos {
  if (img && img !== had) return chosen(plan, { [key]: img });
  const logos = { ...(plan.logos || {}) };
  if (img) logos[key] = img;
  else if (had) delete logos[opened];
  return { logos: Object.keys(logos).length ? logos : undefined, ...(!img && had ? { ...settled(plan, [opened]), logosPicked: (plan.logosPicked || []).filter((k) => k !== opened) } : {}) };
}

export const tick = (set: (on: boolean) => void) => (e: MouseEvent) => set((e.currentTarget as HTMLInputElement).checked);

export function Field({ label, children, wide }: { label: string; children: any; wide?: boolean }) {
  return <label class={'field' + (wide ? ' wide' : '')}>{label}{children}</label>;
}

export function MoneyField({ label, value, set, hint, sign, focus }: { label: string; value: string; set: (s: string) => void; hint?: string; sign?: string; /** The field to change first: focused, all of it selected. */ focus?: boolean }) {
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => { if (focus) { box.current?.focus(); box.current?.select(); } }, []);
  return <Field label={label}><span class="moneyfield"><span aria-hidden="true">{sign || currencySign()}</span><input ref={box} inputmode="decimal" value={value} placeholder={hint || '0.00'} onInput={input(set)} /></span></Field>;
}

export function AccountSelect({ label, value, set, accounts, none }: { label: string; value: string; set: (s: string) => void; accounts: finance.Account[]; none?: string }) {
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
export function ScheduleFields({ every, setEvery, start, setStart, day2, setDay2, startLabel, people, person, setPerson, until, setUntil }: { every: string; setEvery: (s: string) => void; start: string; setStart: (s: string) => void; day2: string; setDay2: (s: string) => void; startLabel: string; people?: finance.Earner[]; person?: string; setPerson?: (s: string) => void; until?: string; setUntil?: (s: string) => void }) {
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

export function BrandPick({ kind, value, set, payment }: { kind: string; value: string; set: (k: string) => void; payment?: boolean }) {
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
  const shown = kind === 'car' && !payment ? searchBrands(q, all).filter((k) => all.includes(k)) : searchBrands(q, all);
  const broker = kind === 'investment' || kind === 'retirement';
  const label = payment || kind === 'home' ? 'Logo' : kind === 'car' ? 'Make' : broker ? 'Broker' : kind === 'card' ? 'Bank or store' : 'Bank';
  const none = payment || kind === 'home' ? 'None' : kind === 'car' ? 'Another make' : broker ? 'Another broker' : kind === 'card' ? 'Another card' : 'Another bank';
  const what = payment ? 'logos' : kind === 'car' ? 'makes' : kind === 'card' ? 'banks and stores' : 'banks and brokers';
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
  // A logo is drawn as its tile nears the view: 640 at once held the form back for seconds.
  const [near, setNear] = useState<ReadonlySet<string>>(new Set());
  const names = list.join(' ');
  useLayoutEffect(() => {
    const g = grid.current;
    if (!g) return undefined;
    const io = new IntersectionObserver((es) => {
      const come = es.filter((e) => e.isIntersecting).map((e) => (e.target as HTMLElement).dataset.brand!);
      if (come.length) setNear((had) => (come.every((k) => had.has(k)) ? had : new Set([...had, ...come])));
    }, { root: g, rootMargin: '200px 0px' });
    g.querySelectorAll('button[data-brand]').forEach((b) => io.observe(b));
    return () => io.disconnect();
  }, [names]);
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
          <button key={k} data-brand={k} type="button" role="radio" aria-checked={value === k} tabIndex={stop === k ? 0 : -1} class={value === k ? 'on' : ''} onClick={() => set(k)}>{near.has(k) ? <Mark brand={k} name={brandName(k)} size="sm" /> : <span class="fmark sm" aria-hidden="true" />}<span>{brandName(k)}</span></button>
        ))}
        <button type="button" role="radio" aria-checked={!value} tabIndex={stop === '' ? 0 : -1} class={!value ? 'on' : ''} onClick={() => set('')}><Mark kind={kind} name={none} size="sm" /><span>{none}</span></button>
      </div>
      {!shown.length && <p class="muted brandnone">None by that name: pick {none}, and type its name below.</p>}
    </div>
  );
}
