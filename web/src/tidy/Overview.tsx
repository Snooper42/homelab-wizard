// Overview: three figures, what needs your OK beside what can be undone, the libraries with their covers, genres, the
// drive, and what was done.
import { useEffect, useState } from 'preact/hooks';
import { Widget } from '../finances/ui/Widget';
import { Stat } from '../finances/ui/Amount';
import { hue } from '../finances/ui/Legend';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { count, factsOf, hiddenOf, lib, meterOf, names, shown, size, standing, things } from './words';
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
  // In order: three figures; what came in and what couldn't be placed; what to do now beside what can be undone; how each
  // library is doing (its covers, how far, what it waits on); genres beside the drive; and the rest of what was done.
  return (
    <>
      {folders && <div class="fx-board"><InboxWidget d={d} job={job} act={act} /></div>}
      <Kpis d={d} waiting={waiting} gain={gain} />
      {!quiet ? now : needsLook && look}
      <div class="fx-board tidytop">
        <Widget title="Needs your OK" kind="fx-paycheck tidyneeds" actions={waiting ? <span class="muted">{count(waiting, 'thing')}{gain ? ' · ' + size(gain) + ' to win back' : ''}</span> : undefined}>
          {todos.length ? <TodoRows todos={todos} job={job} pick={pick} /> : (
            <div class="tidyclear"><span class="fmark logo tidyicon fx-h-in" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M20 6 9 17l-5-5" /></svg></span>
              <div><strong>Everything's tidy</strong></div></div>
          )}
        </Widget>
        <div class="tidyside"><DoneWidget d={d} job={job} act={act} span={1} only="undo" /><DriveWidget d={d} /></div>
      </div>
      {quiet && later}
      <Shelf d={d} act={act} review={review} pick={pick} />
      <div class="fx-board tidybottom">
        <GenresWidget d={d} job={job} act={act} />
        <DoneWidget d={d} job={job} act={act} span={1} only="rest" />
      </div>
    </>
  );
}

/** Three figures across the top: what waits on you, what was won back, and the drive's room. */
function Kpis({ d, waiting, gain }: { d: library.TidyUp; waiting: number; gain: number }) {
  const most = [...d.libraries].sort((a, b) => b.freed - a.freed)[0];
  const dr = d.drive;
  const found = d.libraries.filter((l) => l.found).length;
  return (
    <div class="fx-board tidykpis">
      <Widget title="Needs your OK" kind="tidykpi">
        <Stat value={<span class="fx-amount">{waiting ? count(waiting, 'thing') : 'Nothing'}</span>} caption={gain ? `${size(gain)} to win back` : waiting ? undefined : 'Everything is tidy'} />
      </Widget>
      <Widget title="Won back" kind="tidykpi">
        <Stat value={<span class="fx-amount">{d.freed ? size(d.freed) : 'None yet'}</span>} caption={d.freed && most?.freed ? `Most from ${names[most.kind]}` : undefined} />
      </Widget>
      {dr ? (
        <Widget title={dr.name ? `Free on ${dr.name}` : 'Free on this machine'} kind="tidykpi">
          <Stat value={<span class="fx-amount">{size(dr.free)}</span>} caption={`Of ${size(dr.total)}`} />
        </Widget>
      ) : (
        <Widget title="Libraries found" kind="tidykpi">
          <Stat value={<span class="fx-amount">{found} of {d.libraries.length}</span>} />
        </Widget>
      )}
    </div>
  );
}

/** Each library's shape of cover: square for albums and audiobooks, a poster or a book's for the rest. */
const square = (k: string) => k === 'music' || k === 'audiobooks';

/** Up to three of a library's covers, fanned out: read once the tile shows (the Mac's own small copies). Games' box art
 * is shown whole (contain): boxes come in every shape. */
export function Art({ kind, act }: { kind: string; act: TidyActions }) {
  const [art, setArt] = useState<string[]>([]);
  useEffect(() => { let on = true; act.artwork?.(kind).then((a) => { if (on) setArt(a.slice(0, 3)); }); return () => { on = false; }; }, [kind]);
  if (!art.length) return null;
  return (
    <span class={'tidyart' + (square(kind) ? ' square' : kind === 'games' ? ' contain' : '')} aria-hidden="true">
      {art.map((src, i) => <img key={i} src={src} alt="" style={{ '--i': String(i) }} />)}
    </span>
  );
}

/** The libraries side by side, each in its colour: what it holds, how far along it is, and what it waits on. A tile
 * opens its tab. It sits outside the boards: it starts no job, so it never waits on one. */
function Shelf({ d, act, review, pick }: { d: library.TidyUp; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void }) {
  return (
    <section class="tidyshelf" aria-labelledby="tidyShelfTitle">
      <h2 id="tidyShelfTitle">Your libraries</h2>
      <ul>
        {shown(d).map((k) => {
          if (k === 'games') return <GamesTile key={k} d={d} act={act} pick={pick} />;
          const l = lib(d, k);
          if (!l) return null;
          const todos = l.found ? todosFor(l, d, act, review, pick) : [];
          const next = todos.find((t) => t.go && !t.go.risky) || todos[0];
          const m = l.found ? meterOf(l) : undefined;
          const facts = l.found ? factsOf(l) : '';
          const pct = m ? Math.round(m.share * 100) : 0;
          const word = standing(d, k);
          return (
            <li key={k}>
              <button type="button" class={'tidytile ' + hue(looks[k].hue) + (l.found ? '' : ' away')} onClick={() => pick(k)}>
                <LibIcon kind={k} />
                {l.found && <Art kind={k} act={act} />}
                <span class="tidytilename">{names[k]}</span>
                <span class="tidytilefacts">{l.found ? facts || 'Not looked at yet' : word}</span>
                {m && <span class="tidymeter" aria-hidden="true"><span style={{ width: `${pct}%` }} /></span>}
                <span class="tidytilenext">{m && <strong>{pct}% {m.words}</strong>}{m && next && <br />}{l.found ? next ? next.title : 'Nothing to tidy' : word === 'Not set up' ? (k === 'comics' ? 'Comes with Komga or Kavita' : 'Choose its folder') : 'Shows up again once it is back'}</span>
              </button>
            </li>
          );
        })}
      </ul>
      {!!hiddenOf(d).length && <p class="muted tidyhidden">Hidden: {hiddenOf(d).map((k) => <button key={k} type="button" class="small" title={`Show ${names[k]} in Library again`} onClick={() => act.hide(k, false)}>Show {names[k]}</button>)}</p>}
    </section>
  );
}

/** Games' tile: how many, on how many platforms; or where its folder stands. */
function GamesTile({ d, act, pick }: { d: library.TidyUp; act: TidyActions; pick: (t: TidyTab) => void }) {
  const g = d.games!;
  const word = standing(d, 'games'), n = (g.platforms || []).length;
  return (
    <li>
      <button type="button" class={'tidytile ' + hue(looks.games.hue) + (g.found ? '' : ' away')} onClick={() => pick('games')}>
        <LibIcon kind="games" />
        {g.found && <Art kind="games" act={act} />}
        <span class="tidytilename">Games</span>
        <span class="tidytilefacts">{g.found ? (g.games ? things('games', g.games).replace(/ /g, '\u00a0') : 'No games yet') : word}</span>
        <span class="tidytilenext">{g.found ? (n ? count(n, 'platform') : 'Nothing to tidy') : word === 'Not set up' ? 'Comes with RomM' : 'Shows up again once it is back'}</span>
      </button>
    </li>
  );
}
