// A box of rows folded to one line (the owner, Dec 20: To do "would just always hang around"): its name, a few grey words,
// and Show; opened, its rows sit under that line in the same box. Each fold remembers how it was left on this Mac.
import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { BoxRow, type BoxRowProps } from '../settings/Box';

const key = (id: string) => 'tidy.fold.' + id;
function read(id: string): boolean {
  try { return localStorage.getItem(key(id)) === 'open'; } catch { return false; }
}
function keep(id: string, open: boolean) {
  try { localStorage.setItem(key(id), open ? 'open' : 'closed'); } catch { /* a private window keeps nothing */ }
}

export function Fold({ id, kind, head, sub, foot, children }: { id: string; kind?: string; head: string; sub?: ComponentChildren; foot?: ComponentChildren; children: ComponentChildren }) {
  const [open, setOpen] = useState(() => read(id));
  const flip = () => { keep(id, !open); setOpen(!open); };
  return (
    <section class={'setgroup tidyfold' + (kind ? ' ' + kind : '') + (open ? ' open' : '')} id={id}>
      <div class="setbox">
        <button type="button" class="boxrow tidyfoldhead" aria-expanded={open} aria-controls={id + 'Rows'} onClick={flip}>
          <svg class="tidyfoldarrow" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
          <span class="boxname"><strong>{head}</strong>{sub && <span class="muted tidyfoldsub">{sub}</span>}</span>
          <span class="boxend tidyfoldshow">{open ? 'Hide' : 'Show'}</span>
        </button>
        {open && <ul id={id + 'Rows'} class="tidyfoldrows">{children}</ul>}
      </div>
      {open && foot && <div class="boxfoot">{foot}</div>}
    </section>
  );
}

/** One of a fold's rows: a list item, its name the row's title (a link to its page, with `open`). */
export const FoldRow = ({ name, open, ...p }: BoxRowProps & {
  /** The name opens the thing's own page (a link, by click or Return); the row's buttons still only do the thing. */
  open?: { label: string; go: () => void } }) => (
  <li><BoxRow {...p} name={open
    ? <strong class="tidyname" role="link" tabIndex={0} title={open.label} onClick={open.go} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); open.go(); } }}>{name}</strong>
    : <strong>{name}</strong>} /></li>
);
