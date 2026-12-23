import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../../core';
import { ago } from '../../format';
import { Row, Rows } from '../../parts/Row';
import { Mark } from '../Mark';

/** Reads the banks now (true), or only says how they stand. */
export type SyncBank = (read: boolean) => Promise<banksync.Quick>;

/** Sync now, on a phone or another computer: the homelab reads its banks, and what came in is said beside it. No button with no bank read here. */
export function SyncButton({ sync }: { sync: SyncBank }) {
  const [q, setQ] = useState<banksync.Quick | null>(null);
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState<{ text: string; bad?: boolean } | null>(null);
  useEffect(() => { sync(false).then(setQ, () => {}); }, []);
  if (!q?.on) return null;
  const run = async () => {
    setBusy(true); setSaid(null);
    try {
      const now = await sync(true);
      setQ(now);
      setSaid({ text: now.added ? `${now.added.toLocaleString('en-US')} new` : 'Nothing new' });
    } catch (e) { setSaid({ text: errorText(e), bad: true }); }
    setBusy(false);
  };
  return <span class="fx-sync">
    <button type="button" class="small" disabled={busy} title={q.last ? `Read ${ago(q.last)}` : undefined} onClick={run}>{busy ? 'Syncing…' : 'Sync now'}</button>
    {said && <span class={said.bad ? 'fx-sub bad' : 'fx-sub'} role={said.bad ? 'alert' : 'status'}>{said.text}</span>}
    {q.again && !said?.bad && <span class="fx-sub warn" title="A bank wants you to sign in again">Reconnect on the Mac</span>}
  </span>;
}

/** Bank Sync, on Accounts: whether the banks are read here, and the way to turn it on. It is set up in the app on the homelab's
 *  own computer (setUp), as a bank's key never passes through a page; anywhere else says where. */
export function BankSyncRow({ sync, setUp, seen }: { sync: SyncBank; setUp?: () => void; /** Counts up as the bank's sheet closes: asked again then. */ seen?: number }) {
  const [q, setQ] = useState<banksync.Quick | null>(null);
  useEffect(() => { sync(false).then(setQ, () => {}); }, [seen]);
  if (!q) return null;
  const sub = q.unmatched ? (setUp ? 'Pick the accounts to bring in' : 'Pick its accounts in the Mac app') : q.again ? (setUp ? 'A bank wants you to sign in again' : 'Reconnect in the Mac app') : q.on ? (q.last ? `Read ${ago(q.last)}` : 'Read every day') : setUp ? 'Off' : 'Set up in the Mac app, on Accounts';
  return <Rows kind="fx-rows fx-banksync"><Row lead={<Mark kind="checking" type="checking" name="Bank Sync" stock />} title="Bank Sync" sub={sub} subTone={q.again || q.unmatched ? 'warn' : ''}
    end={setUp ? <button type="button" class="small" onClick={setUp}>{q.unmatched ? 'Finish' : q.again ? 'Reconnect' : q.on ? 'Manage' : 'Set up'}</button> : q.on ? <SyncButton key={seen} sync={sync} /> : undefined} /></Rows>;
}
