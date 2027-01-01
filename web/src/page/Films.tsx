// Try one film (Decypharr's page, Play without Decypharr): a film goes to the homelab's own player and comes back, one at a
// time. It opens at the ones the homelab plays already, so the way back is the first thing there.
import { useEffect, useRef, useState } from 'preact/hooks';
import { Sheet } from '../parts/Sheet';
import type { FilmsDo } from './types';

const sheet = () => document.getElementById('filmsSheet');

export const openFilms = () => { const s = sheet(); if (s) s.hidden = false; };
const close = () => { const s = sheet(); if (s) s.hidden = true; };

const why = (e: unknown) => String((e as Error)?.message || e);

export function Films({ on }: { on: FilmsDo }) {
  const [words, setWords] = useState('');
  const [asked, setAsked] = useState(''); // what the list answers
  const [found, setFound] = useState<links.Films | null>(null);
  const [busy, setBusy] = useState(''); // 'find', or the path being changed
  const [said, setSaid] = useState<{ film: string; own: boolean } | null>(null);
  const [error, setError] = useState('');
  // The newest look counts: a name typed while the library is still being read is looked for at once.
  const nth = useRef(0), changes = useRef(false);
  const look = async (w: string) => {
    const mine = ++nth.current;
    setBusy('find'); setError('');
    let got: links.Films | null = null;
    try { got = await on.find(w); } catch { /* said below */ }
    if (mine !== nth.current) return;
    setFound(got); setAsked(w); setBusy('');
    if (!got) setError('The library can’t be read right now.');
  };
  // The library is read when the sheet opens, not with the page.
  const first = useRef(look);
  first.current = look;
  useEffect(() => {
    const s = sheet()!;
    let shown = !s.hidden;
    const seen = new MutationObserver(() => {
      if (shown === !s.hidden) return;
      shown = !s.hidden;
      // Closed while a film goes, it says so when opened again.
      if (shown && !changes.current) { setWords(''); setSaid(null); setFound(null); void first.current(''); }
    });
    seen.observe(s, { attributes: true, attributeFilter: ['hidden'] });
    return () => seen.disconnect();
  }, []);
  const go = async (f: links.Film) => {
    changes.current = true; setBusy(f.path); setError(''); setSaid(null);
    try {
      await (f.own ? on.back(f) : on.move(f));
      setFound((v) => v && { ...v, films: v.films.map((x) => (x.path === f.path ? { ...x, own: !f.own } : x)) });
      setSaid({ film: f.name, own: !f.own });
    } catch (e) { setError(why(e)); }
    changes.current = false; setBusy('');
  };
  const changing = !!busy && busy !== 'find';
  return (
    <Sheet id="filmsSheet" titleId="filmsTitle">
      <div class="row sheethead"><h2 id="filmsTitle">Try one film</h2><button type="button" class="btn" data-closes onClick={close}>Done</button></div>
      <form class="filmsfind" onSubmit={(e) => { e.preventDefault(); if (!changing && words.trim()) { setSaid(null); void look(words.trim()); } }}>
        <input class="search" type="search" aria-label="Film or episode" placeholder="Film or episode" value={words} enterkeyhint="search" autocomplete="off" onInput={(e) => setWords(e.currentTarget.value)} />
        <button type="submit" class="btn" disabled={changing || !words.trim()}>Find</button>
      </form>
      <div aria-live="polite">
        {said && <div class="filmssaid"><strong>{said.own ? `${said.film} plays without Decypharr` : `Decypharr plays ${said.film} again`}</strong>
          {said.own && <span class="muted">Play it in Infuse and in Jellyfin, skip ahead twice, and stop.</span>}</div>}
        {busy === 'find' && <p class="muted">Looking…</p>}
      </div>
      {error && <p class="bad" role="alert">{error}</p>}
      {busy !== 'find' && found && (found.films.length ? <ul class="filmslist">
        {found.films.map((f) => (
          <li key={f.path}>
            <span class="filmsname"><strong>{f.name}</strong><span class="muted">{f.own ? 'Without Decypharr' : 'Decypharr'}</span></span>
            <button type="button" class="small" disabled={!!busy} aria-label={`${f.own ? 'Take back' : 'Try'} ${f.name}`} onClick={() => void go(f)}>
              {busy === f.path ? (f.own ? 'Taking back…' : 'Trying…') : f.own ? 'Take it back' : 'Try it'}</button>
          </li>
        ))}
      </ul> : <p class="muted">{asked ? 'Not found' : 'No films tried yet'}</p>)}
      {busy !== 'find' && !!found?.more && <p class="muted">{found.more} more. Type more of the name.</p>}
    </Sheet>
  );
}
