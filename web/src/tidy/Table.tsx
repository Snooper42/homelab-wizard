// A library's items as Finder lists files (Music's albums, Movies' films, TV's shows): a column's heading sorts by it (again
// turns it round), typing finds, 100 to a page, and a genre narrows it once its genres are counted; the table takes the window's height left
// below it, so the page itself fits one screen. Covers are small copies the Mac caches, loaded as rows come into view
// (asked for a few dozen at a time from a phone or another computer). A row opens the item's own page.
import type { ComponentChildren, RefObject } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { remote } from '../core';
import { looks } from './shared';
import { lastSeen, seen } from '../parts/lastSeen';
import type { TidyActions } from './types';

const PAGE = 100;

/** A cover file: the Mac's own window serves it (app/tidy.go, coverFiles); the preview stands one in. */
const coverURL = (kind: string, id: string) => {
  const stand = (window as unknown as { __tidyCover?: (k: string, i: string) => string }).__tidyCover;
  return stand ? stand(kind, id) : `/covers/${kind}/${id.split('/').map(encodeURIComponent).join('/')}`;
};

// Covers a phone asked for: the rows in view within a moment of each other go in one call, and what came is kept (the
// last four hundred, four pages: memory stays flat however long it's browsed), so scrolling back asks for nothing.
const kept = new Map<string, string>();
let asked: { kind: string; id: string; act: TidyActions; got: (u: string) => void }[] = [];
let soon: number | undefined;
function askCover(act: TidyActions, kind: string, id: string, got: (u: string) => void) {
  asked.push({ kind, id, act, got });
  soon ??= window.setTimeout(() => {
    const all = asked;
    asked = []; soon = undefined;
    for (const k of new Set(all.map((a) => a.kind))) {
      const mine = all.filter((a) => a.kind === k);
      for (let i = 0; i < mine.length; i += 40) {
        const some = mine.slice(i, i + 40);
        // An older computer has no covers to give: the rows keep their blank squares.
        some[0].act.covers?.(k, some.map((a) => a.id)).then((r) => {
          for (const a of some) {
            kept.set(k + '/' + a.id, r?.[a.id] || '');
            a.got(r?.[a.id] || '');
          }
          for (const key of kept.keys()) { if (kept.size <= 400) break; kept.delete(key); }
        }, () => {});
      }
    }
  }, 60);
}

/** Where a cover isn't: what kind of thing it is, in a quiet square, not a blank one. */
function NoCover({ kind, at }: { kind: string; at?: RefObject<HTMLSpanElement> }) {
  return <span ref={at} class="tidythumb none" aria-hidden="true">{looks[kind] && <svg viewBox="0 0 24 24"><path d={looks[kind].icon} /></svg>}</span>;
}

function FarCover({ kind, it, act }: { kind: string; it: library.TidyItem; act: TidyActions }) {
  const [src, setSrc] = useState(kept.get(kind + '/' + it.id) || '');
  const at = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (kept.has(kind + '/' + it.id) || !at.current) return;
    let on = true;
    // The page scrolls in main: a margin around the window alone adds nothing there, and each cover came late.
    const seen = new IntersectionObserver((es) => {
      if (!es.some((e) => e.isIntersecting)) return;
      seen.disconnect();
      askCover(act, kind, it.id, (u) => { if (on) setSrc(u); });
    }, { root: at.current.closest('main'), rootMargin: '200px' });
    seen.observe(at.current);
    return () => { on = false; seen.disconnect(); };
  }, [kind, it.id]);
  return src ? <img class="tidythumb" src={src} alt="" /> : <NoCover kind={kind} at={at} />;
}

export function Cover({ kind, it, act }: { kind: string; it: library.TidyItem; act: TidyActions }) {
  const [broken, setBroken] = useState(false);
  if (it.cover && remote()) return <FarCover kind={kind} it={it} act={act} />;
  if (!it.cover || broken) return <NoCover kind={kind} />;
  return <img class="tidythumb" src={coverURL(kind, it.id)} alt="" loading="lazy" decoding="async" onError={() => setBroken(true)} />;
}

/** The words a library's table opens on next (Show all, under the front page's search), then everything again. */
let finding: { kind: string; query: string } | null = null;
export const findIn = (kind: string, query: string) => { finding = { kind, query }; };

/** What a library narrows to beside its genres (Items' filters), in the menu's words. */
const SHOWS: Record<string, string> = { nolyrics: 'Missing lyrics', nocover: 'No cover', unwatched: 'Not watched', unreadable: "Won't open" };
export const showWord = (only: string) => SHOWS[only] || only.replace(/^quality:/, '');

export interface Column {
  /** What it sorts by (Items' sortBy); none for a column that doesn't sort. */
  sort?: string;
  label: string;
  /** A figure: right-aligned, as a number column is. */
  r?: boolean;
  cell: (it: library.TidyItem) => ComponentChildren;
  /** Its own class on each cell (amber, muted). */
  cls?: (it: library.TidyItem) => string;
}

export function ItemTable({ act, kind, cols, find, empty, one, label, cls, lead, word = showWord }: { act: TidyActions; kind: string; cols: Column[];
  /** What stands in the cover's place (Games: the console's icon); a cover, without it. */
  lead?: (it: library.TidyItem) => ComponentChildren;
  /** A Show menu's line in words (Games: the console's name). */
  word?: (only: string) => string;
  /** One of what it lists, for "No album matches…": album, film, show. */
  one: string;
  /** The search box's words: "Find an album or artist". */
  find: string;
  /** With nothing in it: "No albums here yet." */
  empty: string;
  label: string; cls: string }) {
  const [query, setQuery] = useState(() => { const f = finding; finding = null; return f?.kind === kind ? f.query : ''; });
  const [sort, setSort] = useState('added');
  const [desc, setDesc] = useState(false);
  const [page, setPage] = useState(0);
  const [genre, setGenre] = useState('');
  const [show, setShow] = useState('');
  // Not watched is asked to see what could go: the biggest first.
  const pickShow = (what: string) => { setShow(what); if (what === 'unwatched') { setSort('size'); setDesc(true); } };
  const only = [genre, show].filter(Boolean).join('|');
  const [got, setGot] = useState(() => (query ? null : lastSeen<library.TidyItems | null>(`items ${kind}`, null)));
  const [why, setWhy] = useState('');
  const [tries, setTries] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const fit = () => {
      const el = box.current, main = el?.closest('main');
      if (!el || !main) return;
      const top = el.getBoundingClientRect().top - main.getBoundingClientRect().top + main.scrollTop;
      let h = Math.max(240, main.clientHeight - top - 24);
      el.style.maxHeight = `${h}px`;
      // Whatever still spills (the page's own padding below) comes off the table too, down to its least.
      const over = main.scrollHeight - main.clientHeight;
      if (over > 0) { h = Math.max(240, h - over); el.style.maxHeight = `${h}px`; }
    };
    fit();
    window.addEventListener('resize', fit);
    return () => window.removeEventListener('resize', fit);
  });
  useEffect(() => { setPage(0); }, [query, sort, desc, only]);
  useEffect(() => {
    let on = true;
    const t = window.setTimeout(() => {
      act.items?.(kind, query, (desc ? '-' : '') + sort, page * PAGE, PAGE, only).then((r) => { if (!query && !only && !page && !desc && sort === 'added') seen(`items ${kind}`, r); if (on) { setGot(r); setWhy(''); } }, (e) => { if (on) setWhy(String(e?.message || e)); });
    }, query ? 200 : 0);
    return () => { on = false; window.clearTimeout(t); };
  }, [kind, query, sort, desc, page, only, tries]);
  if (!act.items) return null;
  const items = got?.items || [], total = got?.total || 0;
  // On a phone, who made it sits under the name (51-library.css reads data-by) and only the last figure keeps its column.
  const by = cols.find((c) => c.sort === 'artist');
  const lone = (c: Column, i: number) => (by && i && (c !== cols[cols.length - 1] || c === by) ? ' wide' : '');
  const head = (c: Column, i: number) => {
    if (!c.sort) return <span key={i} role="columnheader" class={'tidyth' + lone(c, i) + (c.r ? ' r' : '')}>{c.label}</span>;
    const on = sort === c.sort;
    return (
      <span key={i} role="columnheader" class={'tidyth' + lone(c, i) + (c.r ? ' r' : '') + (on ? ' on' : '')} aria-sort={on ? (desc ? 'descending' : 'ascending') : 'none'}>
        <button type="button" onClick={() => { if (on) setDesc(!desc); else { setSort(c.sort!); setDesc(false); } }}>{c.label}{on ? (desc ? ' ▴' : ' ▾') : ''}</button>
      </span>
    );
  };
  return (
    <section class={'tidyalbums ' + cls} aria-label={label}>
      <div class="tidyalbumsbar">
        {/* Its menus' place, kept until they're read: on a phone they have a line of their own. */}
        {!got && !why && <select class="tidyshow" style={{ visibility: 'hidden' }} aria-hidden="true" tabIndex={-1} disabled />}
        {!!got?.genres?.some((g) => g.name) && (
          <select class="tidygenre" aria-label="Genre" value={genre} onChange={(e) => setGenre(e.currentTarget.value)}>
            <option value="">All genres</option>
            {got.genres.map((g) => <option key={g.name} value={`genre:${g.name}`}>{g.name || 'No genre'} ({g.count.toLocaleString()})</option>)}
          </select>
        )}
        {/* What's picked stays in the menu once nothing is left of it (the last cover found), so it can be put back. */}
        {(!!got?.filters?.length || !!show) && (
          <select class="tidyshow" aria-label="Show" value={show} onChange={(e) => pickShow(e.currentTarget.value)}>
            <option value="">All {label.toLowerCase()}</option>
            {got?.filters?.map((f) => <option key={f.only} value={f.only}>{word(f.only)} ({f.count.toLocaleString()})</option>)}
            {!!show && !got?.filters?.some((f) => f.only === show) && <option value={show}>{word(show)}</option>}
          </select>
        )}
        <label class="catfind"><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="8" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>
          <input type="search" placeholder={find} aria-label={find} value={query} onInput={(e) => setQuery((e.target as HTMLInputElement).value)} /></label>
      </div>
      {why && <p class="warn" role="alert">This library couldn't be read: {why} <button type="button" class="small" onClick={() => setTries(tries + 1)}>Try again</button></p>}
      <div class="tidytable" role="table" aria-label={label} aria-rowcount={total} ref={box}>
        <div class="tidytr tidythead" role="row"><span role="columnheader"><span class="sr">Cover</span></span>{cols.map(head)}</div>
        {items.map((it) => (
          <div key={it.id} class={'tidytr' + (act.openItem ? ' opens' : '')} role="row" title={it.id} onClick={act.openItem && (() => act.openItem!(kind, it))}>
            <span role="cell" class="tidycovercell">{lead ? lead(it) : <Cover kind={kind} it={it} act={act} />}</span>
            {cols.map((c, i) => <span key={i} role="cell" class={(i === 0 ? 't' : (c.r ? 'r ' : '') + (c.cls?.(it) || 'muted')) + lone(c, i)} data-by={(!i && by && String(by.cell(it) || '')) || undefined}>{i === 0 && act.openItem ? <button type="button" class="tidyopen" onClick={(e) => { e.stopPropagation(); act.openItem!(kind, it); }}>{c.cell(it)}</button> : c.cell(it)}</span>)}
          </div>
        ))}
        {/* The first read of a big library on a USB drive takes a while: say so, rather than an empty table. */}
        {!got && !why && <div role="row" class="tidyempty tidyreading"><span role="cell" class="muted">Reading your {label.toLowerCase()}…</span></div>}
        {got && !items.length && <div role="row" class="tidyempty"><span role="cell" class="muted">{query ? `No ${one} matches “${query}”.` : show ? `No ${one} like that here.` : genre ? `No ${one} in this genre.` : empty}</span></div>}
      </div>
      {total > PAGE && (
        <div class="tidypager">
          <span class="muted">{page * PAGE + 1}–{Math.min(total, (page + 1) * PAGE)} of {total.toLocaleString()}</span>
          <span><button type="button" class="small" disabled={!page} onClick={() => setPage(page - 1)}>Previous</button><button type="button" class="small" disabled={(page + 1) * PAGE >= total} onClick={() => setPage(page + 1)}>Next</button></span>
        </div>
      )}
    </section>
  );
}
