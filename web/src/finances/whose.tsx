import { useState } from 'preact/hooks';
import { Segmented } from '../parts/Segmented';
import { perMonth } from './money';

// Mine, Yours, Ours: each account is one person's, or everyone's (Account.whose left out).

const kept = 'homelab-fin-whose';

/** The view with only the accounts of the person picked ('' everyone's own and shared, 'ours' the shared ones). For reading
 * only: a plan saved from it would drop the other accounts. */
export function onlyOf(v: finance.View, who: string): finance.View {
  if (!who) return v;
  return { ...v, plan: { ...v.plan, accounts: (v.plan.accounts || []).filter((a) => (a.whose || 'ours') === who) } };
}

/** Whose accounts a page shows, kept from page to page; offered once an account is marked as someone's. */
export function useWhose(v: finance.View) {
  const people = v.plan.people || [];
  const marked = (v.plan.accounts || []).some((a) => a.whose);
  const [was, set] = useState(() => { try { return localStorage.getItem(kept) || ''; } catch { return ''; } });
  const who = marked && (was === 'ours' || people.some((p) => p.id === was)) ? was : '';
  const pick = (k: string) => { set(k); try { localStorage.setItem(kept, k); } catch { /* kept until the window closes */ } };
  const picker = marked ? <div class="fx-whose"><Segmented label="Whose accounts" value={who} pick={pick}
    options={[['', 'All'], ...people.map((p): [string, string] => [p.id, p.name]), ['ours', 'Shared']]} /></div> : null;
  return { who, shown: onlyOf(v, who), picker };
}

export interface Part { id: string; name: string; share: number; amount: number }

/** The bills paid from shared accounts and what the shared goals want, a month, and each person's part of them. */
export function sharedParts(v: finance.View): { bills: number; goals: number; parts: Part[] } {
  const people = v.plan.people || [];
  const shared = new Set((v.plan.accounts || []).filter((a) => !a.whose).map((a) => a.id));
  const bills = (v.plan.payments || []).filter((x) => !x.to && !x.payer && shared.has(x.from || v.checking))
    .reduce((t, x) => t + x.amount * perMonth(x.schedule, people, v.checking), 0);
  const plans = v.plan.goals || [];
  const goals = (v.goals || []).filter((g) => (plans.find((x) => x.id === g.id)?.shares || []).some((s) => shared.has(s.account)))
    .reduce((t, g) => t + (g.needsMonth || 0), 0);
  const income = people.map((p) => p.net * perMonth(p.schedule));
  const all = income.reduce((t, n) => t + n, 0);
  const total = bills + goals;
  const parts = people.map((p, i) => {
    const share = v.plan.split === 'income' && all > 0 ? income[i] / all : 1 / people.length;
    return { id: p.id, name: p.name, share, amount: Math.round(total * share * 100) / 100 };
  });
  // The cent rounding leaves goes to the first, so the parts always add up.
  if (parts.length) parts[0].amount = Math.round((parts[0].amount + Math.round(total * 100) / 100 - parts.reduce((t, x) => t + x.amount, 0)) * 100) / 100;
  return { bills, goals, parts };
}
