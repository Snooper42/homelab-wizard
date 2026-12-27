// Audiobooks and Comics in Music's shape (the owner's pick, Dec 20): To do and Recently done folded to a line each (the
// podcasts have a page of their own), then every audiobook or comics series in a table (cover, title, author or issues, size). Every workflow
// stays where it was, in To do: Merge (and what it wins back), the match through Audiobookshelf, Comic Vine's key, Check,
// File… (only on the Mac elsewhere); each Undo is in Recently done. Scan again or Check again is in More.
import type { TidyActions, TidyJob } from './types';
import { count, last, size } from './words';
import { TodoFold } from './TodoFold';
import type { Todo } from './todos';
import { DoneWidget } from './widgets';
import { ItemTable } from './Table';
import { Gaps } from './Gaps';

export function ShelfPage({ l, d, job, act, rows }: { l: library.TidyLibrary; d: library.TidyUp; job: TidyJob | null; act: TidyActions; rows: Todo[] }) {
  const main = rows.find((t) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost);
  const ab = l.kind === 'audiobooks';
  const scan = last(l, 'scan');
  return (
    <div class="tidymusic tidyshelf">
      <div class="tidyfolds">
        <TodoFold rows={rows} job={job} main={main} />
        <DoneWidget d={d} job={job} act={act} kind={l.kind} max={6} />
        {ab && act.gaps && <Gaps gaps={act.gaps} open={act.carryOn?.open} />}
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
