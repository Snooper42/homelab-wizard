import { CategoryPick } from '../CategoryPick';
import { type EditProps, money2 } from './shared';

/** A card's rewards as they are typed: a category ("" for everything else) and its percent. */
export interface RewardRow { category: string; percent: string }

export const rewardRows = (a?: finance.Account): RewardRow[] => (a?.rewards || []).map((r) => ({ category: r.category || '', percent: money2(r.percent).replace(/\.00$/, '') }));

/** What a card gives back: on everything, and more on some categories. */
export function Rewards({ rows, set, categories }: { rows: RewardRow[]; set: (rows: RewardRow[]) => void; categories: EditProps['categories'] }) {
  const put = (i: number, r: Partial<RewardRow>) => set(rows.map((x, j) => (j === i ? { ...x, ...r } : x)));
  if (!rows.length) return <p class="fx-extras"><button type="button" class="small" title="Finances says which card gives the most" onClick={() => set([{ category: '', percent: '' }])}>Add its rewards</button></p>;
  const spend = (categories || []).filter((c) => !c.income);
  return (
    <>
      <h3 class="formsub">Rewards</h3>
      {rows.map((r, i) => (
        <div class="dedrow fx-reward" key={i}>
          <CategoryPick category={r.category} options={[...new Set([...spend.map((c) => c.name), r.category].filter(Boolean))]} categories={categories} label={`Reward ${i + 1}, on`} none="Everything else" pick={(k) => put(i, { category: k })} />
          <span class="moneyfield"><input aria-label={`Reward ${i + 1}, percent back`} inputmode="decimal" value={r.percent} placeholder="3" onInput={(e) => put(i, { percent: e.currentTarget.value })} /><span aria-hidden="true">%</span></span>
          <button type="button" class="small" aria-label={`Remove reward ${i + 1}`} onClick={() => set(rows.filter((_, j) => j !== i))}>Remove</button>
        </div>
      ))}
      <p><button type="button" class="small addded" onClick={() => set([...rows, { category: spend.find((c) => c.parent && !rows.some((r) => r.category === c.name))?.name || '', percent: '' }])}>Add a category</button></p>
    </>
  );
}
