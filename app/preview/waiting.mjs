// What waits on a phone away from home (web/src/finances/waiting.ts): only additions wait, and none is sent twice or lost.
// Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const kept = new Map([['homelab.companion.token', 'one']]);
globalThis.localStorage = { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => { if (kept.full) throw new Error('full'); kept.set(k, v); }, removeItem: (k) => kept.delete(k) };
const out = await build({ entryPoints: [join(root, 'web/src/finances/waiting.ts')], bundle: true, write: false, format: 'esm', platform: 'node' });
const src = 'data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64');
const w = await import(src);
let failed = 0;
const ok = (what, yes) => { if (!yes) { console.error('waiting: ' + what); failed++; } };
const t = (id, amount = -1, more = {}) => ({ id, date: '2026-10-30', account: 'a', amount, ...more });
const home = { rev: 'r1', transactions: [t('x'), t('y')] }, ids = (l) => l.transactions.map((q) => q.id).join();
const none = { phone: '', items: [], gone: [] };

ok('one added is not seen as only added', w.added(home, { ...home, transactions: [t('x'), t('n'), t('y')] })?.map((q) => q.id).join() === 'n');
ok('a change to another waits', w.added(home, { ...home, transactions: [t('x', -2), t('y'), t('n')] }) === null);
ok('one deleted waits', w.added(home, { ...home, transactions: [t('x'), t('n')] }) === null);
ok('something else in the ledger changed, and it waits', w.added(home, { ...home, pending: [1], transactions: [...home.transactions, t('n')] }) === null);

let h = w.hold(none, [t('n'), t('m')]);
ok('both show with home’s', ids(w.withHeld(home, h)) === 'x,y,n,m');
ok('one there already still waits', w.left(h, { transactions: [t('x'), t('n')] }).items.map((i) => i.t.id).join() === 'm');
h = w.hold(h, [t('n', -5)]);
ok('one changed after it got through is forgotten', w.withHeld({ transactions: [t('n')] }, w.left(h, { transactions: [t('n')] })).transactions[0].amount === -5);
ok('one taken back that got through stays', ids(w.withHeld({ transactions: [t('x'), t('m')] }, w.left(h, { transactions: [t('x'), t('m')] }))) === 'x,n');
ok('one taken back that never got there is kept as gone', w.left(h, home).gone.length === 0);

const n = w.named({ transactions: [t(''), t(''), t('x')] }).transactions;
ok('new ones share an ID', n[0].id && n[1].id && n[0].id !== n[1].id && n[2].id === 'x');

ok('not kept', w.setWaiting({ phone: '', items: [{ t: t('n'), why: 'no' }, { t: t('m') }], gone: [] }) && /"n"/.test(kept.get('homelab.finances.waiting')));
ok('the refused one is sent with the rest', ids(w.sendable({ transactions: [t('x'), t('n'), t('m')] })) === 'x,m');
ok('a refused one put right stays behind', ids(w.sendable({ transactions: [t('n', -9)] })) === 'n');
kept.full = true;
ok('said to be kept when the phone could not', w.setWaiting({ phone: '', items: [{ t: t('z') }], gone: [] }) === false && w.waiting().items.length === 2);
kept.full = false;
ok('gone after the page is opened again', (await import(src + '#2')).waiting().items.length === 2);
kept.set('homelab.companion.token', 'someone else');
ok('another pairing sees it', (await import(src + '#3')).waiting().items.length === 0 && !kept.has('homelab.finances.waiting'));

if (failed) process.exit(1);
console.log('what waits away from home: only additions, never twice');
