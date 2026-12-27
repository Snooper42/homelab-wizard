// One film, album or book, opened from its row: its cover, what it is, its files, and the app that plays or reads it.
// Read only: nothing here changes a file, on the Mac or from a phone.
import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../core';
import { Sheet } from '../parts/Sheet';
import { showIn } from './Inbox';
import { LibIcon } from './shared';
import { filmWords, size } from './words';
import { ranges } from './Video';
import { lasts } from './Tonight';
import { songs } from './songs';

/** What was opened: its library, its row, and the apps that open that library (those running, with their address). */
export interface OpenedItem { kind: string; it: library.TidyItem; apps: { id: string; name: string; url: string }[] }

const FEW = 8;

/** What is missing from a season, among its episodes: each a line in its place. */
type Line = { n: number; ep?: library.TidyEpisode };
const many = (n: number, one: string) => (n === 1 ? `1 ${one}` : `${n.toLocaleString()} ${one}s`);

const seasonOf = (n: number) => (n === 0 ? 'Specials' : n > 0 ? `Season ${n}` : 'Episodes');

export function ItemPage({ o, read, open, reveal, close }: { o: OpenedItem | null; read: (kind: string, id: string) => Promise<library.TidyItemDetail>;
  open: (url: string) => void; reveal?: (path: string) => void; close: () => void }) {
  const [got, setGot] = useState<{ o: OpenedItem; d?: library.TidyItemDetail; why?: string } | null>(null);
  const [all, setAll] = useState(false);
  useEffect(() => {
    setAll(false);
    if (!o) return;
    let on = true;
    read(o.kind, o.it.id).then((d) => { if (on) setGot({ o, d }); }, (e) => { if (on) setGot({ o, why: errorText(e) }); });
    return () => { on = false; };
  }, [o]);
  const now = got && got.o === o ? got : null, d = now?.d, it = o?.it;
  const files = d?.files || [], shown = all ? files : files.slice(0, FEW);
  const named = o?.kind === 'music' ? songs(files.map((f) => f.name)) : null;
  // A film streamed: one line of what its name says, never the name itself nor the size of a few letters (the owner's picture,
  // Dec 24). Its files are listed only when it has more than one version.
  const streamed = o?.kind === 'movies' ? files.filter((f) => f.stream) : [];
  const onlyStream = streamed.length === 1 && !files.some((f) => !f.stream && f.size > 50e6);
  let folder = '';
  // A show: its seasons, each folded with what it has and what it lacks. One missing whole is a line of its own.
  const guide = o?.kind === 'tv' ? d?.guide || [] : [];
  const gaps = new Map((d?.missing || []).map((g) => [g.season, g.episodes]));
  const seasons = guide.length ? [...guide.map((s) => ({ ...s, gone: gaps.get(s.number) || [] })), ...(d?.missing || []).filter((g) => !guide.some((s) => s.number === g.season)).map((g) => ({ number: g.season, episodes: [], size: 0, gone: g.episodes }))]
    .sort((a, b) => (a.number === 0 ? 1 : 0) - (b.number === 0 ? 1 : 0) || a.number - b.number) : [];
  const eps = guide.reduce((t, s) => t + s.episodes.length, 0), streams = guide.reduce((t, s) => t + s.episodes.filter((e) => e.stream).length, 0);
  const facts = d && o && onlyStream ? [filmWords(streamed[0].name), d.genre || '', 'Streamed'].filter(Boolean) : d && o ? [guide.length ? many(eps, 'episode') : '', d.quality || '', d.minutes ? lasts(d.minutes) : '', d.genre || '', o.kind === 'music' && it?.tracks ? many(it.tracks, 'track') : '', guide.length ? '' : d.format || '', guide.length ? (streams === eps ? 'Streamed' : size(guide.reduce((t, s) => t + (s.size || 0), 0))) : size(d.size),
    d.lyrics ? `${d.lyrics.toLocaleString()} with lyrics` : ''].filter(Boolean) : [];
  // A book Calibre-Web has: its own page there has the send button and who it goes to. Handing it the file again would add a second copy.
  const calibre = o?.kind === 'books' && d?.calibre ? o.apps.find((a) => a.id === 'calibre-web') : undefined;
  return (
    <Sheet id="tidyItem" titleId="tidyItemTitle" onClose={close}>
      {o && it && <>
        <div class={'tidyitemhead ' + o.kind}>
          {d?.art ? <img src={d.art} alt="" /> : <span class={'tidyitemnone' + (d || now?.why ? '' : ' waiting')} aria-hidden="true"><LibIcon kind={o.kind} /></span>}
          <div>
            <h2 id="tidyItemTitle">{it.title}</h2>
            <p class="muted">{[it.artist || (it.sub !== it.year ? it.sub : ''), it.year].filter(Boolean).join(' · ')}</p>
            {!!facts.length && <p class="tidyitemfacts muted">{facts.map((f, i) => [i ? ' ' : '', <span key={f}>{f}{i < facts.length - 1 ? ' ·' : ''}</span>])}</p>}
          </div>
        </div>
        {now?.why && <p class="warn" role="alert">{now.why}</p>}
        {d?.unreadable && <p class="warn">{files.length > 1 ? 'A video here won’t open' : 'This video won’t open'}</p>}
        {!!seasons.length && <div class="tidyseasons">
          {seasons.map((s) => {
            const lines: Line[] = [...s.episodes.map((ep) => ({ n: ep.number, ep })), ...s.gone.map((n) => ({ n }))].sort((a, b) => a.n - b.n);
            return (
              <details key={s.number} name="tidyseason" open={seasons.length === 1}>
                <summary><strong>{seasonOf(s.number)}</strong>
                  <span class={s.gone.length ? 'warn' : 'muted'} title={s.gone.length ? `Missing ${ranges(s.gone)}` : undefined}>{s.gone.length ? `${s.gone.length} missing` : many(s.episodes.length, 'episode')}</span></summary>
                <ol>{lines.map(({ n, ep }) => (
                  <li key={n} class={ep ? '' : 'gone'} title={ep?.file.slice(ep.file.lastIndexOf('/') + 1)}>
                    <span class="tidyepn">{ep?.to ? `${n}–${ep.to}` : n}</span>
                    <span class="grow">{ep?.title || (ep?.to ? `Episodes ${n} and ${ep.to}` : `Episode ${n}`)}</span>
                    {ep ? (!ep.stream && ep.size ? <span class="muted">{size(ep.size)}</span> : streams < eps && <span class="muted">Stream</span>) : <span class="warn">Missing</span>}
                  </li>
                ))}</ol>
              </details>
            );
          })}
        </div>}
        {!seasons.length && !!d?.missing?.length && (
          <ul class="tidyitemgaps" aria-label="Missing episodes">
            {d.missing.map((g) => <li key={g.season}><span>{seasonOf(g.season)}</span><span class="warn">Missing {ranges(g.episodes)}</span></li>)}
          </ul>
        )}
        {!seasons.length && !onlyStream && files.length > 1 && (
          <ul class="tidyitemfiles" aria-label={named?.size ? 'Songs' : 'Files'}>
            {shown.map((f) => {
              const cut = f.name.lastIndexOf('/'), dir = cut < 0 ? '' : f.name.slice(0, cut), head = dir !== folder && dir, song = named?.get(f.name);
              folder = dir;
              return <>{head && <li class="tidyitemdir" key={'d' + f.name}>{dir}</li>}<li key={f.name} class={song ? 'song' : ''}>{song?.n && <span class="tidyepn">{song.n}</span>}<span class="name" title={f.name}>{song?.title || f.name.slice(cut + 1)}</span><span class="muted">{f.stream ? 'Stream' : size(f.size)}</span></li></>;
            })}
          </ul>
        )}
        {!seasons.length && files.length > FEW && !all && <button type="button" class="linkbtn tidyitemall" onClick={() => setAll(true)}>Show all {files.length.toLocaleString()}</button>}
        {!seasons.length && all && !!d?.more && <p class="muted">And {many(d.more, 'more file')}</p>}
        <div class="actions">
          <button type="button" class="small" onClick={close}>Close</button>
          {d && reveal && <button type="button" class="small" onClick={() => reveal(d.folder)}>{showIn}</button>}
          {calibre && <button type="button" class="primary small" title="In Calibre-Web" onClick={() => open(`${calibre.url.replace(/\/+$/, '')}/book/${d!.calibre}`)}>Send to Kindle</button>}
          {o.apps.map((a, i) => <button key={a.id} type="button" class={i || calibre ? 'small' : 'primary small'} onClick={() => open(a.url)}>Open {a.name}</button>)}
        </div>
      </>}
    </Sheet>
  );
}
