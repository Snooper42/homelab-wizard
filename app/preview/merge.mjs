// A save after another device's (web/src/finances/merge.ts): both changes are kept, or the save is refused; nothing is lost
// or counted twice. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ entryPoints: [join(root, 'web/src/finances/merge.ts')], bundle: true, write: false, format: 'esm', platform: 'node' });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const ok = (what, yes) => { if (!yes) { console.error('merge: ' + what); failed++; } };

const plan = { rev: '1', cushion: 100, budgets: [{ category: 'Food', amount: 600 }], logos: { a: 'x' }, quiet: ['k'] };
const latest = { ...plan, rev: '2', logos: { a: 'x', b: 'y' } };
const both = m.mergePlan(plan, { ...plan, budgets: [{ category: 'Food', amount: 650 }], quiet: undefined }, latest);
ok('a budget and a logo are not both kept', both?.budgets[0].amount === 650 && both.logos.b === 'y' && both.rev === '2');
ok('a setting taken off comes back', both?.quiet === undefined);
ok('both changed the budgets, and one is lost', m.mergePlan(plan, { ...plan, budgets: [] }, { ...latest, budgets: [{ category: 'Food', amount: 1 }] }) === null);
ok('both made the same change, and it is refused', m.mergePlan(plan, { ...plan, cushion: 5 }, { ...latest, cushion: 5 })?.cushion === 5);

const t = (id, amount = -1, more = {}) => ({ id, date: '2026-10-30', account: 'a', amount, ...more });
const base = { rev: '1', transactions: [t('x', -1), t('y', -2), t('z', -3)] };
const there = { rev: '2', transactions: [t('x', -1), t('y', -2, { category: 'Food' }), t('new', -9)] }; // y changed, z deleted, one added
const said = (l) => l?.transactions.map((q) => `${q.id || '+'}${q.amount}${q.category || ''}`).join();
ok('one added on each is not there twice over', said(m.mergeLedger(base, { ...base, transactions: [...base.transactions, t('', -7)] }, there)) === 'x-1,y-2Food,new-9,+-7');
ok('one changed here is lost', said(m.mergeLedger(base, { ...base, transactions: [t('x', -5), t('y', -2), t('z', -3)] }, there)) === 'x-5,y-2Food,new-9');
ok('one deleted here comes back', said(m.mergeLedger(base, { ...base, transactions: [t('y', -2), t('z', -3)] }, there)) === 'y-2Food,new-9');
ok('both changed one, and it is not refused', m.mergeLedger(base, { ...base, transactions: [t('x'), t('y', -8), t('z', -3)] }, there) === null);
ok('one deleted there and changed here is not refused', m.mergeLedger(base, { ...base, transactions: [t('x'), t('y', -2), t('z', -4)] }, there) === null);
ok('the same bill added on both is counted twice', m.mergeLedger(base, { ...base, transactions: [...base.transactions, t('', -9)] }, there) === null);
ok('one that got through already is added again', said(m.mergeLedger(base, { ...base, transactions: [...base.transactions, t('new', -9)] }, there)) === 'x-1,y-2Food,new-9');
ok('another refusal is taken for this one', !m.changedElsewhere(new Error('no planned payment')) && m.changedElsewhere(new Error('Finances were changed on another device after this was read.')));

console.log(failed ? `${failed} wrong` : 'a save after another device\'s keeps both, or is refused');
process.exit(failed ? 1 : 0);
