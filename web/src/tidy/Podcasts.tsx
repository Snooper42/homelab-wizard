// Podcasts in Music's shape (the owner's pick, Dec 21): To do (a feed that can't keep up, Audiobookshelf not answering)
// and Recently done folded to a line each, then every podcast in a table (cover, podcast, episodes, size, latest episode).
// Audiobookshelf's folder, read only: nothing here moves, renames or deletes an episode.
import { ago, dayText } from '../format';
import type { TidyActions, TidyJob } from './types';
import { count, n, size } from './words';
import { Standing } from './Standing';
import type { Todo } from './todos';
import { DoneWidget } from './widgets';
import { ItemTable } from './Table';
import { TodoFold } from './TodoFold';

/** What Library's last look at Audiobookshelf (every half hour) left to say: Audiobookshelf not answering, or each podcast
 * that can't keep up, with why. Nothing before the first look, or while all keep up. */
export function podcastTodos(d: library.TidyUp): Todo[] {
  const p = d.podcasts;
  if (!p) return [];
  if (!p.ok) return [{ kind: 'podcasts', title: 'Audiobookshelf', sub: 'Not answering', warn: true, hint: `Looked ${ago(p.at)}` }];
  return ((p.result?.behind || []) as { title: string; why: string }[]).map((b) => ({ kind: 'podcasts', title: b.title, sub: b.why, warn: true }));
}

/** Under the page's name: 12 podcasts · 40 GB. */
export function podcastsLead(d: library.TidyUp): string {
  const f = d.podcastsFolder;
  if (!f?.found || !f.podcasts) return '';
  return [count(f.podcasts, 'podcast'), f.size ? size(f.size) : ''].filter(Boolean).join(' · ');
}

/** When its newest episode came: "3 days ago", and past two months the month it was ("900 days ago" says nothing). */
const when = (secs: number) => {
  if (!secs) return '';
  const d = new Date(secs * 1000);
  return Date.now() - d.getTime() > 60 * 86400e3 ? dayText(d, { month: 'short', year: 'numeric' }) : ago(d.toISOString());
};

export function PodcastsTab({ d, job, act }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions }) {
  const f = d.podcastsFolder;
  if (!f) return null;
  return (
    <>
      <Standing d={d} kind="podcasts" act={act} />
      {f.found && (
        <div class="tidymusic tidyshelf tidypodcastpage">
          <div class="tidyfolds">
            <TodoFold rows={podcastTodos(d)} job={job} />
            <DoneWidget d={d} job={job} act={act} kind="podcasts" boxed max={6} />
          </div>
          <ItemTable act={act} kind="podcasts" one="podcast" label="Podcasts" cls="tidypodcasttable" find="Find a podcast" empty="No podcasts here yet."
            cols={[
              { sort: 'title', label: 'Podcast', cell: (it) => it.title },
              { label: 'Episodes', r: true, cell: (it) => (n(it.episodes) ? n(it.episodes).toLocaleString() : '') },
              { sort: 'size', label: 'Size', r: true, cell: (it) => (it.size ? size(it.size) : '') },
              { sort: 'added', label: 'Latest episode', r: true, cell: (it) => (n(it.episodes) ? when(it.added) : '') },
            ]} />
        </div>
      )}
    </>
  );
}
