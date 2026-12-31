// Many asked for at once: Add a list, and the list as it is asked for, one after another, by the homelab. The page can be
// closed meanwhile.
import { useEffect, useRef, useState } from 'preact/hooks';
import { errorText, go } from '../core';
import { clockText, never } from '../format';
import { CardHead } from '../parts/Card';
import { Segmented } from '../parts/Segmented';
import { Sheet } from '../parts/Sheet';
import { Poster } from './RequestPoster';
import { changeRequests } from './requestsLive';
import { count, phrases } from './words';

const one = (kind: string) => (kind === 'tv' ? 'show' : 'film');
const show = (id: string, on: boolean) => { const s = document.getElementById(id); if (s) s.hidden = !on; };

const held = (b: requests.Batch): string => {
  switch (b.held) {
    case 'room': return 'waiting for space';
    case 'drive': return 'waiting for the drive';
    case 'seerr': return 'waiting for Seerr';
    case 'torbox': return never(b.until) ? 'waiting for TorBox' : `waiting for TorBox until ${clockText(new Date(b.until!)).replace(/\s/g, '\u00a0')}`;
  }
  return b.left < 3 ? 'nearly done' : b.left < 90 ? `about ${b.left} minutes left` : `about ${Math.round(b.left / 60)} hours left`;
};

function Run({ b, next, down, stop }: { b: requests.Batch; next: boolean; down: boolean; stop: () => void }) {
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState('');
  const flip = async () => { setBusy(true); setWhy(await changeRequests(() => go().RequestsListDo(b.id, b.paused ? 'resume' : 'pause'))); setBusy(false); };
  const note = b.paused ? 'paused' : down ? 'waiting for Seerr' : next ? 'next' : held(b);
  return (
    <section class="setbox reqrun" aria-label={b.name}>
      <CardHead title={b.name}><span class="reqacts">
        <button type="button" class="small" disabled={busy} aria-label={`${b.paused ? 'Resume' : 'Pause'} ${b.name}`} onClick={flip}>{b.paused ? 'Resume' : 'Pause'}</button>
        <button type="button" class="small" aria-label={`Stop ${b.name}…`} onClick={stop}>Stop…</button></span></CardHead>
      <div class="reqbar" role="progressbar" aria-label={b.name} aria-valuemin={0} aria-valuemax={b.of} aria-valuenow={b.done}><span style={{ width: `${(b.done / b.of) * 100}%` }} /></div>
      <p class="muted">{b.done.toLocaleString()} of {b.of.toLocaleString()} {b.look ? 'looked for' : 'requested'} · {note}</p>
      {why && <p class="bad" role="alert">{why}</p>}
    </section>
  );
}

/** The lists being asked for, the one that goes on first; Stop… asks once. */
export function Lists({ lists, down }: { lists: requests.Batch[]; down: boolean }) {
  const [stopping, setStopping] = useState('');
  const [why, setWhy] = useState('');
  const b = lists.find((x) => x.id === stopping);
  // Done, or stopped from another device, while it asks: there is nothing left to stop.
  useEffect(() => { show('reqStopSheet', !!b); if (!b) setStopping(''); }, [!!b]);
  const stop = async () => { const no = await changeRequests(() => go().RequestsListDo(b!.id, 'stop')); setWhy(no); if (!no) setStopping(''); };
  const first = lists.findIndex((x) => !x.paused);
  return (
    <>
      {lists.map((x, i) => <Run key={x.id} b={x} next={first >= 0 && i > first} down={down} stop={() => { setWhy(''); setStopping(x.id); }} />)}
      <Sheet id="reqStopSheet" titleId="reqStopTitle">
        <h2 id="reqStopTitle">Stop “{b?.name}”?</h2>
        {b && <p class="muted">{b.look ? `The other ${(b.of - b.done).toLocaleString()} are looked for when their turn comes.` : b.done ? `The ${b.done.toLocaleString()} already requested carry on. The other ${(b.of - b.done).toLocaleString()} won’t be requested.` : 'Nothing was requested yet.'}</p>}
        {why && <p class="bad" role="alert">{why}</p>}
        <div class="actions"><button type="button" class="btn" data-closes onClick={() => setStopping('')}>Keep going</button><button type="button" class="primary small" onClick={stop}>Stop</button></div>
      </Sheet>
    </>
  );
}

// TMDB's numbers for its genres.
const genres: Record<string, [number, string][]> = {
  movies: [[28, 'Action'], [12, 'Adventure'], [16, 'Animation'], [35, 'Comedy'], [80, 'Crime'], [99, 'Documentary'], [18, 'Drama'], [10751, 'Family'], [14, 'Fantasy'], [36, 'History'], [27, 'Horror'], [10402, 'Music'], [9648, 'Mystery'], [10749, 'Romance'], [878, 'Science fiction'], [53, 'Thriller'], [10752, 'War'], [37, 'Western']],
  tv: [[10759, 'Action and adventure'], [16, 'Animation'], [35, 'Comedy'], [80, 'Crime'], [99, 'Documentary'], [18, 'Drama'], [10751, 'Family'], [10762, 'Kids'], [9648, 'Mystery'], [10764, 'Reality'], [10765, 'Science fiction and fantasy'], [10768, 'War and politics'], [37, 'Western']],
};
const decades = () => { const out: number[] = []; for (let d = Math.floor(new Date().getFullYear() / 10) * 10; d >= 1920; d -= 10) out.push(d); return out; };

function Picks({ close, added }: { close: () => void; added: () => void }) {
  const [kind, setKind] = useState('movies');
  const [top, setTop] = useState(100);
  const [decade, setDecade] = useState(0);
  const [genre, setGenre] = useState(0);
  const [got, setGot] = useState<{ key: string; hits: requests.Hit[]; why: string } | null>(null);
  const [off, setOff] = useState<ReadonlySet<number>>(new Set());
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState('');
  const key = [kind, top, decade, genre].join();
  const last = useRef(key);
  last.current = key;
  useEffect(() => {
    setWhy('');
    void (async () => {
      let next = { key, hits: [] as requests.Hit[], why: '' };
      try {
        const f = await go().RequestsTop({ kind, top, decade, genre });
        next = { key, hits: f.hits || [], why: f.trouble ? 'Seerr didn’t answer' : '' };
      } catch (e) { next.why = errorText(e); }
      if (last.current === key) { setGot(next); setOff(new Set()); }
    })();
  }, [key]);
  const reading = got?.key !== key, hits = got?.hits || [];
  const open = hits.filter((h) => !h.state || h.state === 'part');
  const here = hits.filter((h) => h.state === 'here').length, blocked = hits.filter((h) => h.state === 'blocked').length;
  const asked = hits.length - open.length - here - blocked, picked = open.filter((h) => !off.has(h.id));
  const flip = (id: number) => setOff((s) => { const n = new Set(s); if (!n.delete(id)) n.add(id); return n; });
  const words = phrases([!!here && `${here.toLocaleString()} in Library`, !!asked && `${asked.toLocaleString()} requested`, !!blocked && `${blocked.toLocaleString()} blocked`, !!open.length && `${open.length.toLocaleString()} missing`]);
  const request = async () => {
    setBusy(true);
    const name = [`Top ${top} ${one(kind)}s`, decade && `${decade}s`, genres[kind].find(([n]) => n === genre)?.[1]].filter(Boolean).join(', ');
    const no = await changeRequests(() => go().RequestsAddList(name, picked.map(({ kind, id, title, year, poster }) => ({ kind, id, title, year, poster }))));
    setBusy(false); setWhy(no);
    if (!no) added();
  };
  return (
    <>
      <div class="reqpicks">
        <Segmented label="Films or shows" value={kind} pick={(k) => { setKind(k); setGenre(0); }} options={[['movies', 'Films'], ['tv', 'Shows']]} />
        <select class="finpick" aria-label="How many" value={top} onChange={(e) => setTop(Number(e.currentTarget.value))}>{[50, 100, 250].map((n) => <option key={n} value={n}>Top {n}</option>)}</select>
        <select class="finpick" aria-label="Years" value={decade} onChange={(e) => setDecade(Number(e.currentTarget.value))}><option value={0}>Any year</option>{decades().map((d) => <option key={d} value={d}>{d}s</option>)}</select>
        <select class="finpick" aria-label="Genre" value={genre} onChange={(e) => setGenre(Number(e.currentTarget.value))}><option value={0}>Any genre</option>{genres[kind].map(([n, w]) => <option key={n} value={n}>{w}</option>)}</select>
      </div>
      <p class="muted reqcount" role="status">{reading ? 'Reading…' : got!.why || words || 'Nothing found'}</p>
      {/* What it was stays while the next one is read, so the sheet doesn't jump. */}
      {!!open.length && <ul class="reqlist" aria-busy={reading}>{open.map((h) => (
        <li key={h.id}><label><input type="checkbox" disabled={reading} checked={!off.has(h.id)} onChange={() => flip(h.id)} /><Poster r={h} /><span class="grow"><strong>{h.title}</strong><span class="muted">{[h.year, h.state === 'part' && 'Some seasons here'].filter(Boolean).join(' · ')}</span></span></label></li>
      ))}</ul>}
      {why && <p class="bad" role="alert">{why}</p>}
      <div class="actions"><button type="button" class="btn" data-closes onClick={close}>Cancel</button>
        <button type="button" class="primary small" disabled={reading || busy || !picked.length} onClick={request}>{busy ? 'Requesting…' : reading || !picked.length ? 'Request' : `Request ${count(picked.length, one(kind))}`}</button></div>
    </>
  );
}

/** Add a list…: its button, and the sheet it opens. Nothing is read, or kept, while it is closed. */
export function AddList({ added }: { added: () => void }) {
  const [open, setOpen] = useState(false);
  useEffect(() => show('reqList', open), [open]);
  return (
    <>
      <button type="button" class="btn" id="reqAdd" onClick={() => setOpen(true)}>Add a list…</button>
      <Sheet id="reqList" titleId="reqListTitle">
        <h2 id="reqListTitle">Add a list</h2>
        {open && <Picks close={() => setOpen(false)} added={() => { setOpen(false); added(); }} />}
      </Sheet>
    </>
  );
}
