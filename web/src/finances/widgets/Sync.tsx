import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../../core';
import { ago } from '../../format';
import { lastSeen, seen as kept } from '../../parts/lastSeen';
import { Row, Rows } from '../../parts/Row';
import { Mark } from '../Mark';

/** Reads the banks now (true), or only says how they stand. */
export type SyncBank = (read: boolean) => Promise<banksync.Quick>;

/** Sync now, on a phone or another computer: the homelab reads its banks, and what came in is said beside it. No button with no bank read here. */
export function SyncButton({ sync, quiet }: { sync: SyncBank; /** Beside the banks themselves, each saying so if it wants a sign-in. */ quiet?: boolean }) {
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
    {q.again && !quiet && !said?.bad && <span class="fx-sub warn" title="A bank wants you to sign in again">Reconnect on Accounts</span>}
  </span>;
}

/** Bank Sync, on Accounts: whether the banks are read here, and the way to connect one (Connect.tsx). */
export function BankSyncRow({ sync, setUp, seen }: { sync: SyncBank; setUp?: () => void; /** Counts up as the bank's sheet closes: asked again then. */ seen?: number }) {
  // Not answered yet: its line is there, so what comes in moves nothing under it. Can't be asked: no line.
  const [q, setQ] = useState(() => lastSeen<banksync.Quick | null | undefined>('bankSync', undefined));
  useEffect(() => { sync(false).then((r) => setQ(kept('bankSync', r)), () => setQ((was) => was ?? kept('bankSync', null))); }, [seen]);
  if (q === null) return null;
  if (!q) return <Rows kind="fx-rows fx-banksync"><Row lead={<Mark kind="checking" type="checking" name="Bank Sync" stock />} title="Bank Sync" sub={'\u00a0'}
    end={setUp && <button type="button" class="small" style={{ visibility: 'hidden' }} disabled>Manage</button>} /></Rows>;
  const sub = q.unmatched ? 'Pick the accounts to bring in' : q.again ? 'A bank wants you to sign in again' : q.on ? (q.last ? `Read ${ago(q.last)}` : 'Read every day') : 'Off';
  return <Rows kind="fx-rows fx-banksync"><Row lead={<Mark kind="checking" type="checking" name="Bank Sync" stock />} title="Bank Sync" sub={sub} subTone={q.again || q.unmatched ? 'warn' : ''}
    end={<>{q.on && !q.again && <SyncButton key={seen} sync={sync} />}{setUp && <button type="button" class="small" onClick={setUp}>{q.unmatched ? 'Finish' : q.again ? 'Reconnect' : q.on ? 'Manage' : 'Connect a bank'}</button>}</>} /></Rows>;
}
