import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { dayShort, money, plural } from '../money';

/** A month as YYYY-MM in words: its year said when it isn't this one. */
export const monthName = (m: string, today: string) => new Date(+m.slice(0, 4), +m.slice(5, 7) - 1, 1).toLocaleDateString(undefined, m.slice(0, 4) === today.slice(0, 4) ? { month: 'long' } : { month: 'long', year: 'numeric' });

/** Checking month by month for a year: what comes in and goes out, where it ends, and its lowest day (yellow under the cushion, red below zero). */
export function YearAheadWidget({ v, tryChange }: { v: finance.View; /** Opens Try a change. */ tryChange?: () => void }) {
  const months = v.months || [];
  if (months.length < 2) return null;
  const cushion = v.plan.cushion || 0;
  return (
    <Widget title="The year ahead" span="all" kind="fx-yearahead" actions={tryChange && <button type="button" class="small" onClick={tryChange}>Try a change</button>}>
      <table class="fx-holdings fx-yeartable" aria-label="Checking month by month for the year ahead">
        <thead><tr><th scope="col">Month</th><th scope="col" class="n">Comes in</th><th scope="col" class="n">Goes out</th><th scope="col" class="n">Ends at</th><th scope="col" class="n">Lowest</th></tr></thead>
        <tbody>
          {months.map((m, i) => {
            const tone = m.low < 0 ? 'out' : m.low < cushion ? 'warn' : '';
            return (
              <tr key={m.month}>
                <th scope="row">{monthName(m.month, v.today)}<span class="fx-sub">{[i === 0 && m.month === v.today.slice(0, 7) ? 'From today' : '', m.paychecks ? plural(m.paychecks, 'paycheck') : ''].filter(Boolean).join(' · ')}</span></th>
                <td class="n" data-label="Comes in"><Amount value={m.in} form="full" tone={m.in ? 'in' : ''} /></td>
                <td class="n" data-label="Goes out" title={m.saved >= 0.005 ? `${money(m.saved)} of it saved` : undefined}><Amount value={m.out} form="full" /></td>
                <td class="n" data-label="Ends at"><Amount value={m.end} form="full" tone={m.end < 0 ? 'out' : ''} /></td>
                <td data-label="Lowest" class={'n fx-yearlow' + (tone ? ' fx-' + tone : '')} title={`On ${dayShort(m.lowDate)}`}><Amount value={m.low} form="full" tone={tone} /></td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </Widget>
  );
}
