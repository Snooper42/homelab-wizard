// What an account holds today, in the plan's currency. Apart from model.ts, so sums over it run without a page.

/** How much of the plan's currency one of an account's is (its rate); 1 for the plan's own. */
export function rateOf(plan: finance.Plan, a?: finance.Account): number {
  const c = a?.currency?.toUpperCase();
  return (c && plan.rates?.[c]) || 1;
}

/** Each account today (as typed in, with what has happened since), in the plan's currency: what is there, or for a card or loan what is owed. */
export const todayOf = (v: finance.View, a: finance.Account): number => v.start?.[a.id] ?? (a.kind === 'card' ? a.balance + (a.pending || 0) : a.balance) * rateOf(v.plan, a);
