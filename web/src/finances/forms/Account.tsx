import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { brandName, brandOf, Mark, ownKey } from '../Mark';
import { currencyCode, dayLong as dayLongOf, money, moneyIn, monthName, owed, perMonth, signOf, todayISO } from '../money';
import { papers } from '../payoffPlan';
import { siteFor } from '../sites';
import { carFromPrice } from '../model';
import { rewardRows, Rewards } from './Rewards';
import { AccountSelect, Actions, BrandPick, type EditProps, Field, MoneyField, OwnLogo, cents, held, input, money2, named, num, text, tick, useSaving, withLogo, hadLogo } from './shared';

/** The kinds of account, as adding one lists them: in groups, each with what it is for. */
const kindGroups: { name: string; kinds: [string, string, string][] }[] = [
  { name: 'Cash', kinds: [['checking', 'Checking', 'Where paychecks land and bills come out'], ['savings', 'Savings', 'Kept apart, earning interest']] },
  { name: 'Credit', kinds: [['card', 'Credit card', 'What it owes, and what is pending'], ['loan', 'Loan', 'A mortgage, a car loan, a student loan']] },
  { name: 'Investing', kinds: [['investment', 'Investment', 'A brokerage account, crypto'], ['retirement', 'Retirement', 'A 401(k), an IRA']] },
  { name: 'What you own', kinds: [['home', 'Home', 'What it is worth, and the loan against it'], ['car', 'Car', 'Picked by its make'], ['collectible', 'Collection', 'Trading cards, jewelry, art'], ['other', 'Something else', 'A boat, a share in a business']] },
];
/** "Add a checking account", "Add collectibles". */
const adding: Record<string, string> = { checking: 'a checking account', savings: 'a savings account', card: 'a credit card', loan: 'a loan', investment: 'an investment account', retirement: 'a retirement account', home: 'a home', car: 'a car', collectible: 'a collection', other: 'something else' };

export function AccountForm(props: EditProps) {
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
  const had = hadLogo(plan, opened);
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
  const [whose, setWhose] = useState(a?.whose || '');
  const [paidEach, setPaidEach] = useState(!!a?.paidEach);
  const [rewards, setRewards] = useState(() => rewardRows(a));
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
      : kind === 'card' && rewards.some((r) => num(r.percent) < 0 || num(r.percent) > 100) ? 'A reward is a percent, as 3.' : kind === 'card' && rewards.some((r, i) => rewards.findIndex((q) => q.category === r.category) !== i) ? 'One reward for each category.'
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
    // What this form doesn't show stays: its balance over time, its bank's link, what it holds.
    const next: finance.Account = { ...a, id: a?.id || '', kind, name: name.trim() || (real ? named(kind, brandName(real)) : ''), institution: brand || undefined, balance: owesNow, detail: detail.trim() || undefined, whose: whose || undefined, updated: retyped ? todayISO() : a?.updated,
      pending: kind === 'card' ? num(pending) : undefined, rate: kind === 'savings' || kind === 'loan' || kind === 'card' ? num(rate) || undefined : undefined, original: kind === 'loan' ? num(original) : undefined,
      firstDue: kind === 'loan' && firstDue ? firstDue : undefined, payment: kind === 'loan' && num(payment) > 0 ? num(payment) : undefined,
      term: kind === 'loan' && num(term) > 0 ? Math.round(num(term)) : undefined, charge: kind === 'loan' && num(charge) > 0 ? num(charge) : undefined,
      loan: kind === 'home' || kind === 'car' ? loan || undefined : undefined,
      rewards: kind === 'card' && rewards.some((r) => num(r.percent) > 0) ? rewards.filter((r) => num(r.percent) > 0).map((r) => ({ category: r.category || undefined, percent: num(r.percent) })) : undefined,
      paidEach: kind === 'card' && paidEach ? true : undefined, spend: kind === 'card' && paidEach ? num(spend) || undefined : undefined, currency: foreign ? code : undefined,
      bought: kind === 'car' && num(bought) > 0 ? num(bought) : undefined, boughtOn: kind === 'car' && num(bought) > 0 ? boughtOn : undefined, holds: kind === 'car' && num(bought) > 0 ? holds || undefined : undefined };
    const list = (plan.accounts || []).slice();
    const at = list.findIndex((q) => q.id === a?.id);
    if (at >= 0) list[at] = next; else list.push(next);
    keep({ ...plan, accounts: list, ...withLogo(plan, ownKey(brand, next.name), img, opened, had), rates: foreign ? { ...(plan.rates || {}), [code]: num(xrate) } : plan.rates });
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
      {a && (a.kind === 'other' || a.kind === 'collectible') && <div class="kindswap"><Segmented label="Kind" value={kind} pick={setKind} options={[['collectible', 'Collection'], ['other', 'Something else']]} /></div>}
      {kind !== 'other' && kind !== 'collectible' && <BrandPick kind={kind} value={real} set={pickBrand} />}
      <OwnLogo value={img} set={setImg} what={real ? brandName(real) : said || 'this account'} fetchLogo={props.fetchLogo} guess={siteFor(real || brandOf(undefined, name, kind), name)} />
      <div class="formgrid">
        <Field label="Name"><input value={name} onInput={input(rename)} placeholder={real ? named(kind, brandName(brand)) : { checking: 'Chase Checking', savings: 'Savings', card: 'Chase Freedom', investment: 'Brokerage', retirement: '401(k)', loan: 'Car loan', home: 'Home', car: '2022 RAV4', collectible: 'Trading cards, jewelry', other: 'A boat' }[kind]} required={!brand} /></Field>
        {(plan.people || []).length > 1 && <Field label="Whose"><select value={whose} onChange={(e) => setWhose(e.currentTarget.value)}><option value="">Shared</option>{plan.people!.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>}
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
      {kind === 'card' && <Rewards rows={rewards} set={setRewards} categories={props.categories} />}
      {a && <BalancesLately a={a} />}
      <Actions busy={busy} exists={!!a} remove={remove} close={props.close} problem={problem} touched={touched} uses={uses} removeAll={() => without(true)} />
    </form>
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
