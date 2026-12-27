import { render } from '../parts/guard';
import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { Icon } from '../Icon';
import { useNarrow } from '../parts/narrow';
import { type AppListProps, Actions, matches, repeatWords, stateOf } from './AppList';
import { whyOf } from './Tiles';
import { RowMenu } from './RowMenu';
import { heavyWords } from './memory';
import { AddOwnRow, Others } from './Others';
import { upFor } from './upFor';

export interface CategoryPageProps {
  /** Its name, as the menu has it. */
  label: string;
  /** Its apps on this machine, in the list's order. */
  apps: api.AppStatus[];
  /** Every catalog app of the category not installed; none for your own apps. */
  add: api.App[];
  /** "On this Mac", "On the server". */
  here: string;
  /** The app list's props: its actions, icons, what each button is doing. */
  list: AppListProps;
  /** Install: its sheet, with its page atop the plan (choose.ts openInstall). */
  install: (id: string) => void;
  /** The starter sets and bundles to show first (All apps), each installing its apps together. */
  sets?: api.Preset[];
  installSet?: (id: string) => void;
  /** All apps: a New stack tile first among the stacks, opening its sheet. */
  newStack?: () => void;
  /** Your own apps: a tile that opens Add your own app. */
  addOwn?: () => void;
  /** Your own apps: the containers that aren't the homelab's, and Watch. */
  others?: outside.Other[];
  watch?: (name: string, on: boolean) => Promise<void>;
  /** The shelf's heading: "Add to Media", "Add apps". */
  addLabel?: string;
  /** Apps that go with ones you run (All apps), first, as Choose apps suggested them. */
  goes?: api.App[];
  /** Its breadcrumbs: Home, and back to it. */
  /** What Find an app starts with (typed on the overview). */
  find?: string;
}

const plainOf = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
/** What Find an app matches an app by: its name, what it does, its other names, and what it replaces. */
const wordsOf = (x: api.App) => plainOf([x.name, x.description, ...(x.aliases || []), ...(x.replaces || [])].join(' '));

const doing: Record<string, string> = { start: 'Starting…', stop: 'Stopping…', restart: 'Restarting…', update: 'Updating…', rollback: 'Rolling back…' };

/** A tile's dot and its one live line: what its button is doing, else its state (how long it's been up when well). */
export function tileLine(a: api.AppStatus, p: Pick<AppListProps, 'pending' | 'batteryPaused' | 'held'> & Partial<Pick<AppListProps, 'memory' | 'catalog'>>, now = Date.now()): [string, string] {
  const pend = p.pending[a.id];
  if (pend && !pend.failed) return ['warn', pend.note || doing[pend.action] || 'Working…'];
  const [cls, words] = stateOf(a, p.batteryPaused, p.held);
  if (pend?.failed) return ['bad', `Could not ${pend.action}`];
  // Holding well over its usual memory: said in amber where its state is, Restart and Stop in its ⋯ menu.
  const heavy = cls === 'ok' ? heavyWords(a, p.memory, p.catalog || null) : '';
  if (heavy) return ['warn', heavy];
  const again = cls === 'ok' ? repeatWords(a) : null;
  if (again) return again;
  if (cls === 'ok' && a.health === 'native' && !a.since) return [cls, 'Running']; // its start isn't known (Windows)
  return [cls, cls === 'ok' && a.since ? upFor(a.since, now) : words];
}

interface MenuAt { id: string; x: number; y: number; up?: number; from: Element | null }

function Tile({ a, p, menu, setMenu }: { a: api.AppStatus; p: AppListProps; menu: MenuAt | null; setMenu: (m: MenuAt | null) => void }) {
  const [cls, line] = tileLine(a, p);
  const [said, say] = useState('');
  const entry = p.catalog?.apps.find((c) => c.id === a.id);
  const pend = p.pending[a.id];
  const menuable = a.state !== 'missing' && a.state !== 'elsewhere' && (!p.companion || document.documentElement.classList.contains('can-change'));
  const close = (refocus?: boolean) => {
    const from = menu?.from as HTMLElement | null;
    setMenu(null);
    if (refocus && from?.isConnected) from.focus();
  };
  // Its menu, as Home's rows had it (the owner, Dec 4: the list of every app is gone): a right-click opens it at the
  // pointer; Shift+F10 or the menu key, under its name, as the ⋯ does.
  const openAt = (e: MouseEvent) => {
    if (!menuable || (e.target as Element).closest('.rowmenu')) return;
    e.preventDefault();
    setMenu({ id: a.id, x: e.clientX, y: e.clientY, from: e.currentTarget as Element });
  };
  const openByKey = (e: KeyboardEvent) => {
    if (!menuable || !(e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) || (e.target as Element).closest('.rowmenu')) return;
    e.preventDefault();
    const r = (e.currentTarget as Element).querySelector('.catname')!.getBoundingClientRect();
    setMenu({ id: a.id, x: r.left, y: r.bottom + 4, up: r.top - 4, from: document.activeElement });
  };
  return (
    <li class={'cattile' + (menu?.id === a.id ? ' menued' : '')} data-app={a.id} onContextMenu={openAt} onKeyDown={openByKey}
      onClick={a.state !== 'missing' ? (e) => { if (!(e.target as Element).closest('button, .rowmenu')) p.on.page(a); } : undefined}>
      <span class={'dot ' + cls} role="img" aria-label={line} />
      {menuable && <button type="button" class="iconbtn catmore" aria-label={`${a.name}: more`} aria-haspopup="menu"
        onClick={(e) => { const r = (e.currentTarget as HTMLElement).getBoundingClientRect(); setMenu({ id: a.id, x: r.right - 200, y: r.bottom + 4, up: r.top - 4, from: e.currentTarget }); }}>
        <Icon name="more" /></button>}
      <AppMark id={a.id} name={a.name} icon={p.icons?.[a.id] || ''} />
      <strong class="catname">{a.name}</strong>
      <span class={'catline' + (cls === 'bad' ? ' bad' : '')} title={line === 'Not answering' ? whyOf(a) : line}>{said || line}</span>
      <span class="catbtn"><Actions a={a} entry={entry} busy={p.busy || (!!pend && !pend.failed)} os={p.os} on={p.on} marks /></span>
      {menu?.id === a.id && <RowMenu a={a} x={menu.x} y={menu.y} up={menu.up} native={entry?.kind === 'native'} busy={p.busy} companion={p.companion} on={p.on.menu} close={close} said={say} />}
    </li>
  );
}

function Shelf({ app, icon, install, change }: { app: api.App; icon: string; install: (id: string) => void; change: boolean }) {
  // The whole tile opens the app's page (in its install sheet) on the computer, as an installed app's tile opens its own.
  return (
    <li class={'cattile toadd' + (change ? ' opens' : '')} data-app={app.id} onClick={change ? (e) => { if (!(e.target as Element).closest('button')) install(app.id); } : undefined}>
      <AppMark id={app.id} name={app.name} icon={icon} />
      <strong class="catname">{app.name}</strong>
      <span class="catline" title={app.description}>{app.description}</span>
      {change && <span class="catbtn"><button type="button" class="small" onClick={() => install(app.id)}><Icon name="update" />Install</button></span>}
    </li>
  );
}

/** A set (Music, Household): its first app's logo, its name and what it's for, and Install for all of its apps; none once
 * every one of them is here. */
function SetTile({ set, catalog, icons, install, change, whole }: { set: api.Preset; catalog: api.Catalog | null; icons?: Record<string, string>; install: (id: string) => void; change: boolean; whole: boolean }) {
  const first = catalog?.apps.find((a) => a.id === set.apps[0]);
  return (
    <li class={'cattile toadd set' + (change ? ' opens' : '')} data-set={set.id} onClick={change ? (e) => { if (!(e.target as Element).closest('button')) install(set.id); } : undefined}>
      <AppMark id={first?.id} name={set.name} icon={(first && icons?.[first.id]) || ''} />
      <strong class="catname">{set.name}</strong>
      <span class="catline" title={set.description}>{set.description || `${set.apps.length} apps`}</span>
      {whole ? <span class="catbtn muted">Installed</span> : change && <span class="catbtn"><button type="button" class="small" onClick={() => install(set.id)}><Icon name="update" />Install</button></span>}
    </li>
  );
}

/** What there is to add: tiles, and on a phone rows, as its own app store has them. Over your own apps it shows its first
 *  few (whole lines of three, in tiles), and the rest on a tap: what you have isn't under a page of what you don't. */
function Shelves({ rows, first }: { rows: ComponentChildren[]; first?: number }) {
  const [all, setAll] = useState(false);
  const narrow = useNarrow();
  const n = !first ? 0 : narrow ? first : Math.ceil((first - 1) / 3) * 3;
  const few = n > 0 && !all && rows.length > n + (narrow ? 1 : 0);
  return <>
    <ul class={`cattiles shelves${few ? ' few' : ''}`}>{few ? rows.slice(0, n) : rows}</ul>
    {few && <button type="button" class="linkbtn shelfall" onClick={() => setAll(true)}>Show all</button>}
  </>;
}

export function CategoryPage({ label, apps, add, here, list, install, sets = [], installSet, newStack, addOwn, others = [], watch, addLabel, goes = [], find: typed = '' }: CategoryPageProps) {
  const [menu, setMenu] = useState<MenuAt | null>(null);
  const [find, setFind] = useState(typed);
  const running = apps.filter((a) => a.state === 'running').length;
  const entryOf = (a: api.AppStatus) => list.catalog?.apps.find((x) => x.id === a.id);
  const shown = find ? apps.filter((a) => { const e = entryOf(a); return matches(a, find) || (!!e && wordsOf(e).includes(plainOf(find))); }) : apps;
  const plain = (s: string) => s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
  // By name, what it does, its other names, and what it replaces (photos, Spotify, budget…), as Choose apps' search was.
  const words = (x: api.App) => plain([x.name, x.description, ...(x.aliases || []), ...(x.replaces || [])].join(' '));
  const toAdd = find ? add.filter((x) => words(x).includes(plain(find))) : add;
  // The stacks you made first: they are never behind Show all.
  const setsFound = find ? sets.filter((x) => plain(x.name + ' ' + (x.description || '')).includes(plain(find))) : sets;
  const mine = setsFound.filter((x) => x.own), rest = setsFound.filter((x) => !x.own);
  // Then what there is to install; a stack that is all here comes last.
  const whole = (x: api.Preset) => x.apps.length > 0 && x.apps.every((id) => apps.some((a) => a.id === id));
  const setsShown = [...mine, ...rest.filter((x) => !whole(x)), ...rest.filter(whole)];
  const change = !list.companion || (document.documentElement.classList.contains('can-change') && !document.documentElement.classList.contains('kiosk'));
  const theirs = watch && <Others others={find ? others.filter((o) => plain(`${o.name} ${o.image || ''}`).includes(plain(find))) : others} change={change} watch={watch} />;
  const facts = [`${apps.length} ${here.replace(/^On /, 'on ')}`, apps.length ? `${running} running` : '', add.length ? `${add.length} to add` : ''].filter(Boolean).join(' · ');
  // Nothing on it and nothing to add (Your own apps at first): no count of none, no box to search them.
  const bare = !apps.length && !add.length && !goes.length && !sets.length;
  return (
    <div class="catpage">
      <div class="row header">
        <div><h1>{label}</h1>{!bare && <p class="lead">{facts}</p>}</div>
        {!bare && <label class="catfind"><Icon name="search" /><input type="search" placeholder="Find an app" aria-label="Find an app" value={find} autoFocus={!!typed} onInput={(e) => setFind((e.currentTarget as HTMLInputElement).value)} /></label>}
      </div>
      {!find && goes.length > 0 && <>
        <h2 class="cathead">Goes with your apps <span class="n">{goes.length}</span></h2>
        <Shelves first={3} rows={goes.map((x) => <Shelf key={x.id} app={x} icon={list.icons?.[x.id] || ''} install={install} change={change} />)} />
      </>}
      {(setsShown.length > 0 || (!find && newStack && change)) && installSet && <>
        <h2 class="cathead">Stacks <span class="n">{setsShown.length}</span></h2>
        <Shelves first={find ? 0 : mine.length + 4} rows={[
          !find && newStack && change && <li key="new" class="cattile toadd opens newstack" onClick={(e) => { if (!(e.target as Element).closest('button')) newStack(); }}>
            <span class="appmark ownmark" aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><rect x="3" y="3" width="7" height="7" rx="1.5" /><rect x="14" y="3" width="7" height="7" rx="1.5" /><rect x="3" y="14" width="7" height="7" rx="1.5" /><path d="M17.5 14v7M14 17.5h7" /></svg></span>
            <strong class="catname">New stack</strong>
            <span class="catline">Apps that work together</span>
            <span class="catbtn"><button type="button" class="small" onClick={() => newStack()}>New</button></span>
          </li>,
          ...setsShown.map((x) => <SetTile key={x.id} set={x} catalog={list.catalog} icons={list.icons} install={installSet} change={change} whole={whole(x)} />),
        ].filter(Boolean)} />
      </>}
      {/* No app of your own yet: the containers first, what the page was opened for. */}
      {!apps.length && theirs}
      {!bare && (!find || shown.length > 0) && <h2 class="cathead">{here} <span class="n">{apps.length}</span></h2>}
      {/* None of your own yet: a row, as the containers over it have; beside your own, a tile as theirs. */}
      {addOwn && change && !apps.length ? <AddOwnRow add={addOwn} /> : shown.length || (addOwn && change) ? <ul class="cattiles">{shown.map((a) => <Tile key={a.id} a={a} p={list} menu={menu} setMenu={setMenu} />)}
        {addOwn && change && <li class="cattile toadd opens addown" onClick={addOwn}>
          <span class="appmark ownmark" aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16zM3.27 6.96 12 12.01l8.73-5.05M12 22.08V12" /></svg></span>
          <strong class="catname">Add your own app</strong>
          <span class="catline">Any container image</span>
          <span class="catbtn"><button type="button" class="small" onClick={(e) => { e.stopPropagation(); addOwn(); }}>Add</button></span>
        </li>}</ul>
        : !find && !others.length && <p class="muted catnone">None yet</p>}
      {apps.length > 0 && theirs}
      {add.length > 0 && <>
        <h2 class="cathead">{addLabel || `Add to ${label}`} <span class="n">{add.length}</span></h2>
        {toAdd.length ? <Shelves rows={toAdd.map((x) => <Shelf key={x.id} app={x} icon={list.icons?.[x.id] || ''} install={install} change={change} />)} />
          : <p class="muted catnone">None by that name</p>}
      </>}
    </div>
  );
}

// Keyed by its name: another page (All apps, then Media) starts afresh; the same page drawn again keeps its focus and Find.
export const mountCategoryPage = (el: Element, props: CategoryPageProps | null) => render(props && <CategoryPage key={props.label} {...props} />, el);
