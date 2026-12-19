import { type InputHTMLAttributes, type TargetedInputEvent } from 'preact';
import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { Hover } from '../parts/Hover';
import { copiedFor } from '../page/controls';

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

// Setup's backup steps: optional (DEV-12, Stage 3), yet their settings still say To do until a backup leaves the machine.
const keepsData = new Set(['backups', 'duplicati', 'kopia']);

/** The search names this setting by its .env name (a word of it, like IMPORT_MIN): someone who knows the file. */
export const namedByKey = (query: string, key: string) => query.split(/\s+/).some((w) => w.length >= 2 && /[_A-Z]/.test(w) && key.toLowerCase().includes(w.toLowerCase()));

function Row({ s, page, p, value, hidden, edit }: RowProps) {
  const [result, setResult] = useState<Result | null>(null);
  const [testing, setTesting] = useState(false);
  // A value Test saved: shown until the form is read again.
  const [kept, setKept] = useState<string | undefined>(undefined);
  const step = p.checks[s.key];
  const toggle = !s.secret && /^(true|false)$/i.test(s.value || '');
  // The full name for a screen reader (its page isn't read with it); the short one on the row.
  const label = p.label(s.key);
  const shown = ownLabel(label, page);
  const choices = !s.secret && p.choices?.(s.key);
  const current = value ?? kept ?? s.value ?? '';
  const unit = !s.secret && !toggle && !choices ? p.unit?.(s.key) || '' : '';
  const field = toggle
    ? <input type="checkbox" class="switch" role="switch" aria-label={label} disabled={p.readOnly} checked={/^true$/i.test(value ?? kept ?? s.value)} onChange={(e) => edit(s.key, e.currentTarget.checked ? 'true' : 'false')} />
    : choices
      // A value the list doesn't know (typed in .env by hand) stays a choice, as it is.
      ? <select aria-label={label} disabled={p.readOnly} value={current} onChange={(e) => edit(s.key, e.currentTarget.value)}>
          {[...(choices.some(([v]) => v === current) ? [] : [[current, current] as [string, string]]), ...choices].map(([v, t]) => <option key={v} value={v}>{t}</option>)}
        </select>
      : textField(s.secret, { autocomplete: 'off', spellcheck: false, 'aria-label': label, disabled: p.readOnly,
        value: value ?? kept ?? (s.secret ? '' : s.value || ''), placeholder: s.secret ? (s.set ? 'set · leave empty to keep' : 'not set') : '',
        onInput: (e: TargetedInputEvent<HTMLInputElement>) => edit(s.key, e.currentTarget.value) });
  const input = unit ? <span class="unitfield">{field}<span class="unit">{unit}</span></span> : field;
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
    p.testable.has(s.key) && <button class="small" title="Check the saved value with the service it is for" disabled={testing} onClick={test}>Test</button>,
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
              {head && <h3 class="boxhead">{head}</h3>}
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
