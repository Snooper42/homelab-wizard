import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../../core';
import { ago } from '../../format';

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
