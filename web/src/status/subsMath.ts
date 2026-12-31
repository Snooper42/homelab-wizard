// The Subscriptions page's sums, apart from its drawing so they can be checked under Node (app/preview/subs.mjs):
// the headline, the month beside it, each kind of app's share, and what could be saved, always adding up.

export interface Offer {
  /** The apps that together replace it, by ID. */
  apps: string[];
  replaces: string;
  /** Direct (the same thing), Equivalent (does the same job), or Library (your own media instead of a catalogue). */
  kind: string;
  monthly: number;
  annual: number;
  /** What it takes for the saving to be real. */
  condition: string;
  counted?: boolean;
}

export interface CatalogLike {
  apps: { id: string; name: string; category: string }[];
  categories: { id: string; label: string }[];
}

/** The paid service an offer replaces, by its name without the note in brackets: two apps that replace one service count it once. */
export const serviceOf = (o: Offer) => o.replaces.replace(/\s*\(.*\)$/, '').trim().toLowerCase();
export const isLibrary = (o: Offer) => o.kind === 'Library';

/** The offers, one per paid service, with every app that can stand in for it (any one of them does). Its price, kind
 * and condition are the row the computer counts (`counted`, so this page and Home's yearly figure agree), else the
 * dearest row's (a computer before it sent `counted`). */
export function perService(list: Offer[]): Offer[] {
  const out = new Map<string, Offer>();
  for (const o of list) {
    const k = serviceOf(o), had = out.get(k);
    if (!had) { out.set(k, { ...o, apps: [...o.apps] }); continue; }
    const apps = [...had.apps];
    for (const id of o.apps) if (!apps.includes(id)) apps.push(id);
    out.set(k, o.counted && !had.counted ? { ...o, apps } : { ...had, apps });
  }
  return [...out.values()];
}

/** One kind of app's share of the year, in the order the bar draws them. */
export interface Part { id: string; label: string; n: number }

export interface Summary {
  /** Replaced now, one per service, dearest first. */
  now: Offer[];
  /** Could replace too: not replaced yet, one per service. */
  more: Offer[];
  /** Replaced now and in the total: all of now, or all but your own media. */
  counted: Offer[];
  /** The headline: the year's saving, the sum of counted's years. */
  year: number;
  /** A month of it: the year over 12, so the two always agree (a service's monthly plan can cost more than a twelfth of its yearly). */
  month: number;
  /** Each kind of app's share; they add up to year. */
  parts: Part[];
  /** What the apps not running yet would save a year (your own media left out, as it is from year when not counted). */
  could: number;
  /** The services that make up could, dearest first. */
  couldList: Offer[];
}

/** The category an offer's saving is under: its first app's; your own media its own, whatever plays it. */
export const ownMedia: Part = { id: 'library', label: 'Your own media', n: 0 };
const categoryOf = (o: Offer, c: CatalogLike | null): { id: string; label: string } => {
  if (isLibrary(o)) return ownMedia;
  const id = c?.apps.find((a) => a.id === o.apps[0])?.category || 'other';
  return { id, label: c?.categories.find((x) => x.id === id)?.label || 'Other' };
};

/** A service priced only by the year (no monthly plan) is a twelfth of it a month. */
export function priced(list: Offer[]): Offer[] {
  return list.filter((o) => Number.isFinite(o.annual))
    .map((o) => ({ ...o, monthly: Number.isFinite(o.monthly) && o.monthly > 0 ? o.monthly : o.annual / 12 }))
    .sort((a, b) => b.annual - a.annual);
}

/** The page's sums. countOwn: your own media counts in the total (off by default, as Home's yearly figure). */
export function summarize(offers: Offer[] | null, running: Set<string>, catalog: CatalogLike | null, countOwn = false): Summary {
  const list = priced(offers || []);
  const runs = (o: Offer) => o.apps.every((id) => running.has(id));
  const now = perService(list.filter(runs));
  const replaced = new Set(now.map(serviceOf));
  const more = perService(list.filter((o) => !runs(o) && !replaced.has(serviceOf(o))));
  const inTotal = (o: Offer) => countOwn || !isLibrary(o);
  const counted = now.filter(inTotal);
  const year = counted.reduce((t, o) => t + o.annual, 0);
  const byCat = new Map<string, Part>();
  for (const o of counted) {
    const c = categoryOf(o, catalog);
    const p = byCat.get(c.id) || { id: c.id, label: c.label, n: 0 };
    p.n += o.annual;
    byCat.set(c.id, p);
  }
  const couldList = more.filter(inTotal);
  return {
    now, more, counted, year, month: year / 12,
    parts: [...byCat.values()].sort((x, y) => y.n - x.n),
    could: couldList.reduce((t, o) => t + o.annual, 0),
    couldList,
  };
}

/** A paid program and the free ones that stand in for it on your computer (docs/Free Software.md). */
export interface FreeOffer { replaces: string; group: string; monthly: number; annual: number; apps: { name: string; url: string; here: boolean }[]; used: boolean }
/** Creative Cloud Pro's year: several Adobe programs never cost more than all of them (as internal/savings.AdobeAll). */
export const adobeAll = 779.88;
/** The programs by group, in the list's order, each group with what those used save a year. */
export function freeGroups(list: FreeOffer[]): { label: string; rows: FreeOffer[]; year: number }[] {
  const out = new Map<string, FreeOffer[]>();
  for (const f of list) out.set(f.group, [...(out.get(f.group) || []), f]);
  return [...out].map(([label, rows]) => {
    const sum = rows.filter((f) => f.used).reduce((t, f) => t + f.annual, 0);
    return { label, rows, year: label === 'Adobe' ? Math.min(sum, adobeAll) : sum };
  });
}

/** A shorter name for a service whose own is long or reads as a web address (the owner, Nov 29). The full name stays
 * in the row's hover. */
const shortNames: Record<string, string> = {
  'google home premium standard (formerly nest aware)': 'Nest Aware / Google Home',
  'google home premium standard': 'Nest Aware / Google Home',
  'changedetection.io (hosted)': 'changedetection.io Cloud',
  'changedetection.io': 'changedetection.io Cloud',
};
/** A plan's words after a service's name ("UptimeRobot Solo", "ngrok Hobbyist"): left off its monogram, which names the service. */
const planWords = new Set(['solo', 'hobbyist', 'starter', 'core', 'vip', 'complete', 'premium', 'plus', 'pro', 'household', 'hosted', 'paid', 'plan']);
/** The service alone, for its mark's letters: no "(No Ads)" and no plan words at its end, never empty ("Pro" stays). */
export const markName = (replaces: string): string => {
  const w = replaces.replace(/\s*\([^)]*\)/g, '').trim().split(/\s+/);
  while (w.length > 1 && planWords.has(w[w.length - 1].toLowerCase())) w.pop();
  return w.join(' ');
};
export const shortName = (replaces: string): string => shortNames[replaces.trim().toLowerCase()] || replaces.replace(/\s*\(.*\)$/, '');

/** What the apps have saved since the first record, at most the last 365 days (the record itself goes back little
 * further): each day counts its yearly figure over 365, and a day with none the one before it. `since` is '' once a
 * whole year is counted, and null is a record under a week old, which says too little. With your own media left out, only
 * the nights that kept it apart count (a record from before that can't say). */
export function savedSoFar(history: { date: string; annual: number; library?: number }[], countOwn: boolean, today: string): { total: number; since: string } | null {
  const at = (day: string) => Date.parse(day + 'T12:00:00Z') / 864e5;
  const pts = history.filter((p) => p.date <= today && (countOwn || p.library !== undefined))
    .map((p) => ({ date: p.date, annual: p.annual - (countOwn ? 0 : p.library!) })).sort((a, b) => a.date.localeCompare(b.date));
  if (!pts.length || at(today) - at(pts[0].date) < 6) return null;
  const from = Math.max(at(pts[0].date), at(today) - 364);
  let total = 0;
  pts.forEach((p, i) => { total += Math.max(0, (pts[i + 1] ? at(pts[i + 1].date) : at(today) + 1) - Math.max(at(p.date), from)) * p.annual / 365; });
  return { total, since: at(today) - at(pts[0].date) >= 364 ? '' : pts[0].date };
}
