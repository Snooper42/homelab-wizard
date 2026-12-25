import { useEffect, useState } from 'preact/hooks';
import { copiedFor } from '../page/controls';

export interface ToSaveProps {
  secrets: kept.Secret[];
  copy: (key: string) => Promise<void>;
  /** Ticked once it is in the password manager (by its name, never its value). */
  keep: (key: string, saved: boolean) => Promise<void>;
  close: () => void;
}

const words = (e: unknown) => String((e as Error)?.message ?? e).replace(/^Error: /, '');

/** Every password still to save, in one list: Copy, paste it into the password manager, tick it. They were a ⚙ on each
 * app's page, one app at a time (the owner, Dec 25). The list stays as it opened, so a tick can be taken back. */
export function ToSave({ secrets, copy, keep, close }: ToSaveProps) {
  const [ticked, setTicked] = useState<Record<string, boolean>>({});
  const [copied, setCopied] = useState('');
  const [why, setWhy] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(''), copiedFor);
    return () => clearTimeout(t);
  }, [copied]);
  const tick = async (key: string, on: boolean) => {
    setTicked((t) => ({ ...t, [key]: on }));
    try { await keep(key, on); setWhy(''); } catch (e) { setTicked((t) => ({ ...t, [key]: !on })); setWhy(words(e)); throw e; }
  };
  const left = secrets.filter((s) => !ticked[s.key]);
  // One after another: the ticks are kept in one file.
  const all = async () => {
    setBusy(true);
    try { for (const s of left) await tick(s.key, true); } catch { /* said above the buttons */ }
    setBusy(false);
  };
  const row = (s: kept.Secret) => {
    const [app, what] = s.label.includes(': ') ? s.label.split(/: (.*)/) : [s.label, ''];
    return (
      <li key={s.key} class={ticked[s.key] ? 'kept' : ''}>
        <label>
          <input type="checkbox" checked={!!ticked[s.key]} disabled={busy} onChange={(e) => { void tick(s.key, e.currentTarget.checked).catch(() => {}); }} />
          <span class="tosavename"><strong>{app}</strong>{what && <span class="muted">{what.charAt(0).toUpperCase() + what.slice(1)}</span>}</span>
        </label>
        <button type="button" class={'small copybtn' + (copied === s.key ? ' copied' : '')} aria-live="polite" aria-label={`Copy ${s.label}`}
          onClick={async () => { try { await copy(s.key); setWhy(''); setCopied(s.key); } catch (e) { setWhy(words(e)); } }}>{copied === s.key ? '✓ Copied' : 'Copy'}</button>
      </li>
    );
  };
  const first = secrets.filter((s) => s.recovery), rest = secrets.filter((s) => !s.recovery);
  return (
    <div class="tosave">
      <p class="muted">Paste each into your password manager, then tick it.</p>
      {!!first.length && <><h3>Opens your backups</h3><ul>{first.map(row)}</ul></>}
      {!!rest.length && <>{!!first.length && <h3>Apps</h3>}<ul>{rest.map(row)}</ul></>}
      {why && <p class="bad" role="status">{why}</p>}
      <div class="actions finactions">
        <span class="muted">{left.length ? `${left.length} left` : 'All saved'}</span>
        {!!left.length && <button type="button" class="small" disabled={busy} onClick={all} title="Ticks every one, if they are in your password manager already">I have them all</button>}
        <button type="button" class="small primary" onClick={close}>Done</button>
      </div>
    </div>
  );
}
