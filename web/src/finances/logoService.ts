import { brandOf, hintOf, ownKey, payeeBrand } from './Mark';
import { brands, settledMark } from './logos';
import { allPayments } from './money';
import { cleanPayee } from './payees';
import { siteFor } from './sites';

/** The kinds of bill a name can say (Mark's hints) that no shop's name does: such a payee keeps its glyph, never asked by name. */
const bills = new Set(['water', 'heat', 'utilities', 'trash', 'home', 'insurance', 'internet', 'phone', 'health', 'school']);

/** One logo asked of the logo service (sitelogo.Ask): under the key Mark reads it by, by its website when known, else its name. */
export interface LogoAsk { key: string; name: string; site?: string }

/**
 * What Finances would ask the logo service (Logo.dev, with the household's key) for: every account at a bank or broker,
 * bill, subscription and payee drawn with a monogram or a one-colour glyph, by its brand's website, and each payee or
 * subscription with no brand by its name. Never one the household has an image for, nor one asked before (each is asked
 * once), nor a transfer, a payee marked as having no logo, a name that is a kind of bill ("Water and sewer" keeps its
 * drop), or a name with one of the household's people in it. Newest payees first.
 */
export function logoAsks(plan: finance.Plan, ledger?: finance.Ledger): LogoAsk[] {
  // The household's own images are never asked for. One the service gave (logosAsked) is looked at once more: it was kept
  // small, or not found by a name the service didn't know (logosTried is what has been).
  const asked = new Set(plan.logosAsked || []);
  const skip = new Set([...Object.keys(plan.logos || {}).filter((k) => !asked.has(k)), ...(plan.logosTried || [])]);
  const people = (plan.people || []).map((p) => ' ' + p.name.trim().split(/\s+/)[0]?.toLowerCase() + ' ').filter((w) => w.trim().length > 1);
  const out: LogoAsk[] = [];
  const add = (a: LogoAsk) => { if (!skip.has(a.key)) { skip.add(a.key); out.push(a); } };
  // A brand already drawn in its own colours (logos.ts's art), or an account's mark, is as rich as it gets; a shop's glyph or letters asks.
  const byBrand = (b: string) => { if (brands[b] && (!brands[b].art || brands[b].letters) && !settledMark(brands[b]) && siteFor(b)) add({ key: ownKey(b, undefined), name: brands[b].name, site: siteFor(b) }); };
  const byName = (raw: string, said: string) => {
    const name = said.trim(), w = ' ' + name.toLowerCase().replace(/[^a-z0-9]+/g, ' ') + ' ';
    if (!/[a-z]/i.test(name) || bills.has(hintOf(undefined, name) || '') || people.some((p) => w.includes(p))) return;
    add({ key: ownKey(undefined, raw), name });
  };
  for (const a of plan.accounts || []) {
    if (['home', 'car', 'collectible', 'other'].includes(a.kind)) continue;
    const b = brandOf(a.institution, a.name, a.kind);
    if (b) byBrand(b);
  }
  for (const x of allPayments(plan)) {
    const b = brandOf(x.institution, x.name, x.kind);
    if (b) byBrand(b);
    else if (x.kind === 'subscriptions') byName(x.name, x.name);
  }
  const txs = [...(ledger?.transactions || [])].sort((p, q) => (q.date < p.date ? -1 : q.date > p.date ? 1 : 0));
  for (const t of txs) {
    if (t.to || !t.payee?.trim() || t.institution === 'none') continue;
    const b = payeeBrand(t.institution, t.payee);
    if (b) byBrand(b);
    else byName(t.payee, cleanPayee(t.payee) || t.payee);
  }
  return out;
}
