import { Fragment, type TargetedInputEvent } from 'preact';
import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { Icon } from '../Icon';
import { Empty } from '../parts/Empty';
import { AppMark } from '../parts/AppMark';
import { type Walkthrough, walkthroughs } from './walkthroughs';
import { questions } from './questions';
import { openAt } from '../status/openAt';

/** A starter's symbol and tint, as an app's icon in System Settings, and what it is in a few words (its whole description on hover). */
export const starterLooks: Record<string, [string, string, string]> = {
  photos: ['photos', 'var(--tint-orange)', 'Phone backup'], passwords: ['lock', 'var(--tint-green)', 'Shared vault'], movies: ['film', 'var(--tint-red)', 'Stream your films'],
  music: ['music', 'var(--tint-pink)', 'Stream your music'], files: ['folder', 'var(--tint-blue)', 'Synced folders'],
};

/** A pick is lit while all of its apps are ticked. */
const lit = (p: api.Preset, selected: Set<string>) => !!p.apps.length && p.apps.every((id) => selected.has(id));

export interface PicksProps {
  presets: api.Preset[];
  selected: Set<string>;
  status: Record<string, api.AppStatus>;
  toggle: (p: api.Preset) => void;
}

/** The starter picks: a card each, Running once all its apps run. */
export function Starters({ presets, selected, status, toggle }: PicksProps) {
  return (
    <>
      {presets.map((p) => {
        const running = p.apps.every((id) => status[id]?.state === 'running');
        const [glyph, tint, few] = starterLooks[p.id] || [];
        return (
          <button key={p.id} class={'starter' + (lit(p, selected) ? ' on' : '')} aria-pressed={lit(p, selected)} title={p.description || ''} onClick={() => toggle(p)}>
            {glyph && <span class="glyph" style={`--tint:${tint}`}><Icon name={glyph} /></span>}
            <strong>{p.name}</strong>
            <span class="desc">{few || p.description || ''}</span>
            {running && <span class="state">Running</span>}
          </button>
        );
      })}
    </>
  );
}

/** The bundles, as chips. */
export function Bundles({ presets, selected, toggle }: PicksProps) {
  return <>{presets.map((p) => <button key={p.id} class={'chip' + (lit(p, selected) ? ' on' : '')} title={p.description || ''} onClick={() => toggle(p)}>{p.name}</button>)}</>;
}

export interface GroupsProps {
  catalog: api.Catalog;
  status: Record<string, api.AppStatus>;
  selected: Set<string>;
  /** The search, lower case. */
  query: string;
  tick: (id: string, on: boolean) => void;
  open: (url: string) => void;
  settings: (keys: string[]) => void;
  /** A line where the app does less on this system (differs.ts), or "". */
  note: (id: string) => string;
  /** What the plan brings in for a picked app (a tunnel): id → the app that needs it. */
  needed?: Record<string, string>;
}

/** The search box filters by name, what an app does, and what it replaces. */
const matches = (a: api.App, query: string) => !query || [a.name, a.id, a.description, ...(a.replaces || []), ...(a.aliases || [])].join(' ').toLowerCase().includes(query);

const stateBadge: Record<string, [string, string]> = { running: ['running', 'ok'], stopped: ['stopped', 'warn'], elsewhere: ['runs elsewhere', 'warn'] };

const installed = (p: Pick<GroupsProps, 'status'>, id: string) => ['running', 'stopped'].includes(p.status[id]?.state || '');

/** The apps a, not yet run, adds to among those you run (x-homelab goes_with), each with what it brings them. */
export function suggested(a: api.App, p: Pick<GroupsProps, 'status' | 'catalog'>): [api.App, string][] {
  if (installed(p, a.id) || a.kind === 'native') return [];
  return Object.entries(a.goesWith || {}).flatMap(([id, why]): [api.App, string][] => {
    const with_ = p.catalog.apps.find((o) => o.id === id);
    return with_ && installed(p, id) ? [[with_, why]] : [];
  });
}

/** Apps that do much the same as a and are installed (running or stopped), each with why one might keep one or both;
 * a pair is written on one side (x-homelab same_job) and said on both. Not said on an app that is itself installed. */
export function sameJob(a: api.App, p: Pick<GroupsProps, 'status' | 'catalog'>): [api.App, string][] {
  if (installed(p, a.id)) return [];
  return p.catalog.apps.flatMap((o): [api.App, string][] => {
    const why = a.sameJob?.[o.id] || o.sameJob?.[a.id];
    return o.id !== a.id && why && installed(p, o.id) ? [[o, why]] : [];
  });
}

function AppRow({ a, p }: { a: api.App; p: GroupsProps }) {
  const native = a.kind === 'native';
  const st = p.status[a.id];
  const [stateText, stateCls] = (st && stateBadge[st.state]) || [];
  const target = st?.state === 'running' ? openAt(st) : '';
  // Links inside the label must not toggle the checkbox.
  const quiet = (fn: () => void) => (e: Event) => { e.preventDefault(); e.stopPropagation(); fn(); };
  // Buttons, so Tab reaches them (usability task 3, item 21: a link with no address is skipped).
  const links = [
    target && <button type="button" class="linkbtn" onClick={quiet(() => p.open(target!))}>Open</button>,
    !!a.inputs?.length && <button type="button" class="linkbtn" onClick={quiet(() => p.settings(a.inputs!))}>Settings</button>,
  ].filter(Boolean);
  // Brought in by a picked app (usability task 3, item 20): ticked and greyed while that one needs it.
  const by = !p.selected.has(a.id) && p.needed?.[a.id] ? p.catalog.apps.find((x) => x.id === p.needed![a.id])?.name || p.needed[a.id] : '';
  return (
    <label class="app">
      <input type="checkbox" checked={p.selected.has(a.id) || !!by} disabled={native || !!by} title={by ? `Installed with ${by}, which needs it` : undefined} onChange={(e) => p.tick(a.id, e.currentTarget.checked)} />
      <AppMark id={a.id} name={a.name} icon="" small />
      <div class="grow">
        <strong>{a.name}</strong>
        {native && <span class="badge">runs natively</span>}
        {stateText && <span class={'badge ' + stateCls}>{stateText}</span>}
        <div class="desc">{a.description}</div>
        {!!p.note(a.id) && <div class="sysnote muted">{p.note(a.id)}</div>}
        {by && <div class="sysnote muted">Installed with {by}, which needs it</div>}
        {!!a.replaces?.length && <div class="replaces">Replaces {a.replaces.join(', ')}</div>}
        {sameJob(a, p).map(([other, why]) => <div key={other.id} class="samejob muted">You already run {other.name}: {why}</div>)}
        {suggested(a, p).map(([with_, why]) => <div key={with_.id} class="goeswith muted">Goes with {with_.name}, which you run: {why}</div>)}
      </div>
      {!!links.length && <div class="links-inline">{links}</div>}
    </label>
  );
}

/** Every app (helpers aside) by category, with how many run. */
export function Groups(p: GroupsProps) {
  const byCategory: Record<string, api.App[]> = {};
  for (const a of p.catalog.apps) if (a.kind !== 'helper' && matches(a, p.query)) (byCategory[a.category] ??= []).push(a);
  if (p.query && !Object.keys(byCategory).length) return <Empty>No app matches “{p.query}”. Add your own below.</Empty>;
  // Suggestions from what you use, first, while nothing is searched for.
  const suggestions = p.query ? [] : p.catalog.apps.filter((a) => a.kind !== 'helper' && suggested(a, p).length);
  return (
    <>
      {!!suggestions.length && (
        <div class="group suggested" key="suggested">
          <h2>Suggested for what you run<span class="n">{suggestions.length}</span></h2>
          {suggestions.map((a) => <AppRow key={a.id} a={a} p={p} />)}
        </div>
      )}
      {p.catalog.categories.filter((c) => byCategory[c.id]).map((c) => {
        const apps = byCategory[c.id];
        const running = apps.filter((a) => p.status[a.id]?.state === 'running').length;
        return (
          <div class="group" key={c.id} data-cat={c.id}>
            <h2>{c.label}<span class="n">{running} of {apps.length} running</span></h2>
            {apps.map((a) => <AppRow key={a.id} a={a} p={p} />)}
          </div>
        );
      })}
    </>
  );
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

function List({ title, items, cls }: { title: string; items: preact.ComponentChildren[]; cls?: string }) {
  if (!items.length) return null;
  return <><h2>{title}</h2><ul class={cls}>{items.map((i, n) => <li key={n}>{i}</li>)}</ul></>;
}

export interface PlanProps {
  /** null before anything is ticked; a string when planning failed. */
  plan: api.Plan | string | null;
  appName: (id: string) => string;
  /** A skip's reason in plain words. */
  reason: (r: string) => string;
}

/** A skip for a setting not filled in yet. */
const forSetting = (r: string) => /^set .* in \.env first/.test(r);

/** The app a skip waits for, by its id. */
const waitsFor = (r: string) => r.match(/^waits for (\S+)$/)?.[1];

/** The skips that only a setting holds up: its own, or an app's it needs. The settings' own count says those. */
export function heldBySetting<S extends { app: string; reason: string }>(skips: S[]): Set<S> {
  const held = new Set(skips.filter((s) => forSetting(s.reason)));
  for (let more = true; more;) {
    more = false;
    const names = new Set([...held].map((s) => s.app));
    for (const s of skips) if (!held.has(s) && names.has(waitsFor(s.reason) || '')) { held.add(s); more = true; }
  }
  return held;
}

/** Why an app waits, in a few words: "Waiting for a setting", "After Gluetun"; else the plain reason. */
export function waitWord(r: string, appName: (id: string) => string, reason: (r: string) => string): string {
  if (/^set .* in \.env first/.test(r)) return 'Waiting for a setting';
  const after = waitsFor(r);
  if (after) return 'After ' + appName(after);
  return reason(r);
}

export function Plan({ plan: p, appName, reason }: PlanProps) {
  if (p === null) return <>Nothing selected yet. Pick something to start with, or tick an app.</>;
  if (typeof p === 'string') return <p class="bad">{p}</p>;
  const picked = p.start.filter((id) => !p.added[id]);
  const helpers = p.start.filter((id) => p.added[id]);
  const running = p.skips.filter((s) => /^already running/.test(s.reason));
  const quiet = p.skips.filter((s) => /^only needed by/.test(s.reason));
  // Apps that run on the computer itself (Jellyfin): installed by hand, or there already.
  const outside = p.skips.filter((s) => /^(runs natively|is installed on)/.test(s.reason));
  const needs = p.skips.filter((s) => !running.includes(s) && !quiet.includes(s) && !outside.includes(s));
  const held = heldBySetting(p.skips);
  const lead = picked.length ? `Installs ${plural(picked.length, 'app', 'apps')}` + (helpers.length ? `, with ${plural(helpers.length, 'more app', 'more apps')} ${picked.length === 1 ? 'it needs' : 'they need'}` : '') : '';
  const details = [
    { title: 'Also started, as they need them', items: helpers.map((id) => `${appName(id)} (for ${appName(p.added[id])})`) },
    { title: 'Port changes', items: p.portChanges.map((c) => `${c.var}: ${c.from} → ${c.to} (${c.reason})`) },
    { title: 'Settings written', items: p.envChanges.map((c) => (c.secret ? `${c.key} (hidden)` : `${c.key} = ${c.value}`)) },
  ].filter((d) => d.items.length);
  return (
    <>
      {/* Just this app and nothing waiting: the page's Install moves up beside its name (the owner, Dec 19), its Details
          a click away there; a plan with more to say keeps its card. */}
      {picked.length === 1 && !helpers.length && !needs.length && !outside.length && <span class="plansimple" hidden />}
      {lead && <p class="planLead">{lead}</p>}
      {!!picked.length && <ul class="ok planApps">{picked.map((id) => <li key={id}><AppMark id={id} name={appName(id)} icon="" small />{appName(id)}</li>)}</ul>}
      {/* A wait for a setting is the settings' own count below; the plan names only what waits on another app. */}
      <List title="Waiting" cls="warn" items={needs.filter((s) => !held.has(s)).map((s) => <span><strong>{appName(s.app)}</strong> · {waitWord(s.reason, appName, reason)}</span>)} />
      <List title="Runs outside the homelab" items={outside.map((s) => <span><strong>{appName(s.app)}</strong> {reason(s.reason)}</span>)} />
      <List title="Problems" cls="bad" items={p.problems} />
      <List title="Worth knowing" cls="warn" items={p.warnings} />
      {!!running.length && <ul class="planApps planRunning">{running.map((s) => <li key={s.app}><AppMark id={s.app} name={appName(s.app)} icon="" small />{appName(s.app)}<span class="muted"> · Running</span></li>)}</ul>}
      {!!details.length && (
        <details class="planDetails">
          <summary class="muted">Details</summary>
          {details.map((d) => <List key={d.title} title={d.title} items={d.items} />)}
        </details>
      )}
      {/* Install greys out when nothing would start: with nothing waiting, say so in a word (the waits say the rest). */}
      {!p.start.length && !needs.length && <p id="nothingToInstall" class="muted">All already running</p>}
    </>
  );
}

export interface InputsProps {
  keys: string[];
  /** What .env holds for each: its help, whether it is secret or set. */
  meta: Record<string, settings.Setting>;
  values: Record<string, string>;
  label: (key: string) => string;
  input: (key: string, value: string) => void;
  /** Opens a walkthrough's page in the browser. */
  open?: (url: string) => void;
}

/** A setting still to fill in: not in .env, and nothing typed for it. */
export const leftToFill = (k: string, meta: Record<string, settings.Setting>, values: Record<string, string>) => !questions[k] && !meta[k]?.set && !values[k];

export function Inputs({ keys, meta, values, label, input, open }: InputsProps) {
  // Settings .env holds already, opened to change; and settings whose ⓘ is open.
  const [changing, setChanging] = useState<Record<string, boolean>>({});
  const [about, setAbout] = useState<Record<string, boolean>>({});
  const left = keys.filter((k) => leftToFill(k, meta, values)).length;
  return (
    <>
      {!!keys.length && <h2 class="inputshead">Settings{left > 0 && <span class="pill warn" id="settingsLeft">{left} left</span>}</h2>}
      {keys.map((k) => {
        const m: Partial<settings.Setting> = meta[k] || {};
        const secret = m.secret ?? /KEY|TOKEN|PASS|SECRET/.test(k);
        const walk = walkthroughs[k];
        const q = questions[k];
        if (q) {
          const current = values[k] || m.value || q.answers[0].value;
          const picked = q.answers.find((a) => a.value === current) || q.answers[0];
          return (
            <div class="field question" key={k} role="group" aria-label={q.ask}>
              <span class="fieldName">{q.ask}</span>
              <span class="answers">
                {q.answers.map((a) => (
                  <button type="button" key={a.value} class={a === picked ? 'small tint' : 'small'} aria-pressed={a === picked} onClick={() => input(k, a.value)}>{a.label}</button>
                ))}
              </span>
              <span class="help">{picked.detail}</span>
            </div>
          );
        }
        // Set in .env already and nothing typed: one row. Nothing is sent for it, so .env keeps what it holds; Change
        // opens the field, empty, and only what is typed there is saved.
        if (m.set && !values[k] && !changing[k]) {
          return (
            <div class="field setrow" key={k} data-key={k}>
              <span class="fieldName">{label(k)}</span>
              <span class="setstate ok"><Icon name="check" /> Set</span>
              <button type="button" class="linkbtn small" onClick={() => setChanging({ ...changing, [k]: true })}>Change</button>
            </div>
          );
        }
        const more = walk || m.help;
        return (
          <Fragment key={k}>
          <label class="field">
            <span class="fieldhead">
              <span class="fieldName">{label(k)}</span>
              {more && <button type="button" class="iconbtn info" aria-expanded={!!about[k]} aria-label={'About ' + label(k)} title={'About ' + label(k)} onClick={(e) => { e.preventDefault(); setAbout({ ...about, [k]: !about[k] }); }}>ⓘ</button>}
            </span>
            {(() => {
              // A secret is typed hidden; Preact 11 types a password field apart from a text one. A saved value is never
              // put in the field: it shows empty, kept as it is unless something is typed.
              const field = { value: values[k] || '', autocomplete: 'off', spellcheck: false, placeholder: m.set ? 'Kept unless you type a new one' : '',
                onInput: (e: TargetedInputEvent<HTMLInputElement>) => input(k, e.currentTarget.value) };
              return secret ? <input type="password" {...field} /> : <input type="text" {...field} />;
            })()}
            {about[k] && !walk && m.help && <span class="help">{m.help}</span>}
          </label>
          {about[k] && walk && <Walk w={walk} open={open} />}
          </Fragment>
        );
      })}
    </>
  );
}

/** A hard-to-find key's steps: what's needed first, then where to find it. */
function Walk({ w, open }: { w: Walkthrough; open?: (url: string) => void }) {
  return (
    <div class="help walk">
      <p class="walkLead">{w.lead}</p>
      <ol>{w.steps.map((s) => <li key={s}>{s}</li>)}</ol>
      {w.link && open && <button type="button" class="small" onClick={() => open(w.link.url)}>{w.link.label}</button>}
    </div>
  );
}

export const mountStarters = (el: Element, props: PicksProps) => render(<Starters {...props} />, el);
export const mountBundles = (el: Element, props: PicksProps) => render(<Bundles {...props} />, el);
export const mountGroups = (el: Element, props: GroupsProps) => render(<Groups {...props} />, el);
// The plan's box holds index.html's first words until the first plan;
// Preact renders beside what it did not render, so they go first.
const planned = new WeakSet<Element>();
export const mountPlan = (el: Element, props: PlanProps) => {
  if (!planned.has(el)) { el.replaceChildren(); planned.add(el); }
  render(<Plan {...props} />, el);
};
export const mountInputs = (el: Element, props: InputsProps) => render(<Inputs {...props} />, el);
/** Shows only why the catalog could not be read. */
export const catalogProblem = (el: Element, problem: string) => render(<p class="bad">{problem}</p>, el);
