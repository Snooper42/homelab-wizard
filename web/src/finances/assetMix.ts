import { rateOf } from './model';

/** What a holding is, as a broker groups it. */
export const mixKinds = ['US stocks', 'International stocks', 'Company shares', 'Bonds', 'Target date and mixed', 'Crypto', 'Real estate and metals', 'Cash'] as const;
export type MixKind = (typeof mixKinds)[number];

const set = (s: string) => new Set(s.split(' '));
const cash = set('SPAXX FDRXX FZFXX SPRXX FDLXX VMFXX VMRXX SWVXX SNVXX SNOXX TTTXX SGOV BIL');
const crypto = set('BTC ETH SOL ADA DOGE XRP LTC DOT AVAX LINK USDC USDT IBIT FBTC GBTC ETHA ETHE FETH BITO ARKB BITB');
const bonds = set('BND BNDX AGG TLT IEF SHY LQD HYG JNK TIP MUB VTEB VGIT VGSH VGLT VCIT VCSH VBTLX VTABX FXNAX SWAGX SCHZ SCHP BSV BIV GOVT IUSB');
const abroad = set('VXUS VTIAX VEA VWO IXUS EFA EEM IEFA IEMG FTIHX FZILX FSPSX SWISX SCHF SCHE VEU VGK VPL INDA MCHI');
const real = set('VNQ VNQI VGSLX SCHH IYR XLRE GLD IAU SLV GLDM SGOL FREL');
const us = set('VTI VOO VUG VTV VIG VYM VB VO VGT VTSAX VFIAX VIMAX VSMAX VIGAX SPY IVV ITOT IWM IJH IJR QQQ QQQM DIA RSP SCHB SCHD SCHX SCHG SCHA SWTSX SWPPX FXAIX FSKAX FZROX FNILX FCNTX FBGRX FDGRX FSMDX FSSNX FDVV XLK XLF XLV XLE SPLG VOOG');
const mixed = set('VT VTWAX FBALX VFFVX AOR AOA AOM VWELX VWINX');

/** A holding's kind, from its ticker, then its name; a ticker known for neither is a company's shares. */
export function kindOfHolding(symbol: string, name = ''): MixKind {
  const s = symbol.toUpperCase(), n = ` ${name.toLowerCase()} `;
  if (cash.has(s) || /money market|treasury bill|t-bill/.test(n)) return 'Cash';
  if (crypto.has(s) || crypto.has(s.replace(/-?USD$/, '')) || s.endsWith('-USD') || /bitcoin|ethereum|\bcrypto/.test(n)) return 'Crypto';
  if (bonds.has(s)) return 'Bonds';
  if (abroad.has(s)) return 'International stocks';
  if (real.has(s)) return 'Real estate and metals';
  if (us.has(s)) return 'US stocks';
  if (mixed.has(s) || /target (date|retirement)|retirement 20\d\d|freedom.* 20\d\d|index 20\d\d|lifepath|balanced/.test(n)) return 'Target date and mixed';
  const fund = /\b(fund|etf|index|trust|portfolio)\b/.test(n);
  if (fund && /\b(bond|treasury|fixed income|municipal)\b/.test(n)) return 'Bonds';
  if (fund && /\b(international|intl|ex-us|ex us|emerging|developed|europe|pacific|world)\b/.test(n)) return 'International stocks';
  if (fund && /\b(real estate|reit|gold|silver)\b/.test(n)) return 'Real estate and metals';
  return fund ? 'US stocks' : 'Company shares';
}

/** What the accounts' holdings and cash come to by kind, in the plan's currency, largest first; an account with no holdings
 *  read is left out: what is in it isn't known. */
export function assetMix(plan: finance.Plan, accounts: finance.Account[]): { kind: MixKind; value: number }[] {
  const by = new Map<MixKind, number>();
  const add = (k: MixKind, n: number) => by.set(k, (by.get(k) || 0) + n);
  for (const a of accounts) {
    if (!a.holdings?.length) continue;
    const rate = rateOf(plan, a);
    for (const h of a.holdings) add(kindOfHolding(h.symbol, h.name), h.value * rate);
    const left = a.balance - a.holdings.reduce((t, h) => t + h.value, 0);
    if (left >= 0.01) add('Cash', left * rate);
  }
  return [...by].map(([kind, value]) => ({ kind, value })).filter((x) => x.value >= 0.005).sort((a, b) => b.value - a.value);
}
