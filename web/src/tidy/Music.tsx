// Music's page (the owner's pick from Gemini's brief, Dec 20): the swap's five steps in one slim bar until Step 5, its
// chores in one box, every album in a table (cover, album, artist, year, lyrics, size) that sorts, finds and pages, and
// what was done with Undo. Covers are small copies the Mac caches, loaded as rows come into view; none on another computer.
import { useEffect, useState } from 'preact/hooks';
import { ago } from '../format';
import type { TidyActions, TidyJob } from './types';
import { count, last, size } from './words';
import { Go, LibIcon, OnHost } from './shared';
import { Fold, FoldRow } from './Fold';
import { Hover } from '../parts/Hover';
import type { Todo } from './todos';
import { DoneWidget } from './widgets';
import { ItemTable } from './Table';
import { showIn as showInWords } from './Inbox';

const STEPS: [string, string][] = [['scan', 'Scanned'], ['run', 'Built'], ['finalize', 'Swapped'], ['verify', 'Checked'], ['free-space', 'Freed']];
const STAGES = ['new', 'scanned', 'built', 'swapped', 'verified', 'freed'];
const NEXT = ['Scan', 'Build a tidy copy', 'Swap it in', 'Check nothing went missing', 'Free the old library'];

/** The swap's five steps in one line: the next one named with its button, and a bar in five parts, the done ones filled
 * (which, and when, on hover). */
function SwapBar({ l, step, job }: { l: library.TidyLibrary; step?: Todo; job: TidyJob | null }) {
  const at = Math.max(0, STAGES.indexOf(l.stage));
  return (
    <div class="tidyswap tidyswapbar" role="group" aria-label="The clean-up, step by step">
      <span class="tidyswapnow"><strong>{NEXT[at]}</strong><span class="muted">Step {at + 1} of 5</span></span>
      <ol class="tidyswapsteps">
        {STEPS.map(([action, label], i) => {
          const r = i < at ? last(l, action) : undefined;
          const said = i < at ? `${label}${r ? ` ${ago(r.at)}` : ''}` : i === at ? `Next: ${NEXT[i]}` : NEXT[i];
          return <li key={action} class={i < at ? 'done' : i === at ? 'now' : undefined} title={said}><span class="sr">{said}</span></li>;
        })}
      </ol>
      {step?.go && <span class="tidyswapgo">{step.go.onHost ? <OnHost /> : <Go label={step.go.label} job={job} onClick={step.go.run} />}</span>}
    </div>
  );
}

/** Every album: cover, album, artist, year, lyrics (amber with none for any song), size. */
export function AlbumTable({ act }: { act: TidyActions }) {
  return <ItemTable act={act} kind="music" one="album" label="Albums" cls="tidymusictable" find="Find an album or artist" empty="No albums here yet." cols={[
    { sort: 'title', label: 'Album', cell: (it) => it.title },
    { sort: 'artist', label: 'Artist', cell: (it) => it.artist || it.sub },
    { sort: 'year', label: 'Year', r: true, cell: (it) => it.year || '' },
    // How many songs have lyrics, from the lyrics check's record (most are written into the songs): a dash
    // until a check has read the album, amber with none.
    { label: 'Lyrics', r: true, cell: (it) => (it.tracks && it.lyricsKnown ? `${it.lyrics || 0}/${it.tracks}` : '—'), cls: (it) => (it.tracks && it.lyricsKnown && !it.lyrics ? 'warn' : 'muted') },
    { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
  ]} />;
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
              end={<>{t.also && <button type="button" class="small" onClick={t.also.run}>{t.also.label}</button>}{t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} primary={t === main} job={job} onClick={t.go.run} />)}</>} />)}
          </Fold>
        )}
        <DoneWidget d={d} job={job} act={act} kind="music" boxed max={3} />
      </div>
      <AlbumTable act={act} />
    </div>
  );
}

/** A library's More menu, in the window's toolbar: Show in Finder, Scan again, and Hide (never while work is under way).
 * Games: Check again reads them for what there is to file. Podcasts: Check again (Library's look at the feeds,
 * as every half hour) once Audiobookshelf can be asked (check). romm: RomM is there and not connected. */
export function MoreMenu({ l, job, act, check, romm }: { l: Pick<library.TidyLibrary, 'kind' | 'folder' | 'inUse' | 'comicVineKey'>; job: TidyJob | null; act: TidyActions; check?: boolean; romm?: boolean }) {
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
          {l.kind === 'games' && romm && act.connectRomm && item('Connect RomM', act.connectRomm)}
          {l.kind === 'games' ? item('Check again', () => act.run('games', 'scan'), running) : l.kind === 'podcasts' ? (check && item('Check again', () => act.run('podcasts', 'tend'), running)) : l.kind === 'books' ? item('Review again', () => act.run('books', 'review'), running)
            // Comics' check needs Comic Vine's key: until it's added, To do asks for it and there's nothing to check again.
            : l.kind === 'comics' ? (l.comicVineKey && <>{item('Check again', () => act.run('comics', 'scan'), running)}{act.comicKey && item('Change Comic Vine key…', act.comicKey)}</>)
              : item('Scan again', () => act.run(l.kind, 'scan'), running)}
          {!l.inUse && item('Hide', () => act.hide(l.kind, true))}
        </ul>
      )}
    </span>
  );
}
