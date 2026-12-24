import { amountsHidden } from '../money';
import { Row, Rows } from '../../parts/Row';
import { Segmented } from '../../parts/Segmented';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { Who } from '../Mark';
import type { Lookup } from '../money';
import { sharedParts } from '../whose';

/** Shared bills and goals a month, and each person's part: evenly, or by what each takes home. */
export function FairWidget({ v, L, keep }: { v: finance.View; L: Lookup; keep?: (plan: finance.Plan) => Promise<boolean> }) {
  const { bills, goals, parts } = sharedParts(v);
  if (parts.length < 2 || bills + goals <= 0) return null;
  const by = v.plan.split || '';
  return (
    <Widget title="Shared, each month" span="all" kind="fx-fair"
      actions={keep && <Segmented label="Split" value={by} pick={(k) => { if (k !== by) void keep({ ...v.plan, split: k || undefined }); }} options={[['', 'Evenly'], ['income', 'By income']]} />}>
      <Rows kind="fx-rows">
        {parts.map((p) => <Row key={p.id} lead={<Who name={p.name} n={L.order[p.id] ?? 0} />} title={p.name} sub={amountsHidden() ? undefined : `${Math.round(p.share * 100)}%`} when={<Amount value={p.amount} form="full" />} whenPlain />)}
      </Rows>
      <p class="fx-sub"><Amount value={bills} form="full" /> in bills{goals > 0 && <> · <Amount value={goals} form="full" /> toward goals</>}</p>
    </Widget>
  );
}
