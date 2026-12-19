import { render } from 'preact';
import { AppMark } from '../parts/AppMark';
import { Card, CardHead } from '../parts/Card';
import { type Crumb, Crumbs } from '../parts/Crumbs';
import { Sheet } from '../parts/Sheet';
import { Tile } from '../status/Tiles';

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
  /** What each installed app is doing now (running, stopped), by ID: a dependency's live state. */
  states?: Record<string, string>;
}

/** A note's line: `code` and **bold** kept, the rest as written. */
export function Rich({ text }: { text: string }) {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*)/g).filter(Boolean);
  return <>{parts.map((t, i) => t.startsWith('`') && t.endsWith('`') && t.length > 1 ? <code key={i}>{t.slice(1, -1)}</code>
    : t.startsWith('**') && t.endsWith('**') && t.length > 3 ? <strong key={i}>{t.slice(2, -2)}</strong> : t)}</>;
}

const money = (n: number) => '$' + (Number.isInteger(n) ? String(n) : n.toFixed(2));
const priced = (n: number | null | undefined): n is number => typeof n === 'number' && Number.isFinite(n);

/** The page's head (#storeHead) and its facts (#storeFacts); the plan sits beside the facts (#storePlan). */
export function StoreHead(p: StoreHeadProps) { return <Store {...p} part="head" />; }
export function StoreFacts(p: StoreHeadProps) { return <Store {...p} part="facts" />; }
export function StoreNotes(p: StoreHeadProps) { return <Store {...p} part="notes" />; }
/** A dependency's state in a word: Running, Stopped, or what the install does with it. */
const depState = (state: string | undefined) => state === 'running' ? 'Running' : state && state !== 'missing' ? 'Stopped' : 'Installs with it';
/** A category's label as the sidebar has it: Media automation, in sentence case. */
export const catLabel = (id: string, label: string) => (id === 'media-automation' ? 'Media automation' : label);

function Store({ app, set, catalog, icons, notes = [], trail, here = [], open, guide, offers = [], openURL, edit, states = {}, part }: StoreHeadProps & { part: 'head' | 'facts' | 'notes' }) {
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
  if (part === 'head') return (
    <>
      <Crumbs trail={trail} here={app.name} />
      <div class="pagehead storehead">
        <div class="who">
          <AppMark id={app.id} name={app.name} icon={icons?.[app.id] || ''} />
          <div>
            <div class="titlerow"><h1>{app.name}</h1><span class="pill">{app.kind === 'native' ? 'Runs natively' : 'Not installed'}</span><span class="pill storecat">{cat}</span></div>
            <p class="lead">{app.description}</p>
          </div>
        </div>
      </div>
    </>
  );
  if (part === 'facts') return (
    <>
      {/* Its kind is a pill by its name and what it replaces is its own card: here only what it needs or goes with. */}
      {(needs.length > 0 || goes.length > 0) && <div class="tiles facts storefacts">
        {needs.length > 0
          ? <Tile label="Needs" value={name(needs[0])} sub={<span class={states[needs[0]] === 'running' ? 'ok' : ''} id="storeDep">{depState(states[needs[0]])}</span>} />
          : goes.length > 0 && <Tile label="Goes with" value={name(goes[0][0])} sub={goes[0][1]} />}
      </div>}
    </>
  );
  const mine = offers.filter((o) => o.apps.includes(app.id));
  const g = guide || {};
  // What it does without its closing "It replaces Todoist.": the card under it says what it replaces, with the price.
  const purpose = (g.purpose || []).map((p) => (mine.length ? p.replace(/\s*It replaces [^.]+\.\s*$/, '') : p)).filter(Boolean);
  const facts = [
    g.memory ? `Uses about ${g.memory >= 1000 ? (g.memory / 1000).toFixed(1).replace(/\.0$/, '') + ' GB' : g.memory + ' MB'} of memory when busy.` : '',
    g.updates ? `Updates: ${g.updates}` : '',
  ].filter(Boolean);
  return (
    <>
      {purpose.length > 0 && (
        <Card kind="storenotes storeabout">
          <h2>What it does</h2>
          {purpose.length > 1
            ? <ul>{purpose.map((p) => <li key={p}><Rich text={p} /></li>)}</ul>
            : purpose.map((p) => <p key={p}><Rich text={p} /></p>)}
        </Card>
      )}
      {mine.length > 0 && (
        <Card kind="storenotes storesaves">
          <h2>What it can replace</h2>
          {/* One price a service, a year's, as Subscriptions says it by default; its monthly plan and what it takes on hover. */}
          <ul class="saves">
            {mine.map((o) => (
              <li key={o.replaces + o.kind} title={[priced(o.monthly) ? `${money(o.monthly)} a month` : '', o.condition].filter(Boolean).join(' · ') || undefined}>
                <span class="what"><strong>{o.replaces}</strong><span class="pill subkind">{o.kind === 'Library' ? 'Your own media' : o.kind}</span></span>
                {priced(o.annual) && <span class="price ok">{money(o.annual)}<span class="muted"> a year</span></span>}
              </li>
            ))}
          </ul>
        </Card>
      )}
      {(notes.length > 0 || app.warning || goes.length > 1 || facts.length > 0) && (
        <Card kind="storenotes">
          <h2>To know</h2>
          {/* One thing to know is a line, not a list of one. */}
          <ul class={(app.warning ? 1 : 0) + notes.length + goes.slice(1).length + facts.length === 1 ? 'one' : undefined}>
            {app.warning && <li class="warn">{app.warning}</li>}
            {notes.map((n) => <li key={n} class="aboutnote">{n}</li>)}
            {goes.slice(1).map(([id, why]) => <li key={id}>Goes with <button type="button" class="linkbtn" onClick={() => open(id)}>{name(id)}</button>: {why}</li>)}
            {facts.map((f) => <li key={f} class="guidefact"><Rich text={f} /></li>)}
          </ul>
        </Card>
      )}
      {g.everyday && g.everyday.length > 0 && (
        <Card kind="storenotes storeuse storedocs">
          <details>
            <summary><h2>Day to day</h2></summary>
            <ul>{g.everyday.map((t) => <li key={t}><Rich text={t} /></li>)}</ul>
          </details>
        </Card>
      )}
      {g.connects && g.connects.length > 0 && (
        <Card kind="storenotes storeworks">
          <h2>Works with</h2>
          <ul class="storeapps">
            {g.connects.map((l) => (
              <li key={l.id}><button type="button" class="storeapp" onClick={() => open(l.id!)}>
                <AppMark id={l.id!} name={l.label} icon={icons?.[l.id!] || ''} small />
                <span><strong>{name(l.id!)}</strong>{l.text && <span class="muted"><Rich text={l.text} /></span>}</span>
              </button></li>
            ))}
          </ul>
        </Card>
      )}
      {((g.setup && g.setup.length > 0) || (g.ideas && g.ideas.length > 0)) && (
        <Card kind="storenotes storedocs">
          {g.setup && g.setup.length > 0 && (
            <details>
              <summary><h2>Setting it up</h2></summary>
              <ol>{g.setup.map((t) => <li key={t}><Rich text={t} /></li>)}</ol>
            </details>
          )}
          {g.ideas && g.ideas.length > 0 && (
            <details>
              <summary><h2>Ideas to try</h2></summary>
              <ul>{g.ideas.map((t) => <li key={t}><Rich text={t} /></li>)}</ul>
            </details>
          )}
        </Card>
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
