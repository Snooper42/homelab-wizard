import { type InputHTMLAttributes, type TargetedInputEvent } from 'preact';
import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { Hover } from '../parts/Hover';
import { copiedFor } from '../page/controls';
import { onPhone, thisMachine } from '../core';
import { clockText, dayText } from '../format';
import { Picked, isPicked } from './Picked';

/** A box's heading; on the web page the computer's own notifications are said to be the computer's, not this screen's. */
const headed = (head: string) => (head === 'On this screen' && onPhone() ? `On the ${thisMachine.replace('This ', '')}` : head);

/** A setting's text field: hidden as it's typed when it's a secret (Preact 11 types a password field apart from a text one). */
function textField(secret: boolean, field: Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'role' | 'list'>) {
  return secret ? <input type="password" {...field} /> : <input type="text" {...field} />;
}

export interface Page {
  name: string;
  kind: 'general' | 'app';
  items: settings.Setting[];
}

/** A Test or Copy result under a setting. */
export interface Result {
  tone: 'ok' | 'bad' | 'muted';
  text: string;
}

export interface FormActions {
  /** What was typed and not saved yet, after each change. */
  edited: (edits: Record<string, string>) => void;
  test: (key: string, pending?: string) => Promise<{ result: Result; used: boolean }>;
  copy: (key: string) => Promise<Result>;
  /** A folder picked for key, or '' when none was. */
  choose: (key: string) => Promise<string>;
}

export interface FormProps {
  pages: Page[];
  /** The everyday settings; the rest wait behind Show all on the homelab-wide pages. */
  wanted: Set<string>;
  /** Settings just asked for (a Setup step's): marked. */
  focus: string[];
  /** The Setup step each setting is for. */
  checks: Record<string, setup.Step>;
  testable: Set<string>;
  label: (key: string) => string;
  /** What a number is counted in, shown after its field ("GB", "hours"); '' for none. */
  unit?: (key: string) => string;
  /** A setting with a few known values: a pop-up of them, each with its name, rather than a field to type in. */
  choices?: (key: string) => [string, string][] | undefined;
  /** What is shown: the search, else the page (with the rarely changed settings when showAll). */
  view: View;
  on: FormActions;
  /** The box a setting sits in on its page, by its heading ('' for a box with none): rows grouped as System Settings has. */
  box?: (key: string) => string;
  /** The phone's page: no folder picker (the folders are the computer's). */
  phone?: boolean;
  /** The web page: settings changed at the computer, their values only shown. */
  fixed?: Set<string>;
  /** A phone that only looks: every field shown, none to type in. */
  readOnly?: boolean;
}

export interface View {
  query: string;
  page: string;
  showAll: boolean;
}

/** What a view shows: the settings that match, how many per page, and how many wait behind Show all. */
export interface Shown {
  keys: Set<string>;
  counts: Record<string, number>;
  /** Rarely changed settings on the page, behind Show all. */
  pageMore: number;
}

/** Settings that hold a folder get a Choose… button. */
const folderKey = /(_ROOT|_DESTINATION|_LOCATION|_DIR)$/;

export function shown(pages: Page[], view: View, wanted: Set<string>, label: (key: string) => string, checks: Record<string, setup.Step>): Shown {
  const words = view.query.toLowerCase().split(/\s+/).filter(Boolean);
  const out: Shown = { keys: new Set(), counts: {}, pageMore: 0 };
  for (const pg of pages) {
    const here = pg.name === view.page;
    for (const s of pg.items) {
      const more = pg.kind === 'general' && !wanted.has(s.key);
      if (here && more) out.pageMore++;
      const step = checks[s.key];
      const text = [pg.name, label(s.key), s.key.replace(/_/g, ' '), s.help || '', step ? step.title : '', 'setting-' + s.key].join(' ').toLowerCase();
      const match = words.length ? words.every((w) => text.includes(w)) : here && (view.showAll || !more);
      if (match) {
        out.keys.add(s.key);
        out.counts[pg.name] = (out.counts[pg.name] || 0) + 1;
      }
    }
  }
  return out;
}

export function plainHelp(help: string, toggle: boolean): string {
  const words = help.replace(/\s*\((?:\.\/)?homelab [^)]*\)/g, '');
  if (!toggle) return words;
  return words.split(/(?<=\.)\s+/).filter((t) => !/^(true|false)\b/i.test(t)).join(' ');
}

interface RowProps {
  s: settings.Setting;
  /** The page it is on: an app's own page names its settings without the app's name (Duplicati's *Port*). */
  page: Page;
  p: FormProps;
  value: string | undefined;
  hidden: boolean;
  edit: (key: string, value: string | undefined) => void;
}

/** A setting's name on its app's own page, the app's name taken off the front (*Duplicati port* → *Port*): the page says whose. */
export function ownLabel(label: string, page: Pick<Page, 'name' | 'kind'>): string {
  const head = page.name + ' ';
  if (page.kind !== 'app' || !label.toLowerCase().startsWith(head.toLowerCase()) || label.length === head.length) return label;
  const rest = label.slice(head.length);
  return rest.charAt(0).toUpperCase() + rest.slice(1);
}

/** Quiet hours as .env keeps them ("22-7", or "off"): on or off, from and until which hour; the night it ships with
 * when it can't be read. */
export function quietParts(v: string): { on: boolean; from: number; to: number } {
  const t = v.trim().toLowerCase();
  if (t === '') return { on: true, from: 22, to: 7 };
  // Off, or a value notify.QuietHours can't read: the watchdog keeps no quiet hours then, so the switch says off.
  const m = t.match(/^(\d{1,2})\s*-\s*(\d{1,2})$/);
  const from = m ? Number(m[1]) : 22, to = m ? Number(m[2]) : 7;
  return m && from <= 23 && to <= 23 && from !== to ? { on: true, from, to } : { on: false, from: 22, to: 7 };
}

/** Quiet hours: a switch, then from and until which hour, each in the app's own time (the Settings handoff, PR 4). It
 * writes what .env has always held: "22-7", or "off". */
function QuietHours({ value, label, disabled, edit }: { value: string; label: string; disabled?: boolean; edit: (v: string) => void }) {
  const q = quietParts(value);
  const hour = (h: number) => clockText(new Date(2000, 0, 1, h));
  const hours = (skip: number) => Array.from({ length: 24 }, (_, h) => h).filter((h) => h !== skip).map((h) => <option key={h} value={h}>{hour(h)}</option>);
  return (
    <span class="quietpick">
      <input type="checkbox" class="switch" role="switch" aria-label={label} disabled={disabled} checked={q.on} onChange={(e) => edit(e.currentTarget.checked ? `${q.from}-${q.to}` : 'off')} />
      {q.on && <>
        <select aria-label="Quiet from" disabled={disabled} value={q.from} onChange={(e) => edit(`${e.currentTarget.value}-${q.to}`)}>{hours(q.to)}</select>
        <span class="unit">to</span>
        <select aria-label="Quiet until" disabled={disabled} value={q.to} onChange={(e) => edit(`${q.from}-${e.currentTarget.value}`)}>{hours(q.from)}</select>
      </>}
    </span>
  );
}

/** When the nightly updates run, from .env's six fields ("0 30 4 * * *"), as the agent reads them (updates.At): its hour and
 * minute, 4:00 when they aren't plain numbers; they run every day whatever its day fields say. */
export function nightlyAt(v: string): string {
  const f = v.trim().split(/\s+/), h = Number(f[2]), m = Number(f[1]);
  const plain = f.length === 6 && /^\d+$/.test(f[2]!) && /^\d+$/.test(f[1]!) && h <= 23 && m <= 59;
  return plain ? `${h}:${m}` : '4:0';
}
const halfHours = Array.from({ length: 48 }, (_, i) => `${i >> 1}:${(i % 2) * 30}`);

/** A time of day, not a line of cron: every half hour, and the one it has when that is another. */
function DailyTime({ value, label, disabled, edit }: { value: string; label: string; disabled?: boolean; edit: (v: string) => void }) {
  const at = nightlyAt(value), said = (t: string) => { const [h, m] = t.split(':').map(Number); return clockText(new Date(2000, 0, 1, h, m)); };
  const order = (t: string) => { const [h, m] = t.split(':').map(Number); return h! * 60 + m!; };
  return (
    <select aria-label={label} disabled={disabled} value={at} onChange={(e) => { const [h, m] = e.currentTarget.value.split(':'); edit(`0 ${m} ${h} * * *`); }}>
      {(halfHours.includes(at) ? halfHours : [...halfHours, at].sort((x, y) => order(x) - order(y))).map((t) => <option key={t} value={t}>{said(t)}</option>)}
    </select>
  );
}

// Setup's backup steps: optional (DEV-12, Stage 3), yet their settings still say To do until a backup leaves the machine.
const keepsData = new Set(['backups', 'duplicati', 'kopia']);

/** The domain's own line: until when it is the household's, in its last 30 days that it runs out (the watchdog says so
 * too), then that it did. */
export function endsLine(ends: string, now = Date.now()): Result {
  const at = new Date(ends), left = at.getTime() - now, on = (o: Intl.DateTimeFormatOptions) => dayText(at, { month: 'short', day: 'numeric', ...o });
  return left <= 0 ? { tone: 'bad', text: `Ran out ${on({})}` } : left < 30 * 86_400_000 ? { tone: 'bad', text: `Runs out ${on({})}` } : { tone: 'muted', text: `Yours until ${on({ year: 'numeric' })}` };
}

/** The search names this setting by its .env name (a word of it, like IMPORT_MIN): someone who knows the file. */
export const namedByKey = (query: string, key: string) => query.split(/\s+/).some((w) => w.length >= 2 && /[_A-Z]/.test(w) && key.toLowerCase().includes(w.toLowerCase()));

/** A switch kept as on and off, on unless it says otherwise (catalog.App's own reading), not true and false. */
const onUnlessOff = (key: string) => key === 'SEARCH_THROUGH_VPN';

function Row({ s, page, p, value, hidden, edit }: RowProps) {
  const [tested, setResult] = useState<Result | null>(null);
  const [testing, setTesting] = useState(false);
  // A value Test saved: shown until the form is read again.
  const [kept, setKept] = useState<string | undefined>(undefined);
  const step = p.checks[s.key];
  const toggle = !s.secret && (onUnlessOff(s.key) || /^(true|false)$/i.test(s.value || ''));
  const isOn = (v?: string) => (onUnlessOff(s.key) ? !/^(off|false|no|0)$/i.test((v || '').trim()) : /^true$/i.test(v || ''));
  // The full name for a screen reader (its page isn't read with it); the short one on the row.
  const label = p.label(s.key);
  const shown = ownLabel(label, page);
  const choices = !s.secret && p.choices?.(s.key);
  // The date is the saved domain's, not one being typed.
  const result = tested || (s.ends && value === undefined && kept === undefined ? endsLine(s.ends) : null);
  const current = value ?? kept ?? s.value ?? '';
  const unit = !s.secret && !toggle && !choices ? p.unit?.(s.key) || '' : '';
  const field = s.key === 'QUIET_HOURS'
    ? <QuietHours value={current} label={label} disabled={p.readOnly} edit={(v) => edit(s.key, v)} />
    : s.key === 'WATCHTOWER_SCHEDULE'
    ? <DailyTime value={current} label={label} disabled={p.readOnly} edit={(v) => edit(s.key, v)} />
    : isPicked(s.key)
    ? <Picked id={s.key} value={current} label={label} disabled={p.readOnly || p.fixed?.has(s.key)} edit={(v) => edit(s.key, v)} />
    : toggle
    ? <input type="checkbox" class="switch" role="switch" aria-label={label} disabled={p.readOnly} checked={isOn(value ?? kept ?? s.value)} onChange={(e) => edit(s.key, onUnlessOff(s.key) ? (e.currentTarget.checked ? 'on' : 'off') : String(e.currentTarget.checked))} />
    : choices
      // A value the list doesn't know (typed in .env by hand) stays a choice, as it is.
      ? <select aria-label={label} disabled={p.readOnly} value={current} onChange={(e) => edit(s.key, e.currentTarget.value)}>
          {[...(choices.some(([v]) => v === current) ? [] : [[current, current] as [string, string]]), ...choices].map(([v, t]) => <option key={v} value={v}>{t}</option>)}
        </select>
      : textField(s.secret, { autocomplete: 'off', spellcheck: false, 'aria-label': label, disabled: p.readOnly,
        value: value ?? kept ?? (s.secret ? '' : s.value || ''), placeholder: s.secret && s.set ? '••••••••••' : 'Not set', title: s.secret && s.set ? 'Saved. Type to replace it' : undefined,
        onInput: (e: TargetedInputEvent<HTMLInputElement>) => edit(s.key, e.currentTarget.value) });
  const input = p.fixed?.has(s.key) && !isPicked(s.key) ? <span class="fixedvalue">{toggle ? (isOn(s.value) ? 'On' : 'Off') : (choices && choices.find(([v]) => v === s.value)?.[1]) || s.value || 'Not set'}{s.value && unit ? ` ${unit}` : ''}</span> : unit ? <span class="unitfield">{field}<span class="unit">{unit}</span></span> : field;
  const test = async () => {
    setTesting(true);
    setResult({ tone: 'muted', text: 'Testing…' });
    const { result: r, used } = await p.on.test(s.key, value);
    if (used) {
      if (!s.secret) setKept(value);
      edit(s.key, undefined);
    }
    setResult(r);
    setTesting(false);
  };
  const buttons = [
    !s.secret && !p.phone && folderKey.test(s.key) && <button class="small" title="Pick the folder" onClick={async () => { const dir = await p.on.choose(s.key); if (dir) edit(s.key, dir); }}>Choose…</button>,
    s.secret && s.set && <button class="small" title="Copy the saved value, to keep it in the password manager; the clipboard clears after 90 seconds" onClick={async () => { const r = await p.on.copy(s.key); setResult(r); if (r.tone === 'ok') setTimeout(() => setResult((now) => (now === r ? null : now)), copiedFor); }}>Copy</button>,
    p.testable.has(s.key) && !p.fixed?.has(s.key) && <button class="small" title="Check the saved value with the service it is for" disabled={testing} onClick={test}>Test</button>,
  ].filter(Boolean);
  return (
    // Its .env name never on hover (WebKit left a native tooltip of it stuck over the bar once the row redrew); under the
    // row only while the search names it (the Settings handoff, PR 1).
    <div class={'setting' + (toggle ? ' toggle' : '') + (p.focus.includes(s.key) ? ' focus' : '') + (p.wanted.has(s.key) ? '' : ' more')} id={'setting-' + s.key} hidden={hidden}>
      {/* A name and its control, as System Settings has (the owner, Dec 2): how it works is behind ⓘ, on hover or a tap,
          and a Setup step still to do is a word on the row, its why on hover. */}
      <div class="key"><span class="label">{shown}</span>{s.help && <Hover label="i" cls="helptip" tip={plainHelp(s.help, toggle)} />}
        {step && step.state !== 'waiting' && step.state !== 'done' && !step.skipped && ((step.stage || 1) < 3 || keepsData.has(step.id)) && <Hover label="To do" cls="rowword warn" tip={`${step.title}: ${step.detail || 'to do'}`} />}{namedByKey(p.view.query, s.key) && <code>{s.key}</code>}</div>
      {/* The field in the page's one column, its buttons in a slot after it, so every field starts and ends where the
          others do whatever buttons they have (the Settings handoff, PR 3). */}
      {input}{buttons.length > 0 && <span class="rowbtns">{buttons}</span>}
      <div class={'test' + (result ? ' ' + result.tone : '')} hidden={!result}>{result?.text}</div>
    </div>
  );
}

/** A page's settings in their boxes, each box where its first setting is, the settings in their order within it. */
export function boxes(items: settings.Setting[], box?: (key: string) => string): [string, settings.Setting[]][] {
  const out = new Map<string, settings.Setting[]>();
  for (const s of items) {
    const head = box?.(s.key) || '';
    if (!out.has(head)) out.set(head, []);
    out.get(head)!.push(s);
  }
  return [...out];
}

export function Form(p: FormProps) {
  const [edits, setEdits] = useState<Record<string, string>>({});
  const edit = (key: string, value: string | undefined) => {
    setEdits((old) => {
      const next = { ...old };
      if (value === undefined) delete next[key];
      else next[key] = value;
      p.on.edited(next);
      return next;
    });
  };
  const show = shown(p.pages, p.view, p.wanted, p.label, p.checks);
  const searching = !!p.view.query.trim();
  return (
    <>
      {p.pages.map((pg) => (
        <div class="group" data-page={pg.name} data-kind={pg.kind} key={pg.name} hidden={!show.counts[pg.name]}>
          <h2 hidden={!searching}>{pg.name}</h2>
          {boxes(pg.items, p.box).map(([head, items]) => (
            <div class="setgroup" key={'box:' + head} data-box={head} hidden={!items.some((s) => show.keys.has(s.key))}>
              {head && <h3 class="boxhead">{headed(head)}</h3>}
              <div class="setbox">
                {items.map((s) => <Row key={s.key} s={s} page={pg} p={p} value={edits[s.key]} hidden={!show.keys.has(s.key)} edit={edit} />)}
              </div>
            </div>
          ))}
        </div>
      ))}
    </>
  );
}

/** Renders the form; a new version starts it afresh (what was typed is dropped, after a save). */
export function mountForm(el: Element, props: FormProps, version: number) { render(<Form key={version} {...props} />, el); }

/** Shows only why the settings could not be read. */
export function formProblem(el: Element, problem: string) { render(<p class="bad">{problem}</p>, el); }
