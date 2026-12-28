import { useEffect, useRef, useState } from 'preact/hooks';
import { brandOf, Mark } from '../Mark';
import { theHost } from '../../mirror';
import { Row, Rows } from '../../parts/Row';
import { bankAccountName, bankKinds, firstPicks, withBankBalance } from '../bankMatch';
import { money, moneyIn, owed, plural } from '../money';
import type { SyncBank } from '../widgets/Sync';
import { type BankOps, errorOf, Field, held, input, type LinkOps } from './shared';

/** Whether a bank connected no longer lets the homelab in: it is signed in to again, in place. */
export const bankAgain = (st: banksync.BankState) => !!st.refused || st.banks.some((b) => b.again);

type Step = 'start' | 'banks' | 'keys' | 'code' | 'ready' | 'wait' | 'pick' | 'done';

interface ConnectProps {
  plan: finance.Plan;
  /** Signing in on Plaid's own page, and reading what the banks have: on a phone too. */
  link: LinkOps;
  /** What only the homelab's own computer does: a key or a code typed in, a bank's end. */
  host?: BankOps;
  save: (plan: finance.Plan) => Promise<boolean>;
  sync: SyncBank;
  close: () => void;
  /** Opened from Your banks: shows them, whether an account is matched yet or not. */
  list?: boolean;
}

const bankMark = (name: string) => <Mark brand={brandOf('', name, 'checking')} kind="checking" name={name} stock />;

/** Connect your bank, as a banking app does: sign in on Plaid's own page in a window beside this one, watch it come in, say
 *  which account each is, done. Its banks after that, with Reconnect. No password or key ever passes through here but on the
 *  homelab's own computer, where Plaid's keys and SimpleFIN's code are typed in. */
export function ConnectForm({ plan, link, host, save, sync, close, list }: ConnectProps) {
  const [st, setSt] = useState<banksync.BankState | null>(null);
  const [step, setStep] = useState<Step>('start');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [code, setCode] = useState('');
  const [client, setClient] = useState('');
  const [secret, setSecret] = useState('');
  const [ending, setEnding] = useState('');
  // The page to sign in on, the bank it is for ('' a new one), and the window it is in.
  const [page, setPage] = useState('');
  const [forBank, setForBank] = useState('');
  const popup = useRef<Window | null>(null);
  // The bank just connected, its accounts, and what each is to be.
  const [joined, setJoined] = useState('');
  const [theirs, setTheirs] = useState<simplefin.Account[] | null>(null);
  const [picks, setPicks] = useState<Record<string, string>>({});
  const [said, setSaid] = useState('');
  const open = useRef(true);
  useEffect(() => () => { open.current = false; }, []);
  const run = async (f: () => Promise<void>) => {
    setBusy(true); setProblem('');
    try { await f(); } catch (e) { if (open.current) setProblem(errorOf(e)); }
    if (open.current) setBusy(false);
  };
  const mine = (plan.accounts || []).filter((a) => !held(a.kind));
  const matched = mine.some((a) => a.simplefin);

  /** What the banks have that isn't one of the accounts here yet. A bank just connected can take a minute to have it. */
  const readAccounts = (tries = 4) => {
    setStep('pick'); setTheirs(null);
    return run(async () => {
      for (let i = 1; ; i++) {
        try {
          const read = await link.read(), have = new Set((plan.accounts || []).map((a) => a.simplefin));
          if (!open.current) return;
          const left = read.accounts.filter((b) => !have.has(b.id));
          setTheirs(left); setPicks(firstPicks(left, mine, (inst, name) => brandOf(inst, name, 'checking')));
          return;
        } catch (e) {
          if (i >= tries || !/minute|ready|still/i.test(errorOf(e))) throw e;
          await new Promise((r) => { setTimeout(r, 8000); });
          if (!open.current) return;
        }
      }
    });
  };
  useEffect(() => {
    link.state().then((s) => { setSt(s); if (!s.on) return; if (list || matched || bankAgain(s)) setStep('banks'); else readAccounts(); }, (e) => setProblem(errorOf(e)));
  }, []);

  /** Its page is asked for first, so that Continue opens it at once: a browser only lets a click open a window. */
  const ready = (bank: string) => {
    setForBank(bank); setPage(''); setStep('ready');
    run(async () => { const url = await link.signIn(bank); if (!open.current) return; if (url) setPage(url); else setStep('wait'); });
  };
  const goThere = () => { popup.current = link.open(page); setProblem(''); setStep('wait'); };
  useEffect(() => {
    if (step !== 'wait') return;
    let timer = 0, stopped = false, asking = false;
    const ask = () => {
      if (asking) return;
      clearTimeout(timer); asking = true;
      link.signedIn().then((r) => {
        asking = false;
        if (stopped) return;
        if (!r.over) { timer = window.setTimeout(ask, 3000); return; }
        try { popup.current?.close(); } catch { /* the person closes it */ }
        setSt(r.state);
        if (forBank) { setStep('banks'); return; }
        setJoined(r.names.join(' and '));
        readAccounts();
      }, (e) => { asking = false; if (stopped) return; setProblem(errorOf(e)); setStep(st?.on ? 'banks' : 'start'); });
    };
    // Back from Plaid's page (an iPad shows it in front of this one): asked at once.
    const back = () => { if (!document.hidden) ask(); };
    timer = window.setTimeout(ask, 1500);
    document.addEventListener('visibilitychange', back);
    return () => { stopped = true; clearTimeout(timer); document.removeEventListener('visibilitychange', back); };
  }, [step]);

  const start = () => (st?.plaid ? ready('') : setStep('keys'));
  const keepKeys = (e: Event) => { e.preventDefault(); run(async () => { setSt(await host!.plaidKeys(client, secret)); setClient(''); setSecret(''); setTimeout(() => ready('')); }); };
  const claim = (e: Event) => { e.preventDefault(); run(async () => { const was = !!st?.refused; const now = await host!.connect(code.trim()); setSt(now); setCode(''); if (was && matched) setStep('banks'); else { setJoined('SimpleFIN'); setTimeout(() => readAccounts()); } }); };
  const end = (id: string) => {
    if (ending !== id) { setEnding(id); return; }
    run(async () => { setEnding(''); const now = id === 'simplefin' ? await host!.turnOff() : await host!.disconnect(id); setSt(now); if (!now.on) setStep('start'); });
  };

  const bring = (e: Event) => {
    e.preventDefault();
    run(async () => {
      const into = new Map((theirs || []).filter((b) => picks[b.id] && !picks[b.id].startsWith('new:')).map((b) => [picks[b.id], b]));
      const fresh = (theirs || []).filter((b) => picks[b.id]?.startsWith('new:')).map((b): finance.Account => {
        const kind = picks[b.id].slice(4), foreign = !!b.currency && b.currency !== (plan.currency || 'USD');
        return withBankBalance({ id: '', name: bankAccountName(b), kind, institution: brandOf('', b.bank || b.name, kind) || undefined, balance: owed(kind) ? Math.round(-b.balance * 100) / 100 : b.balance, currency: foreign ? b.currency : undefined }, b);
      });
      const n = into.size + fresh.length;
      if (!n) { close(); return; }
      if (!await save({ ...plan, accounts: [...(plan.accounts || []).map((a) => { const b = into.get(a.id); return b ? withBankBalance(a, b) : a; }), ...fresh] })) return;
      let came = '';
      try { const q = await sync(true); came = q.added ? `${plural(q.added, 'transaction')} to review` : ''; } catch { came = 'Its transactions come in tonight'; }
      setSaid([plural(n, 'account'), came].filter(Boolean).join(' · '));
      setStep('done');
    });
  };

  const oops = problem && <p class="formerr bad" role="alert">{problem}</p>;
  const waiting = (what: string) => <p class="fx-signingin" role="status"><span class="spin" aria-hidden="true" />{what}</p>;
  const whose = forBank ? st?.banks.find((b) => b.id === forBank)?.name || '' : joined;
  const head = (title: string, sub?: string) => <>
    <div class="fx-linkhead"><span class="fx-linkpair" aria-hidden="true"><span class="fx-linkhome"><svg viewBox="0 0 24 24"><path d="M4 11.2 12 4.5l8 6.7V19a1 1 0 0 1-1 1h-4.5v-5.5h-5V20H5a1 1 0 0 1-1-1z" /></svg></span><i /><i /><i />{whose ? bankMark(whose) : <span class="fx-linkmany">{['Chase', 'Bank of America', 'American Express'].map(bankMark)}</span>}</span>
      <h2 id="finSheetTitle">{title}</h2>{sub && <p class="muted">{sub}</p>}</div></>;

  if (!st) return <div class="finform fx-connect">{head('Your bank')}{problem ? oops : waiting('Looking…')}<div class="actions finactions"><span class="grow" /><button type="button" class="small" onClick={close}>Cancel</button></div></div>;

  if (step === 'banks') return (
    <div class="finform fx-connect">
      <div class="formhead"><h2 id="finSheetTitle">Your banks</h2></div>
      <Rows kind="fx-rows">
        {st.simplefin && <Row lead={bankMark('SimpleFIN')} title="SimpleFIN" sub={st.refused ? 'Needs a new setup code' : 'Read every day'} subTone={st.refused ? 'warn' : ''}
          end={host ? <>{st.refused && <button type="button" class="small" aria-label="Reconnect SimpleFIN" onClick={() => { setProblem(''); setStep('code'); }}>Reconnect</button>}{endButton('simplefin', 'SimpleFIN')}</> : st.refused ? <span class="muted">{`On ${theHost}`}</span> : undefined} />}
        {st.banks.map((b) => <Row key={b.id} lead={bankMark(b.name)} title={b.name} sub={b.again ? 'Sign in again' : 'Read every day'} subTone={b.again ? 'warn' : ''}
          end={<>{b.again && <button type="button" class="small" aria-label={`Reconnect ${b.name}`} disabled={busy} onClick={() => ready(b.id)}>Reconnect</button>}{host && endButton(b.id, b.name)}</>} />)}
      </Rows>
      {oops}
      <div class="actions finactions"><button type="button" class="small" disabled={busy} onClick={() => readAccounts(1)}>Accounts…</button><span class="grow" />
        <button type="button" class="small" onClick={close}>Done</button>
        {(host || st.plaid) && <button type="button" class="primary small" disabled={busy} onClick={() => { setProblem(''); setStep('start'); }}>Add a bank</button>}
      </div>
    </div>
  );

  if (step === 'start') return (
    <div class="finform fx-connect">
      {head(st.on ? 'Add a bank' : 'Connect your bank', 'New transactions and balances, every day')}
      <ul class="fx-linkfacts">
        <li><strong>Read-only</strong><span class="muted">Nothing can be moved or paid</span></li>
        <li><strong>Your password stays with your bank</strong><span class="muted">You sign in on Plaid’s page, not here</span></li>
        <li><strong>Kept on your homelab</strong><span class="muted">Ends whenever you disconnect</span></li>
      </ul>
      {!st.plaid && !host && <p class="formsub muted">{`First add your Plaid keys here, on ${theHost}.`}</p>}
      {st.plaid && !st.left && <p class="formsub muted">All 10 of the Trial plan’s banks are used.</p>}
      {oops}
      <div class="actions finactions">{host && !(st.simplefin && !st.refused) && <button type="button" class="small" onClick={() => { setProblem(''); setStep('code'); }}>Use SimpleFIN</button>}<span class="grow" />
        <button type="button" class="small" onClick={st.on ? () => { setProblem(''); setStep('banks'); } : close}>{st.on ? 'Back' : 'Cancel'}</button>
        <button type="button" class="primary small" disabled={busy || (!st.plaid && !host) || (st.plaid && !st.left)} onClick={start}>Continue</button></div>
    </div>
  );

  if (step === 'keys') return (
    <form class="finform fx-connect" onSubmit={keepKeys}>
      {head('Your Plaid keys', 'Once, from dashboard.plaid.com')}
      <div class="formgrid">
        <Field label="Client ID" wide><input id="plaidClient" value={client} onInput={input(setClient)} autocomplete="off" spellcheck={false} /></Field>
        <Field label="Production secret" wide><input id="plaidSecret" type="password" value={secret} onInput={input(setSecret)} autocomplete="off" /></Field>
      </div>
      {oops}
      <div class="actions finactions"><button type="button" class="small" onClick={() => link.open('https://dashboard.plaid.com/developers/keys')}>Get them</button><span class="grow" />
        <button type="button" class="small" onClick={() => { setProblem(''); setStep('start'); }}>Back</button>
        <button type="submit" class="primary small" disabled={busy || !client.trim() || !secret.trim()}>{busy ? 'Saving…' : 'Save keys'}</button></div>
    </form>
  );

  if (step === 'code') return (
    <form class="finform fx-connect" onSubmit={claim}>
      {head('SimpleFIN', 'Read-only. Transactions pass through SimpleFIN and MX on the way here.')}
      <div class="formgrid"><Field label={st.simplefin ? 'New setup code' : 'Setup code'} wide><input id="bankCode" value={code} onInput={input(setCode)} autocomplete="off" spellcheck={false} placeholder="From simplefin.org" /></Field></div>
      {oops}
      <div class="actions finactions"><span class="grow" /><button type="button" class="small" onClick={() => { setProblem(''); setStep(st.on ? 'banks' : 'start'); }}>Back</button>
        <button type="submit" class="primary small" disabled={busy || !code.trim()}>{busy ? 'Connecting…' : 'Connect'}</button></div>
    </form>
  );

  if (step === 'ready' || step === 'wait') {
    const name = st.banks.find((b) => b.id === forBank)?.name;
    return (
      <div class="finform fx-connect">
        {head(name ? `Sign in to ${name}` : 'Sign in to your bank', step === 'wait' ? 'Finish in the window that opened, then come back.' : 'Plaid’s page opens in its own window.')}
        {step === 'wait' ? waiting('Waiting for your sign-in…') : !page && !problem && waiting('Getting the page…')}
        {oops}
        <div class="actions finactions">{step === 'wait' && page && <button type="button" class="small" onClick={goThere}>Open it again</button>}<span class="grow" />
          <button type="button" class="small" onClick={close}>Cancel</button>
          {step === 'ready' && (problem ? <button type="button" class="primary small" disabled={busy} onClick={() => ready(forBank)}>Try again</button>
            : <button type="button" class="primary small" disabled={!page} onClick={goThere}>Open Plaid</button>)}</div>
      </div>
    );
  }

  if (step === 'done') return (
    <div class="finform fx-connect">
      {head(joined && joined !== 'SimpleFIN' ? `${joined} is connected` : 'Connected', said)}
      <div class="actions finactions"><span class="grow" /><button type="button" class="primary small" data-closes onClick={close}>Done</button></div>
    </div>
  );

  const taken = new Set(Object.values(picks).filter((p) => p && !p.startsWith('new:')));
  const free = mine.filter((a) => !a.simplefin);
  return (
    <form class="finform fx-connect" onSubmit={bring}>
      {head(joined && joined !== 'SimpleFIN' ? `${joined} is connected` : 'Your accounts', theirs?.length ? 'Which account is each?' : undefined)}
      {!theirs && !problem && waiting('Reading its accounts…')}
      {theirs && !theirs.length && <p class="muted fx-allin">All its accounts are here already.</p>}
      {!!theirs?.length && <Rows kind="fx-rows fx-matches">{theirs.map((b) => <Row key={b.id} lead={bankMark(b.bank || b.name)} title={bankAccountName({ name: b.name })} sub={[b.bank, b.currency && b.currency !== (plan.currency || 'USD') ? moneyIn(b.balance, b.currency) : money(b.balance)].filter(Boolean).join(' · ')}
        end={<select class="fx-pickacct" aria-label={`${b.name} is`} value={picks[b.id]} onChange={(e) => setPicks({ ...picks, [b.id]: e.currentTarget.value })}>
          {!!free.length && <optgroup label="Your accounts">{free.map((a) => <option key={a.id} value={a.id} disabled={taken.has(a.id) && picks[b.id] !== a.id}>{a.name}</option>)}</optgroup>}
          <optgroup label="Add as new">{bankKinds.map(([k, n]) => <option key={k} value={'new:' + k}>New: {n}</option>)}</optgroup>
          <option value="">Leave out</option>
        </select>} />)}</Rows>}
      {oops}
      <div class="actions finactions"><span class="grow" />
        <button type="button" class="small" onClick={close}>{theirs && !theirs.length ? 'Done' : 'Cancel'}</button>
        {problem && !theirs ? <button type="button" class="primary small" disabled={busy} onClick={() => readAccounts()}>Try again</button>
          : !!theirs?.length && <button type="submit" class="primary small" disabled={busy || !Object.values(picks).some(Boolean)}>{busy ? 'Bringing in…' : 'Bring them in'}</button>}</div>
    </form>
  );

  function endButton(id: string, name: string) {
    return <button type="button" class={ending === id ? 'danger small' : 'small'} disabled={busy} aria-label={`Disconnect ${name}`} title="What came in stays" onClick={() => end(id)}>{ending === id ? 'Disconnect now' : 'Disconnect'}</button>;
  }
}
