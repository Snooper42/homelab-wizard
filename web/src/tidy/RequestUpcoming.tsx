// Coming up: the next two weeks' episodes and films, by day, whoever asked for them. Nothing to press but the rest.
import { useState } from 'preact/hooks';
import { clockText } from '../format';
import { BoxRow } from '../settings/Box';
import { seasonWords } from './BestSheet';
import { Poster } from './RequestPoster';
import { day } from './requestDays';
import { count, phrases } from './words';

/** The homelab's day, and its time of day, on this screen's calendar as they are: not moved to where the screen is. */
const at = (u: requests.Upcoming) => new Date(`${u.day}T${u.time || '12:00'}`);

function words(u: requests.Upcoming): string {
  if (u.kind === 'movies') return 'Film';
  return phrases([seasonWords(u.season || 0), (u.episodes || 1) > 1 ? count(u.episodes!, 'episode') : `Episode ${u.episode || 0}`, clockText(at(u))]);
}

const FIRST = 6;
export function UpcomingPart({ list }: { list: requests.Upcoming[] }) {
  const [all, setAll] = useState(false);
  if (!list.length) return null;
  return (
    <section class="setgroup reqpart" id="reqUpcoming" aria-labelledby="reqUpcomingH">
      <h2 class="boxhead" id="reqUpcomingH">Coming up <span class="muted">{list.length.toLocaleString()}</span></h2>
      <div class="setbox"><ul>{list.slice(0, all ? undefined : FIRST).map((u) => (
        <li key={`${u.kind}-${u.id}-${u.season || 0}-${u.day}`}><BoxRow lead={<Poster r={u} />} name={<strong title={u.title}>{u.title}</strong>} sub={words(u)} end={<span class="muted">{day(at(u).toISOString())}</span>} /></li>
      ))}</ul></div>
      {!all && list.length > FIRST && <div class="boxfoot"><button type="button" class="linkbtn" onClick={() => setAll(true)}>Show all {list.length.toLocaleString()}</button></div>}
    </section>
  );
}
