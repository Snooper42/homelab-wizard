import { brandName, payeeBrand } from './Mark';
import { kept } from './filing';
import { asDataURL } from './forms/shared';

// What a photo of a receipt (internal/receiptread) fills in: where it was, and the parts it splits into by what each thing is.

/** Lines at a receipt's top that name no shop: its address, its phone, a greeting, the day. */
const noShop = /\b(?:welcome|thank|receipt|invoice|order|store|server|table|cashier|register|street|st|ave|avenue|road|rd|blvd|suite|save|live better|expires|tel|phone|guest|check|customer|copy|open|hours)\b|\d{3}|www|\.com|[/:@#]/i;

/** The shop's name: one the app knows wherever it is printed, else the first line that could be a name. */
export function shopOf(top: string[]): string {
  for (const l of top) { const b = payeeBrand(undefined, l); if (b) return brandName(b); }
  const l = top.find((x) => /[a-z]{3}/i.test(x) && !noShop.test(x)) || '';
  // SHOUTED, as most are: Corner Market.
  return l === l.toUpperCase() ? l.toLowerCase().replace(/(^|[\s&-])\p{L}/gu, (c) => c.toUpperCase()) : l;
}

/** The headings shops print, by the app's category. */
const sections: Record<string, string> = {
  grocery: 'Groceries', groceries: 'Groceries', produce: 'Groceries', dairy: 'Groceries', deli: 'Groceries', bakery: 'Groceries', meat: 'Groceries', seafood: 'Groceries', frozen: 'Groceries', beverages: 'Groceries', snacks: 'Groceries',
  home: 'Home', kitchen: 'Home', household: 'Home', cleaning: 'Home', garden: 'Home', hardware: 'Repairs', automotive: 'Car', pets: 'Pets', pet: 'Pets', pharmacy: 'Health', baby: 'Kids and school',
  health: 'Personal care', beauty: 'Personal care', cosmetics: 'Personal care', 'health-beauty-cosmetics': 'Personal care',
};

/** The things themselves, as receipts shorten them, the plainest first: dog food is Pets, not food. */
const things: [string, RegExp][] = [
  ['Pets', /\b(?:dog|cat|kitty|puppy|litter|purina|pedigree|friskies|meow mix)\b/i],
  ['Kids and school', /\b(?:diapers?|wipes|huggies|pampers|formula|crayons?|crayola|notebook)\b/i],
  ['Health', /\b(?:vitamins?|tylenol|advil|ibuprofen|aspirin|allergy|bandages?|band-?aid|cough|zyrtec|claritin)\b/i],
  ['Personal care', /\b(?:shampoo|conditioner|toothpaste|toothbrush|colgate|crest|deodorant|deod|razors?|lotion|sunscreen|body ?wash|makeup|mascara|floss)\b/i],
  ['Home', /\b(?:towels?|twls?|detergent|bleach|trash bags?|bulbs?|pillow|lamp|sheets|candle|curtain|sponge|tide|lysol|clorox|dawn|febreze|bounty|charmin|toilet paper|bath tissue|napkins?|foil|ziploc)\b/i],
  ['Shopping', /\b(?:usb|cable|charger|batter(?:y|ies)|headphones?|socks?|shirts?|tee|jeans?|pants|shoes?|dress|bra|toys?|lego|book|gift ?card|hdmi|case)\b/i],
  ['Groceries', /\b(?:milk|mlk|eggs?|bread|brd|bananas?|apples?|chicken|chkn|beef|pork|turkey|cheese|chs|yogurt|ygrt|butter|rice|pasta|cereal|coffee|water|juice|soda|chips|lettuce|tomato(?:es)?|onions?|potato(?:es)?|avocados?|berries|strawberr(?:y|ies)|grapes|fruit|salad|soup|sauce|flour|sugar|cookies?|crackers|ice cream|salmon|shrimp|bacon|ham|tortillas?|beans|cream|oil|snack|organic|org)\b/i],
];

export interface Part { category: string; amount: number; note: string }

const cents = (n: number) => Math.round(n * 100) / 100;

/** The parts a receipt splits into: each thing filed by its heading or its name, else as its shop is, with the tax shared out.
 *  None unless the things add up to the total, there are two kinds of them, and the shop is no restaurant. */
export function partsOf(r: receiptread.Receipt, total: number, shop: string | undefined, categories: finance.Category[]): Part[] {
  const items = r.items || [], sum = items.reduce((n, x) => n + x.amount, 0), over = cents(total - sum);
  const adds = r.tax ? Math.abs(over - r.tax) <= 0.02 : over >= -0.02 && over <= sum * 0.12;
  if (items.length < 2 || !adds || !shop || shop === kept('Eating out', categories)) return [];
  const by = new Map<string, Part>();
  for (const x of items) {
    const want = (x.section && sections[x.section]) || things.find(([, re]) => re.test(x.name))?.[0];
    const category = (want && kept(want, categories, false)) || shop;
    const p = by.get(category) || { category, amount: 0, note: '' };
    p.amount += x.amount;
    p.note = p.note ? `${p.note}, ${x.name}` : x.name;
    by.set(category, p);
  }
  if (by.size < 2) return [];
  const parts = [...by.values()].sort((a, b) => b.amount - a.amount);
  // To the cent: what sharing the tax leaves over goes on the largest.
  for (const p of parts) p.amount = cents(p.amount * total / sum);
  parts[0].amount = cents(parts[0].amount + total - parts.reduce((n, p) => n + p.amount, 0));
  return parts.map((p) => ({ ...p, note: p.note.length > 80 ? p.note.slice(0, 79).trimEnd() + '…' : p.note }));
}

/** The most a receipt may hold (internal/finance's MaxReceipt). */
const maxReceipt = 2 << 20;

/** A picked photo made small enough to keep, or a PDF as it is. */
export async function receiptOf(f: File): Promise<string> {
  if (f.type === 'application/pdf') {
    if (f.size > maxReceipt) throw new Error('That PDF is over 2 MB: keep the page with the receipt on it.');
    return asDataURL(f);
  }
  let bmp: ImageBitmap;
  try { bmp = await createImageBitmap(f); } catch { throw new Error('That file is not a picture this can read: try a photo, a PNG, or a PDF.'); }
  // A long one keeps its width: small print is read off it.
  const scale = Math.min(Math.max(1600 / Math.max(bmp.width, bmp.height), 1100 / Math.min(bmp.width, bmp.height)), 3200 / Math.max(bmp.width, bmp.height), 1);
  const c = new OffscreenCanvas(Math.max(1, Math.round(bmp.width * scale)), Math.max(1, Math.round(bmp.height * scale)));
  c.getContext('2d')!.drawImage(bmp, 0, 0, c.width, c.height);
  for (const quality of [0.82, 0.6, 0.4]) {
    const b = await c.convertToBlob({ type: 'image/jpeg', quality });
    if (b.size <= maxReceipt) return asDataURL(b);
  }
  throw new Error('That picture is too large even made smaller.');
}
