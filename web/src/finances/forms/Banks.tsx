import { useEffect, useRef, useState } from 'preact/hooks';
import { brandOf, Mark } from '../Mark';
import { Row, Rows } from '../../parts/Row';
import { Segmented } from '../../parts/Segmented';
import { type BankOps, errorOf, Field, input } from './shared';

/** Whether a bank connected no longer lets the homelab in: it is signed in to again, in place. */
export const bankAgain = (st: app.BankState) => !!st.refused || st.banks.some((b) => b.again);

/** Your banks: each connection, with Reconnect on one that stopped, and another added, through SimpleFIN or Plaid. On the
 *  computer only: a code or key typed here goes to .env, never to a page. */
export function Banks({ st, ops, changed, read, close }: { st: app.BankState; ops: BankOps; changed: (st: app.BankState) => void; read: () => void; close: () => void }) {
  const [way, setWay] = useState(st.simplefin && !st.refused ? 'plaid' : 'simplefin');
  const [code, setCode] = useState('');
  const [client, setClient] = useState('');
  const [secret, setSecret] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const [ending, setEnding] = useState('');
  // The sign-in waited for on Plaid's page: the bank signed in to again, "new" for another one.
  const [waiting, setWaiting] = useState('');
  const open = useRef(true);
  useEffect(() => () => { open.current = false; }, []);
  useEffect(() => {
    if (!waiting) return;
    let timer = 0, stopped = false;
    const ask = () => ops.signedIn().then((r) => {
      if (stopped) return;
      if (!r.over) { timer = window.setTimeout(ask, 3000); return; }
      setWaiting(''); changed(r.state);
    }, (e) => { if (!stopped) { setWaiting(''); setProblem(errorOf(e)); } });
    timer = window.setTimeout(ask, 1500);
    return () => { stopped = true; clearTimeout(timer); };
  }, [waiting]);
  const run = async (f: () => Promise<void>) => {
    setBusy(true); setProblem('');
    try { await f(); } catch (e) { if (open.current) setProblem(errorOf(e)); }
    if (open.current) setBusy(false);
  };
  const signIn = (id: string) => run(async () => { await ops.signIn(id); setWaiting(id || 'new'); });
  const add = (e: Event) => {
    e.preventDefault();
    if (way === 'simplefin') { run(async () => { changed(await ops.connect(code.trim())); setCode(''); setWay('plaid'); }); return; }
    if (st.plaid) { signIn(''); return; }
    run(async () => { changed(await ops.plaidKeys(client, secret)); setClient(''); setSecret(''); });
  };
  const end = (id: string) => run(async () => {
    if (ending !== id) { setEnding(id); return; }
    setEnding(''); changed(id === 'simplefin' ? await ops.turnOff() : await ops.disconnect(id));
  });
  const endButton = (id: string, name: string) => <button type="button" class={ending === id ? 'danger small' : 'small'} disabled={busy || !!waiting} aria-label={`Disconnect ${name}`} title="What came in stays" onClick={() => end(id)}>{ending === id ? 'Disconnect now' : 'Disconnect'}</button>;
  const again = () => { setWay('simplefin'); document.getElementById('bankCode')?.focus(); };
  const full = way === 'plaid' && st.plaid && !st.left;
  const ready = way === 'simplefin' ? !!code.trim() : st.plaid ? !full : !!client.trim() && !!secret.trim();
  return (
    <form class="finform finbanks" onSubmit={add}>
      <div class="formhead"><h2 id="finSheetTitle">{st.on ? 'Your banks' : 'Connect your bank'}</h2></div>
      {st.on && <Rows kind="fx-rows">
        {st.simplefin && <Row lead={<Mark kind="checking" name="SimpleFIN" stock />} title="SimpleFIN" sub={st.refused ? 'Needs a new setup code' : 'Read every day'} subTone={st.refused ? 'warn' : ''}
          end={<>{st.refused && <button type="button" class="small" aria-label="Reconnect SimpleFIN" onClick={again}>Reconnect</button>}{endButton('simplefin', 'SimpleFIN')}</>} />}
        {st.banks.map((b) => <Row key={b.id} lead={<Mark brand={brandOf('', b.name, 'checking')} kind="checking" name={b.name} stock />} title={b.name} sub={waiting === b.id ? 'Waiting for your sign-in…' : b.again ? 'Sign in again' : 'Read every day'} subTone={b.again ? 'warn' : ''}
          end={<>{b.again && <button type="button" class="small" aria-label={`Reconnect ${b.name}`} disabled={busy || !!waiting} onClick={() => signIn(b.id)}>Reconnect</button>}{endButton(b.id, b.name)}</>} />)}
      </Rows>}
      <div class="fx-bankway"><Segmented label="Through" value={way} pick={(w) => { setWay(w); setProblem(''); }} options={[['simplefin', 'SimpleFIN'], ['plaid', 'Plaid']]} /></div>
      <p class="formsub muted">{way === 'simplefin' ? 'Read-only. Transactions pass through SimpleFIN and MX on the way here.' : full ? 'All 10 of the Trial plan’s banks are used.' : 'Read-only. You sign in on Plaid’s page, in your browser.'}</p>
      {way === 'simplefin' && <div class="formgrid"><Field label={st.simplefin ? 'New setup code' : 'Setup code'} wide><input id="bankCode" value={code} onInput={input(setCode)} autocomplete="off" spellcheck={false} placeholder="From simplefin.org" /></Field></div>}
      {way === 'plaid' && !st.plaid && <div class="formgrid">
        <Field label="Client ID"><input id="plaidClient" value={client} onInput={input(setClient)} autocomplete="off" spellcheck={false} placeholder="From dashboard.plaid.com" /></Field>
        <Field label="Production secret"><input id="plaidSecret" type="password" value={secret} onInput={input(setSecret)} autocomplete="off" /></Field>
      </div>}
      {waiting === 'new' && <p class="formsub muted" role="status">Waiting for your sign-in…</p>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions"><span class="grow" />
        <button type="button" class="small" onClick={close}>{st.on ? 'Done' : 'Cancel'}</button>
        {st.on && <button type="button" class="small" onClick={read} disabled={busy || !!waiting}>Bring in transactions</button>}
        <button type="submit" class="primary small" disabled={busy || !!waiting || !ready}>{busy ? 'Connecting…' : way === 'plaid' && !st.plaid ? 'Save keys' : way === 'plaid' ? 'Connect a bank' : 'Connect'}</button>
      </div>
    </form>
  );
}
