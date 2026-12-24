// A list in the order kept for it. Apart from sideOrder.ts, so what runs without a page (the checks under Node) can use it.

/** items in the order kept. One it doesn't name (new since) goes after the row it usually follows. */
export function ordered<T>(items: T[], key: (it: T) => string, order: string[]): T[] {
  const named = (it: T) => order.includes(key(it));
  const out = items.filter(named).sort((a, b) => order.indexOf(key(a)) - order.indexOf(key(b)));
  items.forEach((it, i) => { if (!named(it)) out.splice(i ? out.indexOf(items[i - 1]) + 1 : 0, 0, it); });
  return out;
}
