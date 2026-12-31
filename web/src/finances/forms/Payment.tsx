import { useRef, useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { brandName, brandOf, kindForBrand, Mark, ownKey, subTypeName, subTypes, suggestType } from '../Mark';
import { dayLong as dayLongOf, money, owed, parseDay, seldom, todayISO } from '../money';
import { siteFor } from '../sites';
import { AccountSelect, Actions, BrandPick, type EditProps, Field, MoneyField, OwnLogo, ScheduleFields, categories, held, input, money2, num, takeDay, tick, useSaving, withLogo, hadLogo } from './shared';

export function PaymentForm(props: EditProps) {
  const { plan, id, checking } = props;
  const x = (plan.payments || []).find((p) => p.id === id);
  const [name, setName] = useState(x?.name || '');
  // The logo: the one picked, else the brand in its name ("AMC A-List"), until one is picked by hand.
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
  const [trial, setTrial] = useState(!!x?.trial);
  const [notice, setNotice] = useState(x?.notice ? String(x.notice) : '');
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
  const had = hadLogo(plan, opened);
  const [img, setImg] = useState(had);
  // A trial is a subscription's, until its first charge.
  const canTry = !comesIn && !card && (kind === 'subscriptions' || trial) && start >= todayISO();
  // One that comes seldom may need notice to cancel; one paid each month is cancelled any time.
  const canNotice = !comesIn && !card && seldom(every);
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
      type: kind === 'subscriptions' && type ? type : undefined, trial: (canTry && trial) || undefined,
      notice: (canNotice && Math.round(num(notice))) || undefined, kept: (canNotice && num(notice) === x?.notice && x?.kept) || undefined };
    const list = (plan.payments || []).slice();
    const at = list.findIndex((q) => q.id === x?.id);
    if (at >= 0) list[at] = p; else list.push(p);
    keep({ ...plan, payments: list, ...withLogo(plan, ownKey(brand, p.name), img, opened, had) });
  };
  const [logos, setLogos] = useState(false);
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
      <p class="paylogo"><button type="button" class="small" aria-expanded={logos} onClick={() => setLogos(!logos)}>{logos ? 'Done with the logo' : 'Change logo'}</button></p>
      {logos && <><BrandPick kind={kind} value={brand === 'none' ? '' : brand} set={(k) => { picked.current = true; setBrand(k || 'none'); follow(k); if (k && !name.trim()) setName(brandName(k)); }} payment />
      <OwnLogo value={img} set={setImg} what={brand && brand !== 'none' ? brandName(brand) : name.trim() || 'this payment'} fetchLogo={props.fetchLogo} guess={siteFor(brand || brandOf(undefined, name, kind), name)} /></>}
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
        {canNotice && <Field label="Days’ notice to cancel"><input inputMode="numeric" value={notice} onInput={input(setNotice)} placeholder="None" title="Finances reminds you a week and a day before the last day to cancel" /></Field>}
        {canTry && <label class="fcheckbox wide" title="Finances reminds you two days before"><input type="checkbox" checked={trial} onClick={tick(setTrial)} /> Free trial until {dayLongOf(start)}</label>}
        <label class="fcheckbox wide"><input type="checkbox" checked={estimate} onClick={tick(setEstimate)} /> The amount changes each time (an estimate)</label>
      </div>
      {x && <PaidLately x={x} ledger={props.ledger} />}
      <Actions busy={busy} exists={!!x} remove={remove} close={props.close} problem={problem} touched={touched} />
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
