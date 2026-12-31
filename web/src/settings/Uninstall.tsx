import { render } from '../parts/guard';
import { useEffect, useRef, useState } from 'preact/hooks';
import { Hover } from '../parts/Hover';
import { hostOnlyWords } from '../mirror';
import { Sheet } from '../parts/Sheet';
import { BoxRow } from './Box';

export interface UninstallActions {
  plan: (o: app.UninstallOptions) => Promise<string>;
  /** Runs it; each line of its log comes to onLine. */
  run: (o: app.UninstallOptions, onLine: (line: string) => void) => Promise<void>;
}

const none: app.UninstallOptions = { data: false, folder: false, backups: false, app: false, everythingElse: false };

interface Choice {
  key: keyof app.UninstallOptions;
  label: string;
  note: string;
  danger?: boolean;
}

/** "This Mac" inside a sentence: "this Mac", "this PC", "this machine" (not "this mac"). */
const inSentence = (machine: string) => machine.charAt(0).toLowerCase() + machine.slice(1);

function choices(machine: string): Choice[] {
  return [
    { key: 'data', label: 'Delete the apps’ data', note: 'Their volumes and data folders. Without this, Start the homelab brings every app back as it was.' },
    { key: 'folder', label: 'Delete the homelab folder too', note: 'With .env: every app’s password, and the passphrase that opens the backups. Print the recovery kit (Backups) first if you may restore them.' },
    { key: 'backups', label: 'Delete the backups on ' + inSentence(machine), note: 'A backup folder in a cloud drive always stays: deleting it here would delete it on every machine signed in to the drive.' },
    { key: 'app', label: 'Remove Homelab Wizard itself', note: 'Its settings and downloads too. It quits when it is done.' },
    { key: 'everythingElse', label: 'Delete everything else in the container runtime', note: 'Every other container, image, and volume (with its data), the homelab’s or not: things you run yourself go too.', danger: true },
  ];
}

const lines = (said: string) => said.split('\n');
/** The plan's rows: what goes for good is marked. */
export const planLines = (plan: string) => lines(plan).flatMap((l, i) => {
  // Every line but the title is said, marked or not: nothing goes that wasn't on the list.
  const m = /^\s*(?:([•!]) +)?(\S.*)$/.exec(l);
  if (!m || (!i && !m[1])) return [];
  const text = m[2].replace('DELETE EVERYTHING ELSE', 'delete everything else').replace(/^DELETE/, 'delete');
  return [{ text: text.charAt(0).toUpperCase() + text.slice(1), goes: m[1] === '!' }];
});
/** What only a person can take off, from the last words of the uninstall. */
export const leftOver = (said: string) => {
  const m = /Left for you: ([^\n]+?),?\n\s*and ([^\n]+)/.exec(said);
  return m ? `Left for you: ${m[1].replace(/, or homelab uninstall --app/, '')}, and ${m[2]}` : '';
};
/** What couldn't be removed, each in its own words. */
export const notGone = (said: string) => lines(said).flatMap((l) => /^\s*[!✗] +(.+)$/.exec(l)?.[1] || []);

/** hostOnly: a mirror on another computer (rule 6: only someone at the Mac takes the homelab off it). */
export function Uninstall({ machine, on, hostOnly }: { machine: string; on: UninstallActions; hostOnly?: boolean }) {
  const [o, setO] = useState<app.UninstallOptions>(none);
  const [plan, setPlan] = useState('');
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  const [log, setLog] = useState('');
  const [result, setResult] = useState<'' | 'done' | 'failed'>('');

  const last = lines(log.trim()).pop() || '', waits = last.startsWith('~') ? last.slice(1) : '';
  const phrase = o.everythingElse ? 'delete everything' : 'uninstall';
  const set = (key: keyof app.UninstallOptions, on: boolean) => {
    const next = { ...o, [key]: on };
    if (key === 'folder' && on) next.data = true; // the folder holds the data
    if (key === 'data' && !on) next.folder = false;
    setO(next);
    setPlan('');
    setTyped('');
    setResult('');
  };
  const review = async () => {
    setBusy(true);
    try { setPlan(await on.plan(o)); } catch { /* shown by app.ts */ }
    setBusy(false);
  };
  const go = async () => {
    setBusy(true);
    setResult('');
    setLog('');
    let text = '';
    try {
      await on.run(o, (line) => { text += line + '\n'; setLog(text); });
      setResult('done');
    } catch {
      setResult('failed');
    }
    setBusy(false);
    setPlan('');
    setTyped('');
  };

  const sheet = useRef<HTMLDivElement>(null);
  const open = () => { const el = sheet.current?.querySelector<HTMLElement>('#uninstallSheet'); if (el) el.hidden = false; };
  const close = () => {
    const el = sheet.current?.querySelector<HTMLElement>('#uninstallSheet');
    if (el) el.hidden = true;
    if (result !== 'done') { setO(none); setPlan(''); setTyped(''); setLog(''); setResult(''); }
  };
  const title = `Remove homelab from ${inSentence(machine)}`;
  const tip = 'Stops and removes every app, the images it pulled, the scheduled jobs, and the tray icon at login. For when another machine runs the homelab now, or to start again. The media drive is never touched.';
  return (
    <>
      {/* One row of its own at the page's foot, apart from Help (the Settings handoff), the ticks in a sheet behind it, as
          System Settings keeps Transfer or Reset (the owner's pick, Dec 3). */}
      <BoxRow name={<>Remove homelab<Hover label="i" cls="helptip" tip={tip} /></>} end={hostOnly ? <span id="uninstallHostOnly" class="muted">{hostOnlyWords}</span> : <button id="uninstallOpen" class="small dangerbtn" onClick={open}>Remove…</button>} />
      <div ref={sheet}>
    <Sheet id="uninstallSheet" titleId="uninstallTitle">
    <div id="uninstall" class="uninstall">
      {/* What each choice takes, on hover; Review what goes… lists it all before anything goes (the owner, Dec 2: said little). */}
      <h2 id="uninstallTitle">{title}</h2>
      {choices(machine).map((c) => (
        <label key={c.key} class={'check' + (c.danger ? ' danger' : '')} title={c.note}>
          <input type="checkbox" id={'uninstall-' + c.key} checked={o[c.key]} disabled={busy || (c.key === 'data' && o.folder)} onChange={(e) => set(c.key, e.currentTarget.checked)} />
          {' '}<strong>{c.label}</strong>
        </label>
      ))}
      {!plan && <button id="uninstallReview" class="btn" disabled={busy} onClick={review}>Review what goes…</button>}
      {plan && (
        <div class="uninstallconfirm">
          <ul id="uninstallPlan">{planLines(plan).map((l) => <li key={l.text} class={l.goes ? 'bad' : ''}>{l.text}</li>)}</ul>
          {o.everythingElse && <p class="bad">Everything else in the container runtime goes too, the homelab’s or not, and cannot be brought back.</p>}
          <label class="check">Type <code>{phrase}</code> to go ahead:{' '}
            <input id="uninstallTyped" type="text" autocomplete="off" spellcheck={false} value={typed} disabled={busy} onInput={(e) => setTyped(e.currentTarget.value)} />
          </label>
          <div class="actions">
            <button id="uninstallGo" class="btn danger" disabled={busy || typed.trim().toLowerCase() !== phrase} onClick={go}>Uninstall</button>
            <button class="btn" disabled={busy} onClick={() => { setPlan(''); setTyped(''); }}>Cancel</button>
          </div>
        </div>
      )}
      {busy && waits && <p class="muted" role="status">{waits}</p>}
      {result === 'done' && <p id="uninstallDone" class="ok">{o.app ? 'Done. Homelab Wizard quits now.' : 'Done.'}</p>}
      {!!result && !!leftOver(log) && <p id="uninstallLeft">{leftOver(log)}</p>}
      {result === 'failed' && !!notGone(log).length && <ul id="uninstallNotGone">{notGone(log).map((l) => <li key={l}>{l}</li>)}</ul>}
      {result === 'failed' && <p id="uninstallFailed" class="bad">Some of it could not be removed.</p>}
      <div class="actions"><button id="uninstallClose" class="small" disabled={busy} onClick={close}>Close</button></div>
    </div>
    </Sheet>
      </div>
    </>
  );
}

export const mountUninstall = (el: Element, props: { machine: string; on: UninstallActions; hostOnly?: boolean }) => render(<Uninstall {...props} />, el);
