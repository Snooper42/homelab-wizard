// Investments' trends, one an account (the owner, Dec 2026: all in one line said nothing of any): each on its own scale,
// from its first real balance, so none starts flat and ends in a cliff. A tap leaves only that account's holdings below.
import { useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { Amount } from '../ui/Amount';
import { AreaChart } from '../ui/charts';
import { AcctMark } from '../Mark';
import { worthOf, worthOn } from '../model';
import { amountsHidden, compact, dayShort, isoDay, money } from '../money';

const ranges: [string, string, number][] = [['3m', '3M', 91], ['1y', '1Y', 365], ['all', 'All', 0]];
const saved = 'homelab.finances.investrange';
const DAY = 86400000;
const at = (day: string) => Date.parse(day + 'T12:00:00');

/** The days a trend is drawn on: evenly from its first real balance, or the range's start if later, to today. */
export function trendDays(a: finance.Account, today: string, back: number): string[] {
  const first = (a.history || []).map((p) => p.date).sort()[0];
  if (!first || first >= today) return [];
  const from = back ? Math.max(at(first), at(today) - back * DAY) : at(first);
  const days = Math.round((at(today) - from) / DAY), n = Math.min(days, 36);
  return n < 2 ? [] : Array.from({ length: n + 1 }, (_, i) => (i === n ? today : isoDay(new Date(from + Math.round((i * days) / n) * DAY))));
}

export function InvestTrends({ v, accounts, picked, pick }: { v: finance.View; accounts: finance.Account[]; picked?: string; pick?: (id: string) => void }) {
  const [range, setRange] = useState(() => localStorage.getItem(saved) || '1y');
  const back = (ranges.find(([k]) => k === range) || ranges[1])[2];
  if (!accounts.length) return null;
  const hidden = amountsHidden();
  return (
    <section class="fx-trends" aria-label="Each account's trend">
      <div class="fx-trendshead"><h3>By account</h3>
        <Segmented label="How far back" value={range} options={ranges.map(([k, t]) => [k, t])} pick={(k) => { setRange(k); localStorage.setItem(saved, k); }} /></div>
      <div class="fx-trendgrid">
        {accounts.map((a) => {
          const now = worthOf(v, a), days = trendDays(a, v.today, back);
          const values = days.map((d) => (d === v.today ? now : worthOn(v, a, d)));
          const by = values.length ? now - values[0] : 0, share = values.length && values[0] ? Math.abs((by / values[0]) * 100).toFixed(1) + '%' : '';
          const body = <>
            <span class="fx-trendwho"><AcctMark a={a} size="sm" /><strong>{a.name}</strong></span>
            <span class="fx-trendfig"><Amount value={now} form="full" /></span>
            <span class="fx-trendby">{values.length ? <><Amount value={by} form="whole" sign tone="auto" />{!hidden && share && <span class={by < 0 ? 'fx-out' : 'fx-in'}> {by < 0 ? '−' : '+'}{share}</span>} <span class="fx-sub">since {dayShort(days[0])}</span></> : <span class="fx-sub">Its line starts with its next balance</span>}</span>
          </>;
          return (
            <div key={a.id} class={'fx-trend' + (picked === a.id ? ' on' : '')} data-account={a.id}>
              {pick ? <button type="button" class="fx-trendbtn" aria-pressed={picked === a.id} title={picked === a.id ? 'Show every holding' : `Only ${a.name}'s holdings`} onClick={() => pick(picked === a.id ? '' : a.id)}>{body}</button> : <div class="fx-trendbtn">{body}</div>}
              {values.length > 1 && <AreaChart values={values} zero={false} axis={false} height={84} format={compact}
                xLabels={[{ i: 0, label: dayShort(days[0]) }, { i: values.length - 1, label: 'Today' }]}
                tip={(i) => <><div class="fx-caption">{i === values.length - 1 ? 'Today' : dayShort(days[i])}</div><Amount value={values[i]} form="full" /></>}
                label={`${a.name} from ${dayShort(days[0])}, to ${money(now)} today`} />}
            </div>
          );
        })}
      </div>
    </section>
  );
}
