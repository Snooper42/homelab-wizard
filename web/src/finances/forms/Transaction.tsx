import { addedAt } from '../recurring';
import { useEffect, useRef, useState } from 'preact/hooks';
import { Suggest, matching } from './Suggest';
import { Segmented } from '../../parts/Segmented';
import { Mark, ownKey, payeeBrand } from '../Mark';
import { allPayments, currencySign, dayShort, isoDay, money, signOf, todayISO } from '../money';
import { taxTags } from '../reportData';
import { betterCard, percentText } from '../rewards';
import { siteFor } from '../sites';
import { categoryFor, paysBill, usualAccount, usualCategories, knownPlaces, usualPlaces } from '../guessCategory';
import { CategoryPick } from '../CategoryPick';
import { categoryHue } from '../hues';
import { hue } from '../ui/Legend';
import { paidDays, plannedFor, allRules, ruleFor, withRules, withLearned, startOf } from '../importData';
import { type Part, partsOf, receiptOf, shopOf } from '../receiptRead';
import { ReceiptView, TxMark } from '../Transactions';
import { AccountSelect, Actions, BrandPick, type EditProps, Field, MoneyField, OwnLogo, categories, cents, held, input, money2, named, num, takeAccount, takeDay, takeDraft, tick, useSaving, withLogo, hadLogo } from './shared';

/** A Paperless document's number, from its link (…/documents/123/details) or typed as it is; 0 for neither. */
export const documentOf = (s: string) => +(s.trim().match(/^#?(\d{1,9})$/) || s.match(/\/documents\/(\d{1,9})(?:\/|$)/) || [])[1]! || 0;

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
        <button type="button" class="small" title={name ? undefined : 'Add a receipt'} disabled={busy} onClick={() => file.current?.click()}>{busy ? 'Keeping the receipt…' : name ? 'Use another receipt' : 'Receipt'}</button>
        {name && <button type="button" class="small" disabled={busy} onClick={() => { set(undefined); setProblem(''); }}>Remove the receipt</button>}
      </div>
      {problem && <span class="formerr bad" role="alert">{problem}</span>}
    </div>
  );
}

/** +$487.60, −$12.00. */

/** A new one from its receipt: a photo taken or picked, kept, and read at home. */
function ScanReceipt({ save, kept, problem }: { save: (dataURL: string) => Promise<string>; kept: (name: string) => void; problem: (s: string) => void }) {
  const file = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const pick = async (f?: File) => {
    if (!f) return;
    setBusy(true);
    problem('');
    try { kept(await save(await receiptOf(f))); } catch (e) { problem(String((e as Error)?.message || e)); }
    setBusy(false);
  };
  return <><input ref={file} type="file" accept="image/*,application/pdf" hidden aria-label="A receipt to read" onChange={(e) => { pick(e.currentTarget.files?.[0]); e.currentTarget.value = ''; }} />
    <button type="button" class="small" disabled={busy} title="A photo fills in the place, the amount and the day" onClick={() => file.current?.click()}>{busy ? 'Keeping it…' : 'Scan a receipt'}</button></>;
}

/** An account on the quick line, picked in place: its name, and the phone's own list on a tap. */
function QuickAccount({ label, value, set, accounts, none }: { label: string; value: string; set: (s: string) => void; accounts: finance.Account[]; none?: string }) {
  return <label class="fx-quickpick" title={label}><span class="fx-quickname">{accounts.find((a) => a.id === value)?.name || none}</span><span class="fx-quickcaret" aria-hidden="true">▾</span>
    <select aria-label={label} value={value} onChange={(e) => set(e.currentTarget.value)}>
      {none !== undefined && <option value="">{none}</option>}
      {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
    </select></label>;
}

export function TransactionForm(props: EditProps) {
  const { plan, checking, ledger } = props;
  const t = (ledger?.transactions || []).find((q) => q.id === props.id);
  // A new one filled in from a planned payment: only what differed is left to type.
  const [draft] = useState(() => (t ? undefined : takeDraft()));
  const from = t || draft;
  const accounts = (plan.accounts || []).filter((a) => !held(a.kind));
  const payments = allPayments(plan);
  const [way, setWay] = useState(from?.to ? 'move' : from && from.amount > 0 ? 'in' : 'out');
  const [payee, setPayee] = useState(from?.payee || '');
  const [amount, setAmount] = useState(from ? cents(Math.abs(from.amount)) : '');
  const [givenDay] = useState(() => from?.date || takeDay());
  const [date, setDateTo] = useState(givenDay || todayISO());
  const dayPicked = useRef(!!givenDay);
  const setDate = (d: string) => { dayPicked.current = true; setDateTo(d); };
  const [asked] = useState(takeAccount);
  const [account, setAccount] = useState(from?.account || asked || usualAccount(ledger, accounts) || checking || accounts[0]?.id || '');
  // Quick add: a new one asks only who and how much, with what
  // it guessed on one line and the rest a click away (More details). Editing one shows it all.
  const [more, setMore] = useState(!!t);
  const acctPicked = useRef(!!from);
  const [to, setTo] = useState(from?.to || '');
  const [catPicked, setCategory] = useState(from?.category || '');
  const [payment, setPayment] = useState(from?.payment || '');
  // Picked by hand (None too); until then, the planned payment it plainly pays, as it is typed.
  const [paymentPicked, setPaymentPicked] = useState(!!from?.payment || !!t?.notPlanned);
  const [note, setNote] = useState(t?.note || '');
  // Parts across categories, as typed (amounts without a sign: the whole's way), and tags, comma between.
  const [parts, setParts] = useState((t?.splits || []).map((sp) => ({ category: sp.category, amount: money2(Math.abs(sp.amount)), note: sp.note || '' })));
  const [tagText, setTagText] = useState((t?.tags || []).join(', '));
  const tagList = tagText.split(',').map((x) => x.trim().toLowerCase()).filter((x, i, all) => x && all.indexOf(x) === i);
  const [receipt, setReceipt] = useState(t?.receipt);
  // What the receipt's photo said: being read, what it splits into, or that it said nothing.
  const [scan, setScan] = useState<{ busy?: boolean; parts?: Part[]; note?: string; problem?: string }>({});
  const [doc, setDoc] = useState(t?.paperless ? String(t.paperless) : '');
  const docNo = documentOf(doc);
  // What few need, each a button until it is asked for or already has something in it.
  const hasPaperless = !!props.receipts && !!(props.openPaperless || t?.paperless);
  const [papers, setPapers] = useState(!!t?.paperless);
  // Money waited for: how much of it is coming back, and by when.
  const [back, setBack] = useState(t?.back ? money2(t.back) : '');
  const [backBy, setBackBy] = useState(t?.backBy || '');
  const [backing, setBacking] = useState(!!t?.back);
  const [taxing, setTaxing] = useState(taxTags.some(([tag]) => t?.tags?.includes(tag)));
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
  // A new one files itself (categoryFor, below) until a category is picked here; one opened to change keeps what it has.
  const catTyped = useRef(!!t || !!draft?.category);
  const pickCategory = (c: string) => { catTyped.current = true; setCategory(c); };
  // Its logo: picked by hand ("none" for none), else the one its payee had last, else found in its name.
  const logoFor = (who: string) => [...(ledger?.transactions || [])].reverse().find((q) => q.institution && q.payee && q.payee.toLowerCase() === who.trim().toLowerCase())?.institution;
  const [logo, setLogo] = useState(from?.institution || '');
  const logoPicked = useRef(!!t?.institution);
  const [picking, setPicking] = useState(false);
  // The payee's own image (a file, or its real logo from its website): kept in the plan, under its brand or its name.
  const imgKey = () => ownKey(logo && logo !== 'none' ? logo : payeeBrand(undefined, payee.trim()), payee.trim());
  const openedKey = useRef(ownKey(t?.institution && t.institution !== 'none' ? t.institution : payeeBrand(undefined, t?.payee), t?.payee || ''));
  const hadImg = hadLogo(plan, openedKey.current);
  const [img, setImg] = useState(hadImg);
  // The account its payee was paid from last time, until one is picked: Costco on the card, the rent from checking.
  const acctFor = (who: string) => [...(ledger?.transactions || [])].reverse().find((q) => !q.to && q.payee && q.payee.toLowerCase() === who.trim().toLowerCase() && accounts.some((a) => a.id === q.account))?.account;
  const typePayee = (who: string) => {
    setPayee(who);
    if (!logoPicked.current) setLogo(logoFor(who) || '');
    if (!acctPicked.current) setAccount(acctFor(who) || (way === 'out' && usualAccount(ledger, accounts)) || checking || accounts[0]?.id || '');
  };
  // A payee renamed (Sunset Palms Eas Sunset Pal to HOA): every other transaction by the old name takes the new one too, unless unticked,
  // and an import of the same bank wording later comes in by it (importData's renameMemory).
  const oldPayee = (t?.payee || '').trim();
  const byOld = (q: finance.Transaction) => !q.to && q.id !== t?.id && !!q.payee && q.payee.trim().toLowerCase() === oldPayee.toLowerCase();
  const renamesToo = oldPayee && payee.trim() && payee.trim().toLowerCase() !== oldPayee.toLowerCase() ? (ledger?.transactions || []).filter(byOld).length : 0;
  const [renameAll, setRenameAll] = useState(true);
  // Do this every time, for its name as it came in: a rule (Plan.Rules) its next imports follow, and its other transactions
  // take the name, and the category where they had none. Offered once it is renamed or given a category.
  const [always, setAlways] = useState(false);
  const canAlways = !!t && !!oldPayee && way !== 'move' && !parts.length && (payee.trim().toLowerCase() !== oldPayee.toLowerCase() || !!catPicked.trim());
  // For that name only, or every name starting with some words: starting with the new name when it starts the old one
  // (Pine Pest Control 80 renamed Pine Pest Control), until picked.
  // The bank's words for the new name (Macy's: "Macys" of "Macys Springfield Mall 12"), or nothing.
  const shopStart = startOf(payee, oldPayee);
  const [scope, setScope] = useState<'' | 'only' | 'start'>('');
  const [start, setStart] = useState<string | null>(null);
  const scopeNow = scope || (shopStart ? 'start' : 'only');
  const startNow = start ?? (shopStart || oldPayee);
  // Only for some amounts (Costco's gas, not its groceries): this one's, until typed.
  const [sized, setSized] = useState(false);
  const [least, setLeast] = useState(t ? cents(Math.abs(t.amount)) : '');
  const [most, setMost] = useState(t ? cents(Math.abs(t.amount)) : '');
  const ruleNow: finance.Rule = { match: scopeNow === 'start' ? startNow.trim() : oldPayee, prefix: scopeNow === 'start' || undefined, ...(sized ? { min: num(least) || undefined, max: num(most) || undefined } : {}) };
  const kind = (r: finance.Rule) => JSON.stringify([r.match.trim().toLowerCase(), !!r.prefix, r.min || 0, r.max || 0, r.account || '']);
  // The ones already in that it is for, changed too unless unticked: the name, and the category, whatever it was.
  const [applyIn, setApplyIn] = useState(true);
  const ruled = (q: finance.Transaction) => !q.to && q.id !== t?.id && !!q.payee && (ruleFor([...(plan.narrowRules || []).filter((r) => kind(r) !== kind(ruleNow)), ruleNow], q) === ruleNow);
  const inCount = always && canAlways ? (ledger?.transactions || []).filter(ruled).length : 0;
  // What it looks like it pays: payee, amount, day and account as typed, a day the ledger has not paid already.
  const others = (ledger?.transactions || []).filter((q) => q.id !== t?.id);
  const guess = !paymentPicked && way !== 'move' && num(amount) > 0
    ? plannedFor({ date, amount: way === 'in' ? num(amount) : -num(amount), payee: payee.trim() }, account, payments.filter((x) => !x.card), props.dues || {}, checking, paidDays(others, props.dues || {}), withLearned(paysBill, others)) : undefined;
  const linked = paymentPicked ? payment : guess?.payment || '';
  const guessed = guess && payments.find((x) => x.id === guess.payment);
  // What it is filed as, worked out as the payee, the amount, the way and the account are typed.
  const pays = payments.find((x) => x.id === linked);
  const auto = catTyped.current || way === 'move' || !(payee.trim() || pays) ? ''
    : categoryFor({ payee, amount: (way === 'in' ? 1 : -1) * (num(amount) || 1), account }, plan, props.categories || [], ledger, pays) || (pays && categories.find(([k]) => k === pays.kind)?.[1]) || '';
  const category = catTyped.current ? catPicked : auto;
  // Another card that gives more here, offered while it is new.
  const better = !t && way === 'out' ? betterCard(category.trim(), account, accounts, props.categories || []) : undefined;
  // A place it can't tell: the ones used most, one tap away, once its name is typed.
  const [named1, setNamed1] = useState(false);
  const quick = !more && named1 && !category && way !== 'move' && payee.trim() ? usualCategories(ledger, props.categories || [], way === 'in') : [];
  // Before anything is typed, the places typed most: one tap, and the amount is all that's left.
  const places = !more && !from && way === 'out' && !payee.trim() ? usualPlaces(ledger) : [];
  // As one is typed, the few typed before that it could be, those gone to most first. They go a moment after the field
  // is left: gone at once, what was pressed next would move from under the finger.
  const [typing, setTyping] = useState(false);
  const leave = useRef(0);
  // Back in the field before then, it stays: the last leaving is called off.
  const stay = () => window.clearTimeout(leave.current);
  useEffect(() => stay, []);
  const alike = typing ? matching(payee, knownPlaces(ledger), 4) : [];
  const amountBox = useRef<HTMLDivElement>(null);
  const goTo = (who: string) => { typePayee(who); amountBox.current?.querySelector<HTMLInputElement>('.moneyfield input')?.focus(); };
  // Money in lands in checking, not on the card things are bought with, until an account is picked.
  const turn = (w: string) => { setWay(w); if (!acctPicked.current) setAccount(acctFor(payee) || (w === 'out' && usualAccount(ledger, accounts)) || checking || accounts[0]?.id || ''); };
  const pickAccount = (a: string) => { acctPicked.current = true; setAccount(a); };
  const choose = (id: string) => {
    setPaymentPicked(true);
    setPayment(id);
    const x = payments.find((q) => q.id === id);
    if (!x) return;
    if (!payee.trim()) setPayee(x.name);
    if (!amount.trim() && x.amount) setAmount(cents(x.amount));
    if (catTyped.current && !category.trim()) setCategory(categories.find(([k]) => k === x.kind)?.[1] || '');
    if (x.card && way !== 'move') setWay('out');
  };
  // A receipt's photo fills in only what is still empty: what was typed is never written over, even while it was being read.
  const now = useRef({ payee, amount, category: '', receipt });
  now.current = { payee, amount, category: category.trim(), receipt };
  const readIt = async (name: string) => {
    setReceipt(name);
    if (!props.receipts?.words || name.endsWith('.pdf')) { setScan({}); return; }
    setScan({ busy: true });
    const r = await props.receipts.words(name).catch(() => undefined);
    if (now.current.receipt !== name) return;
    const shop = shopOf(r?.top || []), total = r?.total || 0;
    if (!r?.read || (!shop && !total)) { setScan({ note: 'Couldn’t read it. The receipt is kept.' }); return; }
    if (shop && !now.current.payee.trim()) typePayee(shop);
    if (total && !now.current.amount.trim()) setAmount(cents(total));
    if (r.day && !dayPicked.current) setDateTo(r.day);
    const whole = num(now.current.amount) || total;
    const as = now.current.category || categoryFor({ payee: now.current.payee.trim() || shop, amount: -(whole || 1), account }, plan, props.categories || [], ledger);
    setScan({ parts: whole ? partsOf(r, whole, as, props.categories || []) : [], note: total ? 'Read from the receipt' : 'No total found: type it.' });
  };
  // Offered while it still fits: the amount changed since, its parts no longer add up to it.
  const offered = way === 'out' && !parts.length && scan.parts?.length && Math.abs(scan.parts.reduce((n, p) => n + p.amount, 0) - num(amount)) < 0.005 ? scan.parts : undefined;
  // Balances typed in today already: whether this was in them is asked, as no one else knows.
  const typedToday = (id: string) => { const a = accounts.find((q) => q.id === id); return !!a && (a.updated || plan.updated) === todayISO(); };
  const asksHad = date === todayISO() && (typedToday(account) || way === 'move' && typedToday(to));
  const [had, setHad] = useState(!!t && !t.at);
  const keepLedger = async (list: finance.Transaction[], rules?: finance.Rule[]) => {
    setSaving(true);
    // An image picked or got for the payee, and a rule, go into the plan first; the transaction is kept only once it is.
    let next = rules ? withRules(plan, rules) : plan;
    if (img !== hadImg && way !== 'move' && payee.trim()) next = { ...next, ...withLogo(next, imgKey(), img, openedKey.current, hadImg) };
    if (next !== plan && !(await props.save(next))) { setSaving(false); return; }
    const ok = await props.saveLedger!({ ...(ledger || { transactions: [] }), transactions: list });
    setSaving(false);
    if (ok) props.close();
  };
  const submit = (e: Event) => {
    e.preventDefault();
    const n = num(amount);
    const used = way === 'move' ? [] : parts.filter((sp) => sp.category.trim() || num(sp.amount));
    const wrong = !(n > 0) ? 'Type how much it was.' : doc.trim() && !docNo ? 'Paste the document’s link from Paperless, or its number.' : way === 'move' && !to ? 'Pick the account it went into.' : way === 'move' && to === account ? 'It went into another account: pick that one.' : way !== 'move' && !payee.trim() ? 'Who was paid, or who paid?' : !date ? 'Pick the day.' : way === 'out' && backing && num(back) > n + 0.004 ? 'More is coming back than it cost.'
      : used.some((sp) => !sp.category.trim()) ? 'Give each part a category.' : used.length && Math.abs(used.reduce((sum, sp) => sum + num(sp.amount), 0) - n) >= 0.005 ? `The parts come to ${money(used.reduce((sum, sp) => sum + num(sp.amount), 0))}, not ${money(n)}.` : '';
    setProblem(wrong);
    if (wrong) return;
    const next: finance.Transaction = { ...(t || {}), review: undefined, id: t?.id || '', date, account, amount: way === 'in' ? n : -n, payee: payee.trim() || undefined, category: category.trim() || undefined,
      note: note.trim() || undefined, payment: linked || undefined, notPlanned: paymentPicked && !payment && (!!t?.notPlanned || !!plannedFor({ date, amount: way === 'in' ? n : -n, payee: payee.trim() }, account, payments.filter((x) => !x.card), props.dues || {}, checking, paidDays(others, props.dues || {}), withLearned(paysBill, others))) || undefined, to: way === 'move' ? to : undefined, institution: way === 'move' ? undefined : logo || undefined,
      splits: used.length > 1 ? used.map((sp) => ({ category: sp.category.trim(), amount: way === 'in' ? num(sp.amount) : -num(sp.amount), note: sp.note.trim() || undefined })) : undefined,
      tags: tagList, receipt, paperless: docNo || undefined, back: (way === 'out' && backing && num(back)) || undefined, backBy: (way === 'out' && backing && num(back) > 0 && backBy) || undefined };
    // Whose paycheck it is, from Recurring.
    next.pay = way === 'in' && !next.payment ? from?.pay : undefined;
    // Added after today's balances were typed: on top of them, unless they have it.
    if (!t) next.at = had ? undefined : addedAt(next, { today: todayISO(), since: props.since });
    else if (asksHad) next.at = had ? undefined : t.at || new Date().toISOString();
    // One part alone is the whole: its category is the transaction's. Split, the categories are the parts'.
    if (used.length === 1) next.category = used[0].category.trim();
    if (used.length > 1) next.category = undefined;
    if (!next.tags!.length) next.tags = undefined;
    // A logo picked by hand is its payee's: every transaction to it takes it, past and to come.
    const same = (q: finance.Transaction) => !q.to && !!q.payee && q.payee.toLowerCase() === (next.payee || '').toLowerCase();
    if (always && canAlways && !ruleNow.match) { setProblem('Type the words the names start with.'); return; }
    const rule: finance.Rule | undefined = always && canAlways ? { ...ruleNow, payee: next.payee && next.payee.toLowerCase() !== oldPayee.toLowerCase() ? next.payee : undefined, category: next.category || undefined } : undefined;
    if (rule && rule.max && rule.max < (rule.min || 0)) { setProblem('The first amount is over the second.'); return; }
    if (rule && !rule.prefix) delete rule.prefix;
    const list = (ledger?.transactions || [])
      .map((q) => (rule && applyIn && ruled(q) ? { ...q, payee: rule.payee || q.payee, category: q.splits?.length ? q.category : rule.category || q.category } : q))
      .map((q) => (!(rule && applyIn) && renameAll && renamesToo && next.payee && byOld(q) ? { ...q, payee: next.payee } : q))
      .map((q) => (logoPicked.current && next.payee && same(q) ? { ...q, institution: next.institution } : q));
    const at = list.findIndex((q) => q.id === t?.id);
    if (at >= 0) list[at] = next; else list.push(next);
    keepLedger(list, rule ? [...allRules(plan).filter((r) => kind(r) !== kind(rule)), rule] : undefined);
  };
  const remove = () => keepLedger((ledger?.transactions || []).filter((q) => q.id !== t?.id));
  return (
    <form class="finform txform" onSubmit={submit} {...watch}>
      <div class="formhead">{img && way !== 'move' ? <Mark brand={logo && logo !== 'none' ? logo : payeeBrand(undefined, payee)} name={payee || '?'} img={img} size="lg" /> : <TxMark t={{ id: '', date, account, amount: 0, payee, institution: logo || undefined, category, to: way === 'move' ? to || 'x' : undefined }} categories={props.categories} size="lg" />}<h2 id="finSheetTitle">{t ? (t.payee || 'Transfer') : 'Add a transaction'}</h2></div>
      <div class="kindswap"><Segmented label="What it was" value={way} pick={turn} options={[['out', 'Money out'], ['in', 'Money in'], ['move', 'Transfer']]} /></div>
      <div class="formgrid" ref={amountBox}>
        <Field label={way === 'in' ? 'From' : way === 'move' ? 'What for (optional)' : 'Paid to'}><input value={payee} onInput={input((s) => { stay(); setTyping(true); typePayee(s); })} onFocus={stay} onBlur={() => { stay(); leave.current = window.setTimeout(() => { setNamed1(true); setTyping(false); }, 200); }} autoFocus={!from} autocomplete="off" aria-label={way === 'in' ? 'From' : way === 'move' ? 'What for' : 'Paid to'} placeholder={way === 'in' ? 'Alex\'s paycheck' : way === 'move' ? 'Emergency fund' : 'Costco'} /></Field>
        <MoneyField label="Amount" value={amount} set={setAmount} focus={!!draft} sign={(() => { const c = accounts.find((q) => q.id === account)?.currency; return c ? signOf(c) : undefined; })()} />
        {!more && <p class="wide fx-quickline">
          {way !== 'move' && !!(payee.trim() || category.trim()) && <CategoryPick category={category.trim()} options={named.filter((n) => !!props.categories?.find((c) => c.name === n)?.income === (way === 'in'))} categories={props.categories} label="Category" pick={pickCategory} />}
          <QuickAccount label={way === 'in' ? 'Into' : way === 'move' ? 'Out of' : 'Paid from'} value={account} set={pickAccount} accounts={accounts} />
          {way === 'move' && <><span class="muted" aria-hidden="true">→</span><QuickAccount label="Into" value={to} set={setTo} accounts={accounts.filter((a) => a.id !== account)} none="Into…" /></>}
          <label class="fx-quickpick" title="Change the day">{date === todayISO() ? 'Today' : dayShort(date)}<span class="fx-quickcaret" aria-hidden="true">▾</span>
            <input type="date" aria-label="Day" value={date} onInput={(e) => { const d = e.currentTarget.value; if (d) setDate(d); }} onClick={(e) => { try { e.currentTarget.showPicker(); } catch { /* The browser opens its own. */ } }} /></label>
          {guessed && <span class="muted"> · pays {guessed.name}</span>}
          <span class="fx-quickacts">{props.receipts && way === 'out' && !receipt && <ScanReceipt save={props.receipts.save} kept={readIt} problem={(problem) => setScan({ problem })} />}
          <button type="button" class="small" aria-expanded="false" onClick={() => setMore(true)}>More details</button></span>
        </p>}
        {!!(scan.busy || scan.problem || offered || (scan.note && !more)) && <p class="wide fx-scan" role="status">
          {scan.problem ? <span class="formerr bad">{scan.problem}</span> : <span class="muted">{scan.busy ? 'Reading the receipt…' : scan.note}</span>}
          {offered && <button type="button" class="small" onClick={() => { setParts(offered.map((p) => ({ category: p.category, amount: money2(p.amount), note: p.note }))); setMore(true); }}>Split: {offered.map((p) => `${p.category} ${money(p.amount)}`).join(' · ')}</button>}
        </p>}
        {better && <p class="wide fx-better"><button type="button" class="small" title={`Pay with ${better.card.name}`} onClick={() => pickAccount(better.card.id)}>{better.card.name} gives {percentText(better.percent)} back</button></p>}
        {!!alike.length && <div class="wide fx-quickcats fx-quickplaces" role="group" aria-label="Typed before">
          {alike.map((p) => <button key={p} type="button" class="fx-quickplace" onMouseDown={(e) => e.preventDefault()} onClick={() => { setTyping(false); goTo(p); }}><Mark brand={logoFor(p) || payeeBrand(undefined, p)} name={p} size="sm" /><span>{p}</span></button>)}
        </div>}
        {!!places.length && <div class="wide fx-quickcats fx-quickplaces" role="group" aria-label="Places you go">
          {places.map((p) => <button key={p} type="button" class="fx-quickplace" onClick={() => goTo(p)}><Mark brand={logoFor(p) || payeeBrand(undefined, p)} name={p} size="sm" /><span>{p}</span></button>)}
        </div>}
        {!!quick.length && !alike.length && <div class="wide fx-quickcats" role="group" aria-label="File it as">
          {quick.map((c) => <button key={c} type="button" class={'fx-cattag fx-cattagbtn ' + hue(categoryHue(c, props.categories))} onClick={() => pickCategory(c)}><span class="fx-cattagdot" aria-hidden="true" />{c}</button>)}
        </div>}
        {more && <>
        <Field label="Day"><input type="date" value={date} onInput={input(setDate)} required /></Field>
        <AccountSelect label={way === 'in' ? 'Into' : way === 'move' ? 'Out of' : 'Out of, or charged to'} value={account} set={(a) => { acctPicked.current = true; setAccount(a); }} accounts={accounts} />
        {way === 'move' && <AccountSelect label="Into" value={to} set={setTo} accounts={accounts.filter((a) => a.id !== account)} none="Pick one" />}
        {way !== 'move' && !parts.length && <Field label="Category"><Suggest value={category} set={pickCategory} known={categoryList} placeholder="Groceries" /></Field>}
        <Field label="Pays a planned payment"><select value={linked} onChange={input(choose)}>
          <option value="">None</option>
          {payments.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
        </select>{guessed && <small class="muted fx-looks">Looks like {guessed.name}, planned {money(guessed.amount)}</small>}</Field>
        <Field label="Note"><input value={note} onInput={input(setNote)} /></Field>
        <Field label="Tags"><input value={tagText} onInput={input(setTagText)} placeholder="vacation, tax" /></Field>
        </>}
      </div>
      {canAlways && <label class="fcheckbox always" title={`For “${oldPayee}”, now and in every import`}><input type="checkbox" checked={always} onClick={tick(setAlways)} /> Do this every time</label>}
      {canAlways && always && <div class="ruleopts">
        <div class="rulerow2"><span class="muted">Names</span>
          <Segmented label="Names it is for" value={scopeNow} pick={(v) => setScope(v as 'only' | 'start')} options={[['start', 'Starting with'], ['only', 'Only this one']]} /></div>
        <div class="rulerow2">{scopeNow === 'start'
          ? <input aria-label="Names starting with" value={startNow} autocomplete="off" onInput={input(setStart)} />
          : <span class="ruleonly">{oldPayee}</span>}</div>
        <div class="rulerow2"><span class="muted">Amounts</span>
          <Segmented label="Amounts it is for" value={sized ? 'some' : 'any'} pick={(v) => setSized(v === 'some')} options={[['any', 'Any'], ['some', 'A range']]} /></div>
        {sized && <div class="rulerow2"><span class="rulerange">
          <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label="The least it is for" inputmode="decimal" value={least} onInput={input(setLeast)} /></span>
          <span class="muted">to</span>
          <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label="The most it is for" inputmode="decimal" value={most} onInput={input(setMost)} /></span></span></div>}
        {inCount > 0 && <label class="fcheckbox"><input type="checkbox" checked={applyIn} onClick={tick(setApplyIn)} /> Also change the {inCount === 1 ? 'one' : inCount} already in</label>}
      </div>}
      {renamesToo > 0 && !(always && canAlways) && <label class="fcheckbox renameall"><input type="checkbox" checked={renameAll} onClick={tick(setRenameAll)} /> Rename {renamesToo === 1 ? 'the other transaction' : `the ${renamesToo} other transactions`} from “{oldPayee}” too, and ones imported later</label>}
      {more && <div class="fx-extras" role="group" aria-label="More for this one">
        {/* What it is and where from, today; not its day's own things (a split, a receipt, a note), nor what is typed here unsaved. */}
        {t && props.again && !touched && <button type="button" class="small" title="A new one like it, today" onClick={() => props.again!({ id: '', date: todayISO(), account: t.account, amount: t.amount, payee: t.payee, category: t.category, to: t.to, institution: t.institution })}>Add again</button>}
        {way !== 'move' && !parts.length && <button type="button" class="small" onClick={split}>Split it</button>}
        {props.receipts && !receipt && <Receipt name={receipt} set={(n) => { if (n) readIt(n); else { setReceipt(undefined); setScan({}); } }} receipts={props.receipts} />}
        {hasPaperless && !papers && <button type="button" class="small" title="Link its document in Paperless" onClick={() => setPapers(true)}>Paperless</button>}
        {way === 'out' && !backing && <button type="button" class="small" title="You're waiting to have money back: a return, a refund" onClick={() => { setBacking(true); setBack(back || amount); setBackBy(backBy || isoDay(new Date(Date.now() + 14 * 864e5))); }}>Money back</button>}
        {way !== 'move' && !taxing && <button type="button" class="small" title="Tag it for taxes: Reports adds the year up" onClick={() => setTaxing(true)}>Taxes</button>}
        {way !== 'move' && <button type="button" class="small" aria-expanded={picking} onClick={() => setPicking(!picking)}>{picking ? 'Done with the logo' : 'Change logo'}</button>}
      </div>}
      {more && way === 'out' && backing && <>
        <h3 class="formsub">Money back <button type="button" class="small" onClick={() => { setBacking(false); setBack(''); setBackBy(''); }}>Not waiting</button></h3>
        <div class="formgrid">
          <MoneyField label="Coming back" value={back} set={setBack} />
          <Field label="By"><input type="date" value={backBy} onInput={input(setBackBy)} /></Field>
        </div>
      </>}
      {more && way !== 'move' && taxing && <p class="fx-taxtags" role="group" aria-label="For taxes">{taxTags.map(([tag, name]) => <button key={tag} type="button" class="small" aria-pressed={tagList.includes(tag)} title={`Tag it ${tag}: Reports adds the year up`} onClick={() => setTagText((tagList.includes(tag) ? tagList.filter((x) => x !== tag) : [...tagList, tag]).join(', '))}>{name}</button>)}</p>}
      {more && way !== 'move' && (picking || (logoPicked.current && !!payee.trim())) && <div class="txlogo">
        {!picking && <span class="muted">Every transaction to {payee.trim()} shows its logo.</span>}
        {picking && <BrandPick kind="" value={logo === 'none' ? '' : logo} set={(k) => { logoPicked.current = true; setLogo(k || 'none'); }} payment />}
        {picking && payee.trim() && <OwnLogo value={img} set={setImg} what={payee.trim()} fetchLogo={props.fetchLogo} guess={siteFor(logo && logo !== 'none' ? logo : payeeBrand(undefined, payee.trim()), payee.trim())} />}
      </div>}
      {more && way !== 'move' && !!parts.length && <>
        <h3 class="formsub">Split across categories <span class="muted">{Math.abs(placed - num(amount)) < 0.005 ? 'all of it placed' : `${money(num(amount) - placed)} left to place`}</span></h3>
        {parts.map((sp, i) => (
          <div class="dedrow" key={i}>
            <Suggest aria-label={`Part ${i + 1} category`} value={sp.category} placeholder="Groceries" known={categoryList} set={(s) => setPart(i, 'category', s)} />
            <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input aria-label={`Part ${i + 1} amount`} inputmode="decimal" value={sp.amount} onInput={(ev) => setPart(i, 'amount', (ev.target as HTMLInputElement).value)} /></span>
            <input aria-label={`Part ${i + 1} note`} value={sp.note} placeholder="Note" onInput={(ev) => setPart(i, 'note', (ev.target as HTMLInputElement).value)} />
            <button type="button" class="small" aria-label={`Remove part ${i + 1}`} onClick={() => setParts(parts.filter((_, j) => j !== i))}>Remove</button>
          </div>
        ))}
        <p><button type="button" class="small addrow" onClick={split}>Add a part</button></p>
      </>}
      {more && props.receipts && !!receipt && <>
        <h3 class="formsub">Receipt</h3>
        <Receipt name={receipt} set={(n) => { if (n) readIt(n); else { setReceipt(undefined); setScan({}); } }} receipts={props.receipts} />
      </>}
      {more && hasPaperless && papers && <div class="formgrid"><Field label="In Paperless" wide><span class="fx-paperless"><input value={doc} onInput={input(setDoc)} placeholder="A document’s link or number" />
        {!!docNo && props.openPaperless && <button type="button" class="small" onClick={() => props.openPaperless!(docNo)}>Open</button>}</span></Field></div>}
      {asksHad && <label class="fcheckbox wide"><input type="checkbox" checked={had} onChange={(e) => setHad(e.currentTarget.checked)} /> Already in the balance typed today</label>}
      <Actions busy={busy || saving} exists={!!t} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
