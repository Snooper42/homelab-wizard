// Books in Music's shape (the owner's pick, Dec 20): the books review as one line across the top that opens into its
// changes (Apply, and Undo once applied, exactly as before: only where they sit moved), then To do and Recently
// done folded to a line each, then every book in a table (cover, title, author, formats, size). The table steps aside
// while the review is open, so the review has the page.
import { useEffect, useState } from 'preact/hooks';
import { ago } from '../format';
import { hostOnlyJob } from '../mirror';
import { Row, Rows } from '../parts/Row';
import { Hover } from '../parts/Hover';
import type { TidyActions, TidyJob } from './types';
import { count, last, size } from './words';
import { Go, LibIcon, OnHost } from './shared';
import { Fold, FoldRow } from './Fold';
import type { Todo } from './todos';
import { DoneWidget } from './widgets';
import { ItemTable } from './Table';
import { SendBook } from './SendBook';

const fieldNames: Record<string, string> = { title: 'Title', series: 'Series', series_index: 'Number', publisher: 'Publisher', tags: 'Genre' };

/** A book in the review: what would change, its cover now and after, and Change or Leave. */
export function BookRow({ b, on, toggle, cover }: { b: library.TidyBook; on: boolean; toggle: () => void; cover: TidyActions['cover'] }) {
  const [art, setArt] = useState<[string, string] | null>(null);
  useEffect(() => { if (b.cover) Promise.all([cover(b.id, 'current'), cover(b.id, 'new')]).then((c) => setArt([c[0], c[1]])).catch(() => {}); }, [b.id]);
  return (
    <Row dot={b.held ? 'warn' : on ? 'ok' : ''} title={b.title}
      sub={b.held ? 'Looks misfiled, so it is left alone' : (b.changes || []).map((c) => `${fieldNames[c.field] || c.field}: ${c.old || '—'} → ${c.new}`).join(' · ') || 'A sharper cover'}
      end={<>
        {art && <span class="tidycovers">{art[0] ? <img src={art[0]} alt="Cover now" /> : <span class="nocover">No cover</span>}<span aria-hidden="true">→</span>{art[1] ? <img src={art[1]} alt="New cover" /> : <span class="nocover">No cover</span>}</span>}
        {!b.held && <label class="switch"><input type="checkbox" checked={on} onChange={toggle} /><span class="sr">Change {b.title}</span><span aria-hidden="true">{on ? 'Change' : 'Leave'}</span></label>}
      </>} />
  );
}

export function BooksPage({ l, d, job, act, rows, look, listing, applied, review, reviewError, reloadReview, skip, toggle }: {
  l: library.TidyLibrary; d: library.TidyUp; job: TidyJob | null; act: TidyActions; rows: Todo[];
  /** "N books could look tidier · Look…" (from Books' to-dos): the review's line until Look… is pressed. */
  look?: Todo;
  /** The review is open (Look… or Review pressed, or applied: its Undo). */
  listing: boolean; applied: boolean;
  review: library.TidyBook[] | null; reviewError?: string; reloadReview?: () => void; skip: Set<number>; toggle: (id: number) => void }) {
  const main = rows.find((t) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost);
  const changing = (review || []).filter((b) => !b.held && !skip.has(b.id));
  const held = (review || []).filter((b) => b.held).length;
  const apply = () => act.ask({
    title: `Apply the changes to ${count(changing.length, 'book')}?`, action: 'Apply',
    lead: `Calibre-Web is paused while Calibre's database is written, and started again after. ${skip.size ? count(skip.size, 'book') + ' you left alone stay as they are. ' : ''}Undo puts back what this changes.`,
    go: () => act.run('books', 'apply', skip.size ? ['--skip', [...skip].join(',')] : [], true),
  });
  const undo = () => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) });
  const open = listing && (!!review || !!reviewError || !!last(l, 'review'));
  const line = (words: preact.ComponentChildren, note: preact.ComponentChildren, end: preact.ComponentChildren) => (
    <div class="tidyswap tidyreviewline" role="group" aria-label="The review">
      <i class="tidyreviewdot" aria-hidden="true" />
      <span class="grow"><strong>{words}</strong>{note && <span class="muted"> · {note}</span>}</span>
      {end}
    </div>
  );
  return (
    <div class="tidymusic tidybooks">
      {!open && look?.go && line(look.title, 'Calibre-Web pauses while they change', look.go.onHost ? <OnHost /> : <Go label={look.go.label} job={job} onClick={look.go.run} />)}
      {open && reviewError && !review && (
        <div id="tidyReviewError">{line("Couldn't read the last review", <span class="warn" role="alert">{reviewError}</span>, <button type="button" class="small" onClick={reloadReview}>Try again</button>)}</div>
      )}
      {open && !review && !reviewError && line('Reading the last review…', '', null)}
      {open && review && (
        <div id="tidyReview" class="tidyreview">
          {applied
            ? line(`Applied ${ago(last(l, 'apply')!.at)}`, 'the books in it were changed', hostOnlyJob('books', 'undo') ? <OnHost what="Undo the last apply" /> : <Go label="Undo the last apply" job={job} onClick={undo} />)
            : line('The review', review.length ? `${changing.length} of ${review.length - held} to change${held ? ` · ${held} left alone, ${held === 1 ? 'it looks' : 'they look'} misfiled` : ''}` : 'every book already looks tidy',
              !!changing.length && (hostOnlyJob('books', 'apply') ? <OnHost /> : <Go primary label={`Apply to ${count(changing.length, 'book')}…`} job={job} onClick={apply} />))}
          {!applied && !!review.length && (
            <section class="setgroup tidychanges">
              <div class="setbox"><Rows kind="tidybooks">{review.map((b) => <BookRow key={b.id} b={b} on={!b.held && !skip.has(b.id)} toggle={() => toggle(b.id)} cover={act.cover} />)}</Rows></div>
            </section>
          )}
        </div>
      )}
      {!open && act.sendBook && <SendBook send={act.sendBook} />}
      <div class="tidyfolds">
        {!!rows.length && (
          <Fold id="tidyTodo" kind="tidyneeds tidytodo" head="To do" sub={count(rows.length, 'thing')}>
            {rows.map((t, i) => <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
              sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.sub}</span> : undefined}
              end={<>{t.also && <button type="button" class="small" onClick={t.also.run}>{t.also.label}</button>}{t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} primary={!open && t === main} job={job} onClick={t.go.run} />)}</>} />)}
          </Fold>
        )}
        <DoneWidget d={d} job={job} act={act} kind="books" boxed max={6} />
      </div>
      {!(open && review && !applied && review.length) && (
        <ItemTable act={act} kind="books" one="book" label="Books" cls="tidybooktable" find="Find a book or author" empty="No books here yet."
          cols={[
            { sort: 'title', label: 'Title', cell: (it) => it.title },
            { sort: 'artist', label: 'Author', cell: (it) => it.artist || it.sub },
            { label: 'Format', r: true, cell: (it) => it.formats || '' },
            { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
          ]} />
      )}
    </div>
  );
}

