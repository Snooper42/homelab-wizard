import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { AppMark } from '../parts/AppMark';
import { type Crumb, Crumbs } from '../parts/Crumbs';
import { Sheet } from '../parts/Sheet';

export function CustomSheet({ close }: { close: () => void }) {
  return (
    <Sheet id="customSheet" titleId="customTitle" onClose={close}>
      <div class="row sheethead"><h2 id="customTitle">Add your own app</h2><button type="button" class="btn" onClick={close}>Close</button></div>
      <div id="customBody" />
    </Sheet>
  );
}

export interface StoreHeadProps {
  app?: api.App;
  set?: api.Preset;
  catalog: api.Catalog;
  icons?: Record<string, string>;
  /** Choose apps' lines for it: how it runs on this system, an app you run that does the same, one it goes with. */
  notes?: string[];
  /** Status, then the page it was opened from. */
  trail: Crumb[];
  /** A set's apps already here, by ID. */
  here?: string[];
  /** Opens another app's page (one it goes with, one of a set's). */
  open: (id: string) => void;
  /** Its note (AppGuide): what it's for, setup, everyday use; undefined while it's read. */
  guide?: docs.Guide;
  /** The subscriptions it replaces (SavingsRows' rows naming it). */
  offers?: savings.Offer[];
  /** Opens a web page (Learn more). */
  openURL?: (url: string) => void;
  /** A stack you made: Edit, its sheet (its name, its apps, Remove). */
  edit?: () => void;
  /** Where it opens, once it's installed: its tailnet or domain address, else this machine's. */
  address?: string;
  /** What each installed app is doing now (running, stopped), by ID: a dependency's live state. */
  states?: Record<string, string>;
}

/** A note's line: `code`, **bold** and *a name on the screen* kept, the rest as written. */
export function Rich({ text }: { text: string }) {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*|(?<![*\w])\*[A-Za-z][^*]*\*(?![*\w]))/g).filter(Boolean);
  return <>{parts.map((t, i) => t.startsWith('`') && t.endsWith('`') && t.length > 1 ? <code key={i}>{t.slice(1, -1)}</code>
    : t.startsWith('**') && t.endsWith('**') && t.length > 3 ? <strong key={i}>{t.slice(2, -2)}</strong>
    : /^\*[A-Za-z][^*]*\*$/.test(t) ? <em key={i}>{t.slice(1, -1)}</em> : t)}</>;
}

/** A note's words as a household reads them: no placeholder address (`https://<TAILSCALE_HOST>:3080`) or example domain
 * (`https://ai.example.com`), the rest as written. The note's own words stay in services/*.md. */
export function household(text: string): string {
  return text
    .replace(/,?\s*or\s+`[^`]*example\.(com|org)[^`]*`(\s+with a domain)?/gi, '')
    .replace(/`https?:\/\/(?:<[A-Z_]+>|[\w*.-]*\bexample\.(?:com|org))(?::\d+)?(\/[^`]*)?`(\s+in Home mode)?/g, (_, path) => (path && path !== '/' ? `its address, then \`${path}\`` : 'its address'))
    .replace(/`\*\.example\.(com|org)`/g, 'your domain')
    .replace(/`(\w[\w.-]*\.)example\.(com|org)`/g, (_, host) => `\`${host}\` on your domain`)
    .replace(/\s{2,}/g, ' ')
    .trim();
}

/** A command, a setting's name or a folder of the homelab's: Terminal's, not the day to day's. */
const plumbing = /`[^`]*(\.\/homelab|\.env\b|[A-Z][A-Z0-9]*_[A-Z0-9_]+|\bappdata\/|\bdata\/)[^`]*`/;
/** A note's list as the page shows it, and what of it goes under Setting it up: asides in brackets that name a command
 * or a setting go; a line that still does is Setting it up's. */
export function sorted(lines: string[] = [], bySentence = false): { shown: string[]; setup: string[] } {
  const shown: string[] = [], setup: string[] = [];
  for (const line of lines) {
    const t = household(line).replace(/\s*\(([^()]*)\)/g, (m, inner) => (plumbing.test(inner) ? '' : m));
    if (!plumbing.test(t)) { shown.push(t); continue; }
    if (!bySentence) { setup.push(household(line)); continue; }
    const all = sentences(t);
    const plain = all.filter((s) => !plumbing.test(s)).join(' ');
    if (plain) shown.push(plain);
    setup.push(all.filter((s) => plumbing.test(s)).join(' '));
  }
  return { shown, setup };
}
const sentences = (text: string) => (text.match(/.+?[.!?](?=\s+[A-Z*`]|$)|.+$/g) || [text]).map((s) => s.trim());
/** The first n sentences of a text. */
export function blurb(text: string, n: number): string {
  return sentences(text).slice(0, n).join(' ');
}

/** A partner's line, short: up to its first command, setting or folder (`./homelab sso setup`, `OAUTH_CLIENT_ID`,
 * `data/sso/…`), which go on hover; "Pocket ID is its sign-in once `./homelab sso setup` has run (…)" is "Pocket ID is
 * its sign-in". */
export function partnerLine(text: string): { short: string; full: string } {
  const full = household(text);
  const m = /`[^`]*(\.\/homelab|[A-Z][A-Z0-9]*_[A-Z0-9_]+|\/)[^`]*`/.exec(full);
  if (!m) return { short: full, full };
  let short = full.slice(0, m.index).replace(/\s*\([^)]*$/, '').replace(/[\s,;:(]+$/, '').replace(/\s+(once|after|when|with|via|by|if|until|using|through)$/i, '').trim();
  if (short.length < 12) return { short: full, full };
  if (!/[.!?]$/.test(short)) short += '.';
  return { short, full };
}

/** Before you install, in sentence case, without the CLI's aside ("(homelab doctor shows how to install it here)"),
 * which is on hover. */
export function warningLine(text: string): string {
  const t = text.replace(/\s*\([^)]*\bhomelab\b[^)]*\)/g, '').replace(/\s{2,}/g, ' ').trim();
  return t.charAt(0).toUpperCase() + t.slice(1);
}

const money = (n: number) => '$' + (Number.isInteger(n) ? String(n) : n.toFixed(2));
/** How an app updates, in a word (By hand, Nightly), the rest on hover. */
const updateWord = (t: string) => (/^Nightly/.test(t) ? 'Nightly' : 'By hand');
const priced = (n: number | null | undefined): n is number => typeof n === 'number' && Number.isFinite(n);

/** The page's head (#storeHead) and its facts (#storeFacts); the plan sits beside the facts (#storePlan). */
export function StoreHead(p: StoreHeadProps) { return <Store {...p} part="head" />; }
export function StoreFacts(p: StoreHeadProps) { return <Store {...p} part="facts" />; }
export function StoreNotes(p: StoreHeadProps) { return <Store {...p} part="notes" />; }
/** A dependency's state in a word: Running, Stopped, or what the install does with it. */
const depState = (state: string | undefined) => state === 'running' ? 'Running' : state && state !== 'missing' ? 'Stopped' : 'Installs with it';
/** A category's label as the sidebar has it: Media automation, in sentence case. */
export const catLabel = (id: string, label: string) => (id === 'media-automation' ? 'Media automation' : label);

/** What it does: a sentence or two; the rest of the note's words behind More. */
function About({ lines }: { lines: string[] }) {
  const [all, setAll] = useState(false);
  const many = lines.length > 1;
  const short = many ? lines.slice(0, 4).map((l) => blurb(l, 1)) : lines.map((l) => blurb(l, 2));
  const more = short.length < lines.length || short.some((l, i) => l !== lines[i]);
  const show = all ? lines : short;
  return (
    <section class="storesection storeabout">
      <h2>What it does</h2>
      {many ? <ul>{show.map((p) => <li key={p}><Rich text={p} /></li>)}</ul> : show.map((p) => <p key={p}><Rich text={p} /></p>)}
      {more && <button type="button" class="linkbtn storemore" aria-expanded={all} onClick={() => setAll(!all)}>{all ? 'Less' : 'More'}</button>}
    </section>
  );
}

function Store({ app, set, catalog, icons, notes = [], trail, here = [], open, guide, offers = [], openURL, edit, address = '', states = {}, part }: StoreHeadProps & { part: 'head' | 'facts' | 'notes' }) {
  const name = (id: string) => catalog.apps.find((a) => a.id === id)?.name || id;
  if (set) {
    const apps = set.apps.map((id) => catalog.apps.find((a) => a.id === id)).filter(Boolean) as api.App[];
    if (part === 'head') return (
      <>
        <Crumbs trail={trail} here={set.name} />
        <div class="pagehead storehead">
          <div class="who">
            <span class="storemarks">{apps.slice(0, 4).map((a) => <AppMark key={a.id} id={a.id} name={a.name} icon={icons?.[a.id] || ''} />)}</span>
            <div><div class="titlerow"><h1>{set.name}</h1>{set.own && edit && <button type="button" class="btn small" id="stackEdit" onClick={edit}>Edit</button>}</div>{set.description && <p class="lead">{set.description}</p>}</div>
          </div>
        </div>
      </>
    );
    if (part === 'facts') return null;
    return (
      <>
        <ul class="storeapps card">
          {apps.map((a) => (
            <li key={a.id}><button type="button" class="storeapp" onClick={() => open(a.id)}>
              <AppMark id={a.id} name={a.name} icon={icons?.[a.id] || ''} small />
              <span><strong>{a.name}</strong><span class="muted">{here.includes(a.id) ? 'Already here' : a.description}</span></span>
            </button></li>
          ))}
        </ul>
      </>
    );
  }
  if (!app) return null;
  const catFound = catalog.categories.find((c) => c.id === app.category);
  const cat = catFound ? catLabel(catFound.id, catFound.label) : 'Your own';
  const goes = Object.entries(app.goesWith || {});
  const needs = (app.dependsOn || []).filter((d) => catalog.apps.find((a) => a.id === d)?.kind !== 'helper');
  const mine = offers.filter((o) => o.apps.includes(app.id));
  const g = guide || {};
  if (part === 'head') return (
    <>
      <Crumbs trail={trail} here={app.name} />
      <div class="pagehead storehead storeapphead">
        <div class="who">
          <AppMark id={app.id} name={app.name} icon={icons?.[app.id] || ''} />
          <div>
            <div class="titlerow"><h1>{app.name}</h1><span class="pill storecat">{cat}</span>{app.kind === 'native' && <span class="pill">Runs natively</span>}{states[app.id] && states[app.id] !== 'missing' && <span id="storeState" class={states[app.id] === 'running' ? 'ok' : 'muted'}>{depState(states[app.id])}</span>}</div>
            <p class="lead">{app.description}</p>
          </div>
        </div>
      </div>
      {/* What it replaces, once, under its name: a strip a service, with one price, the year's; its monthly plan and
          what it takes on hover (the owner, Dec 19). */}
      {mine.map((o) => {
        const how = o.kind === 'Direct' ? 'the same thing, at home' : o.kind === 'Library' ? 'your own media instead' : 'does the same job';
        return (
        <div key={o.replaces + o.kind} class="storereplaces" title={[priced(o.monthly) ? `${money(o.monthly)} a month` : '', o.condition, how].filter(Boolean).join(' · ') || undefined}>
          <span class="muted">Replaces</span><strong>{o.replaces}</strong>
          {/* On a phone's width it would wrap to a line of its own starting "·": there it is on hover only. */}
          <span class="muted how">· {how}</span>
          {priced(o.annual) && <span class="price"><b>{money(o.annual)}</b><span class="muted"> a year</span></span>}
        </div>
        );
      })}
    </>
  );
  // The side column: short facts, each a name and its value (what it needs and its state now, what it goes with, its
  // updates, its memory, what to know), in place of the To know card.
  if (part === 'facts') {
    const rows: [string, ComponentChildren, string?][] = [];
    const here = states[app.id] && states[app.id] !== 'missing';
    if (app.warning) rows.push([here ? 'To know' : 'Before you install', <span title={app.warning !== warningLine(app.warning) ? app.warning : undefined}>{warningLine(app.warning)}</span>, here ? undefined : 'warn']);
    if (address) rows.push(['Address', <button type="button" class="linkbtn" id="storeAddress" onClick={() => openURL?.(address)}>{address.replace(/^https?:\/\//, '')}</button>]);
    for (const d of needs) rows.push(['Needs', <>{name(d)}<span class="muted"> · </span><span id={d === needs[0] ? 'storeDep' : undefined} class={states[d] === 'running' ? 'ok' : 'muted'}>{depState(states[d])}</span></>]);
    // One row for every partner, the ones you run marked; why each goes with it is on hover, not said again in a note.
    if (goes.length) rows.push(['Goes with', <>{goes.map(([id, why]) => (
      <span key={id} class="goes" data-app={id} title={why}>
        <button type="button" class="linkbtn" onClick={() => open(id)}>{name(id)}</button>
        {states[id] && states[id] !== 'missing' && <span class={states[id] === 'running' ? 'ok' : 'muted'}> · {depState(states[id])}</span>}
      </span>
    ))}</>]);
    if (g.updates) rows.push(['Updates', <span title={g.updates.replace(/`/g, '')}>{updateWord(g.updates)}</span>, 'guidefact']);
    if (g.memory) rows.push(['Memory', <span title="When busy">{`About ${g.memory >= 1000 ? (g.memory / 1000).toFixed(1).replace(/\.0$/, '') + ' GB' : g.memory + ' MB'}`}</span>, 'guidefact']);
    notes.forEach((n, i) => rows.push([i ? '' : 'To know', n, 'aboutnote']));
    if (!rows.length) return null;
    return (
      <dl class="storefactlist">
        {rows.map(([k, v, tone], i) => <div key={i} class={'storefact' + (tone ? ' ' + tone : '')}>{k && <dt>{k}</dt>}<dd>{v}</dd></div>)}
      </dl>
    );
  }
  // What it does without its closing "It replaces Todoist.": the strip under its name says it, with the price.
  const about = sorted((g.purpose || []).map((p) => (mine.length ? p.replace(/\s*It replaces [^.]+\.\s*$/, '') : p)).filter(Boolean), true);
  const daily = sorted(g.everyday);
  const setup = [...(g.setup || []), ...about.setup, ...daily.setup].map(household);
  // Day to day's tips as rows: "**Views:** each project has…" a name on the left, its words on the right.
  const tip = (t: string) => {
    // A tip names its subject first, "**Views:** …", "**Views**: …" or a short
    // plain "Phone app: …"; a tip that only starts in bold stays one sentence.
    const plain = t.match(/^([^:*`(\[]{1,28}):\s+(.*)$/);
    const m = t.match(/^\*\*([^*]+?):\*\*\s*(.*)$/) || t.match(/^\*\*([^*]+?)\*\*:\s*(.*)$/)
      || (plain && plain[1].trim().split(/\s+/).length <= 4 ? plain : null);
    if (!m) return { k: '', v: t };
    return { k: m[1].trim(), v: m[2].charAt(0).toUpperCase() + m[2].slice(1) };
  };
  return (
    <>
      {about.shown.length > 0 && <About key={app.id} lines={about.shown} />}
      {daily.shown.length > 0 && (
        <section class="storesection storeuse">
          <h2>Day to day</h2>
          <dl class="storetips">{daily.shown.map(tip).map((t) => (
            <div key={t.k + t.v} class={t.k ? '' : 'plain'}>{t.k && <dt>{t.k}</dt>}<dd><Rich text={t.v} /></dd></div>
          ))}</dl>
        </section>
      )}
      {g.connects && g.connects.length > 0 && (
        <section class="storesection storeworks">
          <h2>Works with</h2>
          <ul class="storeapps">
            {g.connects.map((l) => {
              // Each row alike: its name, a running partner's state, and one short line, the rest on hover.
              const line = l.text ? partnerLine(l.text) : null;
              const st = states[l.id!];
              return (
              <li key={l.id}><button type="button" class="storeapp" title={line && line.full !== line.short ? line.full.replace(/`/g, '') : undefined} onClick={() => open(l.id!)}>
                <AppMark id={l.id!} name={l.label} icon={icons?.[l.id!] || ''} small />
                <span><span class="storeappname"><strong>{name(l.id!)}</strong>{st && st !== 'missing' && <span class={'storeappstate ' + (st === 'running' ? 'ok' : 'muted')}>{depState(st)}</span>}{l.sso && <span class="storeappstate muted">SSO</span>}</span>
                  {line && <span class="muted"><Rich text={line.short} /></span>}</span>
              </button></li>
              );
            })}
          </ul>
        </section>
      )}
      {(setup.length > 0 || (g.ideas && g.ideas.length > 0)) && (
        <section class="storesection storedocs">
          {setup.length > 0 && (
            <details>
              <summary><h2>Setting it up</h2></summary>
              <ol>{setup.map((t) => <li key={t}><Rich text={t} /></li>)}</ol>
            </details>
          )}
          {g.ideas && g.ideas.length > 0 && (
            <details>
              <summary><h2>Ideas to try</h2></summary>
              <ul>{g.ideas.map((t) => <li key={t}><Rich text={household(t)} /></li>)}</ul>
            </details>
          )}
        </section>
      )}
      {g.learn && g.learn.length > 0 && (
        <div class="storelearn">
          <span class="muted">Learn more</span>
          {g.learn.map((l) => <a key={l.url} href={l.url} class="btn" onClick={(e) => { e.preventDefault(); openURL?.(l.url!); }}>{l.label}</a>)}
        </div>
      )}
    </>
  );
}

export const mountCustomSheet = (el: Element, close: () => void) => render(<CustomSheet close={close} />, el);
export function mountStore(head: Element, facts: Element, notes: Element, p: StoreHeadProps | null) {
  render(p && <StoreHead key={p.app?.id || p.set?.id} {...p} />, head);
  render(p && <StoreFacts key={p.app?.id || p.set?.id} {...p} />, facts);
  render(p && <StoreNotes key={p.app?.id || p.set?.id} {...p} />, notes);
}
