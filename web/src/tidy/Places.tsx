import { useEffect, useState } from 'preact/hooks';
import { thisMachine } from '../core';
import { hostOnlyWords } from '../mirror';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Widget } from '../finances/ui/Widget';
import type { TidyActions, TidyJob } from './types';
import { count, names, size } from './words';
import { Go, LibIcon, OnHost } from './shared';

/** What a library's folders are, counted: artists in music, films, shows, authors. */
const shelfUnit: Record<string, [string, string]> = { music: ['artist', 'artists'], movies: ['film', 'films'], tv: ['show', 'shows'], books: ['author', 'authors'], audiobooks: ['author', 'authors'], comics: ['series', 'series'] };
const kindWords: Record<string, string> = { music: 'music', movies: 'films', tv: 'TV', books: 'books', audiobooks: 'audiobooks', comics: 'comics' };
const listWords = (w: string[]) => w.length < 2 ? w.join('') : w.slice(0, -1).join(', ') + ' and ' + w[w.length - 1];

/** Where should your libraries live?: this computer's disk and each drive plugged in (its space, what's on it), or
 * another folder; then where each library would be on the one picked, and Use it. Saving keeps MEDIA_ROOT and runs
 * homelab fix, which lists the apps that read the libraries and recreates them once, after asking. Nothing is moved. */
export function PlacesWidget({ d, job, act, first }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; first: boolean }) {
  const [drives, setDrives] = useState<library.TidyDriveChoice[] | null>(null);
  const [picked, setPicked] = useState('');
  const [place, setPlace] = useState<library.TidyPlace | null>(null);
  useEffect(() => {
    act.drives().then((ds) => {
      setDrives(ds);
      // The one they're on, else one with libraries already, else the roomiest drive plugged in, else this computer.
      const pick = ds.find((x) => x.current) || ds.find((x) => x.found.length && !x.backups) || [...ds].filter((x) => !x.internal && !x.backups).sort((a, b) => b.free - a.free)[0] || ds[0];
      if (pick) setPicked(pick.root);
    }).catch(() => setDrives([]));
  }, []);
  useEffect(() => {
    setPlace(null);
    if (picked) act.place(picked).then(setPlace).catch(() => setPlace(null));
  }, [picked]);
  const label = (x: library.TidyDriveChoice) => x.internal ? thisMachine : x.name;
  const chosen = drives?.find((x) => x.root === picked);
  const other = async () => {
    const p = await act.pickMediaFolder?.();
    if (!p) return;
    if (!drives?.some((x) => x.root === p)) setDrives([...(drives || []), { root: p, name: p.split(/[\\/]/).filter(Boolean).pop() || p, internal: false, free: 0, total: 0, found: [] }]);
    setPicked(p);
  };
  const note = (x: library.TidyDriveChoice) => {
    const free = x.total ? `${size(x.free)} free. ` : '';
    if (x.backups) return 'Duplicati backs up to it, so your libraries stay off it';
    if (x.current) return `${free}Your libraries are here now`;
    if (x.found.length) return `${free}Your ${listWords(x.found.map((k) => kindWords[k]))} ${x.found.length === 1 && (x.found[0] === 'music' || x.found[0] === 'tv') ? 'is' : 'are'} already here`;
    if (x.internal) return `${free}No drive needed`;
    return x.total ? `${free}Nothing here yet` : 'A folder you chose';
  };
  return (
    <Widget title="Where should your libraries live?" span="all" kind="tidyplaces">
      <p class="muted tidyinboxlead">{first ? "Pick the drive for your music, films, shows, books, audiobooks, and comics. The homelab looks for libraries already on it, and files everything new there. You can change this later." : 'Pick the drive or folder for your music, films, shows, books, audiobooks, and comics. Nothing is moved or copied: the homelab and your apps look there from now on.'}</p>
      {!drives ? <Empty>Looking at your drives…</Empty> : (
        <div class="tidydrives" role="radiogroup" aria-label="Where your libraries live">
          {drives.map((x) => (
            <button key={x.root} role="radio" aria-checked={x.root === picked} class={'tidydrive' + (x.root === picked ? ' picked' : '')} disabled={x.backups} onClick={() => setPicked(x.root)}>
              <LibIcon kind={x.internal ? 'machine' : 'drive'} />
              <span class="tidydrivetext">
                <strong>{label(x)}</strong>
                <span class="muted">{x.internal ? `This computer's own disk${x.total ? ' · ' + size(x.total) : ''}` : x.total ? `Drive · ${size(x.total)}` : x.root}</span>
                {!!x.total && <span class="tidydrivebar" aria-hidden="true"><span style={{ width: `${Math.round(100 * (x.total - x.free) / x.total)}%` }} /></span>}
                <span class="tidydrivenote">{note(x)}</span>
              </span>
            </button>
          ))}
          <button class="tidydrive" onClick={other} disabled={!act.pickMediaFolder}>
            <LibIcon kind="folder" />
            <span class="tidydrivetext"><strong>Another folder…</strong><span class="muted">A folder on any drive, or on the network</span><span class="tidydrivenote">{act.pickMediaFolder ? 'For a NAS, or one folder for everything' : hostOnlyWords}</span></span>
          </button>
        </div>
      )}
      {chosen && place && (
        <>
          <h3 class="tidyplacehead">On {label(chosen)}, each library goes here</h3>
          <Rows kind="fx-rows tidytodo">
            {place.libraries.map((s) => (
              <Row key={s.kind} lead={<LibIcon kind={s.kind} />} title={names[s.kind]}
                sub={`${s.folder} · ${s.own ? 'kept where you set it in Settings' : !s.found ? 'new: made when the first one arrives' : s.calibre ? `a Calibre library, ${count(s.items, 'author')}` : s.items ? `found ${count(s.items, shelfUnit[s.kind][0], shelfUnit[s.kind][1])}` : 'found, empty'}`} />
            ))}
          </Rows>
        </>
      )}
      <div class="tidyplacego">
        {chosen?.current ? <span class="muted">Your libraries are here now.</span>
          : !act.useMediaRoot ? <OnHost />
          : <Go primary label={chosen ? `Use ${label(chosen)}` : 'Use it'} job={job} onClick={() => chosen && act.useMediaRoot?.(chosen.root, label(chosen))} />}
        {!first && <button class="small" onClick={() => act.places(false)}>{chosen?.current ? 'Close' : 'Cancel'}</button>}
      </div>
      {!chosen?.current && <p class="muted tidyplacenote">{d.neverHere ? 'Downloads and photos go there too. The apps that use them start or restart once.' : 'The apps that read the libraries restart once. Nothing is moved or copied.'}</p>}
    </Widget>
  );
}
