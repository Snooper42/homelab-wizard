import { sentence } from '../ui/veil';
import { useState } from 'preact/hooks';
import { Row, Rows } from '../../parts/Row';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { brandOf, kindForBrand, Mark, subTypeName, suggestType } from '../Mark';
import { cleanPayee } from '../payees';
import { allPayments, dayShort, money, plural, rhythmWords } from '../money';

type Sub = financeapps.Subscription;

/** Words for matching: lower case, letters and digits, one space between. */
const flat = (s: string) => s.toLowerCase().replace(/['’]/g, '').replace(/[^a-z0-9]+/g, ' ').trim();

/** A Wallos category as a subscription's type ("Entertainment" is streaming); none when it doesn't say. */
export function typeFromCategory(cat: string | undefined): string {
  const c = flat(cat || '');
  const pairs: [RegExp, string][] = [
    [/entertainment|music|video|stream|tv|movie/, 'streaming'], [/cloud|hosting|storage|backup|vpn/, 'cloud'], [/software|productivity|technology|app/, 'software'],
    [/gam/, 'gaming'], [/news|magazine|reading|book/, 'news'], [/health|fitness|sport|wellbeing|gym/, 'fitness'], [/food|beverage|meal|grocer/, 'food'], [/phone|mobile|telecom/, 'phone'],
  ];
  return (c && pairs.find(([re]) => re.test(c))?.[1]) || '';
}

/** The payment a subscription in Wallos becomes: from its next day, its brand's logo, its category's type. */
export function paymentFromWallos(s: Sub, today: string): finance.Payment {
  const brand = brandOf(undefined, s.name) || brandOf(undefined, cleanPayee(s.name));
  const kind = kindForBrand(brand) || (/utilit/i.test(s.category || '') ? 'utilities' : 'subscriptions');
  const type = kind === 'subscriptions' ? typeFromCategory(s.category) || suggestType(brand, s.name) : '';
  return { id: '', name: s.name, amount: s.amount, kind, institution: brand, type: type || undefined, schedule: { every: s.every, start: s.next || today } };
}

/** What Wallos holds, sorted for the widget: to add, in the plan already, turned off, and on a rhythm Finances doesn't keep. */
export function sortWallos(subs: Sub[], plan: finance.Plan) {
  const payments = allPayments(plan);
  const names = new Set(payments.flatMap((x) => [flat(x.name), flat(cleanPayee(x.name))]));
  const brands = new Set(payments.map((x) => brandOf(x.institution, x.name)).filter((b) => b && b !== 'none'));
  const inPlan = (s: Sub) => {
    const b = brandOf(undefined, s.name) || brandOf(undefined, cleanPayee(s.name));
    return names.has(flat(s.name)) || names.has(flat(cleanPayee(s.name))) || (!!b && brands.has(b));
  };
  const out = { add: [] as Sub[], have: [] as Sub[], off: [] as Sub[], odd: [] as Sub[] };
  const seen = new Set<string>();
  for (const s of subs) {
    if (seen.has(flat(s.name))) continue; // the same one twice in Wallos: once
    seen.add(flat(s.name));
    if (s.off) out.off.push(s);
    else if (inPlan(s)) out.have.push(s);
    else if (!s.every) out.odd.push(s);
    else out.add.push(s);
  }
  return out;
}

/** Those in the plan at another price than Wallos has: only where one payment, on the same rhythm, is plainly it. */
export function pricedOtherwise(have: Sub[], plan: finance.Plan): { sub: Sub; pay: finance.Payment }[] {
  return have.flatMap((s) => {
    const b = brandOf(undefined, s.name) || brandOf(undefined, cleanPayee(s.name));
    const is = (plan.payments || []).filter((x) => x.kind === 'subscriptions' && x.schedule.every === s.every
      && ([flat(x.name), flat(cleanPayee(x.name))].some((n) => n === flat(s.name) || n === flat(cleanPayee(s.name))) || (!!b && brandOf(x.institution, x.name) === b)));
    return is.length === 1 && s.amount > 0 && Math.abs(is[0].amount - s.amount) >= 0.005 ? [{ sub: s, pay: is[0] }] : [];
  });
}

/** After a price: "a month", "every 6 months"; a rhythm Finances keeps none of has none. */
const rhythm = (every: string) => (['week', 'month', 'year'].includes(every) ? 'a ' + every : rhythmWords(every));

export function WallosWidget({ v, read, keep }: { v: finance.View; read: () => Promise<Sub[]>; keep: (plan: finance.Plan) => Promise<boolean> }) {
  const [got, setGot] = useState<{ busy?: boolean; subs?: Sub[]; problem?: string }>({});
  const pull = async () => {
    setGot({ busy: true });
    try { setGot({ subs: await read() }); } catch (e) { setGot({ problem: String((e as Error)?.message || e) }); }
  };
  const add = (subs: Sub[]) => keep({ ...v.plan, payments: [...(v.plan.payments || []), ...subs.map((s) => paymentFromWallos(s, v.today))] });
  const sorted = got.subs && sortWallos(got.subs, v.plan);
  const button = <button type="button" class="small" disabled={got.busy} onClick={pull}>{got.busy ? 'Reading Wallos…' : got.subs ? 'Read again' : 'From Wallos'}</button>;
  const reprice = (id: string, amount: number) => keep({ ...v.plan, payments: (v.plan.payments || []).map((x) => (x.id === id ? { ...x, amount } : x)) });
  const other = sorted ? pricedOtherwise(sorted.have, v.plan) : [];
  const names = (list: Sub[]) => list.map((s) => s.name).join(', ');
  return (
    <Widget title="Subscriptions in Wallos" span="all" kind="fx-wallos" actions={button}>
      {got.problem && <p class="formerr bad" role="alert">{got.problem}</p>}
      {sorted && <>
        {sorted.add.length ? <>
          <p class="fx-sub fx-lead" role="status">{plural(sorted.add.length, 'subscription')} not in the plan yet.</p>
          <Rows kind="fx-rows">
            {sorted.add.map((s) => {
              const x = paymentFromWallos(s, v.today);
              return <Row key={s.name} lead={<Mark brand={x.institution} name={s.name} kind={x.kind} type={x.type} />} title={s.name}
                sub={sentence(() => [s.every ? `${money(s.amount)} ${rhythm(s.every)}` : '', s.next && `next ${dayShort(s.next)}`, x.type && subTypeName(x.type)].filter(Boolean).join(' · '))}
                end={<button type="button" class="small" onClick={() => add([s])} aria-label={`Add ${s.name} to the plan`}>Add</button>}
                when={<Amount value={s.amount} form="full" />} whenPlain />;
            })}
          </Rows>
          {sorted.add.length > 1 && <div class="fx-wallosall"><button type="button" class="small" onClick={() => add(sorted.add)}>Add all {sorted.add.length}</button></div>}
        </> : <p class="fx-sub fx-lead" role="status">{!got.subs!.length ? 'Wallos has no subscriptions yet.' : sorted.odd.length || sorted.off.length ? 'Nothing in Wallos to add.' : 'Every subscription in Wallos is in the plan.'}</p>}
        {!!other.length && <Rows kind="fx-rows fx-wallosprices">
          {other.map(({ sub, pay }) => <Row key={pay.id} lead={<Mark brand={brandOf(pay.institution, pay.name)} name={pay.name} kind={pay.kind} type={pay.type} />} title={pay.name}
            sub={<><Amount value={pay.amount} form="full" /> here, <Amount value={sub.amount} form="full" /> in Wallos</>}
            end={<button type="button" class="small" onClick={() => reprice(pay.id, sub.amount)} aria-label={`Update ${pay.name} to Wallos’s price`}>Update</button>} />)}
        </Rows>}
        {!!(sorted.have.length || sorted.odd.length || sorted.off.length) && <div class="fx-wallosnotes">
          {!!sorted.have.length && <p class="fx-sub fx-wallosnote">In the plan already: {names(sorted.have)}.</p>}
          {!!sorted.odd.length && <p class="fx-sub fx-wallosnote">On a rhythm Finances doesn't keep, so add them by hand: {sorted.odd.map((s) => `${s.name} (${s.cycle})`).join(', ')}.</p>}
          {!!sorted.off.length && <p class="fx-sub fx-wallosnote">Turned off in Wallos, so left out: {names(sorted.off)}.</p>}
        </div>}
      </>}
    </Widget>
  );
}
