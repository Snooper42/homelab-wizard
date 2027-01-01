import type { ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { ago } from '../../format';
import { Icon } from '../../Icon';
import { CopyIcon } from '../../page/controls';
import type { EditProps } from './shared';

const copy = async (t: string) => { if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(t); else await navigator.clipboard.writeText(t); return 'Copied'; };

/** Something to paste into the Shortcut, with its copy sign; to is what it is set to there. */
function CopyRow({ label, value, to }: { label: string; value: string; to?: string }) {
  return <div class="fx-taprow">{!to && <span>{label}</span>}<input readOnly value={value} aria-label={label} onFocus={(e) => e.currentTarget.select()} />
    <CopyIcon text={value} what={`Copy ${label}`} copy={copy} />{to && <strong>{to}</strong>}</div>;
}

/** The step one left at: reading the next in Shortcuts, the phone may have closed this page meanwhile. */
const kept = 'homelab.finances.tapstep';
const left = () => { try { return Number(localStorage.getItem(kept)) || 0; } catch { return 0; } };
const leave = (n: number) => { try { localStorage.setItem(kept, String(n)); } catch { /* it starts at the first again */ } };

/** What is done on the iPhone, a step at a time. iOS 26 calls Transaction Wallet, and New Blank Automation Create New Shortcut. */
function steps(link: tapadd.Link): [string, ComponentChildren][] {
  const phone = /iPhone/.test(navigator.userAgent);
  return [
    ['Start an automation', <>
      <ol class="fx-tapsteps">
        <li>In <strong>Shortcuts</strong> on your iPhone: <strong>Automation</strong>, then <strong>+</strong>.</li>
        <li>Choose <strong>Wallet</strong>. Older iPhones call it <strong>Transaction</strong>.</li>
        <li>Pick your cards and <strong>Run Immediately</strong>, then <strong>Next</strong>.</li>
        <li>Choose <strong>Create New Shortcut</strong>, or <strong>New Blank Automation</strong>.</li>
      </ol>
      {phone && <p><a class="button small" href="shortcuts://create-automation">Open Shortcuts</a></p>}
    </>],
    ['Say where it goes', <>
      <p>Add the action <strong>Get Contents of URL</strong>, and paste this as its URL.</p>
      <CopyRow label="Address" value={link.url!} />
    </>],
    ['Add the key', <>
      <p>Open the action with its arrow. Set <strong>Method</strong> to <strong>POST</strong>, then add one <strong>Header</strong>.</p>
      <CopyRow label="Key" value="Authorization" /><CopyRow label="Text" value={link.key!} />
    </>],
    ['Say what was paid', <>
      <p>Set <strong>Request Body</strong> to <strong>JSON</strong> and add three <strong>Text</strong> fields. Each one’s value is <strong>Shortcut Input</strong>: tap it there, and pick the word on the right.</p>
      <CopyRow label="First field" value="shop" to="Merchant" /><CopyRow label="Second field" value="amount" to="Amount" /><CopyRow label="Third field" value="card" to="Card or Pass" />
    </>],
    ['Try it', <>
      <p>Tap <strong>▶</strong> in Shortcuts, or pay for something. Tailscale has to be on.</p>
      <Got heard={link.heard} />
    </>],
  ];
}

/** Whether the iPhone got through, in the same place whichever it is. */
function Got({ heard: h }: { heard: tapadd.Heard }) {
  return (
    <p class={'fx-tapgot' + (h.problem ? ' warn' : h.at ? ' ok' : '')} role="status">
      {h.problem ? <><Icon name="warn" />Your iPhone got through, but {h.problem}.</>
        : h.at ? <><Icon name="check" />{h.added ? 'It works. Your purchase was added.' : 'Your iPhone got through. Now pay for something.'}</>
        : 'Waiting for your iPhone…'}
    </p>
  );
}

/** Apple Pay: an iPhone Shortcut that sends each tap here, which files itself. The key is .env's, and can only add a purchase. */
export function ApplePayForm({ tap, close }: EditProps) {
  const [link, setLink] = useState<tapadd.Link | null>(null);
  const [busy, setBusy] = useState(true);
  const [problem, setProblem] = useState('');
  const [sure, setSure] = useState<'' | 'on' | 'off'>('');
  const [step, go] = useState(-1); // none: how it stands
  const to = (n: number) => { go(n); leave(Math.max(0, n)); };
  const run = (what: string) => {
    setBusy(true); setProblem('');
    return tap!(what).then((l) => { setLink(l); setSure(''); if (what === 'on') to(0); else if (!what && l.on && !l.heard.at) go(Math.min(left(), 4)); },
      (e) => setProblem(String(e?.message || e))).then(() => setBusy(false));
  };
  useEffect(() => { void run(''); }, []);
  const all = link?.on ? steps(link) : [], last = all.length - 1;
  // On the last step it looks until the iPhone got through well, or the sheet is closed (hidden, not gone); one missed look is no matter, the next follows.
  const wait = !!link?.on && step === last && !(link.heard.at && !link.heard.problem);
  useEffect(() => {
    if (!wait) return;
    const t = setInterval(() => { if (document.getElementById('finSheet')?.hidden) clearInterval(t); else tap!('').then(setLink, () => {}); }, 3000);
    return () => clearInterval(t);
  }, [wait]);
  const now = all[step];
  const shut = <button type="button" class="small" data-closes onClick={close}>Close</button>;
  return (
    <div class="finform fx-tap">
      <div class="formhead"><h2 id="finSheetTitle">Apple Pay</h2>{now && <span class="muted">{step + 1} of {all.length}</span>}</div>
      {!link?.on ? <p class="muted">Tap to pay, and it's added here, in its category.</p>
        : sure ? <p>{sure === 'on' ? 'The Shortcut on your iPhone stops until you paste the new key into it.' : 'Taps are no longer added, and the Shortcut on your iPhone stops.'}</p>
        : now ? <section class="fx-tapstep"><h3>{now[0]}</h3>{now[1]}</section>
        : <>
          <p>{link.heard.added ? `Last purchase added ${ago(link.heard.added)}.` : 'Your iPhone got through. Nothing was paid with it yet.'}</p>
          {link.heard.problem && <Got heard={link.heard} />}
          <p class="muted">Keep Tailscale on while you're out. What you buy online isn't a tap.</p>
          <p><button type="button" class="small" onClick={() => to(0)}>Show the steps</button></p>
        </>}
      {problem && <p class="formerr bad" role="alert">{problem}</p>}
      <div class="actions finactions">
        {!link?.on ? <>
          {shut}<span class="grow" />
          {link && <button type="button" class="primary small" disabled={busy} onClick={() => void run('on')}>Set it up</button>}
        </> : sure ? <>
          <span class="grow" />
          <button type="button" class="small" onClick={() => setSure('')}>Cancel</button>
          <button type="button" class="primary small" disabled={busy} onClick={() => void run(sure)}>{sure === 'on' ? 'Make a new key' : 'Turn off'}</button>
        </> : now ? <>
          {step < last && shut}<span class="grow" />
          {step > 0 ? <button type="button" class="small" onClick={() => to(step - 1)}>Back</button>
            : <button type="button" class="small" onClick={() => setSure('off')}>Turn off</button>}
          {step < last ? <button type="button" class="primary small" onClick={() => to(step + 1)}>Next</button>
            : <button type="button" class="primary small" data-closes onClick={close}>Done</button>}
        </> : <>
          <button type="button" class="small" onClick={() => setSure('off')}>Turn off</button>
          <button type="button" class="small" onClick={() => setSure('on')}>New key</button>
          <span class="grow" />{shut}
        </>}
      </div>
    </div>
  );
}
