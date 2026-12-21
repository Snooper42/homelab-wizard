// A library's items as Finder lists files (Music's albums, Movies' films, TV's shows): a column's heading sorts by it (again
// turns it round), typing finds, 100 to a page, and an optional row of filters; the table takes the window's height left
// below it, so the page itself fits one screen. Covers are small copies the Mac caches, loaded as rows come into view;
// none on another computer.
import type { ComponentChildren } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { remote } from '../core';
import { Segmented } from '../parts/Segmented';
import type { TidyActions } from './types';

const PAGE = 100;

/** A cover file: the Mac's own window serves it (app/tidy.go, coverFiles); the preview stands one in. */
const coverURL = (kind: string, id: string) => {
  const stand = (window as unknown as { __tidyCover?: (k: string, i: string) => string }).__tidyCover;
  return stand ? stand(kind, id) : `/covers/${kind}/${id.split('/').map(encodeURIComponent).join('/')}`;
};

function Cover({ kind, it }: { kind: string; it: library.TidyItem }) {
  const [broken, setBroken] = useState(false);
  if (!it.cover || broken || remote()) return <span class="tidythumb none" aria-hidden="true" />;
  return <img class="tidythumb" src={coverURL(kind, it.id)} alt="" loading="lazy" decoding="async" onError={() => setBroken(true)} />;
}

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

export function ItemTable({ act, kind, cols, find, empty, one, filters, label, cls, lead }: { act: TidyActions; kind: string; cols: Column[];
  /** What stands in the cover's place (Games: the console's icon); a cover, without it. */
  lead?: (it: library.TidyItem) => ComponentChildren;
  /** One of what it lists, for "No album matches…": album, film, show. */
  one: string;
  /** The search box's words: "Find an album or artist". */
  find: string;
  /** With nothing in it: "No albums here yet." */
  empty: string;
  /** The filters across its top (All, Could shrink…): each one's words and Items' only; each says how many it holds. */
  filters?: [string, string][];
  label: string; cls: string }) {
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState('added');
  const [desc, setDesc] = useState(false);
  const [page, setPage] = useState(0);
  const [only, setOnly] = useState('');
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [got, setGot] = useState<library.TidyItems | null>(null);
  const [why, setWhy] = useState('');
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
  // How many each filter holds, once: a page of one of each.
  useEffect(() => {
    if (!filters || !act.items) return;
    let on = true;
    Promise.all(filters.map(([, o]) => act.items!(kind, '', '', 0, 1, o).then((r) => [o, r.total] as [string, number], () => [o, 0] as [string, number])))
      .then((all) => { if (on) setCounts(Object.fromEntries(all)); });
    return () => { on = false; };
  }, [kind]);
  useEffect(() => { setPage(0); }, [query, sort, desc, only]);
  useEffect(() => {
    let on = true;
    const t = window.setTimeout(() => {
      act.items?.(kind, query, (desc ? '-' : '') + sort, page * PAGE, PAGE, only).then((r) => { if (on) { setGot(r); setWhy(''); } }, (e) => { if (on) setWhy(String(e?.message || e)); });
    }, query ? 200 : 0);
    return () => { on = false; window.clearTimeout(t); };
  }, [kind, query, sort, desc, page, only]);
  if (!act.items) return null;
  const items = got?.items || [], total = got?.total || 0;
  const head = (c: Column, i: number) => {
    if (!c.sort) return <span key={i} role="columnheader" class={'tidyth' + (c.r ? ' r' : '')}>{c.label}</span>;
    const on = sort === c.sort;
    return (
      <span key={i} role="columnheader" class={'tidyth' + (c.r ? ' r' : '') + (on ? ' on' : '')} aria-sort={on ? (desc ? 'descending' : 'ascending') : 'none'}>
        <button type="button" onClick={() => { if (on) setDesc(!desc); else { setSort(c.sort!); setDesc(false); } }}>{c.label}{on ? (desc ? ' ▴' : ' ▾') : ''}</button>
      </span>
    );
  };
  return (
    <section class={'tidyalbums ' + cls} aria-label={label}>
      <div class="tidyalbumsbar">
        {filters && <Segmented label={`Which ${label.toLowerCase()}`} value={only} pick={setOnly}
          options={filters.map(([words, o]) => [o, counts[o] !== undefined ? `${words} ${counts[o].toLocaleString()}` : words])} />}
        <label class="catfind"><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="8" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>
          <input type="search" placeholder={find} aria-label={find} value={query} onInput={(e) => setQuery((e.target as HTMLInputElement).value)} /></label>
      </div>
      {why && <p class="warn" role="alert">This library couldn't be read: {why}</p>}
      <div class="tidytable" role="table" aria-label={label} aria-rowcount={total} ref={box}>
        <div class="tidytr tidythead" role="row"><span role="columnheader"><span class="sr">Cover</span></span>{cols.map(head)}</div>
        {items.map((it) => (
          <div key={it.id} class="tidytr" role="row" title={it.id}>
            <span role="cell" class="tidycovercell">{lead ? lead(it) : <Cover kind={kind} it={it} />}</span>
            {cols.map((c, i) => <span key={i} role="cell" class={(i === 0 ? 't' : (c.r ? 'r ' : '') + (c.cls?.(it) || 'muted'))}>{c.cell(it)}</span>)}
          </div>
        ))}
        {/* The first read of a big library on a USB drive takes a while: say so, rather than an empty table. */}
        {!got && !why && <div role="row" class="tidyempty tidyreading"><span role="cell" class="muted">Reading your {label.toLowerCase()}…</span></div>}
        {got && !items.length && <div role="row" class="tidyempty"><span role="cell" class="muted">{query ? `No ${one} matches “${query}”.` : empty}</span></div>}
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
