// Which of the household's accounts each of a bank's is, and what a new one is added as. No page, so Node can check it.
import { cleanPayee } from './payees';
import { owed } from './money';

/** What a bank's account can be added as. */
export const bankKinds: [string, string][] = [['checking', 'Checking'], ['savings', 'Savings'], ['card', 'Credit card'], ['loan', 'Loan'], ['investment', 'Investment'], ['retirement', 'Retirement']];

/** What an account is: as its bank says (Plaid), else by its name, else by what it owes. */
export function bankKind(b: { kind?: string; name: string; balance: number }): string {
  if (b.kind) return b.kind;
  const n = b.name.toLowerCase();
  if (/\b(ira|401|403|roth|retirement|pension)/.test(n)) return 'retirement';
  if (/\b(brokerage|invest)/.test(n)) return 'investment';
  if (/\b(mortgage|loan|lending)/.test(n)) return 'loan';
  if (/\b(saving|savings|money market|cd|hysa)\b/.test(n)) return 'savings';
  if (/checking|\bchk\b/.test(n)) return 'checking';
  if (/\b(card|visa|mastercard|credit|freedom|sapphire|platinum|gold|rewards)\b/.test(n) || b.balance < 0) return 'card';
  return 'checking';
}

const words = (s: string) => s.toLowerCase().replace(/[^a-z0-9 ]/g, ' ').split(/\s+/).filter((w) => w.length > 2);

/** The account each of the bank's goes into to start with: the one alike (its bank, its kind and a word of its name), once each, else a new
 *  one ("new:savings"). Never one that is plainly another bank's (bankOf: whose logo it has). */
export function firstPicks(theirs: simplefin.Account[], mine: finance.Account[], bankOf: (institution: string | undefined, name: string) => string | undefined = () => undefined): Record<string, string> {
  const free = mine.filter((a) => !a.simplefin), out: Record<string, string> = {}, taken = new Set<string>();
  for (const b of theirs) {
    const kind = bankKind(b), said = new Set(words(`${b.bank || ''} ${b.name}`));
    const bank = bankOf(undefined, b.bank || b.name), another = (a: finance.Account) => { const its = bankOf(a.institution, a.name); return !!bank && !!its && its !== bank; };
    const alike = free.filter((a) => !taken.has(a.id) && !another(a) && owed(a.kind) === owed(kind) && (a.kind === kind || !b.kind) && words(a.name).some((w) => said.has(w)));
    // Chase Checking and Chase Savings both share "chase": the one with the most words in common, when it is one.
    const score = (a: finance.Account) => words(a.name).filter((w) => said.has(w)).length + (a.kind === kind ? 0.5 : 0);
    const best = alike.sort((x, y) => score(y) - score(x));
    if (best.length && (best.length === 1 || score(best[0]) > score(best[1]))) { out[b.id] = best[0].id; taken.add(best[0].id); } else out[b.id] = 'new:' + kind;
  }
  return out;
}

/** A new account's name: the bank's own words as a person writes them, its bank first when they don't say it. */
export function bankAccountName(b: { name: string; bank?: string }): string {
  const said = b.name.trim(), shouts = said.length > 4 && said === said.toUpperCase();
  const name = shouts ? said.toLowerCase().replace(/\b[a-z]/g, (c) => c.toUpperCase()) : said;
  const bank = (b.bank || '').trim();
  return (!bank || name.toLowerCase().includes(bank.toLowerCase().split(' ')[0]) ? name || bank : `${bank} ${name}`).slice(0, 60);
}

/** An account as the bank says it is today: a card's or loan's balance is what it owes (SimpleFIN says that below zero). */
export function withBankBalance(a: finance.Account, b: simplefin.Account): finance.Account {
  // What it still shows as pending: kept apart from the transactions, which each joins once posted; a card's are owed too.
  const unposted = (b.pending || []).filter((t) => t.date && t.amount).slice(0, 100).map((t) => ({ date: t.date, amount: Math.round(t.amount * 100) / 100, payee: cleanPayee(t.payee).slice(0, 60) })).sort((x, y) => y.date.localeCompare(x.date));
  const next = { ...a, simplefin: b.id, unposted: unposted.length ? unposted : undefined };
  if (!b.balanceDate) return next;
  if (a.kind === 'card') next.pending = Math.max(0, Math.round(-unposted.reduce((s, t) => s + t.amount, 0) * 100) / 100) || undefined;
  return { ...next, balance: owed(a.kind) ? Math.round(-b.balance * 100) / 100 : b.balance, updated: b.balanceDate, typedAt: new Date().toISOString() };
}
