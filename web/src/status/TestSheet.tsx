// Test everything, from Home's More… and ⌘K (the owner, Dec 27: a button that tests the homelab, in place of scripts to
// paste): every check of the watchdog's at once, in a sheet that says what was tested, not only what is wrong. It changes
// nothing. Copy result takes what homelab mac-check proves: fixed words, no name or address, to paste to someone helping.
import { useState } from 'preact/hooks';
import { $, errorText, go, remote } from '../core';
import { render } from '../parts/guard';
import { Sheet } from '../parts/Sheet';
import { checkNow } from './checkNow';
import { healthItems } from './healthCount';
import { state, statusById } from './state';

/** What each check is about, by its name (internal/cli/jobscmd/watchdog.go); an app's own is its id. */
const kinds: [string, RegExp][] = [
  ['Drives', /^(drive health|disk space|disk runway) \(|^apps' drive$/],
  ['Backups', / backup$|^duplicati /],
  ['Addresses', /^(website certificate|domain registration|app addresses|home dns|the devices' DNS|cloudflare tunnel|tunnel)$|^home only \(/],
  ['Requests', /^requests arriving$|^saved key \(TorBox/],
  ['Protection', /^crowdsec bouncer$|^vaultwarden sign-ups$/],
];
const kindOf = (name: string) => kinds.find(([, r]) => r.test(name))?.[0] || (statusById[name] ? 'Apps' : 'Other');
const order = ['Apps', ...kinds.map(([k]) => k), 'Other'];

/** A check's name as people say it: an app by its own, "disk space (Hobbies)" as "Hobbies: space" (a disk by shown, its drive's name). */
export function plainCheck(name: string, shown?: string): string {
  if (statusById[name]) return statusById[name].name;
  const [, what, of] = /^(drive health|disk space|disk runway|home only|log|saved key) \((.+)\)$/.exec(name) || [];
  if (what) return `${shown || of}: ${({ 'drive health': 'health', 'disk space': 'space', 'disk runway': 'filling up', 'home only': 'home only', log: 'errors', 'saved key': 'key works' } as Record<string, string>)[what]}`;
  const app = / backup$/.test(name) ? statusById[name.slice(0, -7)] : undefined;
  if (app) return app.name;
  const said = name.replace(/^duplicati (Homelab )?/, '').replace(/\bdns\b/, 'DNS').replace(/^crowdsec/, 'CrowdSec').replace(/^vaultwarden/, 'Vaultwarden');
  return said[0].toUpperCase() + said.slice(1);
}

/** The checks that passed, by what they are about. */
export function passed(names: string[], failing: string[], shown: Record<string, string> = {}): { kind: string; names: string[] }[] {
  const fine = names.filter((n) => !failing.includes(n));
  return order.map((kind) => ({ kind, names: fine.filter((n) => kindOf(n) === kind).map((n) => plainCheck(n, shown[n])).sort((a, b) => a.localeCompare(b)) })).filter((g) => g.names.length);
}

/** Opens the list of what needs you, each with its fix: clearNumbers.tsx sets it, as importing it here loads the screens out of order. */
export const toFix = { open: () => {} };

let draw = () => {};
let running = false;
let failed = ''; // why the checks couldn't run
let opened = 0;

function Kind({ kind, names }: { kind: string; names: string[] }) {
  const [open, setOpen] = useState(false);
  return (
    <li><button type="button" class="testkind" aria-expanded={open} onClick={() => setOpen(!open)}>
      <span class="testtick" aria-hidden="true">✓</span><strong>{kind}</strong><span class="muted testn">{names.length}</span>
      <svg class="connectchev" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg></button>
      {open && <p class="testnames muted">{names.join(', ')}</p>}
    </li>
  );
}

function Body() {
  const [said, setSaid] = useState('Copy result');
  const w = state.lastWatch, needs = healthItems();
  const groups = passed(w?.names || [], (w?.failing || []).map((f) => f.name), w?.shown);
  const n = groups.reduce((t, g) => t + g.names.length, 0);
  const close = () => { $('testSheet').hidden = true; };
  const copy = async () => {
    setSaid('Testing…');
    try {
      const text = await go().MacCheck();
      if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(text); else await navigator.clipboard.writeText(text);
      setSaid('Copied');
    } catch (e) { setSaid('Couldn’t copy'); failed = errorText(e); draw(); }
  };
  return (
    <>
      <div class="sheethead"><h2 id="testTitle">{running ? 'Testing…' : failed ? 'Couldn’t test' : needs.length ? `${needs.length} need${needs.length === 1 ? 's' : ''} you` : 'Everything works'}</h2>
        {!running && !failed && <span class="muted">{n} passed</span>}</div>
      <div class="testbody" aria-busy={running}>
        {running && <div class="testbar" role="progressbar" aria-label="Testing"><span /></div>}
        {!running && failed && <p class="bad" role="alert">{failed}</p>}
        {!running && !failed && !!needs.length && <ul class="testlist testneeds">{needs.map((x) => <li key={x.key}><strong>{x.name}</strong><span class="warn" title={x.tip || undefined}>{x.why}</span></li>)}</ul>}
        {!running && !failed && !!groups.length && <ul class="testlist">{groups.map((g) => <Kind key={g.kind} {...g} />)}</ul>}
      </div>
      <div class="row testfoot">
        {!remote() && !running && !failed && <button type="button" class="btn" id="testCopy" title="No names or addresses in it" disabled={said === 'Testing…'} onClick={copy}>{said}</button>}
        <span class="grow" />
        {!running && <button type="button" class="btn" id="testAgain" onClick={() => { void testEverything(); }}>Test again</button>}
        {!running && !failed && !!needs.length && <button type="button" class="primary small" id="testFix" onClick={() => { close(); toFix.open(); }}>Fix…</button>}
        <button type="button" class={needs.length && !running && !failed ? 'btn' : 'primary small'} data-closes onClick={close}>{running ? 'Hide' : 'Done'}</button>
      </div>
    </>
  );
}

function TestSheet() {
  const [, again] = useState(0);
  draw = () => again((n) => n + 1);
  return <Sheet id="testSheet" titleId="testTitle"><Body key={opened} /></Sheet>;
}

/** Runs every check, in its sheet; hidden meanwhile, it goes on, and opens again as it stands. */
export async function testEverything() {
  if (!$('testSheet')) render(<TestSheet />, $('testSheetBox'));
  $('testSheet').hidden = false;
  if (running) return;
  running = true; failed = ''; opened++;
  draw();
  failed = await checkNow();
  running = false;
  draw();
}
