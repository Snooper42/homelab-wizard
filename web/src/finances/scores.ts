// Credit scores as they are typed in: whose, of which kind, and how they have gone.
import { daysBetween, type Lookup } from './money';

/** One person's scores of one kind, oldest first: kinds weigh things differently, so they never share a trend. */
export interface ScoreLine { key: string; who: string; name: string; kind: string; list: finance.Score[] }

export const kindName = (kind?: string) => (kind === 'fico' ? 'FICO' : kind === 'vantage' ? 'VantageScore' : '');

export const whoName = (who: string, L: Lookup) => L.person[who]?.name || who;

export function scoreLines(plan: finance.Plan, L: Lookup): ScoreLine[] {
  const lines = new Map<string, ScoreLine>();
  for (const s of [...(plan.scores || [])].sort((a, b) => a.on.localeCompare(b.on))) {
    const key = `${s.who.toLowerCase()}|${s.kind || ''}`;
    if (!lines.has(key)) lines.set(key, { key, who: s.who, name: whoName(s.who, L), kind: s.kind || '', list: [] });
    lines.get(key)!.list.push(s);
  }
  const place = (l: ScoreLine) => { const i = (plan.people || []).findIndex((p) => p.id === l.who); return i < 0 ? 99 : i; };
  return [...lines.values()].sort((a, b) => place(a) - place(b) || a.name.localeCompare(b.name) || a.kind.localeCompare(b.kind));
}

/** Where a score stands, in the words of whoever makes it (FICO's when the kind isn't known). */
export function bandOf(score: number, kind?: string): string {
  const bands: [number, string][] = kind === 'vantage'
    ? [[781, 'Excellent'], [661, 'Good'], [601, 'Fair'], [500, 'Poor'], [0, 'Very poor']]
    : [[800, 'Exceptional'], [740, 'Very good'], [670, 'Good'], [580, 'Fair'], [0, 'Poor']];
  return bands.find(([from]) => score >= from)![1];
}

/** The scores spread over time, so a long gap looks like one; each step says the score it is nearest after. */
export function scoreSteps(list: finance.Score[]): { values: number[]; from: finance.Score[]; marks: number[] } {
  if (list.length < 2) return { values: list.map((s) => s.score), from: list, marks: [] };
  const days = daysBetween(list[0].on, list[list.length - 1].on);
  const n = Math.min(240, Math.max(list.length * 4, days));
  const at = list.map((s) => Math.round((daysBetween(list[0].on, s.on) / days) * n));
  const values: number[] = [], from: finance.Score[] = [];
  for (let i = 0, k = 0; i <= n; i++) {
    while (k < list.length - 2 && i >= at[k + 1]) k++;
    const span = at[k + 1] - at[k] || 1, t = Math.max(0, Math.min(1, (i - at[k]) / span));
    values.push(list[k].score + (list[k + 1].score - list[k].score) * t);
    from.push(t >= 0.5 ? list[k + 1] : list[k]);
  }
  return { values, from, marks: at };
}
