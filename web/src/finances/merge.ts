// A save of the plan after something else saved it (another device, or logos being fetched): both changes are kept when they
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

/** Whether a save was refused because the plan changed after it was read (finance.ErrChanged). */
export const changedElsewhere = (e: unknown) => /changed on another device/.test(String((e as Error | null)?.message ?? e));
