// Library's front page, as Home's overview is drawn (the owner's pick, Dec 20): the libraries as Home's two-column list,
// each with its icon, opening its own page; the drive as one bar split by library. Over them, only while there is any:
// what Fix all can tidy and what needs you. Chores are on their library's page, and what was done is in History (the owner,
// Dec 26: "things shouldn't hang around"). A running shrink is the line under the title.
import { RequestsRow } from './Requests';
import { ArrangedBoard, Place } from '../finances/Arrange';
import { useState } from 'preact/hooks';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { about, hiddenOf, lib, names, shown, standing, wrong } from './words';
import { LibIcon } from './shared';
import { FixCard } from './FixSheet';
import { frontNeeds, needsFor } from './todos';
import { Empty } from '../parts/Empty';
import { DoneWidget, ProblemsWidget } from './widgets';
import { FindBox, Found } from './Find';
import { InboxWidget, NeedsLookWidget, TodayWidget } from './Inbox';
import { PlacesWidget } from './Places';
import { Newest } from './Newest';
import { CarryOn } from './CarryOn';
import { Tonight } from './Tonight';
import { LetGo } from './LetGo';
import { diskBytes } from '../format';
import { Card, CardHead } from '../parts/Card';
import { segments, StorageLegend, StorageParts } from '../parts/storage';

export function Overview({ d, job: at, act, review, pick, placing, folders, phone }: { phone?: boolean; d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void; placing?: boolean; folders?: boolean }) {
  // While Fix all runs, everything else here waits for it.
  const job = act.fix?.job || at;
  // The first time (no library anywhere, and no drive Tidy Up waits for but one never seen here), or when asked: where the libraries live, first.
  const first = d.libraries.every((l) => !l.found) && (d.neverHere || !d.checks.some((c) => c.id === 'drive' && !c.ok));
  if (first || placing) return <div class="fx-board"><PlacesWidget d={d} job={job} act={act} first={first && !placing} /></div>;
  return (
    <>
      {folders && <div class="fx-board"><InboxWidget d={d} job={job} act={act} /></div>}
    {act.fix && <FixCard {...act.fix.card} />}
    <NeedsLookWidget d={d} job={job} act={act} todos={frontNeeds(needsFor(d, act, review, pick))} pick={pick} />
    {act.requests && <RequestsRow open={() => pick('requests')} />}
    <ArrangedBoard page="library" rows="tidyfront" phone={phone}>
      <Place id="libraries" title="Your libraries"><Libraries d={d} act={act} pick={pick} /></Place>
      <Place id="carryon" title="Carry on"><CarryOn act={act} /></Place>
      <Place id="newest" title="New"><Newest act={act} at={job?.ended ? job.started : 1} /></Place>
      <Place id="tonight" title="Tonight"><Tonight act={act} /></Place>
      <Place id="letgo" title="Keep or let go"><LetGo act={act} /></Place>
      <Place id="drive" title="Drive"><Drive d={d} /></Place>
    </ArrangedBoard>
    </>
  );
}

/** What was done, newest first, each with its Undo while there is one: behind the clock beside the title, never on the page. */
export function History({ d, job, act }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions }) {
  const fixed = act.fix?.card.fix.last ? act.fix.card : null;
  const others = !!d.today?.length || !!fixed || (d.needs || []).some((x) => x.waiting);
  if (!others && !d.activity.length) return <Empty>Nothing yet.</Empty>;
  return (
    <div class="tidyhistory" id="tidyHistory">
      {fixed && <FixCard {...fixed} past />}
      <NeedsLookWidget d={d} job={job} act={act} todos={[]} waiting />
      <TodayWidget d={d} job={job} act={act} />
      <DoneWidget d={d} job={job} act={act} alone={!others && !d.activity.some(wrong)} max={60} />
      <ProblemsWidget d={d} />
    </div>
  );
}

/** The libraries as Home lists its kinds of app: the icon, the name, and ›, every row alike (how many files each holds is
 * under its own page's name). One that's away says so. */
function Libraries({ d, act, pick }: { d: library.TidyUp; act: TidyActions; pick: (t: TidyTab) => void }) {
  const [query, setQuery] = useState('');
  return (
    <Card kind="tidylibs" id="tidyLibraries">
      <CardHead title="Your libraries">{act.items && <FindBox query={query} set={setQuery} />}</CardHead>
      {query.trim() ? <Found d={d} act={act} query={query.trim()} pick={pick} /> : <ul class="ovrows">
        {shown(d).map((k) => {
          const away = standing(d, k);
          const open = () => pick(k as TidyTab);
          return (
            <li key={k} class="ovli" data-kind={k}>
              <button type="button" class="ovrow" onClick={open}>
                {/* Each library's own icon, every row alike (the owner, Dec 20: Audiobooks' covers alone broke the rows'
                    uniformity, since the other libraries keep their art inside the files or in Jellyfin). Covers are on each page. */}
                <span class="ovlogos"><LibIcon kind={k} /></span>
                <span class="ovname"><strong>{names[k]}</strong></span>
                {away && <span class={'tidyaway' + (away === 'Not set up' ? ' muted' : ' warn')}>{away === 'Folder not found' ? 'Folder missing' : away}</span>}
              </button>
              <button type="button" class="ovchev" tabIndex={-1} aria-hidden="true" onClick={open}><svg class="icon" viewBox="0 0 24 24"><path d="m9 18 6-6-6-6" /></svg></button>
            </li>
          );
        })}
      </ul>}
      {!!hiddenOf(d).length && <p class="muted tidyhidden">Hidden: {hiddenOf(d).map((k) => <button key={k} type="button" class="small" title={`Show ${names[k]} in Library again`} onClick={() => act.hide(k, false)}>Show {names[k]}</button>)}</p>}
    </Card>
  );
}

/** Games' and Podcasts' colours in the bar: the two of the palette's eight no library has (parts/storage's colour). */
const barKind: Record<string, string> = { games: 'apps', podcasts: 'downloads' };
/** What a section takes on the drive, as last measured. */
const taken = (d: library.TidyUp, k: string) => (k === 'games' ? d.games?.size : k === 'podcasts' ? d.podcastsFolder?.size : lib(d, k)?.size) || 0;

const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
/** About when a drive fills: the day while it's a month off, else its month. */
export function fullWords(day: string, now: Date): { words: string; soon: boolean } {
  const at = new Date(day + 'T12:00:00'), days = (at.getTime() - now.getTime()) / 864e5;
  if (days < 1.5) return { words: 'Full within a day or two', soon: true };
  const month = months[at.getMonth()];
  return days <= 30 ? { words: `Full around ${month.slice(0, 3)} ${at.getDate()}`, soon: true } : { words: `Full around ${month}${days > 300 ? ` ${at.getFullYear()}` : ''}`, soon: false };
}

/** The drive the libraries are on: one bar split by library, its sizes under it, the rest as Other. */
function Drive({ d }: { d: library.TidyUp }) {
  const dr = d.drive;
  const [grew, setGrew] = useState(false);
  // Unplugged, there's nothing to measure: the libraries' rows say Drive not plugged in.
  if (!dr?.total || d.checks.some((c) => c.id === 'drive' && !c.ok)) return null;
  const parts = shown(d).filter((k) => taken(d, k)).map((k) => ({ kind: barKind[k] || k, name: names[k], bytes: taken(d, k) }));
  const name = dr.name || 'Drive';
  const segs = segments({ total: dr.total, free: dr.free, name, parts });
  const full = dr.fullOn ? fullWords(dr.fullOn, new Date()) : null;
  return (
    <Card kind="tidydrivecard" id="tidyDrive">
      <div class="tidydrivehead"><h2>{name}</h2><span class="muted">{diskBytes(dr.total - dr.free)} of {diskBytes(dr.total)} used</span>
        {full && (dr.grew ? <button type="button" class={'tidyfull' + (full.soon ? ' warn' : '')} aria-expanded={grew} title={`This week: ${dr.grew}`} onClick={() => setGrew(!grew)}>{full.words}</button>
          : <span class={'tidyfull' + (full.soon ? ' warn' : ' muted')}>{full.words}</span>)}</div>
      {full && grew && dr.grew && <p class="muted tidygrew">This week: {dr.grew}</p>}
      <StorageParts total={dr.total} free={dr.free} segs={segs} label={`${name}: ${diskBytes(dr.free)} free`} showFree />
      {!!segs.length && <StorageLegend segs={segs} sizes />}
    </Card>
  );
}

/** The line under the title: what Tdarr is shrinking now (the film or episode, how far, how long, how many after it). */
export function frontLead(d: library.TidyUp) {
  const l = d.libraries.find((x) => x.shrinking?.on.length && !x.hidden && x.found);
  if (!l?.shrinking) return null;
  const on = l.shrinking.on[0], now = Date.now() / 1000;
  const after = l.shrinking.left - 1;
  return <span class="tidyshrinkline" role="status"><i class="dot" aria-hidden="true" /><strong>Shrinking {on.name}</strong>{[`${on.percent}%`, on.doneAt ? about(on.doneAt - now) : '', after > 0 ? `${after} after it` : ''].filter(Boolean).map((f) => <>{' '}<span class="tidyjobfact"><span class="tidyjobdot">· </span>{f}</span></>)}</span>;
}
