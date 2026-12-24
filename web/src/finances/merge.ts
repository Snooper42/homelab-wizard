// A save of the plan, or of the transactions, after something else saved it (another device, or logos being fetched): both changes are kept when they
// are to different parts of it. Budgets typed on a phone were refused because the Mac had kept a logo meanwhile.
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** latest with what mine changed since base, or null when both changed the same part: that one is for its owner to look at. */
export function mergePlan(base: finance.Plan, mine: finance.Plan, latest: finance.Plan): finance.Plan | null {
  const was = base as unknown as Record<string, unknown>, my = mine as unknown as Record<string, unknown>;
  const now = latest as unknown as Record<string, unknown>, out = { ...now };
  for (const k of new Set([...Object.keys(was), ...Object.keys(my)])) {
    if (k === 'rev' || same(my[k], was[k]) || same(my[k], now[k])) continue;
    if (!same(now[k], was[k])) return null;
    out[k] = my[k];
  }
  return out as unknown as finance.Plan;
}

/** latest with what mine did to base's transactions: added, changed or taken out, one at a time. None when both did something
 * to the same one, or both added what may be the same one (a bill added on two devices): never counted twice, never lost. */
export function mergeLedger(base: finance.Ledger, mine: finance.Ledger, latest: finance.Ledger): finance.Ledger | null {
  type Tx = finance.Transaction;
  const was = new Map((base.transactions || []).map((t) => [t.id, t])), now = new Map((latest.transactions || []).map((t) => [t.id, t]));
  const mineToo = new Map((mine.transactions || []).filter((t) => t.id).map((t) => [t.id, t]));
  const alike = (t: Tx) => [t.date, t.account, t.to || '', Math.round(t.amount * 100)].join('|');
  const theirs = new Set([...now.values()].filter((t) => !was.has(t.id)).map(alike));
  const put = new Map<string, Tx | null>(), more: Tx[] = [];
  for (const [id, t] of was) {
    const my = mineToo.get(id), cur = now.get(id);
    if (same(my, t) || same(my, cur)) continue;
    if (!same(cur, t)) return null;
    put.set(id, my || null);
  }
  for (const t of mine.transactions || []) {
    if (t.id && (was.has(t.id) || now.has(t.id))) continue;
    if (theirs.has(alike(t))) return null;
    more.push(t);
  }
  return { ...latest, transactions: [...(latest.transactions || []).flatMap((t) => { const p = put.get(t.id); return p === undefined ? [t] : p ? [p] : []; }), ...more] };
}

/** Whether a save was refused because the plan changed after it was read (finance.ErrChanged). */
export const changedElsewhere = (e: unknown) => /changed on another device/.test(String((e as Error | null)?.message ?? e));
