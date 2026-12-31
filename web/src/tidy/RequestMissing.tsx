// The shows with episodes that aired and aren't here, whoever asked for them: why, and when they are looked for next.
import { useState } from 'preact/hooks';
import { go } from '../core';
import { BoxRow } from '../settings/Box';
import { seasonWords, whyWords } from './BestSheet';
import { Poster } from './RequestPoster';
import { lookWords } from './requestDays';
import { changeRequests } from './requestsLive';
import { count, phrases } from './words';

type Season = requests.MissingSeason;
const at = (s: Season) => Date.parse(s.next || '') || 0;
const end = (s: Season) => (s.coming ? 'On the way' : lookWords(s.next, s.look));

function Show({ m }: { m: requests.Missing }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [no, setNo] = useState('');
  const more = `reqmiss-${m.id}`, one = m.seasons.length === 1 ? m.seasons[0] : null, left = m.seasons.filter((s) => !s.coming);
  // The one that is nearest speaks for the show: on its way, else looked for soonest.
  const first = [...m.seasons].sort((a, b) => Number(!!b.coming) - Number(!!a.coming) || at(a) - at(b))[0];
  const sub = phrases([one ? seasonWords(one.season) : count(m.seasons.length, 'season'), count(m.seasons.reduce((n, s) => n + s.episodes, 0), 'episode'), one && !one.coming && whyWords[one.why || '']]);
  const look = async () => { setBusy(true); setNo(await changeRequests(() => go().RequestsLookMissing(m.id))); setBusy(false); };
  return (
    <li class={open ? 'reqopen' : undefined}>
      <BoxRow lead={<Poster r={{ kind: 'tv', poster: m.poster }} />} name={<strong title={m.title}>{m.title}</strong>} sub={sub} end={<span class="muted">{end(first)}</span>} onOpen={() => setOpen(!open)} expanded={open} controls={more} />
      {open && <div class="reqmore" id={more}>
        <ul>{m.seasons.map((s) => <li key={s.season}>{phrases([seasonWords(s.season), count(s.episodes, 'episode'), !s.coming && whyWords[s.why || ''], end(s)])}</li>)}</ul>
        {no && <p class="bad" role="alert">{no}</p>}
        {!!left.length && <div class="reqacts"><button type="button" class="small" disabled={busy || left.every((s) => s.look)} onClick={look}>Look now</button></div>}
      </div>}
    </li>
  );
}

/** What Missing episodes can't do without, in a few words, and the button that sees to it. */
export interface Needs { say: string; label?: string; act?: () => void }

const FIRST = 6;
/** running: Look for all was pressed, and goes on over the page. */
export function MissingPart({ shows, running, needs }: { shows: requests.Missing[]; running: boolean; needs?: Needs }) {
  const [all, setAll] = useState(false);
  const [busy, setBusy] = useState(false);
  const [no, setNo] = useState('');
  // Not left out: it would be looked for, and not found.
  if (needs) return (
    <section class="setgroup reqpart" id="reqMissing" aria-labelledby="reqMissingH">
      <h2 class="boxhead" id="reqMissingH">Missing episodes</h2>
      <div class="setbox"><BoxRow name={needs.say} end={needs.act && <button type="button" class="small" onClick={needs.act}>{needs.label}</button>} /></div>
    </section>
  );
  if (!shows.length) return null;
  const every = async () => { setBusy(true); setNo(await changeRequests(() => go().RequestsLookForAll())); setBusy(false); };
  return (
    <section class="setgroup reqpart" id="reqMissing" aria-labelledby="reqMissingH">
      <div class="reqhead"><h2 class="boxhead" id="reqMissingH">Missing episodes <span class="muted">{count(shows.length, 'show')}</span></h2>
        {!running && shows.some((m) => m.seasons.some((s) => !s.coming)) && <button type="button" class="linkbtn" disabled={busy} onClick={every}>Look for all</button>}</div>
      {no && <p class="bad" role="alert">{no}</p>}
      <div class="setbox"><ul>{shows.slice(0, all ? undefined : FIRST).map((m) => <Show key={m.id} m={m} />)}</ul></div>
      {!all && shows.length > FIRST && <div class="boxfoot"><button type="button" class="linkbtn" onClick={() => setAll(true)}>Show all {shows.length.toLocaleString()}</button></div>}
    </section>
  );
}
