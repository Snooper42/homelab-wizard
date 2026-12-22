// Every logo the app draws is on this computer, and none is missing (the owner, Nov 29: "zero external network calls"):
// each app the catalog lists has a sharp logo in web/dist/applogos; the banks, cards and household payees people name
// find their brand; each brand's ink reads on its colour; a name no brand knows still gets a mark of its own. Checked
// under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
const entry = `export { brandOf, payeeBrand, autoMark } from './web/src/finances/Mark'; export { brands } from './web/src/finances/logos'; export { appLogos } from './web/src/status/appLogos';`;
const out = await build({ stdin: { contents: entry, resolveDir: root, loader: 'ts' }, bundle: true, format: 'esm', write: false, logLevel: 'warning', jsx: 'automatic', jsxImportSource: 'preact', platform: 'neutral', mainFields: ['module', 'main'] });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const fail = (why) => { console.error('logos: ' + why); failed++; };

// 1. Every app logo is there, sharp on a Retina screen at the largest it's drawn (512 px, web/logos.py), and listed.
const png = (f) => { const b = readFileSync(f); return [b.readUInt32BE(16), b.readUInt32BE(20)]; };
const files = readdirSync(join(root, 'web', 'dist', 'applogos')).filter((f) => f.endsWith('.png'));
for (const f of files) {
  const [w, h] = png(join(root, 'web', 'dist', 'applogos', f));
  if (w < 512 || h < 512) fail(`${f} is ${w}×${h}: under the 512 px web/logos.py makes`);
  if (!m.appLogos.has(f.slice(0, -4))) fail(`${f} is not in appLogos.ts`);
}
for (const id of m.appLogos) if (!files.includes(id + '.png')) fail(`appLogos.ts lists ${id}, with no file`);
// Each app the catalog shows (compose's x-homelab names; internal helpers have none on a screen) has one, or its app's.
const logoId = (id) => { for (let b = id; ; b = b.slice(0, b.lastIndexOf('-'))) { for (const c of [b, b + '-server', b + '-frontend']) if (m.appLogos.has(c)) return c; if (!b.includes('-')) return ''; } };
const composeFiles = [join(root, 'compose.yaml'), ...readdirSync(join(root, 'compose')).filter((f) => f.endsWith('.yaml')).map((f) => join(root, 'compose', f)),
  ...readdirSync(join(root, 'stacks')).map((d) => join(root, 'stacks', d, 'compose.yaml'))];
const apps = [];
for (const f of composeFiles) {
  let text; try { text = readFileSync(f, 'utf8'); } catch { continue; }
  // A service: two spaces, its id, a colon; it is an app on a screen when its x-homelab has a name and isn't internal.
  for (const block of text.split(/\n(?=  [a-z0-9][a-z0-9-]*:\s*\n)/)) {
    const id = block.match(/^\s*([a-z0-9][a-z0-9-]*):\s*\n/)?.[1];
    if (id && /\n\s+x-homelab:/.test(block) && /\n\s+name: /.test(block) && !/\n\s+internal: true/.test(block)) apps.push(id);
  }
}
if (apps.length < 60) fail(`only ${apps.length} apps read from the compose files: the reader is wrong`);
const missing = apps.filter((id) => !logoId(id));
if (missing.length) fail('apps without a logo: ' + missing.join(', '));

// 2. The banks, cards and payees the household names find their brand (as typed, and as a bank's statement says them).
const want = {
  chase: ['Chase', 'Chase Checking', 'CHASE CREDIT CRD AUTOPAY', 'Chase Freedom'], bankofamerica: ['Bank of America', 'BofA Savings', 'BofA'],
  wellsfargo: ['Wells Fargo'], citi: ['Citi', 'Citibank'], capitalone: ['Capital One', 'Capital One Quicksilver'], americanexpress: ['Amex', 'American Express', 'Amex Gold'],
  discover: ['Discover It'], ally: ['Ally Bank', 'Ally'], schwab: ['Charles Schwab', 'Schwab'], fidelity: ['Fidelity', 'Fidelity 401(k)'], vanguard: ['Vanguard'],
  sofi: ['SoFi'], paypal: ['PayPal'], venmo: ['Venmo'], cashapp: ['Cash App'], apple: ['Apple Card', 'Apple Wallet', 'Apple Cash'], marcus: ['Marcus by Goldman Sachs'],
  healthequity: ['HealthEquity HSA', 'HEALTH EQUITY'], thriftsavingsplan: ['TSP'], salliemae: ['Sallie Mae'], voya: ['Voya 401(k)'], etrade: ['E*TRADE'], jpmorgan: ['J.P. Morgan Self-Directed'],
  dave: ['Dave Bank'], current: ['Current Bank'],
  usbank: ['US Bank', 'U.S. Bank'], pnc: ['PNC', 'PNC Bank'],
  amazon: ['Amazon', 'AMAZON MKTPL*2K4'], netflix: ['Netflix', 'NETFLIX.COM'], spotify: ['Spotify'], hulu: ['Hulu'], disneyplus: ['Disney+', 'Disney Plus'], youtube: ['YouTube Premium'],
  costco: ['Costco'], walmart: ['Walmart'], target: ['Target'], traderjoes: ["Trader Joe's", 'TRADER JOE S #552'], wholefoods: ['Whole Foods'], kroger: ['Kroger'], publix: ['Publix'],
  starbucks: ['Starbucks'], uber: ['Uber'], lyft: ['Lyft'], doordash: ['DoorDash'], instacart: ['Instacart'], tmobile: ['T-Mobile'], verizon: ['Verizon'], atandt: ['AT&T'],
  xfinity: ['Xfinity', 'Comcast'], shell: ['Shell'], chevron: ['Chevron'], steam: ['Steam'], playstation: ['PlayStation', 'PlayStation Plus'], xboxgamepass: ['Xbox', 'Xbox Game Pass'],
  github: ['GitHub'], cloudflare: ['Cloudflare'], proton: ['Proton', 'Proton Mail'],
};
for (const [brand, names] of Object.entries(want)) {
  if (!m.brands[brand]) { fail(`no ${brand} among the brands`); continue; }
  for (const n of names) {
    const got = m.brandOf(undefined, n) || m.payeeBrand(undefined, n);
    if (got !== brand) fail(`"${n}" finds ${got || 'nothing'}, want ${brand}`);
  }
}

// A friend, or a word, is not the bank of that name.
for (const n of ['Dave', 'Current account', 'Principal payment', 'Mercury', 'Upgrade', 'Popular', 'Lively']) if (m.brandOf(undefined, n)) fail(`"${n}" is taken for ${m.brandOf(undefined, n)}`);

// 3. Each brand's ink reads on its colour (3:1, the large bold letters' contrast; WCAG 1.4.11 for a mark).
const lum = (hex) => { const c = hex.replace('#', ''); const v = [0, 2, 4].map((i) => parseInt(c.length === 3 ? c[i / 2] + c[i / 2] : c.slice(i, i + 2), 16) / 255).map((x) => (x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4)); return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2]; };
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
for (const [k, b] of Object.entries(m.brands)) {
  if (b.art && !b.letters) continue; // a picture of its own
  if (!/^#[0-9a-f]{3,6}$/i.test(b.bg) || !/^#[0-9a-f]{3,6}$/i.test(b.ink)) { fail(`${k}: colours ${b.bg} on ${b.ink}`); continue; }
  if (!b.path && !b.letters) fail(`${k}: neither a drawing nor letters`);
  if (ratio(b.bg, b.ink) < 3) fail(`${k}: ${b.ink} on ${b.bg} is ${ratio(b.bg, b.ink).toFixed(2)}:1`);
}

// 4. A payee no brand knows (a local restaurant, a landlord) still gets its own mark, the same each time.
for (const n of ['Rosa’s Taqueria', 'Landlord', 'J. Smith Plumbing', '  ', 'Ünïcode Café']) {
  if (m.brandOf(undefined, n)) continue;
  const a = m.autoMark(n), b = m.autoMark(n);
  if (!a.letters || a.letters.length > 2 || a.letters !== b.letters || a.hue !== b.hue) fail(`"${n}": its own mark is ${JSON.stringify(a)}`);
}

if (failed) process.exit(1);
console.log(`logos: ok (${files.length} app logos, ${apps.length} apps, ${Object.keys(m.brands).length} brands)`);
