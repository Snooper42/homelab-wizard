import { useState } from 'preact/hooks';
import { Empty } from '../../parts/Empty';
import { Row, Rows } from '../../parts/Row';
import { Amount } from '../ui/Amount';
import { IconButton, Widget } from '../ui/Widget';
import { MenuButton } from '../../parts/MenuButton';
import { showUndo } from '../../status/UndoNote';
import { Mark } from '../Mark';
import { iconOf } from '../Transactions';
import { amountsHidden, currencySign, daysBetween, dayShort, money, monthName, whole } from '../money';
import { money2, num } from '../forms/shared';
import type { BudgetPlan } from '../budgetPlan';
import { categoryHue } from '../hues';

/** How a budget stands: over, ahead of its pace, or fine. */
export const budgetTone = (b: finance.BudgetNow): 'out' | 'warn' | '' => (amountsHidden() ? '' : b.left < 0 ? 'out' : b.spent > b.pace + 0.005 ? 'warn' : '');

/** Worth a look on the Dashboard: over, ahead of its pace, or nine tenths gone. */
export const toWatch = (b: finance.BudgetNow): boolean => amountsHidden() || budgetTone(b) !== '' || b.spent >= b.amount * 0.9;

/** What a budget is set at, changed where it stands: Enter or leaving it keeps it, Esc puts it back. */
function Planned({ name, amount, save }: { name: string; amount: number; save: (n: number) => void }) {
  const [text, setText] = useState<string | null>(null);
  const done = () => {
    const n = num(text ?? '');
    setText(null);
    if (text !== null && n > 0 && Math.abs(n - amount) > 0.004) save(n);
  };
  return <span class="moneyfield fx-planned"><span aria-hidden="true">{currencySign()}</span><input aria-label={`${name} budget`} inputmode="decimal" autocomplete="off" value={text ?? money2(amount)}
    onInput={(e) => setText(e.currentTarget.value)} onFocus={(e) => e.currentTarget.select()} onBlur={done}
    onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); if (e.key === 'Escape') { e.stopPropagation(); e.currentTarget.value = money2(amount); setText(null); } }} /></span>;
}

export function BudgetsWidget({ v, table, plan, edit, only, open, title = 'Budgets', span = 'all', show, keep }: { v: finance.View; /** In columns, planned, spent, and left. */ table?: boolean; plan?: BudgetPlan | null; edit?: () => void; only?: (b: finance.BudgetNow) => boolean; open?: () => void; title?: string; span?: 1 | 2 | 'all';
  /** Shows a budget's transactions: its category, in its month (a budget a paycheck, every month). */
  show?: (category: string, month?: string) => void;
  /** Keeps the plan: with it, a budget gone over can be covered from another. */
  keep?: (plan: finance.Plan) => Promise<boolean> }) {
  // The month looked at, by how many back; this one opens. A month before is the budgets as they are now.
  const months = only ? [] : v.budgetMonths || [];
  const [back, setBack] = useState(0);
  const past = back > 0 ? months[back] : undefined;
  const month = past || months[0];
  const nameOf = (m: string) => monthName(m + '-01') + (m.slice(0, 4) === v.today.slice(0, 4) ? '' : ' ' + m.slice(0, 4));
  const list = ((past ? past.budgets : v.budgets) || []).filter(only || (() => true));
  // Everything else: this month's spending no budget covers, on the whole list only; its categories a click away.
  const others = past ? past.unbudgeted : v.unbudgeted;
  const rest = !only && list.length && others && others.spent > 0.005 ? others : null;
  const [restOpen, setRestOpen] = useState(false);
  if (only && !list.length) return null;
  // Budgets that could give to one gone over, the most left first: never a group and one of its own, which share their money.
  const groupOf = (c: string) => (v.categories || []).find((x) => x.name.toLowerCase() === c.toLowerCase())?.parent?.toLowerCase();
  const givers = (b: finance.BudgetNow) => (v.budgets || []).filter((x) => x.left > 0.005 && x.category !== b.category
    && groupOf(x.category) !== b.category.toLowerCase() && groupOf(b.category) !== x.category.toLowerCase()).sort((x, y) => y.left - x.left);
  const given = (b: finance.BudgetNow) => (v.plan.budgetMoves || []).filter((m) => m.to === b.category && m.day >= b.start && m.day <= b.last);
  const move = async (words: string, moves: finance.BudgetMove[]) => {
    const was = v.plan.budgetMoves;
    if (await keep!({ ...v.plan, budgetMoves: moves.length ? moves : undefined })) showUndo(words, () => { keep!({ ...v.plan, budgetMoves: was }); });
  };
  const setAt = async (b: finance.BudgetNow, amount: number) => {
    const was = v.plan.budgets;
    if (await keep!({ ...v.plan, budgets: (was || []).map((x) => (x.category === b.category ? { ...x, amount } : x)) })) showUndo(`${b.category}: ${money(amount)}`, () => { keep!({ ...v.plan, budgets: was }); });
  };
  const overAll = !!month && !amountsHidden() && month.spent > month.amount + 0.005;
  const coverRow = (b: finance.BudgetNow) => {
    if (!keep || past || amountsHidden()) return null;
    const from = b.left < -0.005 ? givers(b) : [], had = given(b);
    if (!from.length && !had.length) return null;
    const items = [...from.map((x) => { const n = Math.round(Math.min(-b.left, x.left) * 100) / 100;
      return { label: `${x.category} · ${money(x.left)} left`, onClick: () => { move(`${money(n)} from ${x.category} to ${b.category}`, [...(v.plan.budgetMoves || []), { day: v.today, from: x.category, to: b.category, amount: n }]); } }; }),
    ...(had.length ? [{ label: 'Give back what was moved', onClick: () => { move(`${b.category} as it was set`, (v.plan.budgetMoves || []).filter((m) => !had.includes(m))); } }] : [])];
    return <li key={'cover:' + b.category} class="fx-cover"><MenuButton cls="small" label={from.length ? `Cover ${money(-b.left)} from` : 'Moved'} menuLabel={`${from.length ? 'Cover' : 'What was moved to'} ${b.category}`} items={items} foot={from.length ? `For this ${b.per === 'paycheck' ? 'pay period' : 'month'} only` : undefined} /></li>;
  };
  return (
    <Widget title={title} span={span} kind="fx-budgets" open={open} openLabel="Open Budgets"
      actions={(months.length > 1 || edit) && <>
        {months.length > 1 && <span class="fx-budgetmonth" role="group" aria-label="Month">
          <IconButton icon="prev" label="The month before" disabled={!months[back + 1]} onClick={() => setBack(back + 1)} />
          <span aria-live="polite" title={past ? 'Against your budgets as they are now' : undefined}>{nameOf(month.month)}</span>
          <IconButton icon="next" label="The month after" disabled={!back} onClick={() => setBack(back - 1)} />
        </span>}
        {edit && <button type="button" class="small" onClick={edit}>{v.budgets?.length ? 'Edit budgets' : 'Set budgets'}</button>}
      </>}>
      {plan && !past && <div class="fx-tobudget">
        <span><strong>{amountsHidden() || plan.left > -0.005 ? 'Left to budget' : 'Budgeted too much'}</strong> <span class={'fx-tobudgetsum' + (!amountsHidden() && plan.left < -0.005 ? ' fx-out' : '')}>{amountsHidden() ? <Amount value={0} /> : whole(Math.abs(plan.left))}</span></span>
        {!amountsHidden() && <span class="muted" title="In a typical month. Bills a budget covers count in that budget.">{[`${whole(plan.in)} in`, plan.bills > 0.5 && `${whole(plan.bills)} bills`, plan.saved > 0.5 && `${whole(plan.saved)} saved`, `${whole(plan.budgets)} budgets`].filter(Boolean).map((x, i) => <>{!!i && ' · '}<span key={i} class="fx-keep">{x}</span></>)}</span>}
      </div>}
      {table && !!list.length && <div class="fx-budgetcols fx-budgethead" aria-hidden="true"><span /><span>Planned</span><span>Spent</span><span>Left</span></div>}
      {month && list.length > 1 && <div class={'fx-budgetall' + (table ? ' fx-budgetcols' : '')}>
        <span class="grow"><strong>All budgets</strong>{!table && <> <span class="fx-keep">{money(month.spent)} of {money(month.amount)}</span></>}</span>
        {table && <><span class="fx-num">{money(month.amount)}</span><span class="fx-num">{money(month.spent)}</span></>}
        <span class={'fx-budgetleft' + (overAll ? ' fx-out' : '')}>{amountsHidden() ? <Amount value={0} /> : overAll ? <>{money(month.spent - month.amount)} over</> : <><Amount value={month.amount - month.spent} form="full" /> left</>}</span>
        <span class={'fx-budgetbar' + (overAll ? ' out' : '')} role="img" aria-label={`All budgets: ${money(month.spent)} spent of ${money(month.amount)}`}>
          <span style={{ width: `${amountsHidden() ? 0 : month.amount > 0 ? Math.min(100, Math.max(0, (month.spent / month.amount) * 100)) : 100}%` }} />
        </span>
      </div>}
      {list.length ? <Rows kind="fx-rows">
        {list.map((b) => {
          const tone = budgetTone(b);
          const share = amountsHidden() ? 0 : b.amount > 0 ? Math.min(100, (b.spent / b.amount) * 100) : 100;
          const pace = b.amount > 0 ? Math.min(100, (b.pace / b.amount) * 100) : 0;
          const icon = iconOf(v.categories, b.category);
          const hue = categoryHue(b.category, v.categories);
          // What is left spread over the days to the end, today's included: how much a day keeps it on budget. The
          // end is in the line under the name, so this says only the sum, short enough for one line on a phone.
          const days = Math.max(1, daysBetween(v.today, b.last) + 1);
          const daily = !amountsHidden() && b.left > 0.005 && b.last >= v.today ? `${money(b.left / days)} ${days > 1 ? 'a day' : 'today'}` : '';
          const left = <span class={'fx-budgetleft' + (tone ? ' fx-' + tone : '')}>{amountsHidden() ? <Amount value={0} /> : b.left < 0 ? <>{money(-b.left)} over</> : <><Amount value={b.left} form="full" /> left</>}{daily && <span class="fx-budgetday">{daily}</span>}</span>;
          const notes = [b.per === 'paycheck' && (past ? `${dayShort(b.start)} to ${dayShort(b.last)}` : `To ${dayShort(b.last)}`),
            !!b.rolled && (amountsHidden() ? 'Rolled over' : `${b.rolled > 0 ? '+' : '−'}${money(Math.abs(b.rolled))} rolled over`),
            !!b.moved && (amountsHidden() ? 'Moved' : `${money(Math.abs(b.moved))} moved ${b.moved > 0 ? 'in' : 'out'}`)].filter(Boolean);
          const bar = <span class={'fx-budgetbar' + (tone ? ' ' + tone : '')} role="img" aria-label={`${b.category}: ${money(b.spent)} spent of ${money(b.amount)}${tone === 'warn' ? ', ahead of an even pace' : ''}`}>
            <span style={{ width: `${share}%` }} />
            {!past && !amountsHidden() && <i style={{ left: `${pace}%` }} />}
          </span>;
          if (table) {
            const set = (v.plan.budgets || []).find((x) => x.category === b.category);
            const what = <><Mark kind={icon} type={icon} name={b.category} hue={hue} /><span class="grow"><strong>{b.category}</strong>{!!notes.length && <span class="muted line">{notes.map((n, i) => <>{!!i && ' · '}<span key={i} class="fx-keep">{n}</span></>)}</span>}{bar}</span></>;
            return [<li key={b.category} class={'fx-budgetcols' + (show ? ' opens' : '')}>
              {show ? <button type="button" class="rowopen" onClick={() => show(b.category, past ? past.month : b.per === 'paycheck' ? undefined : b.start.slice(0, 7))}>{what}<span class="sr">, see its transactions</span></button> : <span class="fx-budgetwhat">{what}</span>}
              {keep && set && !past && !amountsHidden() ? <Planned name={b.category} amount={set.amount} save={(n) => { setAt(b, n); }} /> : <span class="fx-num">{money(past || !set ? b.amount : set.amount)}</span>}
              <span class="fx-num">{money(b.spent)}</span>
              {left}
            </li>, coverRow(b)];
          }
          return [<Row key={b.category} lead={<Mark kind={icon} type={icon} name={b.category} hue={hue} />} title={b.category}
            // Its parts break apart on a narrow card, never inside one ("$200.00 / of $150.00").
            sub={<>
              {b.per === 'paycheck' && past ? <><span class="fx-keep">{dayShort(b.start)} to {dayShort(b.last)}</span>{' · '}</> : !past && b.per === 'paycheck' && <><span class="fx-keep">To {dayShort(b.last)}</span>{' · '}</>}
              <span class="fx-keep">{money(b.spent)} of {money(b.amount)}</span>
              {!!b.rolled && <>{' '}<span class="fx-keep fx-rolled">({amountsHidden() ? '' : b.rolled > 0 ? 'with ' : 'less '}{money(Math.abs(b.rolled))} rolled over)</span></>}
              {!!b.moved && <>{' '}<span class="fx-keep fx-rolled">({money(Math.abs(b.moved))} moved {b.moved > 0 ? 'in' : 'out'})</span></>}
            </>}
            when={left} whenPlain
            onOpen={show && (() => show(b.category, past ? past.month : b.per === 'paycheck' ? undefined : b.start.slice(0, 7)))} openLabel={show ? 'see its transactions' : undefined}>
            {bar}
          </Row>, coverRow(b)];
        })}
        {rest && <Row lead={<Mark kind="other" type="other" name="Everything else" hue={categoryHue('Everything else', v.categories)} />} title="Everything else"
          when={<span class="fx-budgetleft"><Amount value={rest.spent} form="full" /> spent</span>} whenPlain
          onOpen={() => setRestOpen(!restOpen)} pressed={restOpen} openLabel="its categories" />}
        {rest && restOpen && rest.categories.map((c) => {
          const name = c.category || 'No category';
          const icon = c.category ? iconOf(v.categories, name) : 'other';
          return <Row key={'rest:' + name} lead={<span class="fx-restlead"><Mark kind={icon} type={icon} name={name} hue={categoryHue(name, v.categories)} size="sm" /></span>} title={name}
            when={money(c.spent)} whenPlain
            onOpen={show && c.category ? () => show(c.category, rest.start.slice(0, 7)) : undefined} openLabel={show && c.category ? 'see its transactions' : undefined} />;
        })}
      </Rows> : <Empty>{edit ? 'No budgets yet: set how much a category may take a month or a paycheck, and see what is left as you go.' : 'No budgets yet.'}</Empty>}
    </Widget>
  );
}
