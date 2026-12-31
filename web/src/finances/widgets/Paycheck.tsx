import { covered, veil } from '../ui/veil';
import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { Rows, Row } from '../../parts/Row';
import { Empty } from '../../parts/Empty';
import { Amount, Delta, Stat } from '../ui/Amount';
import { Legend, SplitBar } from '../ui/Legend';
import { IconButton, Widget } from '../ui/Widget';
import { goesTo } from './Forecast';
import { AcctMark, Mark, PayMark, Who } from '../Mark';
import { kindName, todayOf, wantsUpdate } from '../model';
import { ago } from '../Worth';
import { updatedOn } from './Worth';
import { compact, dayLong, dayShort, type Lookup, money, payOn } from '../money';

/** Accounts that stand on their own in the row; the cards go together, the collectibles too, and a loan, home, or car is Net worth's. */
const ownTile = ['checking', 'savings', 'investment', 'retirement'];

const names = (ids: string[], L: Lookup) => ids.map((id) => L.person[id]?.name || id).join(' and ');

/** A payday's title: whose paycheck and its day. */
export const paydayTitle = (pd: finance.Payday, L: Lookup): string => `${names(pd.people, L)}'s paycheck · ${dayLong(pd.date)}`;

/** The period's title: whose paycheck and its day, or now, until the next one. */
export const periodTitle = (p: finance.Period, L: Lookup): string => (p.now ? `Now · until ${dayLong(p.last)}` : paydayTitle(p.pay!, L));

/** What goes into each account in a period: payments to it, and pay put there (a check into savings, a 401(k) taken from the pay). */
function into(v: finance.View, L: Lookup, p: finance.Period): Record<string, number> {
  const out: Record<string, number> = {};
  const add = (id: string | undefined, n: number) => { if (id && id !== v.checking) out[id] = (out[id] || 0) + n; };
  for (const r of p.rows) add(L.payment[r.payment]?.to, r.amount);
  // Pay that lands in the period: the paycheck that starts it, and any check into savings on its days.
  for (const d of v.paydays || []) {
    if (d.date < p.start || d.date > p.last) continue;
    for (const id of d.people) {
      const e = L.person[id] && payOn(L.person[id], d.date);
      if (!e) continue;
      add(e.account, e.net);
      for (const x of e.deductions || []) add(x.account, x.amount);
    }
  }
  return out;
}

interface Tile { key: string; name: string; lead: ComponentChildren; after: number; was: number; owes: boolean; in: number }

/** The account tiles for a period: each account's balance after it and the period before it (today, for now). */
function tiles(v: finance.View, L: Lookup, i: number): Tile[] {
  const p = v.periods[i], before = v.periods[i - 1];
  const went = into(v, L, p);
  const at = (a: finance.Account, q?: finance.Period) => (q ? q.accounts?.[a.id] ?? todayOf(v, a) : todayOf(v, a));
  const accounts = v.plan.accounts || [];
  const out: Tile[] = accounts.filter((a) => ownTile.includes(a.kind)).map((a) => ({
    key: a.id, name: a.name, lead: <AcctMark a={a} size="sm" />,
    after: at(a, p), was: at(a, before), owes: false, in: went[a.id] || 0,
  }));
  // Collectibles, together as one tile: what they are worth counts in net worth as the rest does.
  const held = accounts.filter((a) => a.kind === 'collectible');
  const heldTile = (): Tile => {
    const sum = (q?: finance.Period) => held.reduce((t, a) => t + at(a, q), 0);
    return { key: 'collectibles', name: 'Collection', owes: false, after: sum(p), was: sum(before), in: held.reduce((t, a) => t + (went[a.id] || 0), 0), lead: <Mark kind="collectible" name="Collectibles" size="sm" /> };
  };
  const cards = accounts.filter((a) => a.kind === 'card');
  if (cards.length) {
    const sum = (q?: finance.Period) => cards.reduce((t, a) => t + at(a, q), 0);
    // A card's payment is money into it: what it owes goes down.
    out.push({ key: 'cards', name: cards.length === 1 ? cards[0].name : 'Cards', owes: true, after: sum(p), was: sum(before), in: cards.reduce((t, a) => t + (went[a.id] || 0), 0) + p.rows.filter((r) => cards.some((a) => L.payment[r.payment]?.card === a.id)).reduce((t, r) => t + r.amount, 0),
      lead: cards.length === 1 ? <AcctMark a={cards[0]} size="sm" /> : <Mark kind="card" name="Cards" size="sm" /> });
  }
  if (held.length) out.push(heldTile());
  return out;
}

export function PaycheckWidget({ v, L, sel, edit, open, update, pick, brief, phone }: { /** One column: the first few payments, the rest a tap away, so it isn't a long scroll. */ phone?: boolean; /** The phone's Dashboard: the first few, and no accounts (Paychecks, a tap away, has them all). */ brief?: boolean; /** Steps to the paycheck before or after (Paychecks): its bar shows too. */ pick?: (i: number) => void; v: finance.View; L: Lookup; sel: number; edit?: (what: 'payment', id: string) => void; /** Types checking's balance in again. */ update?: (id: string) => void; /** Shows Paychecks, every period ahead. */ open?: () => void }) {
  const [all, setAll] = useState(false);
  const few = brief ? 4 : phone ? 3 : Infinity;
  const i = Math.min(sel, v.periods.length - 1);
  const p = v.periods[i];
  if (!p) return null;
  const rows = all ? p.rows : p.rows.slice(0, few);
  const cushion = v.plan.cushion || 0;
  const row = brief ? [] : tiles(v, L, i);
  // Everything here starts from checking: a week old, it asks for it again.
  const checking = update && (v.plan.accounts || []).find((a) => a.id === v.checking && wantsUpdate(v, a));
  const own = L.account[v.checking] && <AcctMark a={L.account[v.checking]} />;
  const left = (amount: ComponentChildren, after?: number) => (brief ? amount : <span class="fx-whenstack">{amount}{after !== undefined && <span class="fx-sub"><Amount value={after} form="full" /> left</span>}</span>);
  return (
    <Widget title={p.now ? 'Until the next paycheck' : 'This paycheck'} kind="fx-paycheck" span="all" open={open} openLabel="Open Paychecks"
      actions={<>{checking && <button type="button" class="small fx-updatechk" title={`${checking.name}, ${ago(updatedOn(checking), v.today)}`} onClick={() => update!(checking.id)}>Update checking</button>}
        {pick && <><IconButton icon="prev" label="The paycheck before" disabled={i === 0} onClick={() => pick(i - 1)} /><IconButton icon="next" label="The next paycheck" disabled={i >= v.periods.length - 1} onClick={() => pick(i + 1)} /></>}</>}>
      <p class="fx-sub fx-lead fx-dates">{dayShort(p.start)} – {dayShort(p.last)}{p.now ? ', from today' : ''}</p>
      {!!row.length && <ul class="fx-acctrow" aria-label="Each account after this paycheck's bills">
        {row.map((t) => {
          // What is owed reads as a minus, and owing less is the good direction.
          const sign = t.owes ? -1 : 1, d = (t.after - t.was) * sign;
          return (
            <li key={t.key} class={'fx-accttile' + (t.in >= 0.005 ? ' fx-gets' : '')}>
              <span class="fx-acctname">{t.lead}<span>{t.name}</span></span>
              <Amount value={t.after * sign} form="full" />
              <span class="fx-acctnote">
                {Math.abs(d) >= 0.005 ? <span class={d < 0 ? 'fx-out' : 'fx-in'}><Amount value={d} form="full" sign /></span> : <span class="fx-sub">No change</span>}
                {t.in >= 0.005 && <span class="fx-gotin">{covered(() => `${compact(t.in)} ${t.owes ? 'paid' : 'in'}`)}</span>}
              </span>
            </li>
          );
        })}
      </ul>}
      {!brief && <Stat value={<Amount value={p.left} tone={p.left < 0 ? 'out' : p.left < cushion ? 'warn' : ''} />}
        caption={<>{p.now ? `Checking on ${dayShort(p.last)}, before the next paycheck` : `Checking on ${dayShort(p.last)}, after its bills`}
          {veil(() => (p.left < 0 ? <span class="fx-out">, short {money(-p.left)}</span> : p.left < cushion ? <span>, under your {compact(cushion)} cushion</span> : ''))}</>}
        aside={!p.now && <Delta value={p.in - p.out} />} />}
      {!p.now && !brief && (() => {
        const day = v.days?.find((d) => d.date === p.pay!.date);
        return day && <p class="fx-sub fx-onpayday">On payday, {dayShort(p.pay!.date)}, once its own payments are out: <strong><Amount value={day.balance} form="full" tone={day.balance < 0 ? 'out' : ''} /></strong></p>;
      })()}
      {pick && !p.now && (() => {
        const parts = goesTo(v, L, p);
        return parts.length > 1 && <div class="fx-goes"><SplitBar label="Where it goes" parts={parts} /><Legend layout="inline" items={parts.map((x) => ({ label: x.label, color: x.color, value: <Amount value={x.value} form="whole" /> }))} /></div>;
      })()}
      <Rows kind="fx-rows">
        {!brief && <Row lead={own} title={p.now ? 'In checking today' : 'In checking before it'} when={<Amount value={p.carried} form="full" />} whenPlain />}
        {!p.now && <Row lead={<Who name={L.person[p.pay!.people[0]]?.name} n={L.order[p.pay!.people[0]] ?? 0} />} title={`${names(p.pay!.people, L)}'s paycheck`} sub={dayLong(p.pay!.date)}
          when={left(<Amount value={p.pay!.amount} sign tone="in" form="full" />, p.carried + p.pay!.amount)} whenPlain />}
        {rows.map((r, k) => {
          const x = L.payment[r.payment];
          const src = L.account[x?.from];
          const via = x?.payer ? 'from ' + x.payer : r.outside || r.into ? (src?.kind === 'card' ? 'on ' : 'from ') + (src?.name || 'another account') : kindName(x?.kind || 'other');
          return <Row key={k} lead={<PayMark x={x} />}
            title={<>{x?.name || r.payment}{r.estimate && <span class="fx-sub"> (about)</span>}</>} sub={`${dayShort(r.date)} · ${via}`}
            when={left(<Amount value={r.into ? r.amount : -r.amount} sign={r.into} tone={r.into ? 'in' : ''} form="full" />, r.outside ? undefined : r.after)} whenPlain
            onOpen={edit && x ? () => edit('payment', x.id) : undefined} openLabel={x ? 'edit' : undefined} />;
        })}
        {!p.rows.length && <li><Empty>Nothing to pay before the next paycheck.</Empty></li>}
        {!brief && <Row lead={own} title={<strong>Left on {dayShort(p.last)}</strong>} when={<strong><Amount value={p.left} form="full" tone={p.left < 0 ? 'out' : ''} /></strong>} whenPlain />}
      </Rows>
      {p.rows.length > few && <p class="actions fx-more"><button type="button" class="small" onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${p.rows.length} payments`}</button></p>}
    </Widget>
  );
}
