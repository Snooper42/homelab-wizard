// Investments' one trend line, and which accounts it adds up (the owner, Dec 2026: "one trend line that I can choose to only
// show one, two together, all three"). It starts at the first day every picked account had a real balance, so an account
// that came later is no cliff in it.
import { useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { Amount } from '../ui/Amount';
import { AreaChart } from '../ui/charts';
import { AcctMark } from '../Mark';
import { rateOf, worthOf, worthOn } from '../model';
import { amountsHidden, compact, dayShort, isoDay, money } from '../money';

const ranges: [string, string][] = [['1m', '1M'], ['3m', '3M'], ['ytd', 'YTD'], ['1y', '1Y'], ['all', 'All']];
const saved = 'homelab.finances.investrange';
const DAY = 86400000;
const at = (day: string) => Date.parse(day + 'T12:00:00');
/** How many days back a range goes; 0, all of it. */
const reach = (range: string, today: string) => ({ '1m': 30, '3m': 91, ytd: Math.max(2, Math.round((at(today) - at(today.slice(0, 4) + '-01-01')) / DAY)), all: 0 } as Record<string, number>)[range] ?? 365;
const firstOf = (a: finance.Account) => (a.history || []).map((p) => p.date).sort()[0];

/** The days the line is drawn on: evenly to today, from the range's start or, if later, the day every account had a balance. */
export function trendDays(accounts: finance.Account[], today: string, back: number): string[] {
  const first = accounts.map(firstOf).filter((d): d is string => !!d).sort().at(-1);
  if (!first || first >= today) return [];
  const from = back ? Math.max(at(first), at(today) - back * DAY) : at(first);
  const days = Math.round((at(today) - from) / DAY), n = Math.min(days, 60);
  return n < 2 ? [] : Array.from({ length: n + 1 }, (_, i) => (i === n ? today : isoDay(new Date(from + Math.round((i * days) / n) * DAY))));
}

/** What had been paid into these accounts by a day, in the plan's currency: nothing unless it was kept for each of them by then. */
export function paidInBy(v: finance.View, accounts: finance.Account[], day: string): number | undefined {
  let t = 0;
  for (const a of accounts) {
    const pt = (a.paidIn || []).filter((p) => p.date <= day).at(-1);
    if (!pt) return undefined;
    t += pt.amount * rateOf(v.plan, a);
  }
  return t;
}

/** A followed ticker's price on a day: that day's, or the last before it within a week (weekends, holidays). */
export function priceOn(w: finance.Watched, day: string): number | undefined {
  const pt = (w.history || []).filter((p) => p.date <= day).at(-1);
  return pt && at(day) - at(pt.date) <= 7 * DAY ? pt.amount : undefined;
}

/** The same money in a ticker instead: worth the same on the first day, and all put in or taken out since moved in or out at that
 *  day's price. Undefined when a price, or what was put in, isn't known all the way. */
export function sameMoneyIn(v: finance.View, accounts: finance.Account[], w: finance.Watched, days: string[], start: number): number[] | undefined {
  let put = paidInBy(v, accounts, days[0]), units = 0;
  const first = priceOn(w, days[0]);
  if (put === undefined || !first) return undefined;
  units = start / first;
  const moved = new Set(accounts.flatMap((a) => (a.paidIn || []).map((p) => p.date)));
  const out: number[] = [];
  for (const day of [...new Set([...moved, ...days])].filter((d) => d >= days[0]).sort()) {
    const price = priceOn(w, day), now = paidInBy(v, accounts, day);
    if (!price || now === undefined) return undefined;
    units += (now - put) / price;
    put = now;
    if (days.includes(day)) out.push(units * price);
  }
  return out;
}

const against = 'homelab.finances.investagainst';
/** What most people set their own against, offered before anything is followed. */
const market = { symbol: 'VOO', name: 'Vanguard S&P 500 ETF', currency: 'USD', dataSource: 'YAHOO' };

/** The accounts picked, none meaning all: from all, a tap shows that one alone; another adds to it; a tap again takes one off. */
export function toggled(picked: string[], id: string, of: number): string[] {
  const next = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id];
  return next.length === of ? [] : next;
}

export function AccountPicks({ v, accounts, picked, pick }: { v: finance.View; accounts: finance.Account[]; picked: string[]; pick: (ids: string[]) => void }) {
  if (accounts.length < 2) return null;
  return (
    <div class="fx-picks" role="group" aria-label="Accounts shown">
      <button type="button" class="fx-pick" aria-pressed={!picked.length} onClick={() => pick([])}><span>All accounts</span><Amount value={accounts.reduce((t, a) => t + worthOf(v, a), 0)} form="compact" /></button>
      {accounts.map((a) => <button key={a.id} type="button" class="fx-pick" data-account={a.id} aria-pressed={picked.includes(a.id)} onClick={() => pick(toggled(picked, a.id, accounts.length))}>
        <AcctMark a={a} size="sm" /><span>{a.name}</span><Amount value={worthOf(v, a)} form="compact" />
      </button>)}
    </div>
  );
}

/** One line: what the accounts given come to together. */
export function InvestTrend({ v, accounts, follow }: { v: finance.View; accounts: finance.Account[]; /** Follows a ticker (the Watchlist's), to be set against. */ follow?: (sym: app.AppSymbol) => Promise<void> }) {
  const [range, setRange] = useState(() => localStorage.getItem(saved) || '1y');
  const days = trendDays(accounts, v.today, reach(range, v.today));
  const values = days.map((d) => accounts.reduce((t, a) => t + (d === v.today ? worthOf(v, a) : worthOn(v, a, d)), 0));
  const by = values.length ? values[values.length - 1] - values[0] : 0;
  const share = values[0] ? Math.abs((by / values[0]) * 100).toFixed(1) + '%' : '';
  // What of it was put in, and what was made: once both ends of the line have it.
  const from = days.length ? paidInBy(v, accounts, days[0]) : undefined, to = paidInBy(v, accounts, v.today);
  const put = from !== undefined && to !== undefined && Math.abs(to - from) >= 0.5 ? to - from : undefined;
  const names = accounts.map((a) => a.name).join(' and ');
  // Set against a followed ticker, in the plan's own currency.
  const [other, setOther] = useState(() => localStorage.getItem(against) || '');
  const [said, setSaid] = useState('');
  const home = v.plan.currency || 'USD';
  const list = (v.plan.watch || []).filter((w) => (w.currency || home) === home);
  const w = list.find((x) => x.symbol === other);
  const offers = !!follow && home === market.currency && !(v.plan.watch || []).some((x) => x.symbol === market.symbol);
  const compare = async (symbol: string) => {
    setSaid('');
    if (symbol === market.symbol && offers) {
      setSaid('Looking…');
      try { await follow!(market); setSaid(''); } catch (e) { setSaid(String((e as Error)?.message || e)); return; }
    }
    setOther(symbol); localStorage.setItem(against, symbol);
  };
  const same = w && days.length ? sameMoneyIn(v, accounts, w, days, values[0]) : undefined;
  const was = w && days.length ? priceOn(w, days[0]) : undefined, is = w && priceOn(w, v.today);
  const ahead = same ? values[values.length - 1] - same[same.length - 1] : 0;
  return (
    <section class="fx-trend" aria-label="Trend">
      <div class="fx-trendhead">
        <span class="fx-trendby">{values.length ? <><Amount value={by} form="whole" sign tone="auto" />{!amountsHidden() && share && put === undefined && <span class={by < 0 ? 'fx-out' : 'fx-in'}> {by < 0 ? '−' : '+'}{share}</span>} <span class="fx-sub">since {dayShort(days[0])}</span></> : <span class="fx-sub">The line starts with the next balance</span>}</span>
        {values.length > 1 && (!!list.length || offers) && <select class="fx-reporttag fx-against" aria-label="Compare with" value={w ? w.symbol : ''} onChange={(e) => compare(e.currentTarget.value)}>
          <option value="">Compare</option>
          {offers && <option value={market.symbol}>S&P 500 (VOO)</option>}
          {list.map((x) => <option key={x.symbol} value={x.symbol}>{x.symbol === market.symbol ? 'S&P 500 (VOO)' : x.symbol}</option>)}
        </select>}
        <Segmented label="How far back" value={ranges.some(([k]) => k === range) ? range : '1y'} options={ranges} pick={(k) => { setRange(k); localStorage.setItem(saved, k); }} />
      </div>
      {put !== undefined && <p class="fx-sub fx-trendput">{put < 0 ? 'Taken out' : 'Put in'} <Amount value={Math.abs(put)} form="whole" /> · Gain <Amount value={by - put} form="whole" sign tone="auto" /></p>}
      {said && <p class="fx-sub fx-trendput" role="status">{said}</p>}
      {w && values.length > 1 && <p class="fx-sub fx-trendput fx-beside" title={`The same money in ${w.symbol} instead, by its price alone: the dividends it paid are not counted.`}>{same
        ? <><i class="fx-besidekey" aria-hidden="true" />In {w.symbol} <Amount value={same[same.length - 1]} form="whole" /> · You’re <Amount value={Math.abs(ahead)} form="whole" /> {ahead < 0 ? 'behind' : 'ahead'}</>
        : was && is ? (amountsHidden() ? '' : `${w.symbol} ${is < was ? '−' : '+'}${Math.abs((is / was - 1) * 100).toFixed(1)}% over the same days`)
          : `No ${w.symbol} prices back to ${dayShort(days[0])} yet`}</p>}
      {values.length > 1 && <AreaChart values={values} beside={same} zero={false} height={170} format={compact}
        xLabels={[{ i: 0, label: dayShort(days[0]) }, { i: values.length - 1, label: 'Today' }]}
        tip={(i) => <><div class="fx-caption">{i === values.length - 1 ? 'Today' : dayShort(days[i])}</div><Amount value={values[i]} form="full" />
          {same && <div class="fx-tiptotal"><span>In {w!.symbol}</span><Amount value={same[i]} form="whole" /></div>}
          {accounts.length > 1 && accounts.map((a) => <div key={a.id} class="fx-tiptotal"><span>{a.name}</span><Amount value={i === values.length - 1 ? worthOf(v, a) : worthOn(v, a, days[i])} form="whole" /></div>)}</>}
        label={`${names} from ${dayShort(days[0])}, to ${money(values[values.length - 1])} today`} />}
    </section>
  );
}

/** The picks and the line on their own, for accounts typed in with nothing read from Ghostfolio. */
export function InvestTrends({ v, accounts }: { v: finance.View; accounts: finance.Account[] }) {
  const [picked, pick] = useState<string[]>([]);
  if (!accounts.length) return null;
  return <div class="fx-portfolio"><AccountPicks v={v} accounts={accounts} picked={picked} pick={pick} /><div class="fx-portmain"><InvestTrend v={v} accounts={picked.length ? accounts.filter((a) => picked.includes(a.id)) : accounts} /></div></div>;
}
