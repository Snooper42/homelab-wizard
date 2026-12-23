import { useEffect, useState } from 'preact/hooks';
import type { EditProps } from './shared';

/** Something to paste into the Shortcut, with its Copy. */
function CopyRow({ label, value }: { label: string; value: string }) {
  const [said, setSaid] = useState('Copy');
  const copy = async () => {
    try { if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(value); else await navigator.clipboard.writeText(value); setSaid('Copied'); } catch { setSaid('Select it'); }
    setTimeout(() => setSaid('Copy'), 2000);
  };
  return <div class="fx-taprow"><span>{label}</span><input readOnly value={value} aria-label={label} onFocus={(e) => e.currentTarget.select()} /><button type="button" class="small" aria-label={`Copy ${label}`} onClick={copy}>{said}</button></div>;
}

/** Apple Pay: an iPhone Shortcut that sends each tap here, which files itself. The key is .env's, and can only add a purchase. */
export function ApplePayForm({ tap, close }: EditProps) {
  const [link, setLink] = useState<tapadd.Link | null>(null);
  const [busy, setBusy] = useState(true);
  const [problem, setProblem] = useState('');
  const [sure, setSure] = useState('');
  const run = (what: string) => {
    setBusy(true); setProblem(''); setSure('');
    tap!(what).then(setLink, (e) => setProblem(String(e?.message || e))).then(() => setBusy(false));
  };
  useEffect(() => { run(''); }, []);
  // Each asks again: the Shortcut on the phone stops working.
  const ask = (what: string, label: string) => <button type="button" class="small" disabled={busy} onClick={() => (sure === what ? run(what) : setSure(what))}>{sure === what ? 'Click again: the Shortcut stops' : label}</button>;
  return (
    <div class="finform fx-tap">
      <div class="formhead"><h2 id="finSheetTitle">Apple Pay</h2></div>
      {!link?.on ? <>
        <p class="muted">Tap to pay, and it's added here, in its category.</p>
        {link && <p><button type="button" class="primary small" disabled={busy} onClick={() => run('on')}>Set it up</button></p>}
      </> : <>
        <p class="muted">On your iPhone, in Shortcuts:</p>
        <ol class="fx-tapsteps">
          <li><strong>Automation</strong>, <strong>+</strong>, <strong>Transaction</strong>. Pick your cards, then <strong>Run Immediately</strong>.</li>
          <li>Add <strong>Get Contents of URL</strong>, with this address:<CopyRow label="Address" value={link.url!} /></li>
          <li>Under its arrow, Method <strong>POST</strong>, and a header:<CopyRow label="Key" value="Authorization" /><CopyRow label="Text" value={link.key!} /></li>
          <li>Request Body <strong>JSON</strong>, three Text fields, each from <strong>Shortcut Input</strong>:
            <ul><li><code>shop</code> Merchant</li><li><code>amount</code> Amount</li><li><code>card</code> Card or Pass</li></ul></li>
        </ol>
        <p class="muted">Keep Tailscale on while you're out. Paying online may not count as a tap.</p>
      </>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions">
        {link?.on && <>{ask('off', 'Turn off')}{ask('on', 'New key')}</>}
        <span class="grow" />
        <button type="button" class="small" onClick={close}>Done</button>
      </div>
    </div>
  );
}
