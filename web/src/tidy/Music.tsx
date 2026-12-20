// Music's page (the owner's pick from Gemini's brief, Dec 20): the swap's five steps in one slim bar until Step 5, its
// chores in one box, every album in a table (cover, album, artist, year, lyrics, size) that sorts, finds and pages, and
// what was done with Undo. Covers are small copies the Mac caches, loaded as rows come into view; none on another computer.
import { useEffect, useRef, useState } from 'preact/hooks';
import { remote } from '../core';
import { ago } from '../format';
import type { TidyActions, TidyJob } from './types';
import { count, factsOf, last, size } from './words';
import { Go, LibIcon, OnHost } from './shared';
import { Fold, FoldRow } from './Fold';
import { Hover } from '../parts/Hover';
import type { Todo } from './todos';
import { DoneWidget } from './widgets';
import { showIn as showInWords } from './Inbox';

const STEPS: [string, string][] = [['scan', 'Scanned'], ['run', 'Built'], ['finalize', 'Swapped'], ['verify', 'Checked'], ['free-space', 'Freed']];
const STAGES = ['new', 'scanned', 'built', 'swapped', 'verified', 'freed'];
const NEXT = ['Scan', 'Build a tidy copy', 'Swap it in', 'Check nothing went missing', 'Free the old library'];

/** The swap's five steps in one line: each done one with a tick (when, on hover), the next named with its button. */
function SwapBar({ l, step, job }: { l: library.TidyLibrary; step?: Todo; job: TidyJob | null }) {
  const at = Math.max(0, STAGES.indexOf(l.stage));
  return (
    <div class="tidyswap" role="group" aria-label="The clean-up, step by step">
      {STEPS.slice(0, at).map(([action, label]) => {
        const r = last(l, action);
        return <span key={label} class="tidyswapstep done" title={r ? ago(r.at) : undefined}><span class="tidyswapnum" aria-hidden="true">✓</span>{label}</span>;
      })}
      <span class="tidyswapstep now"><span class="tidyswapnum" aria-hidden="true">{at + 1}</span><span><strong>{NEXT[at]}</strong><span class="muted"> · Step {at + 1} of 5</span></span></span>
      {step?.go && <span class="tidyswapgo">{step.go.onHost ? <OnHost /> : <Go label={step.go.label} job={job} onClick={step.go.run} />}</span>}
    </div>
  );
}

const PAGE = 100;
type Sort = 'added' | 'title' | 'artist' | 'year' | 'size';

/** An album's cover file: the Mac's own window serves it (app/tidy.go, coverFiles); the preview stands one in. */
const coverURL = (id: string) => {
  const stand = (window as unknown as { __tidyCover?: (k: string, i: string) => string }).__tidyCover;
  return stand ? stand('music', id) : `/covers/music/${id.split('/').map(encodeURIComponent).join('/')}`;
};

function Cover({ it }: { it: library.TidyItem }) {
  const [broken, setBroken] = useState(false);
  if (!it.cover || broken || remote()) return <span class="tidythumb none" aria-hidden="true" />;
  return <img class="tidythumb" src={coverURL(it.id)} alt="" loading="lazy" decoding="async" onError={() => setBroken(true)} />;
}

/** Every album, 50 to a page: click a column to sort by it (again to turn it round), type to find. */
export function AlbumTable({ act }: { act: TidyActions }) {
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<Sort>('added');
  const [desc, setDesc] = useState(false);
  const [page, setPage] = useState(0);
  const [got, setGot] = useState<library.TidyItems | null>(null);
  const [why, setWhy] = useState('');
  const box = useRef<HTMLDivElement>(null);
  // The table takes the window's height left below it (at least 240 pixels, about six albums): the albums scroll inside it, so the page
  // itself fits one screen, as a Finder list does.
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
  useEffect(() => { setPage(0); }, [query, sort, desc]);
  useEffect(() => {
    let on = true;
    const t = window.setTimeout(() => {
      act.items?.('music', query, (desc ? '-' : '') + sort, page * PAGE, PAGE).then((r) => { if (on) { setGot(r); setWhy(''); } }, (e) => { if (on) setWhy(String(e?.message || e)); });
    }, query ? 200 : 0);
    return () => { on = false; window.clearTimeout(t); };
  }, [query, sort, desc, page]);
  if (!act.items) return null;
  const items = got?.items || [], total = got?.total || 0;
  const col = (key: Sort, label: string, cls = '') => (
    <span role="columnheader" class={'tidyth ' + cls + (sort === key ? ' on' : '')} aria-sort={sort === key ? (desc ? 'descending' : 'ascending') : 'none'}>
      <button type="button" onClick={() => { if (sort === key) setDesc(!desc); else { setSort(key); setDesc(false); } }}>{label}{sort === key ? (desc ? ' ▴' : ' ▾') : ''}</button></span>
  );
  return (
    <section class="tidyalbums" aria-label="Albums">
      <div class="tidyalbumsbar">
        <label class="catfind"><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="8" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>
          <input type="search" placeholder="Find an album or artist" aria-label="Find an album or artist" value={query} onInput={(e) => setQuery((e.target as HTMLInputElement).value)} /></label>
      </div>
      {why && <p class="warn" role="alert">Music couldn't be read: {why}</p>}
      <div class="tidytable" role="table" aria-rowcount={total} ref={box}>
        <div class="tidytr tidythead" role="row"><span role="columnheader"><span class="sr">Cover</span></span>{col('title', 'Album')}{col('artist', 'Artist')}{col('year', 'Year', 'r')}<span role="columnheader" class="tidyth r">Lyrics</span>{col('size', 'Size', 'r')}</div>
        {items.map((it) => (
          <div key={it.id} class="tidytr" role="row" title={it.id}>
            <span role="cell" class="tidycovercell"><Cover it={it} /></span>
            <span role="cell" class="t">{it.title}</span>
            <span role="cell" class="muted">{it.artist || it.sub}</span>
            <span role="cell" class="r muted">{it.year || ''}</span>
            <span role="cell" class={'r ' + (it.tracks && !it.lyrics ? 'warn' : 'muted')}>{it.tracks ? `${it.lyrics || 0}/${it.tracks}` : '—'}</span>
            <span role="cell" class="r muted">{it.size ? size(it.size) : ''}</span>
          </div>
        ))}
        {got && !items.length && <div role="row" class="tidyempty"><span role="cell" class="muted">{query ? `No album matches “${query}”.` : 'No albums here yet.'}</span></div>}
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

export function MusicPage({ l, d, job, act, rows }: { l: library.TidyLibrary; d: library.TidyUp; job: TidyJob | null; act: TidyActions; rows: Todo[] }) {
  const step = rows.find((t) => t.step);
  const chores = rows.filter((t) => !t.step);
  const main = chores.find((t) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost);
  return (
    <div class="tidymusic">
      {/* The swap's five steps stay in sight until the old library is freed (Step 5). */}
      {l.stage !== 'freed' && <SwapBar l={l} step={step} job={job} />}
      {/* Its chores and what was done, each folded to one line until opened: the albums start high. */}
      <div class="tidyfolds">
        {!!chores.length && (
          <Fold id="tidyTodo" kind="tidyneeds tidytodo" head="To do" sub={count(chores.length, 'thing')}>
            {chores.map((t, i) => <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
              sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.sub}</span> : undefined}
              end={t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} primary={t === main} job={job} onClick={t.go.run} />)} />)}
          </Fold>
        )}
        <DoneWidget d={d} job={job} act={act} kind="music" boxed max={3} />
      </div>
      <AlbumTable act={act} />
    </div>
  );
}

/** A library's More menu, in the window's toolbar: Show in Finder, Scan again, and Hide (never while work is under way). */
export function MoreMenu({ l, job, act }: { l: library.TidyLibrary; job: TidyJob | null; act: TidyActions }) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    const close = (e: Event) => { if (!(e.target as Element).closest?.('.tidymore')) setOpen(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('mousedown', close);
    document.addEventListener('keydown', esc);
    return () => { document.removeEventListener('mousedown', close); document.removeEventListener('keydown', esc); };
  }, [open]);
  const running = !!job && !job.ended;
  const item = (label: string, run: () => void, off = false) => (
    <li role="none"><button type="button" role="menuitem" disabled={off} onClick={() => { setOpen(false); run(); }}>{label}</button></li>
  );
  return (
    <span class="tidymore">
      <button type="button" class="btn" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>More ▾</button>
      {open && (
        <ul class="menu tidymoremenu" role="menu" aria-label={`More for this library`}>
          {act.reveal && item(showInWords, () => act.reveal!(l.folder))}
          {item('Scan again', () => act.run(l.kind, 'scan'), running)}
          {!l.inUse && item('Hide', () => act.hide(l.kind, true))}
        </ul>
      )}
    </span>
  );
}

/** Music's first line: what it holds, its size, and where it is (no figures of space won back: the owner, Dec 20). */
export const musicLead = (l: library.TidyLibrary) => [factsOf(l).replace(/\u00a0/g, ' '), l.folder].filter(Boolean).join(' · ');
