// The sidebar as this computer keeps it (the owner, Dec 22): each screen's rows in their own order, the ones hidden, and
// the side of the window it sits on. Kept here (localStorage), never .env, as its width is. A menu asks arrange() for its
// rows as it draws and useSideKept() to draw again when they change; SideEdit.tsx is where they are changed. The web
// page on an iPad or in a browser keeps its own, for that device.
import { useEffect, useState } from 'preact/hooks';
import { asApp, narrowScreen } from '../core';

export type SideSection = 'home' | 'library' | 'finances' | 'settings';

/** A row as the editor lists it. */
export interface SideRow {
  key: string;
  label: string;
  icon: string;
  /** Always shown: a screen's first page. */
  keep?: boolean;
}

export interface SideGroup { head: string; rows: SideRow[] }

interface Kept { order: string[]; hidden: string[] }

const storeKey = 'homelab.sidebar';
const strings = (x: unknown) => (Array.isArray(x) ? x.filter((s): s is string => typeof s === 'string') : []);

let right = false;
let kept: Partial<Record<SideSection, Kept>> = {};
try {
  const saved = JSON.parse(localStorage.getItem(storeKey) || 'null');
  right = saved?.right === true;
  for (const s of ['home', 'library', 'finances', 'settings'] as SideSection[]) {
    const k = saved?.sections?.[s];
    if (k && typeof k === 'object') kept[s] = { order: strings(k.order), hidden: strings(k.hidden) };
  }
} catch { /* the usual sidebar */ }

const watching = new Set<() => void>();
/** Draws again whoever shows the sidebar's rows. */
export function sideChanged() { for (const f of [...watching]) f(); }
function keep() {
  try {
    if (right || Object.keys(kept).length) localStorage.setItem(storeKey, JSON.stringify({ right, sections: kept }));
    else localStorage.removeItem(storeKey);
  } catch { /* this visit only */ }
  sideChanged();
}

/** Draws the component again when the sidebar's rows, side or screen change. */
export function useSideKept() {
  const [, again] = useState(0);
  useEffect(() => {
    const f = () => again((n) => n + 1);
    watching.add(f);
    return () => { watching.delete(f); };
  }, []);
}

/** items in the order kept. One it doesn't name (new since) goes after the row it usually follows. */
export function ordered<T>(items: T[], key: (it: T) => string, order: string[]): T[] {
  const named = (it: T) => order.includes(key(it));
  const out = items.filter(named).sort((a, b) => order.indexOf(key(a)) - order.indexOf(key(b)));
  items.forEach((it, i) => { if (!named(it)) out.splice(i ? out.indexOf(items[i - 1]) + 1 : 0, 0, it); });
  return out;
}

// What each screen's menu last drew, every row of it, for the editor.
const drawn: Record<SideSection, Map<string, SideGroup>> = { home: new Map(), library: new Map(), finances: new Map(), settings: new Map() };

/** A menu's rows as this computer keeps them: its order, without the hidden ones (all: with them, as a search shows). */
export function arrange<T>(section: SideSection, head: string, items: T[], row: (it: T) => SideRow, all = false): T[] {
  const rows = items.map(row), was = drawn[section].get(head);
  if (JSON.stringify(was?.rows) !== JSON.stringify(rows)) {
    drawn[section].set(head, { head, rows });
    if (editing) queueMicrotask(sideChanged);
  }
  const k = kept[section];
  if (!k) return items;
  const keyOf = (it: T) => row(it).key;
  return ordered(items, keyOf, k.order).filter((it) => all || row(it).keep || !k.hidden.includes(keyOf(it)));
}

/** A screen's rows for the editor, the hidden ones in their places; not a lone row that always shows (Settings' Apps). */
export const sideGroups = (section: SideSection): SideGroup[] =>
  [...drawn[section].values()].filter((g) => g.rows.length > 1 || (g.rows[0] && !g.rows[0].keep)).map((g) => ({ head: g.head, rows: ordered(g.rows, (r) => r.key, kept[section]?.order || []) }));

export const isHidden = (section: SideSection, key: string) => !!kept[section]?.hidden.includes(key);
export const isArranged = (section: SideSection) => !!kept[section];

/** Puts a row at a place in its group. */
export function moveRow(section: SideSection, head: string, key: string, to: number) {
  const order = sideGroups(section).flatMap((g) => {
    const keys = g.rows.map((r) => r.key);
    if (g.head !== head) return keys;
    const rest = keys.filter((k) => k !== key);
    rest.splice(Math.max(0, Math.min(rest.length, to)), 0, key);
    return rest;
  });
  kept[section] = { order, hidden: kept[section]?.hidden || [] };
  keep();
}

export function hideRow(section: SideSection, key: string, off: boolean) {
  const k = kept[section] || { order: [], hidden: [] };
  const next = { order: k.order, hidden: off ? [...k.hidden, key] : k.hidden.filter((x) => x !== key) };
  if (next.order.length || next.hidden.length) kept[section] = next; else delete kept[section];
  keep();
}

/** A screen's rows as they come; the other screens' and the side stay. */
export function resetRows(section: SideSection) { delete kept[section]; keep(); }

export const onRight = () => right;
/** Marks the page with the side kept (html.side-right). */
export function applySide() { document.documentElement.classList.toggle('side-right', right && asApp()); }
narrowScreen.addEventListener('change', applySide); // a phone's width has its bar at the bottom
export function setRight(on: boolean) { right = on; applySide(); keep(); }

let editing = false;
export const editingSide = () => editing;
export function editSide(on: boolean) {
  editing = on && asApp();
  document.documentElement.classList.toggle('side-editing', editing);
  sideChanged();
}
