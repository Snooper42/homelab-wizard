// What each card gives back, as the household typed it in once, and the one that gives the most on a category.

/** A card's percent back on a category: its own, else its group's, else on everything else; 0 when it says none. */
export function backOn(a: finance.Account, category: string, categories: finance.Category[]): number {
  const all = a.rewards || [], on = (c?: string) => (c ? all.find((r) => r.category && r.category.toLowerCase() === c.toLowerCase())?.percent : undefined);
  const parent = categories.find((c) => c.name.toLowerCase() === category.toLowerCase())?.parent;
  return on(category) ?? on(parent) ?? all.find((r) => !r.category)?.percent ?? 0;
}

const cardsWith = (accounts: finance.Account[]) => accounts.filter((a) => a.kind === 'card' && !!a.rewards?.length);

/** The card that gives more on this category than the account picked, if one does. */
export function betterCard(category: string, account: string, accounts: finance.Account[], categories: finance.Category[]): { card: finance.Account; percent: number } | undefined {
  if (!category) return undefined;
  const now = accounts.find((a) => a.id === account);
  let best: { card: finance.Account; percent: number } | undefined;
  let most = now?.kind === 'card' ? backOn(now, category, categories) : 0;
  for (const card of cardsWith(accounts)) {
    const percent = backOn(card, category, categories);
    if (percent > most) { most = percent; best = { card, percent }; }
  }
  return best;
}

export interface BestRow { category: string; card: finance.Account; percent: number }

/** The best card for each category one gives something of its own on, the most first, then for everything else. */
export function bestCards(accounts: finance.Account[], categories: finance.Category[]): BestRow[] {
  const cards = cardsWith(accounts), named = new Map<string, string>();
  for (const c of cards) for (const r of c.rewards!) if (r.category) named.set(r.category.toLowerCase(), r.category);
  const best = (category: string): BestRow | undefined => cards.map((card) => ({ category, card, percent: backOn(card, category, categories) })).sort((a, b) => b.percent - a.percent)[0];
  const rows = [...named.values()].map(best).filter((r): r is BestRow => !!r && r.percent > 0).sort((a, b) => b.percent - a.percent || a.category.localeCompare(b.category));
  const rest = best('');
  return rest && rest.percent > 0 ? [...rows, rest] : rows;
}

/** 4%, 1.5%. */
export const percentText = (n: number): string => `${Math.round(n * 100) / 100}%`;
