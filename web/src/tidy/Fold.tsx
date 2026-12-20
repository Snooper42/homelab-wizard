// A box of rows folded to one line (the owner, Dec 20: To do "would just always hang around"): its name, a few grey words,
// and Show; opened, its rows sit under that line in the same box. Each fold remembers how it was left on this Mac.
import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';

const key = (id: string) => 'tidy.fold.' + id;
function read(id: string): boolean {
  try { return localStorage.getItem(key(id)) === 'open'; } catch { return false; }
}
function keep(id: string, open: boolean) {
  try { localStorage.setItem(key(id), open ? 'open' : 'closed'); } catch { /* a private window keeps nothing */ }
}

export function Fold({ id, head, sub, foot, children }: { id: string; head: string; sub?: ComponentChildren; foot?: ComponentChildren; children: ComponentChildren }) {
  const [open, setOpen] = useState(() => read(id));
  const flip = () => { keep(id, !open); setOpen(!open); };
  return (
    <section class={'setgroup tidyfold' + (open ? ' open' : '')} id={id}>
      <div class="setbox">
        <button type="button" class="boxrow tidyfoldhead" aria-expanded={open} aria-controls={id + 'Rows'} onClick={flip}>
          <svg class="tidyfoldarrow" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
          <span class="boxname"><strong>{head}</strong>{sub && <span class="muted tidyfoldsub">{sub}</span>}</span>
          <span class="boxend tidyfoldshow">{open ? 'Hide' : 'Show'}</span>
        </button>
        {open && <div id={id + 'Rows'} class="tidyfoldrows">{children}</div>}
      </div>
      {open && foot && <div class="boxfoot">{foot}</div>}
    </section>
  );
}
