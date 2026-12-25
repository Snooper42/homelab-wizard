// Audiobooks and Comics in Music's shape (the owner's pick, Dec 20): To do and Recently done folded to a line each (the
// podcasts have a page of their own), then every audiobook or comics series in a table (cover, title, author or issues, size). Every workflow
// stays where it was, in To do: Merge (and what it wins back), the match through Audiobookshelf, Comic Vine's key, Check,
// File… (only on the Mac elsewhere); each Undo is in Recently done. Scan again or Check again is in More.
import { Hover } from '../parts/Hover';
import type { TidyActions, TidyJob } from './types';
import { count, last, size } from './words';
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
        end={<>{!!t.gain && <span class="tidygain">{size(t.gain)}</span>}{t.also && <button type="button" class="small" onClick={t.also.run}>{t.also.label}</button>}{t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} free={t.go.free} primary={t === main} job={job} onClick={t.go.run} />)}</>} />)}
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
            // Sorted by publisher on the drive, a series says whose it is: two may share a name.
            { sort: 'title', label: 'Series', cell: (it) => (it.id.includes('/') ? <>{it.title}<span class="muted tidyunder">{it.id.split('/')[0]}</span></> : it.title) },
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
