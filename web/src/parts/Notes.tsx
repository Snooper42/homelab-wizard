// Small notes the screens show: Status's line (or why Status is not
// available), and what to do with a report once it is made.
import { render } from './guard';
import { useState } from 'preact/hooks';
import { Card } from './Card';
import { remote } from '../core';
import { hostOnlyWords } from '../mirror';

/** Home's line under the cards; down: why Home could not read the apps. With the runtime not running (its name in
 * runtime), start opens it, from the computer or a device allowed to make changes: a bad day's one thing to click (the owner,
 * Nov 28). A screen that only looks says where, never a command to type. */
export function StatusNote({ text, down, runtime, start }: { text: string; down?: string; runtime?: string; start?: () => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState('');
  if (!down) return <>{text}</>;
  const off = /not running/.test(down);
  // Open and never answering: opening it again does nothing, so no Start.
  const frozen = /doesn.t answer/.test(down);
  const name = runtime || 'The container runtime';
  const click = async () => {
    setBusy(true);
    setFailed('');
    try { await start!(); } catch (e) { setFailed(String((e as Error)?.message || e)); } finally { setBusy(false); }
  };
  return (
    <Card kind="notice">
      <strong>{off ? `${name} isn’t running` : frozen ? `${name} isn’t responding` : 'Home can’t read the apps right now'}</strong>
      {!(off && start) && <div class="muted">{frozen ? 'Quit it and open it again.' : off && remote() ? 'Start it on the computer.' : down}</div>}
      {!frozen && <div class="muted">Every app is paused until it starts.</div>}
      {off && start && <div class="actions"><button type="button" class="primary small" disabled={busy} onClick={click}>{busy ? 'Starting…' : `Start ${runtime || 'it'}`}</button></div>}
      {failed && <div class="bad">{failed}</div>}
    </Card>
  );
}

/** The report made: show the file, or start an email to the helper with it. */
export function ReportActions({ reveal, show, email }: { reveal: string; show: () => void; email: () => void }) {
  return (
    <div class="actions reveal">
      <button class="small" onClick={show}>{reveal}</button>
      <button id="emailReport" class="small" onClick={email}>Email it to my helper</button>
      <span class="muted">Read it through before you share it.</span>
    </div>
  );
}

export function mountStatusNote(el: Element, props: { text: string; down?: string; runtime?: string; start?: () => Promise<void> }) { render(<StatusNote {...props} />, el); }
/** 'hostOnly': a mirror on another computer, where the report stays on the Mac (Show in Finder, Email it, there). */
export function mountReportActions(el: Element, props: { reveal: string; show: () => void; email: () => void } | 'hostOnly' | null) {
  render(props === 'hostOnly' ? <div class="actions reveal"><span id="reportHostOnly" class="muted">{hostOnlyWords}</span></div> : props ? <ReportActions {...props} /> : null, el);
}
