import { useState } from 'preact/hooks';
import { Amount, Delta, Stat } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { amountsHidden, monthName } from '../money';
import { counted, asSpent, tracked } from '../model';
import { changes, type Highlight, highlights, ranges, stretchBefore, totals, worthOver } from '../reportData';
import { Row, Rows } from '../../parts/Row';
import { Mark, payeeBrand } from '../Mark';

/** How many days of a new month the one just ended is looked back on, and the fewest transactions worth it. */
const days = 7, least = 3;

const hidKey = (month: string) => `homelab.finances.reviewed.${month}`;
const hid = (month: string) => { try { return localStorage.getItem(hidKey(month)) === '1'; } catch { return false; } };

/** The month just ended, for the first week of the next: what came in and went out, what was kept, and what changed most.
 *  Gone after that week, or once hidden; Reports has every month. */
export function MonthReviewWidget({ v, ledger, open, openYear, see }: { v: finance.View; ledger?: finance.Ledger | null; open?: () => void; openYear?: () => void; see?: (f: { q?: string; month?: string }) => void }) {
  const [, redraw] = useState(0);
  if (!ledger) return null;
  // January looks back on the whole year, in December's place.
  if (v.today.slice(5, 7) === '01') return <YearReview v={v} ledger={ledger} open={openYear} see={see} redraw={() => redraw((n) => n + 1)} />;
  if (Number(v.today.slice(8)) > days) return null;
  const all = asSpent(v, counted(v, ledger.transactions));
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
        <Stat size="sm" value={<Amount value={kept} form="whole" sign tone="auto" />} caption={kept < 0 && !amountsHidden() ? 'More out than in' : 'Kept'} />
        {worth && <Stat size="sm" value={<Amount value={worth.to - worth.from} form="whole" sign tone="auto" />} caption="Net worth" />}
      </div>
      {!!most.length && <p class="fx-sub fx-mostchanged"><span>Against {against!.name}</span>
        {most.map((c) => <span key={c.name} class="fx-keep">{c.name} <Delta value={c.now - c.then} downIsGood /></span>)}</p>}
    </Widget>
  );
}

/** What stood out, a row each, opening its transactions. */
export function HighlightRows({ list, see }: { list: Highlight[]; see?: (f: { q?: string; month?: string }) => void }) {
  return (
    <Rows kind="fx-rows fx-highlights">
      {list.map((h) => <Row key={h.what} lead={h.q ? <Mark brand={payeeBrand(undefined, h.q)} name={h.name} auto /> : <Mark kind="month" type="month" name={h.name} />} title={h.name} sub={[h.what, h.sub].filter(Boolean).join(' · ')}
        when={<Amount value={h.amount} form="whole" />} whenPlain onOpen={see && (() => see({ q: h.q, month: h.month }))} openLabel="see its transactions" />)}
    </Rows>
  );
}

/** The year just ended, all January: gone after it, or once hidden. */
function YearReview({ v, ledger, open, see, redraw }: { v: finance.View; ledger: finance.Ledger; open?: () => void; see?: (f: { q?: string; month?: string }) => void; redraw: () => void }) {
  const all = asSpent(v, counted(v, ledger.transactions));
  const r = ranges(v.today, v.today).find((x) => x.key === 'before')!, year = r.from.slice(0, 4);
  const list = highlights(all, r);
  if (hid(year) || !list.length) return null;
  const sum = totals(all, r), kept = sum.in - sum.out, worth = worthOver(v.worth || [], r);
  return (
    <Widget title={`${year} in review`} span="all" kind="fx-monthreview fx-yearreview" actions={<span class="fx-linkbtns">
      {open && <button type="button" class="small" onClick={open}>Report</button>}
      <button type="button" class="small" onClick={() => { try { localStorage.setItem(hidKey(year), '1'); } catch { /* not kept: it goes after January */ } redraw(); }}>Hide</button>
    </span>}>
      <div class="fx-stats">
        <Stat size="sm" value={<Amount value={sum.in} form="whole" tone="in" />} caption="Money in" />
        <Stat size="sm" value={<Amount value={sum.out} form="whole" tone="out" />} caption="Money out" />
        <Stat size="sm" value={<Amount value={kept} form="whole" sign tone="auto" />} caption={kept < 0 && !amountsHidden() ? 'More out than in' : 'Kept'} />
        {worth && <Stat size="sm" value={<Amount value={worth.to - worth.from} form="whole" sign tone="auto" />} caption="Net worth" />}
      </div>
      <HighlightRows list={list} see={see} />
    </Widget>
  );
}
