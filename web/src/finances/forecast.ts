// Changes being tried on Paychecks, on top of the plan and not in it: a sofa, a raise, more into savings. They are this
// window's own, gone when it closes, until Keep them puts them in the plan.
import { useEffect, useState } from 'preact/hooks';

export interface Try {
  /** Its name on its chip, and how much: money in a plus, money out a minus. */
  name: string;
  amount: number;
  /** When it is, in a few words: "Nov 20", "each month". */
  when: string;
  /** The plan with it in. */
  change: (plan: finance.Plan) => finance.Plan;
}

let tries: Try[] = [];
const watching = new Set<(t: Try[]) => void>();
const set = (t: Try[]) => { tries = t; watching.forEach((w) => w(t)); };

export const addTry = (t: Try) => set([...tries, t]);
export const dropTry = (t: Try) => set(tries.filter((x) => x !== t));
export const clearTries = () => set([]);

/** The plan with every change tried in it, in the order they were added. */
export const withTries = (plan: finance.Plan, list: Try[]) => list.reduce((p, t) => t.change(p), plan);

/** The changes being tried, read again as they change. */
export function useTries(): Try[] {
  const [now, setNow] = useState(tries);
  useEffect(() => { watching.add(setNow); setNow(tries); return () => { watching.delete(setNow); }; }, []);
  return now;
}
