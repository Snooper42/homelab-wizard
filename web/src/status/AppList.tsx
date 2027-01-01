import { useState } from 'preact/hooks';
import { Icon } from '../Icon';
import { stopNeedsLook, stoppedByItself, stoppedWords } from './stopFor';
import { busy } from '../job/busy';
import { heavyWords } from './memory';
import { type RowMenuActions } from './RowMenu';
import { onPhone } from '../core';
import { hostOnlyWords, mirrored } from '../mirror';
import { besides, openAt } from './openAt';

export interface Group {
  label: string;
  /** Its category's id (or attention, pinned, other), for the sidebar's menu to find its row. */
  id?: string;
  apps: api.AppStatus[];
  /** What needs a look: its count in red, never folded by default. */
  alert?: boolean;
  /** The apps pinned to the top: open by default, as the point of them is a glance. */
  pinned?: boolean;
  /** What a folded group's line says in place of its apps' names (Media automation's, arr item 8). */
  summary?: string;
}

/** What the rows do; app.ts runs each. */
export interface AppListActions {
  /** start, stop, restart, update, or rollback (Start from a row; the rest from the page). */
  act: (a: api.AppStatus, action: string) => void;
  openNative: (a: api.AppStatus) => Promise<void>;
  install: (a: api.AppStatus) => void;
  adopt: (a: api.AppStatus) => void;
  open: (url: string) => void;
  /** Opens the app's page. */
  page: (a: api.AppStatus) => void;
  /** Starts each app in turn; reports which is at hand. */
  startAll: (apps: api.AppStatus[], progress: (i: number) => void) => Promise<void>;
  /** Starts, stops, or restarts each app of a group in turn (its heading's menu); reports which is at hand. A stop with until is for a while: they start again then. */
  groupAct: (apps: api.AppStatus[], action: 'start' | 'stop' | 'restart', progress: (i: number) => void, until?: string) => Promise<void>;
  /** What a row's own menu does (a right-click, Shift+F10, or the context-menu key). */
  menu: RowMenuActions;
  /** The output of its last command (Start, Stop, Restart), in a sheet: after a failure. */
  /** Its sign-in details (the ⚙): address, logins, keys, what opens the backups, each to copy. */
  signIn: (a: api.AppStatus) => void;
}

/** A row's action the runtime has not confirmed yet, or why it failed. */
export interface Pending {
  /** start, stop, restart, update, or rollback. */
  action: string;
  /** Why it failed: the row is back as it was, with this under it. */
  failed?: string;
  /** What it is doing within the action, in place of "Starting…" ("Downloading the app…"). */
  note?: string;
}

export interface AppListProps {
  groups: Group[];
  /** Each app's own icon as far as it has arrived (status/appIcons.ts), for its category's row. */
  icons?: Record<string, string>;
  /** Each app's action since its click, by app ID. */
  pending: Record<string, Pending>;
  catalog: api.Catalog | null;
  /** Each app's share of the watchdog's passing checks this week, 0 to 1. */
  weekUp: Record<string, number>;
  /** Each app's times down this week, oldest first (the watchdog's). */
  outages?: Record<string, health.Outage[]>;
  batteryPaused: Set<string>;
  /** The apps stopped on purpose, and until when: nothing starts them by itself. */
  held: Record<string, stopped.Stop>;
  /** An app's command runs: every row's buttons wait. */
  busy: boolean;
  /** The phone companion: no Start all, and no menu on a group's heading. */
  companion: boolean;
  /** What each app holds in memory now, in bytes by app ID (its helpers with it); none until Status has sampled it. */
  memory?: Record<string, number>;
  /** The passwords and keys of each app not ticked Saved yet (Sign-in details): a dot on its ⚙. */
  unkept?: Record<string, number>;
  os: 'mac' | 'windows' | 'linux';
  on: AppListActions;
}

/** One dot class and a few words for an app's state and health. */
export function stateOf(a: api.AppStatus, batteryPaused: Set<string>, held: Record<string, stopped.Stop> = {}): [string, string] {
  // Being updated by a running job (job/busy.ts): a plain dot, whatever its container says for the moment.
  if (busy(a.id)) return ['', 'Updating'];
  // Stopped on purpose is no trouble: a plain dot. Stopped by the watchdog for restarting over and over is.
  if (a.state === 'stopped' && held[a.id]) return [stopNeedsLook(held[a.id]) ? 'bad' : '', stoppedWords(held[a.id])];
  if (a.state !== 'running' && batteryPaused.has(a.id)) return ['warn', 'Paused on battery'];
  if (a.state === 'stopped' && a.waitingFor) return ['warn', `Waiting for the ${a.waitingFor.replace(/^\/Volumes\//, '')} drive`];
  // Stopped by itself, not from here: when, and why when Docker knows (a crash needs a look: a red dot).
  if (a.state === 'stopped') return [a.stoppedWhy ? 'bad' : 'warn', stoppedByItself(a)];
  if (a.state === 'running') {
    if (a.health === 'unhealthy') return ['bad', 'Unhealthy'];
    if (a.health === 'restarting') return ['bad', 'Restarting'];
    if (a.health === 'starting') return ['warn', 'Starting'];
    if (a.notAnswering) return ['bad', 'Not answering']; // why ("HTTP 502") is on hover: whyOf
    if (a.settingsChanged) return ['warn', 'Its settings changed: Fix applies them'];
    return ['ok', 'Running'];
  }
  // The phone companion is homelab serve, which the scheduled jobs run.
  if (a.state === 'not running' && a.id === 'homelab-companion') return ['', 'Starts with the scheduled jobs (Setup)'];
  const words: Record<string, [string, string]> = { stopped: ['warn', 'Stopped'], missing: ['bad', 'Not installed'], elsewhere: ['warn', 'Runs elsewhere'], 'not running': ['warn', 'Not running'] };
  return words[a.state] || ['', a.state];
}

// What a row says the moment its button is clicked, and when that failed.
const doing: Record<string, string> = { wake: 'Waking…', start: 'Starting…', stop: 'Stopping…', restart: 'Restarting…', update: 'Updating…', rollback: 'Rolling back…', undo: 'Undoing…' };

/** The dot and the words a row shows: what its button is doing while it works, else its state. */
const rowWords = (a: api.AppStatus, p: AppListProps): [string, string] => {
  const pend = p.pending[a.id];
  if (pend && !pend.failed) return ['warn', pend.note || doing[pend.action] || 'Working…'];
  const [cls, words] = stateOf(a, p.batteryPaused, p.held);
  const heavy = cls === 'ok' ? heavyWords(a, p.memory, p.catalog) : '';
  return heavy ? ['warn', heavy] : cls === 'ok' ? repeatWords(a) || [cls, words] : [cls, words];
};

/** What a running app's log keeps saying (homelab problems): amber for one the homelab knows to matter, and only words for
 * an error it doesn't, which plenty of healthy apps repeat. One that puts itself right (a site that asked for a pause) is
 * on its page alone: there's nothing to do (the owner, Dec 28). */
export const repeatWords = (a: api.AppStatus): [string, string] | null => (a.repeating && !a.repeatingSettles ? [/^Same error/.test(a.repeating) ? 'ok' : 'warn', a.repeating] : null);

/** The Shift key's name as each system says it: ⇧ on a Mac, Shift elsewhere. */
const shift = (os: string) => (os === 'mac' ? '⇧' : 'Shift-');

/** How long, in a few words: "45 minutes", "2 hours", "1 day". */
export function lasted(ms: number): string {
  const mins = Math.max(1, Math.round(ms / 60000)), hours = Math.round(mins / 60);
  return mins < 60 ? (mins === 1 ? 'a minute' : `${mins} minutes`) : hours < 48 ? (hours === 1 ? 'an hour' : `${hours} hours`) : `${Math.round(hours / 24)} days`;
}







/** Open (on a Mac) or start an installed app the homelab does not run itself. */
function NativeButton({ a, title, label, open }: { a: api.AppStatus; title: string; label: string; open: () => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  return <button class="small" title={title} disabled={busy} onClick={() => { setBusy(true); open().catch(() => setBusy(false)); }}>{label}</button>;
}

/** The one thing done most with an app: Open it, or Start it when it is
 * stopped. Everything else is on its page. */
export function Actions({ a, entry, busy, os, on, marks }: { a: api.AppStatus; entry?: api.App; busy: boolean; os: string; on: AppListActions;
  /** Each button with its icon (a category's tiles): ↗ Open, ▷ Start. */
  marks?: boolean }) {
  const mark = (name: string) => (marks ? <Icon name={name} /> : null);
  if (entry?.kind === 'native') {
    const title = os === 'mac' ? `Open ${a.name}; it then keeps running in the menu bar`
      : os === 'windows' ? `Start ${a.name} (Windows asks for approval)` : `Start ${a.name}'s service (asks for your password)`;
    // A mirror can't open an app on the Mac's own screen (companion.OnlyOnHost).
    if (entry.macApp && a.state !== 'running' && mirrored()) return <span class="muted hostonly">{hostOnlyWords}</span>;
    if (entry.macApp && a.state !== 'running') return <NativeButton a={a} title={title} label={os === 'mac' ? 'Open' : 'Start'} open={() => on.openNative(a)} />;
    // A tile has one button always: Open, in the browser, while it runs.
    const page = openAt(a);
    return marks && a.state === 'running' && page ? <button class="small rowmain" title={`Open ${a.name}`} onClick={() => on.open(page)}>{mark('open')}Open</button> : null;
  }
  if (a.state === 'elsewhere') return null;
  if (a.state === 'missing') return <button class="small" onClick={() => on.install(a)}>{mark('update')}Install</button>;
  // Its roll back was cut short: Start would run it on half of each day. Undo replaces its data, so only at the computer.
  if (a.halfPutBack) return onPhone() ? <span class="muted hostonly">{hostOnlyWords}</span> : <button class={'small rowmain' + (marks ? ' primary' : '')} title="Put back what it held before the roll back, and start it" disabled={busy} onClick={() => on.act(a, 'undo')}>{mark('rollback')}Undo</button>;
  // A phone that only looks has no Start (html.companion:not(.can-change) hides .change): it says where to start it.
  if (a.state !== 'running' && !(a.asleep && openAt(a))) return <><button class={'small rowmain change' + (marks ? ' primary' : '')} title={`Start ${a.name}`} disabled={busy} onClick={() => on.act(a, 'start')}>{mark('start')}Start</button><span class="lookonly muted">Start it from the computer</span></>;
  const url = openAt(a);
  // ⇧-click (Shift-click): its address on this machine instead of the domain, for when the domain does not answer.
  const local = besides(a);
  return url ? <button class="small rowmain" title={local ? `Open ${a.name} (${shift(os)}click: on this machine, ${local.replace(/^http:\/\//, '')})` : `Open ${a.name}`} onClick={(e) => on.open(local && e.shiftKey ? local : url)}>{mark('open')}Open</button> : null;
}

/** Where a row's menu is open, and which row: one at a time. */
const plain = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();

/** Whether an app is one the filter keeps: what is typed in its name or ID. */
export function matches(a: api.AppStatus, text: string): boolean {
  const q = plain(text.trim());
  return !q || plain(a.name).includes(q) || plain(a.id).includes(q);
}

const heard = new Map<string, string>();
let heardOnce = false;
const listed = (names: string[]) => (names.length <= 5 ? names.slice(0, -1).join(', ') + (names.length > 1 ? ' and ' : '') + names[names.length - 1] : `${names.slice(0, 4).join(', ')} and ${names.length - 4} more`);
/** Says aloud (statusAloud, for VoiceOver) the apps whose state changed since the last reading: Home's overview calls it as Status is read. */
export function sayChanges(p: AppListProps) {
  const now = new Map<string, [string, string]>();
  for (const g of p.groups) for (const a of g.apps) now.set(a.id, [a.name, rowWords(a, p)[1]]);
  const changed = new Map<string, string[]>();
  if (heardOnce) for (const [id, [name, words]] of now) { const was = heard.get(id); if (was !== undefined && was !== words) changed.set(words, [...(changed.get(words) || []), name]); }
  heard.clear();
  for (const [id, [, words]] of now) heard.set(id, words);
  heardOnce = true;
  const el = document.getElementById('statusAloud');
  if (!changed.size || !el || !document.getElementById('status')?.classList.contains('active')) return;
  const text = [...changed].map(([words, names]) => `${listed(names)}: ${words}`).join('. ');
  // Emptied first, so the same words said again (a second restart) are heard again.
  el.textContent = '';
  requestAnimationFrame(() => { el.textContent = text; });
}

/** The ⚙ for an app's sign-in details, with a dot while a password or key of its isn't ticked Saved. */
export function GearButton({ name, unsaved, open, icon = 'gear' }: { name: string; unsaved: number; open: () => void; icon?: string }) {
  const said = unsaved ? `${name}: sign-in details, ${unsaved === 1 ? '1 not' : unsaved + ' not'} in your password manager yet` : `${name}: sign-in details`;
  return <button class={'iconbtn gear' + (unsaved ? ' unsaved' : '')} title={said} aria-label={said} onClick={open}><Icon name={icon} />{unsaved > 0 && <span class="gearDot" aria-hidden="true" />}</button>;
}
