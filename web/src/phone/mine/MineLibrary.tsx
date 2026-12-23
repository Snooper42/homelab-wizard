// The Library as a member browses it: what came lately, then each kind's covers, found and sorted; one opens with a few
// facts and the app that plays it. Nothing here changes, moves or deletes anything.
import { useEffect, useRef, useState } from 'preact/hooks';
import { errorText, go, showError } from '../../core';
import { bytes } from '../../format';
import { Empty } from '../../parts/Empty';
import { Sheet } from '../../parts/Sheet';
import { openAt } from '../../status/openAt';
import { mine } from './data';

const names: Record<string, string> = { movies: 'Films', tv: 'Shows', music: 'Music', audiobooks: 'Audiobooks', books: 'Books', comics: 'Comics', podcasts: 'Podcasts', games: 'Games' };
const opensWith: Record<string, string[]> = { movies: ['jellyfin', 'jellyfin-container'], tv: ['jellyfin', 'jellyfin-container'], music: ['navidrome'], books: ['calibre-web', 'calibre-web-automated'],
  audiobooks: ['audiobookshelf'], podcasts: ['audiobookshelf'], comics: ['komga', 'kavita'], games: ['romm'] };
const page = 40;

interface Shown { kind: string; item: library.TidyItem; art?: string }

function Tile({ s, open }: { s: Shown; open: () => void }) {
  return <li class={s.kind}><button type="button" onClick={open}>
    {s.art ? <img src={s.art} alt="" /> : <span class="minenoart" aria-hidden="true">{s.item.title.slice(0, 1)}</span>}
    <span class="minename">{s.item.title}</span><span class="minesub">{s.item.sub || s.item.year || ''}</span>
  </button></li>;
}

function Facts({ kind, d }: { kind: string; d: library.TidyItemDetail }) {
  const long = d.minutes ? `${d.minutes >= 60 ? Math.floor(d.minutes / 60) + ' h ' : ''}${d.minutes % 60} min` : '';
  const many = d.seasons ? `${d.seasons} ${d.seasons === 1 ? 'season' : 'seasons'}` : d.tracks ? `${d.tracks} ${d.tracks === 1 ? 'track' : 'tracks'}` : '';
  return <p class="muted">{[kind === 'music' ? d.artist : d.sub, d.year, d.genre, long, many, d.quality, bytes(d.size)].filter((x, i, a) => x && a.indexOf(x) === i).join(' · ')}</p>;
}

export function MineLibrary({ apps, on }: { apps: api.AppStatus[]; /** Whether the Library shows now: read then, not before. */ on: boolean }) {
  const [kinds, setKinds] = useState<string[] | null>(null), [kind, setKind] = useState('');
  const [find, setFind] = useState(''), [order, setOrder] = useState('added');
  const [list, setList] = useState<Shown[] | null>(null), [total, setTotal] = useState(0), [bad, setBad] = useState('');
  const [open, setOpen] = useState<Shown | null>(null), [detail, setDetail] = useState<library.TidyItemDetail | null>(null);
  const asked = useRef(0);
  // Covers come after the titles, a page at a time: a slow drive holds up the pictures, not the list.
  const covers = async (k: string, some: Shown[], at: number) => {
    const ids = some.filter((s) => s.item.cover).map((s) => s.item.id);
    const got = ids.length ? await mine().MyCovers(k, ids).catch(() => ({} as Record<string, string>)) : {};
    if (at === asked.current) setList((l) => l && l.map((s) => (got[s.item.id] ? { ...s, art: got[s.item.id] } : s)));
  };
  const read = async (offset = 0) => {
    const at = ++asked.current;
    setBad('');
    if (!offset) setList(null);
    try {
      if (!kind) {
        const r = await mine().MyNewest();
        if (at === asked.current) { setList(r); setTotal(r.length); }
        return;
      }
      const r = await mine().MyItems(kind, find.trim(), order, offset, page);
      if (at !== asked.current) return;
      const some = (r.items || []).map((item) => ({ kind, item }));
      setList((l) => (offset ? [...(l || []), ...some] : some));
      setTotal(r.total);
      void covers(kind, some, at);
    } catch (e) { if (at === asked.current) { setBad(errorText(e)); setList((l) => l || []); } }
  };
  const lib = () => mine().MyLibrary().then((r) => { setKinds(r.kinds); setBad(''); }, (e) => { setBad(errorText(e)); });
  useEffect(() => { if (on && !kinds) void lib(); }, [on]);
  useEffect(() => { if (!on || !kinds) return; const t = setTimeout(() => { void read(); }, find ? 250 : 0); return () => clearTimeout(t); }, [on, kinds, kind, find, order]);
  const show = (s: Shown) => {
    setOpen(s); setDetail(null);
    document.getElementById('mineItem')!.hidden = false;
    mine().MyItem(s.kind, s.item.id).then((d) => setDetail(d), (e) => { document.getElementById('mineItem')!.hidden = true; showError(e); });
  };
  const player = open && (opensWith[open.kind] || []).map((id) => apps.find((a) => a.id === id && a.state === 'running')).find((a) => a && openAt(a));
  const art = detail?.art || open?.art;
  return <div class="mine minelib">
    <div class="minehead"><h1>Library</h1></div>
    {!!kinds?.length && <div class="minekinds" role="radiogroup" aria-label="What to browse">
      {['', ...kinds].map((k) => <button key={k} type="button" role="radio" aria-checked={kind === k} class={kind === k ? 'on' : ''} onClick={() => { setFind(''); setKind(k); }}>{k ? names[k] : 'New'}</button>)}
    </div>}
    {!!kind && <div class="minefind">
      <input type="search" class="search" aria-label={'Find in ' + names[kind]} placeholder="Find" value={find} onInput={(e) => setFind(e.currentTarget.value)} />
      <select aria-label="Sort by" value={order} onChange={(e) => setOrder(e.currentTarget.value)}><option value="added">Newest</option><option value="title">A to Z</option></select>
    </div>}
    {bad ? <Empty>{bad} <button type="button" class="linkbtn" onClick={() => { if (kinds) void read(); else void lib(); }}>Try again</button></Empty>
      : kinds && !kinds.length ? <Empty>Nothing in the Library yet.</Empty>
      : !list ? <Empty>Reading…</Empty>
      : !list.length ? <Empty>{find ? 'Nothing found.' : kind ? 'Nothing here yet.' : 'Nothing new.'}</Empty>
      : <ul class="minecovers">{list.map((s) => <Tile key={s.kind + '/' + s.item.id} s={s} open={() => show(s)} />)}</ul>}
    {!!kind && !!list && list.length > 0 && list.length < total && <button type="button" class="btn minemore" onClick={() => { void read(list.length); }}>Show more</button>}
    <Sheet id="mineItem" titleId="mineItemTitle" x onClose={() => { setOpen(null); setDetail(null); }}>
      <div class="mineitem">
        {art && <img src={art} alt="" class={open?.kind} />}
        <div><h2 id="mineItemTitle">{open?.item.title}</h2>{detail && open ? <Facts kind={open.kind} d={detail} /> : <p class="muted">Reading…</p>}
          <div class="minefoot">
            <button type="button" class="btn" data-closes onClick={() => { document.getElementById('mineItem')!.hidden = true; }}>Close</button>
            {player && <button type="button" class="btn primary" onClick={() => { Promise.resolve(go().Open(openAt(player))).catch(showError); }}>Open in {player.name}</button>}
          </div></div>
      </div>
    </Sheet>
  </div>;
}
