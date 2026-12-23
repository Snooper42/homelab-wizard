import { Mark, brandOf } from '../Mark';
import { bestCards, percentText } from '../rewards';
import { Widget } from '../ui/Widget';

/** Which card to use for what: only once two have their rewards typed in. */
export function BestCardWidget({ v, open }: { v: finance.View; open: (id: string) => void }) {
  const accounts = v.plan.accounts || [];
  if (accounts.filter((a) => a.kind === 'card' && a.rewards?.length).length < 2) return null;
  const rows = bestCards(accounts, v.categories);
  if (!rows.length) return null;
  return (
    <Widget title="Best card for" span="all" kind="fx-bestcards">
      <ul class="fx-reclist">
        {rows.map((r) => <li key={r.category}>
          <button type="button" class="fx-recface" title="Open the card" onClick={() => open(r.card.id)}>
            <Mark brand={brandOf(r.card.institution, r.card.name, 'card')} kind="card" name={r.card.name} />
            <span class="fx-recname"><strong>{r.category || 'Everything else'}</strong><span class="muted">{r.card.name}</span></span>
            <span class="fx-bestpct">{percentText(r.percent)}</span>
          </button>
        </li>)}
      </ul>
    </Widget>
  );
}
