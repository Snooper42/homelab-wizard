import { Card } from '../../parts/Card';
import { useHoverCard } from '../../parts/Hover';
import { Amount } from '../ui/Amount';
import { amountsHidden, compact, dayShort, type Lookup, money } from '../money';
import { type Safe, safeToSpend } from '../safe';

/** How it adds up: checking's lowest day ahead, less the cushion and what is on a card nothing pays. */
function Working({ s }: { s: Safe }) {
  return (
    <span class="fx-working">
      <span class="fx-workrow fx-workhead"><span>Checking’s lowest, {dayShort(s.day)}</span><Amount value={s.low} form="full" /></span>
      {s.cause && <span class="fx-workrow fx-sub"><span>After {s.cause}</span></span>}
      {!!s.cushion && <span class="fx-workrow"><span>Your cushion</span><Amount value={-s.cushion} form="full" /></span>}
      {s.cards.map((c) => <span key={c.name} class="fx-workrow"><span>{c.name}, no payment planned</span><Amount value={-c.amount} form="full" /></span>)}
      <span class="fx-workrow fx-workhead fx-workend"><span>{s.short && !amountsHidden() ? 'Short by' : 'Safe to spend'}</span><Amount value={s.short || s.free} form="full" tone={s.short ? 'warn' : ''} /></span>
      <span class="fx-sub fx-worknote">Your bills, saving and planned spending are out of it already.</span>
    </span>
  );
}

/** One line: what can go today, and what that is a day until the next paycheck. Its working on a tap. */
export function SafeWidget({ v, L }: { v: finance.View; L: Lookup }) {
  const s = safeToSpend(v, L);
  const { on, card, show } = useHoverCard<HTMLButtonElement>(s ? <Working s={s} /> : null, { wide: true });
  if (!s) return null;
  return (
    <Card kind="fx-widget spanall fx-safe">
      <button type="button" class="fx-safebtn" {...on} onClick={() => show(true)}>
        <span class="fx-safewords"><strong>Safe to spend</strong>
          <span class="fx-sub">{s.short && !amountsHidden() ? <>{compact(s.low)} on {dayShort(s.day)} is under your cushion</> : s.days > 1 ? <>{money(s.free / s.days)} a day until {dayShort(s.until)}</> : s.until ? 'Payday is tomorrow' : 'For the next three months'}</span></span>
        <span class="fx-figure"><Amount value={s.free} tone={s.short ? 'warn' : ''} /></span>
        <span class="sr">How it adds up</span>
      </button>
      {card}
    </Card>
  );
}
