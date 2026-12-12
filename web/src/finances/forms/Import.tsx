import { useEffect, useRef, useState } from 'preact/hooks';
import { brandOf, Mark, payeeBrand } from '../Mark';
import { dayLong as dayLongOf, money, owed, signed as signedOf } from '../money';
import { cleanPayee, withoutTown } from '../payees';
import { guessFor, paysBill } from '../guessCategory';
import { alike, already, chargesPlus, type Columns, csvTable, fromCsv, fromOfx, guessColumns, isOfx, paidDays, noted, plannedFor, type Planned, renameFixes, ruleFor, wayOnly, wayOnlyFixes, renameMemory, withLearned } from '../importData';
import { AccountSelect, type EditProps, Field, held, input, named, text, tick } from './shared';

/** What an error says, for the form. */
const errorOf = (e: unknown) => String((e as Error)?.message || e);

/** Which of the household's accounts a bank's account goes into: the one matched before, else one named alike, else none. */
export function bankInto(b: simplefin.Account, accounts: finance.Account[]): string {
  const linked = accounts.find((a) => a.simplefin === b.id);
  if (linked) return linked.id;
  const words = (s: string) => s.toLowerCase().replace(/[^a-z0-9 ]/g, ' ').split(/\s+/).filter((w) => w.length > 2);
  const theirs = new Set(words(b.name));
  const named = accounts.filter((a) => !a.simplefin && words(a.name).some((w) => theirs.has(w)));
  return named.length === 1 ? named[0].id : '';
}

/** An account as the bank says it is today: a card's or loan's balance is what it owes (SimpleFIN says that below zero). */
export function withBankBalance(a: finance.Account, b: simplefin.Account): finance.Account {
  if (!b.balanceDate) return { ...a, simplefin: b.id };
  return { ...a, simplefin: b.id, balance: owed(a.kind) ? Math.round(-b.balance * 100) / 100 : b.balance, updated: b.balanceDate };
}

export function ImportForm(props: EditProps) {
  const { plan, checking, ledger } = props;
  const accounts = (plan.accounts || []).filter((a) => !held(a.kind));
  const file = useRef<HTMLInputElement>(null);
  const [name, setName] = useState('');
  const [text, setText] = useState('');
  const [account, setAccount] = useState(checking || accounts[0]?.id || '');
  const [cols, setCols] = useState<Columns | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [picked, setPicked] = useState<Record<number, string>>({});
  // A card's file with its charges as plus amounts (American Express): read the other way round, guessed from the file, changeable.
  const [flip, setFlip] = useState<boolean | null>(null);
  // From the bank (SimpleFIN): whether it's connected (null while asked), what it read, the bank account shown, those brought in.
  const fromBank = props.what === 'bank' && !!props.bank;
  const [bankOn, setBankOn] = useState<boolean | null>(null);
  const [bankRead, setBankRead] = useState<simplefin.Read | null>(null);
  const [src, setSrc] = useState('');
  const [done, setDone] = useState<string[]>([]);
  const [code, setCode] = useState('');
  const pickSrc = (id: string, read = bankRead) => {
    const b = read?.accounts.find((x) => x.id === id);
    setSrc(id); setPicked({}); setProblem('');
    if (b) setAccount(bankInto(b, accounts) || account);
  };
  const readBank = async () => {
    setBusy(true); setProblem('');
    try {
      const r = await props.bank!.read();
      setBankRead(r);
      const first = r.accounts.find((b) => !done.includes(b.id)) || r.accounts[0];
      if (first) pickSrc(first.id, r);
    } catch (e) { setProblem(errorOf(e)); }
    setBusy(false);
  };
  useEffect(() => {
    if (!fromBank) return;
    props.bank!.on().then((on) => { setBankOn(on); if (on) readBank(); }, () => setBankOn(false));
  }, []);
  const bankAcc = bankRead?.accounts.find((b) => b.id === src);
  const ofx = !!text && isOfx(text);
  const rows = text && !ofx ? csvTable(text) : [];
  const header = rows[0] || [];
  const read = async (f?: File) => {
    if (!f) return;
    const t = await f.text();
    setName(f.name); setText(t); setProblem(''); setPicked({}); setFlip(null);
    const all = isOfx(t) ? [] : csvTable(t);
    setCols(isOfx(t) ? null : guessColumns(all[0] || [], all.slice(1)));
  };
  // Each payee as a person would write it ("NETFLIX.COM" is Netflix); the bank's own wording goes in the note.
  const asRead = fromBank ? (bankAcc?.transactions || []).map((t) => ({ date: t.date, amount: t.amount, payee: t.payee, memo: t.memo, id: t.id })) : !text ? [] : ofx ? fromOfx(text) : cols && cols.date >= 0 && (cols.amount >= 0 || cols.debit >= 0 || cols.credit >= 0) ? fromCsv(rows, cols) : [];
  const card = accounts.find((a) => a.id === account)?.kind === 'card';
  const signed = !ofx && !!cols && cols.amount >= 0;
  const guessFlip = signed && card && chargesPlus(asRead);
  const flipped = signed && (flip ?? guessFlip);
  const read_ = flipped ? asRead.map((t) => ({ ...t, amount: -t.amount })) : asRead;
  const cards = accounts.filter((a) => a.kind === 'card');
  const amexCards = cards.filter((a) => brandOf(a.institution, a.name) === 'americanexpress');
  const toCard = amexCards.length === 1 ? amexCards[0] : cards.length === 1 ? cards[0] : undefined;
  // Read as money in though most rows are: on a card (its box unticked), or an account that is American Express but not
  // set up as a card, they'd lower what it owes; so Read them as charges. On another account (checking), the card.
  const plusRead = signed && !flipped && chargesPlus(asRead);
  const here = accounts.find((a) => a.id === account);
  const cardHere = card || (!!here && brandOf(here.institution, here.name) === 'americanexpress');
  // The bank's wording is kept only when it says more than the clean name in other capitals. A payee renamed by hand
  // before (HOA for SUNSET PALMS EAS SUNSET PAL) comes in by that name.
  const have = ledger?.transactions || [];
  const memory = renameMemory(have, cleanPayee);
  const found = read_.map((t) => {
    const said = t.payee.replace(/\s+/g, ' ').trim();
    const payee = cleanPayee(withoutTown(t.payee, t.town)), raw = said && said.toLowerCase() !== payee.toLowerCase() ? said : undefined;
    // A rule for its name (Always do this for <payee>) first: its name and its category.
    const rule = ruleFor(plan.rules, payee);
    return { ...t, payee: rule?.payee || (raw && memory.get(payee.toLowerCase())) || payee, raw, ruled: rule?.category };
  });
  const fixes = wayOnlyFixes(found, account, have);
  const renames = renameFixes(found, account, have, fixes);
  const fixed = new Set(fixes.values()), others = have.filter((q) => !fixed.has(q.id));
  // Already in: by its bank ID, day, amount, and a payee alike; or by the bank's wording in its note, however it was renamed since.
  const fresh = found.filter((t, i) => !fixes.has(i) && !renames.has(i) && !already(t, account, others) && !(t.raw && already({ ...t, payee: t.raw }, account, others)) && !noted(t, account, others));
  const lastCat = (payee: string) => [...have].reverse().find((q) => q.payee && q.category && q.payee.toLowerCase() === payee.toLowerCase())?.category;
  // A logo picked for a payee before goes on with it.
  const lastLogo = (payee: string) => [...have].reverse().find((q) => q.payee && q.institution && q.payee.toLowerCase() === payee.toLowerCase())?.institution;
  // What each fresh row plainly pays, in the file's order, no planned day paid twice; then what was picked instead (picked, by row).
  const payments = (plan.payments || []).filter((x) => !x.card);
  const guessed: (Planned | undefined)[] = (() => {
    const taken = paidDays(have, props.dues || {});
    // A payee linked to a payment before links to it again (learnedLinks).
    const same = withLearned(paysBill, have);
    return fresh.map((t) => { const g = plannedFor(t, account, payments, props.dues || {}, checking, taken, same); if (g) taken.add(g.payment + ' ' + g.due); return g; });
  })();
  const linkOf = (i: number) => (i in picked ? picked[i] : guessed[i]?.payment || '');
  // What each fresh row is for: a category, or a move to or from another of the household's accounts (guessCategory.ts).
  const cats = props.categories || [];
  const guesses = fresh.map((t, i) => guessFor(t, account, plan, cats, t.ruled || (t.payee ? lastCat(t.payee) : undefined), payments.find((q) => q.id === linkOf(i))));
  // Rows brought in before with no category take one now: the one this row is, matched by its wording or a payee alike.
  const named = (i: number) => (renames.has(i) ? found[i].payee : undefined);
  const recat = new Map<string, string>();
  found.forEach((t, i) => {
    if (fresh.includes(t) || fixes.has(i)) return;
    const q = have.find((q) => !recat.has(q.id) && q.account === account && !q.to && !q.category && !q.splits?.length && q.date === t.date && Math.abs(q.amount - t.amount) < 0.005
      && ((t.raw && (q.note || '').includes(t.raw)) || (!!q.payee && !!t.payee && alike(q.payee, t.payee))));
    if (!q) return;
    const g = guessFor({ payee: named(i) || q.payee, amount: q.amount, kind: t.kind }, account, plan, cats, (named(i) || q.payee) ? lastCat(named(i) || q.payee!) : undefined, payments.find((x) => x.id === q.payment));
    if (g.category) recat.set(q.id, g.category);
  });
  const nameOf = (id: string) => (plan.accounts || []).find((a) => a.id === id)?.name || 'another account';
  const bring = async (e: Event) => {
    e.preventDefault();
    if (!fresh.length && !fixes.size && !renames.size && !recat.size) { setProblem(found.length ? 'All of them are in already.' : 'Nothing in this file reads as a transaction: check the columns.'); return; }
    // Each CREDIT or DEBIT row takes its payee, the bank's wording as a note, and the payee's last category and logo where it has none.
    const fix = new Map([...fixes].map(([i, id]) => [id, found[i]]));
    // A payee that was the bank's own words takes the clearer name; its category, logo, and note stay.
    const rename = new Map([...renames].map(([i, id]) => [id, found[i].payee!]));
    const kept = have.map((q) => {
      if (rename.has(q.id) || recat.has(q.id)) return { ...q, payee: rename.get(q.id) || q.payee, category: q.category || recat.get(q.id) };
      const t = fix.get(q.id);
      return t ? { ...q, payee: t.payee || q.payee, note: q.note || (t.raw ? (t.memo ? `${t.memo} (${t.raw})` : t.raw) : t.memo) || undefined, category: q.category || (t.payee && lastCat(t.payee)) || undefined, institution: q.institution || (t.payee && lastLogo(t.payee)) || undefined, bank: q.bank || t.id } : q;
    });
    const added: finance.Transaction[] = fresh.map((t, i) => {
      const g = guesses[i];
      const x: finance.Transaction = { id: '', date: t.date, account, amount: t.amount, payee: t.payee || undefined, category: g.category, institution: (t.payee && lastLogo(t.payee)) || undefined, note: t.raw ? (t.memo ? `${t.memo} (${t.raw})` : t.raw) : t.memo || undefined, bank: t.id, payment: linkOf(i) || undefined, review: true };
      // A move between the household's own accounts: out of this one to it, or out of it into this one (its leaving half kept).
      if (!g.account) return x;
      return t.amount < 0 ? { ...x, to: g.account, category: undefined, payment: undefined } : { ...x, account: g.account, to: account, amount: -t.amount, bank: undefined, toBank: t.id, category: undefined, payment: undefined };
    });
    setBusy(true);
    const ok = await props.saveLedger!({ ...(ledger || { transactions: [] }), transactions: [...kept, ...added] });
    if (ok && fromBank && bankAcc) {
      // The bank's account is matched to this one from now on, and its balance is the bank's, on the bank's day.
      const saved = await props.save({ ...plan, accounts: (plan.accounts || []).map((a) => a.id === account ? withBankBalance(a, bankAcc) : a.simplefin === bankAcc.id ? { ...a, simplefin: undefined } : a) });
      setBusy(false);
      if (!saved) return;
      const left = (bankRead?.accounts || []).filter((b) => b.id !== bankAcc.id && !done.includes(b.id));
      setDone([...done, bankAcc.id]);
      if (left.length) { pickSrc(left[0].id); return; }
      props.close();
      return;
    }
    setBusy(false);
    if (ok) props.close();
  };
  const connect = async (e: Event) => {
    e.preventDefault();
    setBusy(true); setProblem('');
    try {
      if (await props.bank!.connect(code.trim())) { setCode(''); setBankOn(true); setBusy(false); await readBank(); return; }
    } catch (err) { setProblem(errorOf(err)); }
    setBusy(false);
  };
  const turnOff = async () => {
    setBusy(true);
    try { await props.bank!.turnOff(); props.close(); } catch (err) { setProblem(errorOf(err)); setBusy(false); }
  };
  if (fromBank && bankOn === false) return (
    <form class="finform finimport" onSubmit={connect}>
      <div class="formhead"><h2 id="finSheetTitle">Connect your bank</h2></div>
      <p class="formsub muted">Through SimpleFIN Bridge, read-only. Transactions pass through SimpleFIN and MX on the way here.</p>
      <div class="formgrid">
        <Field label="Setup code" wide><input id="bankCode" value={code} onInput={input(setCode)} autocomplete="off" spellcheck={false} placeholder="From simplefin.org" /></Field>
      </div>
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions"><span class="grow" />
        <button type="button" class="small" onClick={props.close} disabled={busy}>Cancel</button>
        <button type="submit" class="primary small" disabled={busy || !code.trim()}>{busy ? 'Connecting…' : 'Connect'}</button>
      </div>
    </form>
  );
  const colPick = (label: string, k: keyof Columns) => (
    <Field label={label}><select value={cols?.[k] ?? -1} onChange={(e) => setCols({ ...cols!, [k]: Number((e.target as HTMLSelectElement).value) })}>
      <option value={-1}>None</option>
      {header.map((h, i) => <option key={i} value={i}>{h || `Column ${i + 1}`}</option>)}
    </select></Field>
  );
  return (
    <form class="finform finimport" onSubmit={bring}>
      <div class="formhead"><h2 id="finSheetTitle">{fromBank ? 'From the bank' : "Import a bank's file"}</h2></div>
      {!fromBank && <p class="formsub muted">A CSV or OFX/QFX file from your bank. Read on this device only.</p>}
      {fromBank && !bankRead && <p class="formsub muted" role="status">{busy || bankOn === null ? 'Reading…' : ''}</p>}
      {fromBank && bankRead && !bankRead.accounts.length && <p class="formsub muted">No accounts at SimpleFIN yet.</p>}
      {fromBank && !!bankRead?.problems?.length && <p class="formsub muted importnote" title={bankRead.problems.join('\n')}>{bankRead.problems.length === 1 ? 'A bank needs a look at simplefin.org' : `${bankRead.problems.length} banks need a look at simplefin.org`}</p>}
      {fromBank && bankRead && !!bankRead.accounts.length && <div class="formgrid">
        <Field label="From"><select id="bankFrom" value={src} onChange={(e) => pickSrc((e.target as HTMLSelectElement).value)}>
          {bankRead.accounts.map((b) => <option key={b.id} value={b.id}>{done.includes(b.id) ? '✓ ' : ''}{b.name}{b.bank ? ` · ${b.bank}` : ''}</option>)}
        </select></Field>
        <AccountSelect label="Into" value={account} set={(a) => { setAccount(a); setPicked({}); }} accounts={accounts} none="Pick an account" />
        {bankAcc?.balanceDate && account && <p class="muted wide importnote">Balance {money(owed(accounts.find((a) => a.id === account)?.kind || '') ? -bankAcc.balance : bankAcc.balance)} on {dayLongOf(bankAcc.balanceDate)}</p>}
      </div>}
      {!fromBank && <div class="formgrid">
        <Field label="File"><span class="importfile">
          <input ref={file} type="file" accept=".csv,.ofx,.qfx,text/csv" hidden onChange={(e) => read(e.currentTarget.files?.[0])} />
          <button type="button" class="small" onClick={() => file.current?.click()}>{name ? 'Pick another file' : 'Pick a file'}</button>
          {name && <span class="muted">{name}</span>}
        </span></Field>
        <AccountSelect label="Into the ledger of" value={account} set={(a) => { setAccount(a); setPicked({}); setFlip(null); }} accounts={accounts} />
        {cols && <>
          {colPick('Day', 'date')}
          {colPick('Amount', 'amount')}
          {cols.amount < 0 && colPick('Money out', 'debit')}
          {cols.amount < 0 && colPick('Money in', 'credit')}
          {colPick('Payee', 'payee')}
          {signed && <label class="fcheckbox wide"><input type="checkbox" checked={flipped} onClick={tick(setFlip)} /> Charges are plus amounts in this file (American Express writes them so)</label>}
          {signed && flip === null && guessFlip && <p class="formsub muted wide importnote">Most rows in this card's file are plus amounts, so they're read as charges and its minus amounts as payments to it.</p>}
        </>}
      </div>}
      {(fromBank ? !!bankAcc && !!account : !!text) && <>
        <h3 class="formsub">{found.length ? `${fresh.length} to bring in` : 'Nothing found yet'} <span class="muted">{[fixes.size ? `${fixes.size} brought in before as CREDIT or DEBIT, given their payee` : '', renames.size ? `${renames.size} brought in before, given clearer names` : '', recat.size ? `${recat.size} brought in before, given a category` : '', found.length - fresh.length - fixes.size - renames.size ? `${found.length - fresh.length - fixes.size - renames.size} already in, skipped` : ''].filter(Boolean).join(' · ')}</span></h3>
        {!ofx && found.length > 1 && found.every((t) => !t.payee || wayOnly(t.payee)) && <p class="formerr bad importnote" role="alert">No payee here is a name, only {found.find((t) => t.payee)?.payee ? `“${found.find((t) => t.payee)!.payee}”` : 'empty'}: pick the column with the names under Payee.</p>}
        {plusRead && cardHere && <p class="importnote importwarn" role="alert">Most of these rows are read as money coming in, which on {here?.name || 'this card'} lowers what it owes. A card's file writes its charges as plus amounts (American Express does).{' '}
          <button type="button" class="small" onClick={() => setFlip(true)}>Read them as charges</button></p>}
        {plusRead && !cardHere && <p class="importnote importwarn" role="alert">Most of these rows are money coming in, which is how a card's file writes its charges (American Express does).{' '}
          {toCard ? <button type="button" class="small" onClick={() => { setAccount(toCard.id); setPicked({}); setFlip(null); }}>Bring it into {toCard.name}</button> : "If it's a card's file, pick the card above."}</p>}
        {fresh.length > 0 && (() => {
          // What comes in, before Bring in: how many go out and in, and how much.
          const out = fresh.filter((t) => t.amount < 0), inn = fresh.filter((t) => t.amount > 0);
          const sum = (l: typeof fresh) => money(Math.round(l.reduce((a, t) => a + Math.abs(t.amount), 0) * 100) / 100);
          return <p class="muted importnote importsum">{out.length} out, {sum(out)} · {inn.length} in, {sum(inn)}</p>;
        })()}
        {guessed.some(Boolean) && <p class="muted importnote">Rows that match a planned payment pay it. Change any below.</p>}
        <ul class="importlist">
          {found.slice(0, 60).map((t, i) => {
            const k = fresh.indexOf(t), fixing = fixes.has(i), renaming = renames.has(i), dup = k < 0 && !fixing && !renaming;
            const g = k < 0 ? undefined : guessed[k], link = k < 0 ? '' : linkOf(k), x = payments.find((q) => q.id === link);
            return <li key={i} class={dup ? 'dup' : ''}>
              <Mark brand={payeeBrand(t.payee ? lastLogo(t.payee) : undefined, t.payee)} name={t.payee || '?'} size="sm" auto={!!t.payee} />
              <span class="grow"><strong>{t.payee || 'No payee'}</strong><small>{t.raw ? `${t.raw} · ` : ''}{dayLongOf(t.date)}{fixing ? ' · gives the CREDIT or DEBIT row its payee' : renaming ? ' · gives the one brought in before this name' : dup ? ' · already in' : guesses[k]?.account ? ` · moves ${t.amount < 0 ? 'to' : 'from'} ${nameOf(guesses[k].account!)}` : guesses[k]?.category ? ` · ${guesses[k].category}` : ''}</small>
                {g && <span class="importlink"><small>{!x ? 'Not a planned payment' : k in picked ? `Pays ${x.name}` : `Looks like ${x.name}, planned ${money(x.amount)}`}</small>
                  <select aria-label={`What ${t.payee} on ${dayLongOf(t.date)} pays`} value={link} onChange={(e) => setPicked({ ...picked, [k]: (e.target as HTMLSelectElement).value })}>
                    <option value="">Nothing planned</option>
                    {payments.map((q) => <option key={q.id} value={q.id}>{q.name}</option>)}
                  </select></span>}
              </span>
              <span class={t.amount > 0 ? 'fx-in' : ''}>{signedOf(t.amount)}</span>
            </li>;
          })}
        </ul>
        {found.length > 60 && <p class="muted">And {found.length - 60} more.</p>}
      </>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions">{fromBank && bankOn && <button type="button" id="bankOff" class="small" onClick={turnOff} disabled={busy}>Turn off</button>}<span class="grow" />
        <button type="button" class="small" onClick={props.close} disabled={busy}>{fromBank && done.length ? 'Done' : 'Cancel'}</button>
        <button type="submit" class="primary small" disabled={busy || (fromBank && !account) || (!fresh.length && !fixes.size && !renames.size && !recat.size)}>{[fresh.length ? `Bring in ${fresh.length}` : '', fixes.size + new Set([...renames.values(), ...recat.keys()]).size ? `${fresh.length ? 'fix' : 'Fix'} ${fixes.size + new Set([...renames.values(), ...recat.keys()]).size}` : ''].filter(Boolean).join(', ') || 'Bring in'}</button>
      </div>
    </form>
  );
}
