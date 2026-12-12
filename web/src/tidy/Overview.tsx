// Overview: what needs your OK, the drive, the shelf of libraries, genres, and what was done.
import { Widget } from '../finances/ui/Widget';
import { hue } from '../finances/ui/Legend';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { awayBecause, count, factsOf, lib, LIBRARIES, meterOf, names, size } from './words';
import { LibIcon, looks } from './shared';
import { needsFor, TodoRows, todosFor } from './todos';
import { DoneWidget, DriveWidget, GenresWidget } from './widgets';
import { InboxWidget, NeedsLookWidget, TodayWidget } from './Inbox';
import { PlacesWidget } from './Places';

export function Overview({ d, job, act, review, pick, placing, folders }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void; placing?: boolean; folders?: boolean }) {
  // The first time (no library anywhere, and no drive Tidy Up waits for), or when asked: where the libraries live, first.
  const first = d.libraries.every((l) => !l.found) && !d.checks.some((c) => c.id === 'drive' && !c.ok);
  if (first || placing) return <div class="fx-board"><PlacesWidget d={d} job={job} act={act} first={first && !placing} /></div>;
  const todos = needsFor(d, act, review, pick);
  // What waits on you: the things with a button (a drive away or a tool missing is said, not counted), as the heading counts.
  const waiting = todos.filter((t) => t.go && !t.away).length;
  const gain = todos.reduce((t, x) => t + (x.gain || 0), 0);
  // What came in today, and what couldn't be placed: first when there's any; on a quiet day (nothing filed, nothing to look
  // at) after what needs your OK, not a card of "Nothing yet today" across the top (Library audit L2).
  // With nothing filed today, Needs a look (if anything waits there) has the top to itself, across the page; the empty
  // today card waits below too (Library audit L8: it took two thirds of the top beside what needed a look).
  const quiet = !(d.today || []).length;
  const needsLook = !!(d.needs || []).length;
  const now = <div class="fx-board tidynow"><TodayWidget d={d} job={job} act={act} wide={!needsLook} /><NeedsLookWidget d={d} job={job} act={act} /></div>;
  const look = <div class="fx-board tidynow"><NeedsLookWidget d={d} job={job} act={act} wide /></div>;
  const later = <div class="fx-board tidynow"><TodayWidget d={d} job={job} act={act} wide /></div>;
  // Three questions, in order: what to do now (the list, its first thing larger, beside the drive), how each library is
  // doing (the shelf), and what was done (beside the genres).
  return (
    <>
      {folders && <div class="fx-board"><InboxWidget d={d} job={job} act={act} /></div>}
      {!quiet ? now : needsLook && look}
      <div class="fx-board tidytop">
        <Widget title="Needs your OK" kind="fx-paycheck tidyneeds" actions={waiting ? <span class="muted">{count(waiting, 'thing')}{gain ? ' · ' + size(gain) + ' to win back' : ''}</span> : undefined}>
          {todos.length ? <TodoRows todos={todos} job={job} /> : (
            <div class="tidyclear"><span class="fmark logo tidyicon fx-h-in" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M20 6 9 17l-5-5" /></svg></span>
              <div><strong>Everything's tidy</strong></div></div>
          )}
        </Widget>
        <DriveWidget d={d} />
      </div>
      {quiet && later}
      <Shelf d={d} act={act} review={review} pick={pick} />
      <div class="fx-board tidybottom">
        <GenresWidget d={d} job={job} act={act} />
        <DoneWidget d={d} job={job} act={act} span={1} />
      </div>
    </>
  );
}

/** The libraries side by side, each in its colour: what it holds, how far along it is, and what it waits on. A tile
 * opens its tab. It sits outside the boards: it starts no job, so it never waits on one. */
function Shelf({ d, act, review, pick }: { d: library.TidyUp; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void }) {
  return (
    <section class="tidyshelf" aria-labelledby="tidyShelfTitle">
      <h2 id="tidyShelfTitle">Your libraries</h2>
      <ul>
        {LIBRARIES.map((k) => {
          const l = lib(d, k);
          if (!l) return null;
          const todos = l.found ? todosFor(l, d, act, review, pick) : [];
          const next = todos.find((t) => t.go && !t.go.risky) || todos[0];
          const m = l.found ? meterOf(l) : undefined;
          const facts = l.found ? factsOf(l) : '';
          const pct = m ? Math.round(m.share * 100) : 0;
          // Comics is optional: a folder never there yet comes with Komga or Kavita, rather than "not found".
          const never = k === 'comics' && !l.found && !Object.keys(l.last || {}).length && awayBecause(d, l) !== 'drive';
          return (
            <li key={k}>
              <button type="button" class={'tidytile ' + hue(looks[k].hue) + (l.found ? '' : ' away')} onClick={() => pick(k)}>
                <LibIcon kind={k} />
                <span class="tidytilename">{names[k]}</span>
                <span class="tidytilefacts">{l.found ? facts || 'Not looked at yet' : never ? 'No folder yet' : awayBecause(d, l) === 'drive' ? 'Drive not plugged in' : 'Folder not found'}</span>
                {m && <span class="tidymeter" aria-hidden="true"><span style={{ width: `${pct}%` }} /></span>}
                <span class="tidytilenext">{m && <strong>{pct}% {m.words}</strong>}{m && next && <br />}{l.found ? next ? next.title : 'Nothing to tidy' : never ? 'Comes with Komga or Kavita' : 'Shows up again once it is back'}</span>
              </button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
