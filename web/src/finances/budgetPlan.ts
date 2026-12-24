// What a typical month has left to budget: the pay, less what is saved, the bills no budget covers, and the budgets.
import { categoryFor } from './guessCategory';
import { kindNames, month } from './model';
import { type Lookup, perMonth } from './money';

export interface BudgetPlan { in: number; bills: number; saved: number; budgets: number; left: number }

export function leftToBudget(v: finance.View, L: Lookup, ledger?: finance.Ledger | null): BudgetPlan | null {
  const m = month(v, L);
  if (!(m.in > 0) || !v.plan.budgets?.length) return null;
  const parent = new Map((v.categories || []).map((c) => [c.name.toLowerCase(), c.parent?.toLowerCase()]));
  const has = new Set(v.plan.budgets.map((b) => b.category.toLowerCase()));
  const covered = (c: string) => has.has(c.toLowerCase()) || has.has(parent.get(c.toLowerCase()) || '');
  const bills = m.list.reduce((t, { payment: x, amount }) => {
    // What a card is paid for was spent somewhere: it is budgeted there.
    if (x.kind === 'cards') return t;
    const c = categoryFor({ payee: x.name, amount: -x.amount, account: x.from || v.checking }, v.plan, v.categories || [], ledger, x) || kindNames.find(([k]) => k === x.kind)?.[1];
    return c && covered(c) ? t : t + amount;
  }, 0);
  // A category's budget is part of its group's, when both have one.
  const budgets = v.plan.budgets.reduce((t, b) => (has.has(parent.get(b.category.toLowerCase()) || '') ? t
    : t + b.amount * (b.per === 'paycheck' ? perMonth({ every: 'paycheck', start: '' }, v.plan.people, v.checking) : 1)), 0);
  return { in: m.in, bills, saved: m.saved, budgets, left: m.in - bills - m.saved - budgets };
}
