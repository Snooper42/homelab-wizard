// Audiobooks and Comics in Music's shape (the owner's pick, Dec 20): To do, Podcasts (Audiobooks) and Recently done folded
// to a line each, then every audiobook or comics series in a table (cover, title, author or issues, size). Every workflow
// stays where it was, in To do: Merge (and what it wins back), the match through Audiobookshelf, Comic Vine's key, Check,
// File… (only on the Mac elsewhere); each Undo is in Recently done. Scan again or Check again is in More.
import { ago } from '../format';
import { Hover } from '../parts/Hover';
import type { TidyActions, TidyJob } from './types';
import { count, last, n, size } from './words';
import { Go, LibIcon, OnHost } from './shared';
import { Fold, FoldRow } from './Fold';
import type { Todo } from './todos';
import { DoneWidget } from './widgets';
import { ItemTable } from './Table';

/** A library's to-dos, folded to one line: each with its ⓘ, what it wins back, and its button (the first plain one main). */
export function TodoFold({ rows, job, main }: { rows: Todo[]; job: TidyJob | null; main?: Todo }) {
  if (!rows.length) return null;
  return (
    <Fold id="tidyTodo" kind="tidyneeds tidytodo" head="To do" sub={count(rows.length, 'thing')}>
      {rows.map((t, i) => <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
        sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.sub}</span> : undefined}
        end={<>{!!t.gain && <span class="tidygain">{size(t.gain)}</span>}{t.also && <button type="button" class="small" onClick={t.also.run}>{t.also.label}</button>}{t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} primary={t === main} job={job} onClick={t.go.run} />)}</>} />)}
    </Fold>
  );
}

/** Audiobookshelf's podcasts, as Library's last look (every half hour) left them, folded: how many, and in its line in
 * amber when one can't keep up or Audiobookshelf isn't answering; opened, each that can't, with why. None before the
 * first look, or with no podcasts. */
export function PodcastsFold({ d }: { d: library.TidyUp }) {
  const p = d.podcasts;
  if (!p) return null;
  const r = p.result || {};
  const many = n(r.podcasts);
  if (p.ok && !many) return null;
  const behind = (r.behind || []) as { title: string; why: string }[];
  const how = 'Every half hour Library asks Audiobookshelf for any new episode it missed, and turns auto-download back on where a failing feed turned it off.';
  const sub = !p.ok ? <span class="warn">Not answering</span>
    : <>{count(many, 'podcast')} · {behind.length ? <span class="warn">{behind.length} behind</span> : 'all keeping up'}</>;
  return (
    <Fold id="tidyPodcasts" kind="tidypodcasts" head="Podcasts" sub={sub}>
      {!p.ok ? <FoldRow lead={<LibIcon kind="podcasts" />} name="Audiobookshelf isn't answering" sub={<span class="warn">Looked {ago(p.at)}</span>} />
        : behind.length ? behind.map((b) => <FoldRow key={b.title} lead={<LibIcon kind="podcasts" />} name={b.title} sub={<span class="warn">{b.why}</span>} />)
          : <FoldRow lead={<LibIcon kind="podcasts" />} name={<>{many === 1 ? 'Keeping up' : 'All keeping up'}<Hover label="" cls="helptip tidyhint" lazy tip={how} /></>} end={<span class="muted">Looked {ago(p.at)}</span>} />}
    </Fold>
  );
}

export function ShelfPage({ l, d, job, act, rows }: { l: library.TidyLibrary; d: library.TidyUp; job: TidyJob | null; act: TidyActions; rows: Todo[] }) {
  const main = rows.find((t) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost);
  const ab = l.kind === 'audiobooks';
  const scan = last(l, 'scan');
  return (
    <div class="tidymusic tidyshelf">
      <div class="tidyfolds">
        <TodoFold rows={rows} job={job} main={main} />
        {ab && <PodcastsFold d={d} />}
        <DoneWidget d={d} job={job} act={act} kind={l.kind} boxed max={6} />
      </div>
      {ab ? (
        <ItemTable act={act} kind="audiobooks" one="audiobook" label="Audiobooks" cls="tidyaudiobooktable" find="Find a book or author" empty="No audiobooks here yet."
          cols={[
            { sort: 'title', label: 'Book', cell: (it) => it.title },
            { sort: 'artist', label: 'Author', cell: (it) => it.artist || '' },
            { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
          ]} />
      ) : (
        <ItemTable act={act} kind="comics" one="series" label="Series" cls="tidycomictable" find="Find a series" empty="No comics here yet."
          cols={[
            { sort: 'title', label: 'Series', cell: (it) => it.title },
            { label: 'Issues', r: true, cell: (it) => (it.issues ? count(it.issues, 'issue') : '') },
            { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
          ]} />
      )}
      {/* Comic Vine asks for a link back wherever its data shows. */}
      {!ab && scan && !scan.result?.skipped && (
        <p class="muted tidycredit">Series and issues from <a href="https://comicvine.gamespot.com" onClick={(e) => { e.preventDefault(); act.open('https://comicvine.gamespot.com'); }}>Comic Vine</a></p>
      )}
    </div>
  );
}
