// A box of rows folded to one line (the owner, Dec 20: To do "would just always hang around"): its name, a few grey words,
// and Show; opened, its rows sit under that line in the same box. Each fold remembers how it was left on this Mac.
import type { ComponentChildren } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { BoxRow, type BoxRowProps } from '../settings/Box';

const key = (id: string) => 'tidy.fold.' + id;
function read(id: string): boolean {
  try { return localStorage.getItem(key(id)) === 'open'; } catch { return false; }
}
function keep(id: string, open: boolean) {
  try { localStorage.setItem(key(id), open ? 'open' : 'closed'); } catch { /* a private window keeps nothing */ }
}

// A fold asked to open from elsewhere (a number tapped): this once, so how it was left still holds the next time.
const asked = new Set<string>();
const here = new Map<string, () => void>();
/** Opens a fold and brings it into view, now or as soon as its page is drawn. */
export function openFold(id: string) {
  asked.add(id);
  here.get(id)?.();
}

export function Fold({ id, kind, head, sub, peek, still, alone, tools, foot, children }: { id: string; kind?: string; head: string; sub?: ComponentChildren;
  /** The grey words are only a look at what's inside: gone once open, where the rows say them. */
  peek?: boolean;
  /** Always open, its name a heading: on a page of its own (History) there is nothing to fold it out of the way of. */
  still?: boolean;
  /** The page's only list: its name isn't said again under the page's. */
  alone?: boolean;
  /** Over the rows once open: what picks which are listed. */
  tools?: ComponentChildren; foot?: ComponentChildren; children: ComponentChildren }) {
  const [open, setOpen] = useState(() => read(id));
  const box = useRef<HTMLElement>(null);
  useEffect(() => {
    const show = () => {
      // One already gone from the page leaves it to the one that takes its place.
      if (!box.current?.isConnected || !asked.delete(id)) return;
      setOpen(true);
      requestAnimationFrame(() => document.getElementById(id)?.scrollIntoView({ block: 'start', behavior: 'smooth' }));
    };
    here.set(id, show);
    show();
    return () => { if (here.get(id) === show) here.delete(id); };
  }, [id]);
  if (still) return (
    <section class={'setgroup tidyfold open still' + (kind ? ' ' + kind : '')} id={id} ref={box} aria-label={head}>
      {!alone && <h2 class="tidystillhead">{head}</h2>}
      <div class="setbox"><ul id={id + 'Rows'} class="tidyfoldrows">{children}</ul></div>
    </section>
  );
  const flip = () => { keep(id, !open); setOpen(!open); };
  return (
    <section class={'setgroup tidyfold' + (kind ? ' ' + kind : '') + (open ? ' open' : '')} id={id} ref={box}>
      <div class="setbox">
        <button type="button" class="boxrow tidyfoldhead" aria-expanded={open} aria-controls={id + 'Rows'} onClick={flip}>
          <svg class="tidyfoldarrow" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
          <span class="boxname"><strong>{head}</strong>{sub && !(peek && open) && <span class="muted tidyfoldsub">{sub}</span>}</span>
          <span class="boxend tidyfoldshow">{open ? 'Hide' : 'Show'}</span>
        </button>
        {open && tools && <div class="tidyfoldtools">{tools}</div>}
        {open && <ul id={id + 'Rows'} class="tidyfoldrows">{children}</ul>}
      </div>
      {open && foot && <div class="boxfoot">{foot}</div>}
    </section>
  );
}

/** A small heading over some of a fold's rows: a day, or what kind of thing they are. */
export const FoldGroup = ({ name }: { name: string }) => <li class="tidygroup"><h3>{name}</h3></li>;

/** One of a fold's rows: a list item, its name the row's title (a link to its page, with `open`). */
export const FoldRow = ({ name, open, ...p }: BoxRowProps & {
  /** The name opens the thing's own page (a link, by click or Return); the row's buttons still only do the thing. */
  open?: { label: string; go: () => void } }) => (
  <li><BoxRow {...p} name={open
    ? <strong class="tidyname" role="link" tabIndex={0} title={open.label} onClick={open.go} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); open.go(); } }}>{name}</strong>
    : <strong>{name}</strong>} /></li>
);
