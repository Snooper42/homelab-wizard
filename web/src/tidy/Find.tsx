// One search over every library, on Library's front page: is it here, and where. Read only; a find opens its own page.
import { useEffect, useState } from 'preact/hooks';
import type { TidyActions, TidyTab } from './types';
import { names, shown, standing } from './words';
import { LibIcon } from './shared';
import { Cover, findIn } from './Table';

/** How many of a library's finds show before Show all. */
const FEW = 4;

export function FindBox({ query, set }: { query: string; set: (q: string) => void }) {
  return (
    <label class="catfind"><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="8" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>
      <input type="search" placeholder="Find anything" aria-label="Find in every library" value={query}
        onInput={(e) => set(e.currentTarget.value)} onKeyDown={(e) => { if (e.key === 'Escape' && query) { e.stopPropagation(); set(''); } }} /></label>
  );
}

/** What each library has of it, as each answers: a big one's first read takes a while, and holds up none of the others. */
export function Found({ d, act, query, pick }: { d: library.TidyUp; act: TidyActions; query: string; pick: (t: TidyTab) => void }) {
  // One that's away or not set up has nothing to read, and isn't said to be without it.
  const kinds = shown(d).filter((k) => !standing(d, k));
  const [got, setGot] = useState<{ query: string; by: Record<string, library.TidyItems | null> }>({ query: '', by: {} });
  useEffect(() => {
    let on = true;
    const t = window.setTimeout(() => {
      setGot({ query, by: {} });
      const put = (k: string, r: library.TidyItems | null) => { if (on) setGot((g) => ({ query, by: { ...g.by, [k]: r } })); };
      for (const k of kinds) act.items!(k, query, 'title', 0, FEW, '').then((r) => put(k, r), () => put(k, null));
    }, 200);
    return () => { on = false; window.clearTimeout(t); };
  }, [query, kinds.join()]);
  const now = got.query === query ? got.by : {};
  const waiting = kinds.filter((k) => !(k in now));
  const failed = kinds.filter((k) => now[k] === null);
  const some = kinds.filter((k) => now[k]?.total);
  return (
    <div class="tidyfound" aria-busy={!!waiting.length}>
      {some.map((k) => {
        const r = now[k]!;
        return (
          <section key={k} aria-label={names[k]}>
            <h3><LibIcon kind={k} />{names[k]}{r.total > r.items.length && <button type="button" class="linkbtn" onClick={() => { findIn(k, query); pick(k as TidyTab); }}>Show all {r.total.toLocaleString()}</button>}</h3>
            <ul>
              {r.items.map((it) => (
                <li key={it.id}><button type="button" onClick={() => act.openItem?.(k, it)}>
                  {it.cover && <Cover kind={k} it={it} act={act} />}
                  <span><strong>{it.title}</strong>{it.sub && <span class="muted">{it.sub}</span>}</span>
                </button></li>
              ))}
            </ul>
          </section>
        );
      })}
      <p class="muted" role="status">{waiting.length ? 'Looking…' : [some.length ? '' : `Nothing matches “${query}”.`, failed.length ? `Couldn't read ${failed.map((k) => names[k]).join(', ')}.` : ''].filter(Boolean).join(' ')}</p>
    </div>
  );
}
