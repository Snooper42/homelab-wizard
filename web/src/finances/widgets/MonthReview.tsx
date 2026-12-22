import { useState } from 'preact/hooks';
import { Amount, Delta, Stat } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { amountsHidden, monthName } from '../money';
import { counted, inHome, tracked } from '../model';
import { changes, ranges, stretchBefore, totals, worthOver } from '../reportData';

/** How many days of a new month the one just ended is looked back on, and the fewest transactions worth it. */
const days = 7, least = 3;

const hidKey = (month: string) => `homelab.finances.reviewed.${month}`;
const hid = (month: string) => { try { return localStorage.getItem(hidKey(month)) === '1'; } catch { return false; } };

/** The month just ended, for the first week of the next: what came in and went out, what was kept, and what changed most.
 *  Gone after that week, or once hidden; Reports has every month. */
export function MonthReviewWidget({ v, ledger, open }: { v: finance.View; ledger?: finance.Ledger | null; open?: () => void }) {
  const [, redraw] = useState(0);
  if (!ledger || Number(v.today.slice(8)) > days) return null;
  const all = inHome(v.plan, counted(v, ledger.transactions));
  const first = all.reduce((m, t) => (t.date < m ? t.date : m), v.today);
  const r = ranges(v.today, first).find((x) => x.key === 'last')!, month = r.from.slice(0, 7);
  if (hid(month) || !tracked(v, month) || all.filter((t) => t.date >= r.from && t.date <= r.to).length < least) return null;
  const sum = totals(all, r), kept = sum.in - sum.out, worth = worthOver(v.worth || [], r);
  const against = stretchBefore(r, v.today, first);
  const most = against ? changes(all, v.categories || [], against.now, against.then, 3) : [];
  const hide = () => { try { localStorage.setItem(hidKey(month), '1'); } catch { /* not kept: it goes after the week */ } redraw((n) => n + 1); };
  return (
    <Widget title={`${monthName(r.from)} in review`} span="all" kind="fx-monthreview" actions={<span class="fx-linkbtns">
      {open && <button type="button" class="small" onClick={open}>Report</button>}
      <button type="button" class="small" onClick={hide}>Hide</button>
    </span>}>
      <div class="fx-stats">
        <Stat size="sm" value={<Amount value={sum.in} form="whole" tone="in" />} caption="Money in" />
        <Stat size="sm" value={<Amount value={sum.out} form="whole" tone="out" />} caption="Money out" />
        <Stat size="sm" value={<Amount value={kept} form="whole" sign tone="auto" />} caption={kept < 0 ? 'More out than in' : 'Kept'} />
        {worth && <Stat size="sm" value={<Amount value={worth.to - worth.from} form="whole" sign tone="auto" />} caption="Net worth" />}
      </div>
      {!!most.length && !amountsHidden() && <p class="fx-sub fx-mostchanged"><span>Against {against!.name}</span>
        {most.map((c) => <span key={c.name} class="fx-keep">{c.name} <Delta value={c.now - c.then} downIsGood /></span>)}</p>}
    </Widget>
  );
}
