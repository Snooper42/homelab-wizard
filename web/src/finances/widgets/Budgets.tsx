import { useState } from 'preact/hooks';
import { Empty } from '../../parts/Empty';
import { Row, Rows } from '../../parts/Row';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { Mark } from '../Mark';
import { iconOf } from '../Transactions';
import { daysBetween, dayShort, money } from '../money';
import { categoryHue } from '../hues';

/** How a budget stands: over, ahead of its pace, or fine. */
export const budgetTone = (b: finance.BudgetNow): 'out' | 'warn' | '' => (b.left < 0 ? 'out' : b.spent > b.pace + 0.005 ? 'warn' : '');

/** Worth a look on the Dashboard: over, ahead of its pace, or nine tenths gone. */
export const toWatch = (b: finance.BudgetNow): boolean => budgetTone(b) !== '' || b.spent >= b.amount * 0.9;

export function BudgetsWidget({ v, edit, only, open, title = 'Budgets', span = 'all', show }: { v: finance.View; edit?: () => void; only?: (b: finance.BudgetNow) => boolean; open?: () => void; title?: string; span?: 1 | 2 | 'all';
  /** Shows a budget's transactions: its category, in its month (a budget a paycheck, every month). */
  show?: (category: string, month?: string) => void }) {
  const list = (v.budgets || []).filter(only || (() => true));
  // Everything else: this month's spending no budget covers, on the whole list only; its categories a click away.
  const rest = !only && list.length && v.unbudgeted && v.unbudgeted.spent > 0.005 ? v.unbudgeted : null;
  const [restOpen, setRestOpen] = useState(false);
  if (only && !list.length) return null;
  return (
    <Widget title={title} span={span} kind="fx-budgets" open={open} openLabel="Open Budgets"
      actions={edit && <button type="button" class="small" onClick={edit}>{v.budgets?.length ? 'Edit budgets' : 'Set budgets'}</button>}>
      {list.length ? <Rows kind="fx-rows">
        {list.map((b) => {
          const tone = budgetTone(b);
          const share = b.amount > 0 ? Math.min(100, (b.spent / b.amount) * 100) : 100;
          const pace = b.amount > 0 ? Math.min(100, (b.pace / b.amount) * 100) : 0;
          const icon = iconOf(v.categories, b.category);
          const hue = categoryHue(b.category, v.categories);
          // What is left spread over the days to the end, today's included: how much a day keeps it on budget. The
          // end is in the line under the name, so this says only the sum, short enough for one line on a phone.
          const days = Math.max(1, daysBetween(v.today, b.last) + 1);
          const daily = b.left > 0.005 && b.last >= v.today ? `${money(b.left / days)} ${days > 1 ? 'a day' : 'today'}` : '';
          return <Row key={b.category} lead={<Mark kind={icon} type={icon} name={b.category} hue={hue} />} title={b.category}
            // Its parts break apart on a narrow card, never inside one ("$200.00 / of $150.00").
            sub={<>
              <span class="fx-keep">{b.per === 'paycheck' ? 'This pay period' : 'This month'}, to {dayShort(b.last)}</span>
              {' · '}<span class="fx-keep">{money(b.spent)} of {money(b.amount)}</span>
              {!!b.rolled && <>{' '}<span class="fx-keep fx-rolled">({b.rolled > 0 ? 'with' : 'less'} {money(Math.abs(b.rolled))} rolled over)</span></>}
            </>}
            when={<span class={'fx-budgetleft' + (tone ? ' fx-' + tone : '')}>{b.left < 0 ? <>{money(-b.left)} over</> : <><Amount value={b.left} form="full" /> left</>}{daily && <span class="fx-budgetday">{daily}</span>}</span>} whenPlain
            onOpen={show && (() => show(b.category, b.per === 'paycheck' ? undefined : b.start.slice(0, 7)))} openLabel={show ? 'see its transactions' : undefined}>
            <span class={'fx-budgetbar' + (tone ? ' ' + tone : '')} role="img" aria-label={`${b.category}: ${money(b.spent)} spent of ${money(b.amount)}${tone === 'warn' ? ', ahead of an even pace' : ''}`}>
              <span style={{ width: `${share}%` }} />
              <i style={{ left: `${pace}%` }} />
            </span>
          </Row>;
        })}
        {rest && <Row lead={<Mark kind="other" type="other" name="Everything else" hue={categoryHue('Everything else', v.categories)} />} title="Everything else"
          sub={<span class="fx-keep">This month, to {dayShort(rest.last)}</span>}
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
