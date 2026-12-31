import { covered, sentence, veil } from '../ui/veil';
import { useState } from 'preact/hooks';
import { Amount, Stat } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { AcctMark } from '../Mark';
import { fire } from '../fire';
import { month, todayOf } from '../model';
import { amountsHidden, compact, currencySign, type Lookup, monthName, parseAmount, whole, dotted } from '../money';

/** "Mar 2041", n months from a day. */
const when = (day: string, n: number) => { const d = new Date(+day.slice(0, 4), +day.slice(5, 7) - 1 + n, 1); return `${monthName(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-01`).slice(0, 3)} ${d.getFullYear()}`; };

type Typed = 'withdraw' | 'growth' | 'fireSpend' | 'fireSave';

/** Financial independence: how far there and about when, in short figures; what it counts (which accounts, a month's
 * spending, what is put by) the plan's own until another is typed, with Reset to actual back to it. */
export function FireWidget({ v, L, keep, tryChange }: { v: finance.View; L: Lookup; keep?: (plan: finance.Plan) => Promise<boolean>; tryChange?: () => void }) {
  const m = month(v, L), p = v.plan;
  const withdraw = p.withdraw || 4, growth = p.growth || 5;
  const [problem, setProblem] = useState('');
  const [open, setOpen] = useState(false);
  const could = (p.accounts || []).filter((a) => ['investment', 'retirement', 'savings'].includes(a.kind));
  const usual = could.filter((a) => a.kind !== 'savings').map((a) => a.id);
  const counted = p.fireAccounts?.length ? p.fireAccounts : usual;
  const have = could.filter((a) => counted.includes(a.id)).reduce((t, a) => t + todayOf(v, a), 0);
  const actualSave = m.saved + m.viaPay;
  const spend = p.fireSpend || m.spent, monthly = p.fireSave ?? actualSave;
  if (spend <= 0) return null;
  const f = fire(spend * 12, have, monthly, withdraw, growth);
  const share = Math.min(100, (have / f.target) * 100);
  const own = !!p.fireAccounts?.length || !!p.fireSpend || (p.fireSave !== undefined && p.fireSave !== null);
  const set = (key: Typed, text: string, lo: number, hi: number) => {
    const n = parseAmount(text);
    if (isNaN(n) || n < lo || n > hi || ((key === 'withdraw' || key === 'fireSpend') && n === 0)) {
      setProblem(key === 'withdraw' ? 'A share to spend a year is more than 0 and at most 20%.' : key === 'growth' ? 'Growth a year is between -10% and 20%.' : key === 'fireSpend' ? 'Type what a month costs.' : 'What is put by is nothing or more.');
      return;
    }
    setProblem('');
    keep!({ ...p, [key]: n });
  };
  const count = (id: string, on: boolean) => {
    const next = on ? [...counted, id] : counted.filter((x) => x !== id);
    if (!next.length) { setProblem('Count at least one account.'); return; }
    setProblem('');
    const same = next.length === usual.length && next.every((x) => usual.includes(x));
    keep!({ ...p, fireAccounts: same ? undefined : next });
  };
  const range = f.sooner !== null && f.later !== null && f.sooner !== f.later ? `${when(v.today, f.sooner)} at ${growth + 2}% growth, ${when(v.today, f.later)} at ${growth - 2}%` : undefined;
  return (
    <Widget title="Financial independence" span="all" kind="fx-fire" actions={(keep || tryChange) && <>
      {tryChange && <button type="button" class="small" onClick={tryChange}>Try a change</button>}
      {keep && <button type="button" class="small" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Done' : 'What it counts'}</button>}
    </>}>
      <Stat value={dotted(`${Math.round(share)}%`)} caption="Of the way there" aside={<div class="fx-right fx-firewhen" role="status" title={range}>
        <strong>{f.months === 0 ? 'There already' : f.months === null ? 'Not within 100 years' : `About ${when(v.today, f.months)}`}</strong>
        <div class="fx-sub">An estimate, not advice</div></div>} />
      <span class="fx-budgetbar" role="img" aria-label={`${compact(have)} of ${compact(f.target)}`}><span style={{ width: `${Math.max(share, have > 0 ? 1 : 0)}%` }} /></span>
      <p class="fx-firesays fx-sub"><span class="fx-firehave">{sentence(() => `${compact(have)} of ${compact(f.target)}`)}<span class="sep"> · </span></span>{covered(() => compact(spend * 12))} a year to live on · {covered(() => compact(monthly))} a month put by</p>
      {keep && open && <div class="fx-firecounts">
        <ul class="fx-fireaccts" aria-label="Accounts it counts">
          {could.map((a) => <li key={a.id}><label class="fcheckbox"><input type="checkbox" checked={counted.includes(a.id)} onChange={(e) => count(a.id, (e.target as HTMLInputElement).checked)} /> <AcctMark a={a} size="sm" /> {a.name} <span class="fx-sub"><Amount value={todayOf(v, a)} form="whole" /></span></label></li>)}
        </ul>
        <div class="fx-fireset">
          {veil(() => <>
            <label>Spending {currencySign()}<input class="wide" inputmode="decimal" aria-label="Spending a month" value={String(Math.round(spend))} onChange={(e) => set('fireSpend', (e.target as HTMLInputElement).value, 0, 1e9)} /> a month</label>
            <label>Put by {currencySign()}<input class="wide" inputmode="decimal" aria-label="Put by a month" value={String(Math.round(monthly))} onChange={(e) => set('fireSave', (e.target as HTMLInputElement).value, 0, 1e9)} /> a month</label>
          </>)}
          <label>Draw <input inputmode="decimal" aria-label="Share to spend a year, %" value={String(withdraw)} onChange={(e) => set('withdraw', (e.target as HTMLInputElement).value, 0, 20)} />% a year</label>
          <label title="After rising prices">Growth <input inputmode="decimal" aria-label="Growth a year after rising prices, %" value={String(growth)} onChange={(e) => set('growth', (e.target as HTMLInputElement).value, -10, 20)} />% a year</label>
          {own && <button type="button" class="small" title={`Your plan's own: ${whole(m.spent)} a month spent, ${whole(actualSave)} put by`} onClick={() => { setProblem(''); keep!({ ...p, fireAccounts: undefined, fireSpend: undefined, fireSave: undefined }); }}>Reset to actual</button>}
          {problem && <span class="formerr bad" role="alert">{problem}</span>}
        </div>
      </div>}
    </Widget>
  );
}
