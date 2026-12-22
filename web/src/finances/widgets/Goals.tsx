import { useRef, useState } from 'preact/hooks';
import { Empty } from '../../parts/Empty';
import { MenuButton } from '../../parts/MenuButton';
import { Row, Rows } from '../../parts/Row';
import { showUndo } from '../../status/UndoNote';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { month } from '../model';
import { currencySign, daysBetween, dayShort, type Lookup, money, monthName, parseAmount } from '../money';

/** "Jun 2028" from "2028-06". */
const monthOf = (ym: string) => `${monthName(ym + '-01').slice(0, 3)} ${ym.slice(0, 4)}`;

/** A goal's day with its year, as it is often a year or more away: "Jun 30, 2028". */
const byDay = (d: string) => `${dayShort(d)}, ${d.slice(0, 4)}`;

/** What a goal needs to be there by its day, a paycheck first, as this app thinks in paychecks. */
export function goalWords(g: finance.GoalNow): string {
  if (g.left <= 0) return 'Reached';
  if (g.needsPaycheck && g.needsMonth) return `${money(g.needsPaycheck)} a paycheck (${money(g.needsMonth)} a month) to be there by ${byDay(g.date!)}`;
  if (g.needsMonth) return `${money(g.needsMonth)} a month to be there by ${byDay(g.date!)}`;
  return g.date ? `Wanted by ${byDay(g.date)}` : 'No day set';
}

/** How its accounts' pace stands, for under its bar: "$889.78 a month lately: there by May 2027". */
export function goalPace(g: finance.GoalNow): string {
  if (g.left <= 0 || !g.paced) return '';
  return g.pace > 0 ? `${money(g.pace)} a month lately: there by ${monthOf(g.reaches!)}` : 'Not growing lately';
}

/** What a goal needs, short, for the phone's Dashboard: "$90.16 a paycheck, by Jun 30, 2028". */
export function goalBrief(g: finance.GoalNow): string {
  if (g.left <= 0) return 'Reached';
  if (g.needsPaycheck) return `${money(g.needsPaycheck)} a paycheck, by ${byDay(g.date!)}`;
  if (g.needsMonth) return `${money(g.needsMonth)} a month, by ${byDay(g.date!)}`;
  return g.date ? `Wanted by ${byDay(g.date)}` : g.paced && g.pace > 0 ? `There by ${monthOf(g.reaches!)} at this pace` : 'No day set';
}

/** How many paydays a month, from those read ahead (none read, none). */
export function paydaysAMonth(v: finance.View): number {
  const last = v.paydays.at(-1)?.date;
  const days = last ? daysBetween(v.today, last) : 0;
  return days > 0 ? v.paydays.length / (days / 30.44) : 0;
}

/** The month (YYYY-MM) n months on from a day. */
const monthsOn = (day: string, n: number) => { const d = new Date(+day.slice(0, 4), +day.slice(5, 7) - 1 + n, 1); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`; };

function WhatIf({ v, goals }: { v: finance.View; goals: finance.GoalNow[] }) {
  const open = goals.filter((g) => g.left > 0);
  const [id, setId] = useState('');
  const [amount, setAmount] = useState('');
  const [day, setDay] = useState('');
  const g = open.find((x) => x.id === id) || open[0];
  if (!g) return null;
  const per = paydaysAMonth(v);
  const n = parseAmount(amount);
  const months = n > 0 && per > 0 ? Math.ceil(g.left / (n * per)) : 0;
  const reaches = months ? monthsOn(v.today, months) : '';
  const due = g.date?.slice(0, 7);
  const gap = reaches && due ? (+reaches.slice(0, 4) - +due.slice(0, 4)) * 12 + (+reaches.slice(5) - +due.slice(5)) : 0;
  const paychecks = day && day > v.today ? Math.max(1, Math.floor((daysBetween(v.today, day) / 30.44) * per)) : 0;
  return (
    <section class="fx-whatif" aria-label="What if">
      <h3>What if</h3>
      <div class="fx-whatifrow">
        {open.length > 1 && <select aria-label="Which goal" value={g.id} onChange={(e) => setId((e.target as HTMLSelectElement).value)}>{open.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select>}
        {open.length === 1 && <strong>{g.name}</strong>}
        <label>I put by <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input inputmode="decimal" aria-label="Put by a paycheck" value={amount} placeholder={g.needsPaycheck ? String(Math.round(g.needsPaycheck)) : '100'} onInput={(e) => setAmount((e.target as HTMLInputElement).value)} /></span> a paycheck</label>
        <label>or want it by <input type="date" aria-label="Want it by" value={day} onInput={(e) => setDay((e.target as HTMLInputElement).value)} /></label>
      </div>
      <p class="fx-sub" role="status">
        {months > 0 && <>At {money(n)} a paycheck (about {money(n * per)} a month), {g.name} gets there by {monthOf(reaches)}{due ? (gap > 0 ? `, ${gap} month${gap === 1 ? '' : 's'} after its day` : gap < 0 ? `, ${-gap} month${gap === -1 ? '' : 's'} before its day` : ', the month of its day') : ''}. </>}
        {paychecks > 0 && <>By {byDay(day)}, it needs {money(g.left / paychecks)} a paycheck ({paychecks} paychecks).</>}
        {!months && !paychecks && 'Type an amount a paycheck, or a day, to see what it changes. Nothing is saved.'}
      </p>
    </section>
  );
}

/** The payment that reserves for a goal, by its name. */
export const reserveName = (g: { name: string }) => `For ${g.name}`;

/** Where a goal's money put by goes: the first account it counts that isn't checking, or the loan it pays off; none, it can't be reserved. */
export function reserveInto(v: finance.View, g: finance.GoalNow): string | undefined {
  const kind = (id: string) => (v.plan.accounts || []).find((a) => a.id === id)?.kind;
  if (g.debt) return kind(g.debt) === 'loan' ? g.debt : undefined;
  return v.plan.goals?.find((x) => x.id === g.id)?.shares?.map((s) => s.account).find((id) => kind(id) !== 'checking');
}

function ReserveMenu({ v, goals, keep }: { v: finance.View; goals: finance.GoalNow[]; keep: (plan: finance.Plan) => Promise<boolean> }) {
  const [busy, setBusy] = useState(false);
  const now = useRef(v.plan);
  now.current = v.plan;
  const save = async (words: string, payments: finance.Payment[]) => {
    const was = v.plan.payments;
    setBusy(true);
    const ok = await keep({ ...v.plan, payments });
    setBusy(false);
    if (ok) showUndo(words, () => { keep({ ...now.current, payments: was }); });
  };
  const list = v.plan.payments || [];
  const items = goals.flatMap((g) => {
    const had = list.find((x) => x.name === reserveName(g)), to = reserveInto(v, g);
    if (had) return [{ label: `Stop reserving for ${g.name}`, onClick: () => save(`Nothing reserved for ${g.name}`, list.filter((x) => x !== had)) }];
    if (!to || !g.needsPaycheck || g.left <= 0) return [];
    return [{ label: `${g.name} · ${money(g.needsPaycheck)}`, onClick: () => save(`${money(g.needsPaycheck!)} reserved for ${g.name} each paycheck`,
      [...list, { id: '', name: reserveName(g), kind: 'savings', amount: g.needsPaycheck!, to, schedule: { every: 'paycheck', start: v.today } }]) }];
  });
  return items.length ? <MenuButton cls="small" label="Reserve each paycheck" menuLabel="Reserve each paycheck" title="Counted with the bills, so it isn't spent" disabled={busy} items={items} /> : null;
}

export function GoalsWidget({ v, L, edit, all, own, keep }: { v: finance.View; L: Lookup; edit?: (what: 'goal', id?: string) => void; all?: () => void;
  /** On Goals' own screen, whose main button adds one: no Add a goal of its own. */
  own?: boolean;
  /** Keeps the plan, for Reserve each paycheck; none on a phone allowed only to look. */
  keep?: (plan: finance.Plan) => Promise<boolean> }) {
  const goals = v.goals || [];
  if (all && !goals.length) return null;
  // What the goals with a day need a month together, against what the plan puts by a month.
  const need = goals.reduce((t, g) => t + (g.needsMonth || 0), 0);
  const saved = goals.length ? month(v, L).saved : 0;
  return (
    <Widget title="Goals" span="all" kind="fx-goals" open={all} openLabel="Open Goals" actions={<>{!all && keep && <ReserveMenu v={v} goals={goals} keep={keep} />}{!all && !own && edit && <button type="button" class="small" onClick={() => edit('goal')}>Add a goal</button>}</>}>
      {!all && need > saved + 0.005 && <p class="fx-goalsshort fx-warn" role="note">Together the goals need {money(need)} a month to be there in time; the plan puts by {money(saved)} a month, {money(need - saved)} short.</p>}
      {goals.length ? <Rows kind="fx-rows">
        {goals.map((g) => {
          const share = g.target > 0 ? Math.min(100, (g.saved / g.target) * 100) : 0;
          const tone = g.left <= 0 ? 'done' : g.behind ? 'warn' : '';
          const mark = g.left <= 0 ? ['ok', 'Reached'] : g.behind ? ['warn', 'Behind'] : g.date && g.paced ? ['ok', 'On track'] : null;
          const kept = v.plan.payments?.find((x) => x.name === reserveName(g));
          return <Row key={g.id} title={<>{g.name}{mark && <span class={`pill fx-goalpill ${mark[0]}`}>{mark[1]}</span>}</>} sub={<span class={tone === 'warn' ? 'fx-warn' : ''}>{all ? goalBrief(g) : goalWords(g)}{kept && ` · ${money(kept.amount)} reserved each paycheck`}</span>}
            when={<span class="fx-goalleft">{g.left <= 0 ? <Amount value={g.target} form="full" /> : <><Amount value={g.left} form="full" /> left</>}</span>} whenPlain
            onOpen={edit ? () => edit('goal', g.id) : undefined} openLabel={edit ? 'edit' : undefined}>
            <span class={'fx-budgetbar' + (tone === 'warn' ? ' warn' : '')} role="img" aria-label={`${g.name}: ${money(g.saved)} of ${money(g.target)}`}>
              <span style={{ width: `${Math.max(share, g.saved > 0 ? 1 : 0)}%` }} />
            </span>
            <span class="fx-sub fx-goalsaved">{money(g.saved)} of {money(g.target)}{g.debt ? ' paid off' : ''}{!all && goalPace(g) && <> · <span class={tone === 'warn' ? 'fx-warn' : ''}>{goalPace(g)}</span></>}</span>
          </Row>;
        })}
      </Rows> : <Empty>{edit ? 'No goals yet: an emergency fund, a trip, a car. Say how much, by when, and which accounts count toward it, and see what it needs each paycheck.' : 'No goals yet.'}</Empty>}
      {edit && !all && <WhatIf v={v} goals={goals} />}
    </Widget>
  );
}
