// Keep or let go: what nobody here has watched, one at a time, the biggest first. Swiped or pressed, an answer is only a
// mark: the host's Needs you puts what was let go in the Trash. No Jellyfin, or nothing unwatched: no card.
import { useEffect, useRef, useState } from 'preact/hooks';
import { diskBytes } from '../format';
import { Card } from '../parts/Card';
import { Sheet } from '../parts/Sheet';
import type { TidyActions } from './types';
import { arrive } from '../finances/ui/steady';
import { lastSeen, seen } from '../parts/lastSeen';
import { LibIcon } from './shared';
import { lasts } from './Tonight';

const FAR = 90; // how far a swipe goes before it is an answer
const keyOf = (p: library.TidyPick) => `${p.kind}/${p.item.id}`;

export function LetGo({ act }: { act: TidyActions }) {
  const [got, setGot] = useState(() => lastSeen<library.TidyLetGo | null>('letGo', null));
  const [done, setDone] = useState<{ pick: library.TidyPick; go: boolean }[]>([]);
  const [open, setOpen] = useState(false);
  const live = useRef(true), past = useRef<library.TidyPick[]>([]);
  const load = async (tries = 0) => {
    const r = await act.letGo?.list();
    if (!live.current || !r) return;
    // Jellyfin is read behind the page the first time: asked again a few times, then left for the next visit.
    if (r.reading) { if (tries < 5) setTimeout(() => { if (live.current) load(tries + 1); }, 2000); return; }
    seen('letGo', r);
    arrive(document.getElementById('tidyRoot'), () => setGot(r));
  };
  useEffect(() => { live.current = true; load(); return () => { live.current = false; }; }, []);
  useEffect(() => { if (open) document.getElementById('tidyLetGo')!.hidden = false; }, [open]);
  if (!got || (!got.left && !open)) return null;
  const answered = new Set(done.map((x) => keyOf(x.pick)));
  const cards = got.cards.filter((p) => !answered.has(keyOf(p)));
  const left = Math.max(0, got.left - done.length);
  const size = Math.max(0, got.size - done.reduce((n, x) => n + (x.pick.item.size || 0), 0));
  const decide = async (pick: library.TidyPick, go: boolean) => {
    if (!(await act.letGo!.decide(pick.kind, pick.item.id, go ? 'go' : 'keep'))) return;
    past.current.push(pick);
    const next = [...done, { pick, go }];
    // This page of them is through: the next one, counted afresh.
    if (cards.length <= 1 && got.left > next.length) { setDone([]); await load(); } else setDone(next);
  };
  const back = async () => {
    const last = past.current[past.current.length - 1];
    if (!last || !(await act.letGo!.decide(last.kind, last.item.id, ''))) return;
    past.current.pop();
    // One from the page before: counted afresh, it comes back with them.
    if (done.length) setDone(done.slice(0, -1)); else await load();
  };
  const close = () => { setOpen(false); setDone([]); past.current = []; act.letGo!.changed(); load(); };
  const going = [...got.going.map((g) => g.size), ...done.filter((x) => x.go).map((x) => x.pick.item.size || 0)];
  return (
    <>
      {left > 0 && <Card kind="tidyletgo" id="tidyLetGoCard">
        <div class="tidyletgoline">
          <div><h2>Keep or let go</h2><p class="muted" title="Films and shows here a month or more that nobody has watched">{left.toLocaleString()} unwatched · {diskBytes(size)}</p></div>
          <button type="button" class="small" onClick={() => setOpen(true)}>Go through</button>
        </div>
      </Card>}
      {open && <Sheet id="tidyLetGo" titleId="tidyLetGoTitle" onClose={close}>
        <h2 id="tidyLetGoTitle">Keep or let go</h2>
        {cards.length ? <One key={keyOf(cards[0])} p={cards[0]} next={cards[1]} answer={(go) => decide(cards[0], go)} /> : <p class="tidyletgonone">All gone through</p>}
        <p class="muted tidyletgosum" role="status">{[left ? `${left.toLocaleString()} left` : '', going.length ? `${going.length.toLocaleString()} to let go · ${diskBytes(going.reduce((a, b) => a + b, 0))}` : ''].filter(Boolean).join(' · ') || '\u00a0'}</p>
        <div class="actions">
          <button type="button" class="linkbtn" disabled={!past.current.length} onClick={back}>Undo last</button>
          <button type="button" class="small" onClick={() => { document.getElementById('tidyLetGo')!.hidden = true; }}>Done</button>
        </div>
      </Sheet>}
    </>
  );
}

/** One of them: the cover, what it is, and the two answers. A swipe left lets it go, right keeps it. */
function One({ p, next, answer }: { p: library.TidyPick; next?: library.TidyPick; answer: (go: boolean) => Promise<void> }) {
  const [x, setX] = useState(0);
  const [busy, setBusy] = useState(false);
  const from = useRef<{ x: number; id: number } | null>(null);
  const say = async (go: boolean) => { if (busy) return; setBusy(true); await answer(go); setBusy(false); setX(0); };
  const drop = (e: PointerEvent) => {
    if (from.current?.id !== e.pointerId) return;
    from.current = null;
    if (Math.abs(x) >= FAR && e.type === 'pointerup') say(x < 0); else setX(0);
  };
  const facts = [p.kind === 'tv' ? 'Show' : p.item.year || '', p.minutes ? lasts(p.minutes) : '', p.genre || ''].filter(Boolean).join(' · ');
  return (
    <>
      <div class="tidyletgoart">
        {next?.art && <img class="under" src={next.art} alt="" aria-hidden="true" />}
        <div class={'tidyletgocard' + (x ? ' moving' : '')} style={x ? { transform: `translateX(${x}px) rotate(${x / 28}deg)` } : undefined}
          onPointerDown={(e) => { if (busy || e.button) return; from.current = { x: e.clientX, id: e.pointerId }; e.currentTarget.setPointerCapture(e.pointerId); }}
          onPointerMove={(e) => { if (from.current?.id === e.pointerId) setX(e.clientX - from.current.x); }}
          onPointerUp={drop} onPointerCancel={drop}>
          {p.art ? <img src={p.art} alt="" draggable={false} /> : <span class="tidyletgoblank" aria-hidden="true"><LibIcon kind={p.kind} /></span>}
          {Math.abs(x) >= FAR / 2 && <span class={'tidyletgosay ' + (x < 0 ? 'go' : 'keep')} aria-hidden="true">{x < 0 ? 'Let go' : 'Keep'}</span>}
        </div>
      </div>
      <div class="tidyletgowhat"><strong>{p.item.title}</strong><span class="muted">{facts}</span><span>{diskBytes(p.item.size || 0)}</span></div>
      <div class="tidyletgopick">
        <button type="button" class="small" disabled={busy} onClick={() => say(true)}>Let go</button>
        <button type="button" class="primary small" disabled={busy} onClick={() => say(false)}>Keep</button>
      </div>
    </>
  );
}
