// A key added with one paste: Paste key reads the clipboard (or shows a field, where it may not), ⌘V anywhere in the
// box works too, and Get a key opens where one is made (Ask, and Immich's in Drop).
import { type ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { MenuButton } from './MenuButton';
import { openPage, pasted } from './paste';
import { errorText } from '../core';

export function PasteKey({ line, pages, give, children }: {
  line: string;
  /** Where a key is made, by name: one is a button, more a menu. */
  pages: [name: string, link: string][];
  /** Keeps it, or fails with why not. */
  give: (key: string) => Promise<unknown>;
  /** Another way, under the buttons. */
  children?: (busy: boolean, go: (work: () => Promise<unknown>) => void) => ComponentChildren;
}) {
  const [busy, setBusy] = useState(false);
  const [bad, setBad] = useState('');
  const [field, setField] = useState(false);
  const work = async (fn: () => Promise<unknown>) => {
    setBusy(true); setBad('');
    try { await fn(); } catch (e) { setBad(errorText(e)); setBusy(false); }
  };
  const paste = async () => { const text = await pasted(); if (text) work(() => give(text)); else setField(true); };
  return (
    <div class="askstart" onPaste={(e) => { const text = e.clipboardData?.getData('text').trim(); if (text && !busy) { e.preventDefault(); work(() => give(text)); } }}>
      <p class="askline">{line}</p>
      {field && <input type="password" class="askfield" aria-label="Key" placeholder="Paste it here" autocomplete="off" autoFocus disabled={busy} />}
      <div class="askrow">
        {!field && <button type="button" class="btn primary" disabled={busy} onClick={paste}>{busy ? 'Checking…' : 'Paste key'}</button>}
        {field && busy && <span class="muted" role="status">Checking…</span>}
        {pages.length === 1 ? <button type="button" class="btn" disabled={busy} onClick={() => openPage(pages[0][1])}>Get a key</button>
          : <MenuButton label="Get a key" menuLabel="Get a key from" disabled={busy} items={pages.map(([name, link]) => ({ label: name, onClick: () => openPage(link) }))} />}
      </div>
      {bad && <p class="askline bad" role="alert">{bad[0].toUpperCase() + bad.slice(1)}</p>}
      {children?.(busy, work)}
    </div>
  );
}
