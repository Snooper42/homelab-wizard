// Tonight: three films or shows nobody here has watched, by how long there is and by mood. Each opens its page, where the
// app that plays it is a button away. Read only. No Jellyfin, or nothing unwatched: no card.
import { useEffect, useRef, useState } from 'preact/hooks';
import type { TidyActions } from './types';
import { Card, CardHead } from '../parts/Card';
import { LibIcon } from './shared';
import { keep, kept } from './tonightKept';
import { arrive } from '../finances/ui/steady';
import { lastSeen, seen } from '../parts/lastSeen';

const TIMES: [number, string][] = [[0, 'Any length'], [45, 'Under 45 min'], [90, 'Under 90 min'], [120, 'Under 2 hours']];
export const lasts = (m: number) => (m < 60 ? `${m} min` : m % 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${m / 60} h`);
const idOf = (p: library.TidyPick) => `${p.kind}/${p.item.id}`;

export function Tonight({ act }: { act: TidyActions }) {
  const [want, setWant] = useState(kept);
  const [got, setGot] = useState(() => lastSeen<library.TidyTonight | null>('tonight', null));
  const [busy, setBusy] = useState(false);
  const shown = useRef<string[]>([]), asked = useRef(0), drawn = useRef(false);
  const ask = async (next: typeof want, tries = 0) => {
    if (!act.tonight) return;
    const mine = ++asked.current;
    // Dimmed for what was pressed, not for a look at what's new as the page opens.
    if (drawn.current) setBusy(true);
    let r = await act.tonight(next.minutes, next.mood, shown.current);
    // All of them seen: round again from the start.
    if (!r?.picks.length && shown.current.length && !r?.reading) { shown.current = []; r = await act.tonight(next.minutes, next.mood, []); }
    if (mine !== asked.current) return;
    setBusy(false);
    // Jellyfin is read behind the page the first time: asked again a few times, then left for the next visit.
    if (r?.reading) { if (tries < 5) setTimeout(() => { if (mine === asked.current) ask(next, tries + 1); }, 2000); return; }
    if (r) { seen('tonight', r); shown.current = [...shown.current, ...r.picks.map(idOf)]; if (drawn.current) setGot(r); else arrive(document.getElementById('tidyRoot'), () => setGot(r)); drawn.current = true; }
  };
  useEffect(() => { ask(want); return () => { asked.current++; }; }, []);
  const pick = (part: Partial<typeof want>) => { const next = { ...want, ...part }; setWant(next); keep(next); shown.current = []; ask(next); };
  // Nothing to offer at all: no card. Nothing for this time and mood: it stays, to pick another.
  if (!got || (!got.picks.length && !want.minutes && !want.mood)) return null;
  const moods = want.mood && !got.moods.includes(want.mood) ? [want.mood, ...got.moods] : got.moods;
  const others = got.more || shown.current.length > got.picks.length;
  return (
    <Card kind="tidytonight" id="tidyTonight">
      <CardHead title="Tonight">
        <span class="tidytonightpick">
          <select aria-label="How long" value={String(want.minutes)} onChange={(e) => pick({ minutes: +e.currentTarget.value })}>{TIMES.map(([m, t]) => <option key={m} value={String(m)}>{t}</option>)}</select>
          <select aria-label="Mood" value={want.mood} onChange={(e) => pick({ mood: e.currentTarget.value })}><option value="">Any mood</option>{moods.map((m) => <option key={m} value={m}>{m}</option>)}</select>
        </span>
      </CardHead>
      {got.picks.length ? <ul aria-busy={busy}>
        {got.picks.map((p) => (
          <li key={idOf(p)}>
            <button type="button" onClick={() => act.openItem?.(p.kind, p.item)}>
              {p.art ? <img src={p.art} alt="" /> : <span class="tidytonightnone" aria-hidden="true"><LibIcon kind={p.kind} /></span>}
              <span class="tidytonightwords"><strong>{p.item.title}</strong>
                <span class="muted">{(() => { const what = p.kind === 'tv' ? 'Show' : p.item.year || p.item.sub; return p.minutes ? <>{what && <span class="tidytonightyear">{what} · </span>}{lasts(p.minutes)}</> : what; })()}</span>
                {p.genre && <span class="muted">{p.genre}</span>}</span>
            </button>
          </li>
        ))}
      </ul> : <p class="muted">Nothing unwatched fits</p>}
      {others && !!got.picks.length && <button type="button" class="linkbtn" disabled={busy} title="Nobody here has watched these" onClick={() => ask(want)}>Show others</button>}
    </Card>
  );
}
