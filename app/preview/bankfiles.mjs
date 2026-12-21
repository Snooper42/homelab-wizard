// A bank's file reads as the bank wrote it: each amount at its real size and sign, the header found under a summary, and
// only days on the calendar. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const entry = `export { alreadyIn, csvTable, guessColumns, fromCsv, fromOfx, readDay } from './web/src/finances/importData'; export { parseAmount } from './web/src/finances/money'; export { cleanPayee } from './web/src/finances/payees';`;
const out = await build({ stdin: { contents: entry, resolveDir: root, loader: 'ts' }, bundle: true, format: 'esm', write: false, logLevel: 'warning', platform: 'neutral', mainFields: ['module', 'main'] });
const m = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) { console.error(`bankfiles: ${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`); failed++; } };
const read = (text) => { const rows = m.csvTable(text); return m.fromCsv(rows, m.guessColumns(rows[0], rows.slice(1))); };

// 1. A minus after the figure (some banks' and credit unions' files) is money out, not a hundred times as much in.
same('12.30-', m.parseAmount('12.30-'), -12.3);
same('1,234.56-', m.parseAmount('1,234.56-'), -1234.56);
same('-12.30', m.parseAmount('-12.30'), -12.3);
same('a minus alone', m.parseAmount('-'), NaN);
same('a file of them', read('Date,Description,Amount\n10/02/2026,CORNER BAKERY,12.30-\n10/03/2026,PAYROLL,100.00\n').map((t) => t.amount), [-12.3, 100]);

// 2. Bank of America's checking file: its balances, a blank line, then the header. The rows come in; the summary and
// the beginning balance (no amount) don't.
const bofa = 'Description,,Summary Amt.\nBeginning balance as of 10/01/2026,,"1,234.56"\nTotal credits,,"100.00"\nTotal debits,,"-12.30"\nEnding balance as of 10/31/2026,,"1,322.26"\n\n'
  + 'Date,Description,Amount,Running Bal.\n10/01/2026,Beginning balance as of 10/01/2026,,"1,234.56"\n10/02/2026,"CORNER BAKERY","-12.30","1,222.26"\n10/03/2026,"PAYROLL","100.00","1,322.26"\n';
same('Bank of America', read(bofa), [{ date: '2026-10-02', amount: -12.3, payee: 'CORNER BAKERY' }, { date: '2026-10-03', amount: 100, payee: 'PAYROLL' }]);
// A file with its header first stays as it was.
same('header first', m.csvTable('Date,Description,Amount\n10/02/2026,X,-1.00\n').length, 2);

// Wells Fargo's has no header: its first row is a transaction, and comes in with the rest.
const wf = '"10/02/2026","-12.30","*","","CORNER BAKERY CAFE"\n"10/03/2026","100.00","*","","ZELLE FROM SAM"\n"10/04/2026","-5.00","*","","STARBUCKS"\n';
same('Wells Fargo', read(wf).map((t) => `${t.date} ${t.amount} ${t.payee}`), ['2026-10-02 -12.3 CORNER BAKERY CAFE', '2026-10-03 100 ZELLE FROM SAM', '2026-10-04 -5 STARBUCKS']);
same('no header, and a balance', m.csvTable('2026-10-02,STARBUCKS,-4.10,1000.00\n2026-10-03,PAY,10.00,1010.00\n')[0], ['Date', '', 'Amount', '']);
// A header whose words name nothing (Wells Fargo's own wording aside) is still a header, not made a row.
same('a header of other words', m.csvTable('When,What,How much\n10/02/2026,X,-1.00\n').length, 2);

// 3. An OFX whose cents follow a comma keeps them.
same('OFX -12,30', m.fromOfx('<OFX><STMTTRN><DTPOSTED>20261002<TRNAMT>-12,30<NAME>X</STMTTRN>').map((t) => t.amount), [-12.3]);
same('OFX -12.30', m.fromOfx('<OFX><STMTTRN><DTPOSTED>20261002<TRNAMT>-12.30<NAME>X</STMTTRN>').map((t) => t.amount), [-12.3]);

// 4. Only days on the calendar.
same('02/31', m.readDay('02/31/2026'), '');
same('2026-02-30', m.readDay('2026-02-30'), '');
same('02/29 in a leap year', m.readDay('02/29/2028'), '2028-02-29');
same('12/31', m.readDay('12/31/2026'), '2026-12-31');
same('20261029', m.readDay('20261029'), '2026-10-29');
same('Oct 29, 2026', m.readDay('Oct 29, 2026'), '2026-10-29');
// An amount, or a day without its year, is no day (the browser read -12.30 as Dec 30, 2001).
for (const s of ['-12.30', '12', 'Oct 2', '100.00']) same(s, m.readDay(s), '');

// 5. What is in already: each transaction there is one row. A second coffee the same day, same shop and amount, comes in.
const coffee = { date: '2026-10-29', amount: -4.1, payee: 'Starbucks' };
const had = [{ id: 'a', date: '2026-10-29', account: 'chk', amount: -4.1, payee: 'Starbucks' }];
same('one in, two in the file', [...m.alreadyIn([coffee, coffee], 'chk', had)], [0]);
same('two in, two in the file', [...m.alreadyIn([coffee, coffee], 'chk', [...had, { ...had[0], id: 'b' }])], [0, 1]);
same('none in', [...m.alreadyIn([coffee], 'chk', [])], []);
same('another account', [...m.alreadyIn([coffee], 'card', had)], []);
// By the bank's own ID first: the row with that ID is the one in, the other comes in.
same('by its ID', [...m.alreadyIn([{ ...coffee, id: 'F1' }, { ...coffee, id: 'F2' }], 'chk', [{ ...had[0], bank: 'F2' }])], [1]);
// The bank's wording kept in a note, the payee renamed since.
same('by its note', [...m.alreadyIn([{ ...coffee, payee: 'Coffee', raw: 'SBUX 123' }], 'chk', [{ ...had[0], payee: 'Morning coffee', note: 'SBUX 123' }])], [0]);

// 6. A payee is cleaned as the daily bank read cleans it (internal/banksync/payee.go checks the same list).
for (const { raw, payee } of JSON.parse(readFileSync(join(root, 'internal/banksync/testdata/payees.json'), 'utf8'))) same(raw, m.cleanPayee(raw), payee);

if (failed) process.exit(1);
console.log('bankfiles: ok');
