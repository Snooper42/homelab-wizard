// The mark on each of Home's cards, and what it opens (the owner, Dec 26: no words beside the mark; a click on it says what
// is wrong, with one press that fixes it or a way further in). One small panel under the mark, the same on every device.
import { type ComponentChildren } from 'preact';
import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { mayChange } from '../core';
import { AppMark } from './AppMark';
import { putInside } from './place';
import { fromFront, toFront } from './topLayer';
import { type State, StateMark } from './StateMark';
import { Icon } from '../Icon';

export interface Trouble {
  key: string;
  name: string;
  /** Two or three words: Stopped, Not copied yet. */
  why: string;
  /** The rest, on hover. */
  tip?: string;
  tone?: State;
  /** Its app, for the logo. */
  app?: string;
  /** One press that puts it right, only where this device may make changes. */
  fix?: { label: string; run: () => unknown };
  /** Where there is more to see: the name leads there. */
  open?: () => void;
  /** Puts it away until something new goes wrong. */
  hide?: () => void;
}

interface Props {
  /** The card's name: Apps. */
  of: string;
  state: State;
  rows: Trouble[];
  /** What to say with nothing wrong, under All good. */
  good?: ComponentChildren;
  /** One press for all of them. */
  all?: { label: string; run: () => unknown };
  /** The card's own page. */
  more?: { label: string; go: () => void };
}

const most = 5;

export function StateButton({ of, state, rows, good, all, more }: Props) {
  const [open, setOpen] = useState(false);
  const at = useRef<HTMLButtonElement>(null), box = useRef<HTMLDivElement>(null);
  const close = (back = false) => { setOpen(false); if (back) at.current?.focus(); };
  const place = () => {
    const b = at.current?.getBoundingClientRect(), p = box.current;
    if (b && p) putInside(p, b.right - p.getBoundingClientRect().width + 6, b.bottom + 6, b.top - 6);
  };
  useLayoutEffect(() => {
    const p = box.current;
    if (!open || !p) return;
    toFront(p);
    place();
    p.focus({ preventScroll: true });
    return () => fromFront(p);
  }, [open]);
  // What it lists changed under it (an app came up): it stays whole beside its mark.
  useLayoutEffect(() => { if (open) place(); });
  // Before it is drawn, so a press or Esc right after it opens counts.
  useLayoutEffect(() => {
    if (!open) return;
    const from = at.current!.getBoundingClientRect().top;
    const press = (e: Event) => { const t = e.target as Node; if (!box.current?.contains(t) && !at.current?.contains(t)) close(); };
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); } };
    const moved = (e: Event) => { if (box.current?.contains(e.target as Node)) return; const b = at.current?.getBoundingClientRect(); if (!b || !b.width || Math.abs(b.top - from) > 24) close(); };
    const turned = () => close();
    addEventListener('pointerdown', press, true);
    addEventListener('keydown', key, true);
    addEventListener('scroll', moved, true);
    addEventListener('resize', turned);
    return () => { removeEventListener('pointerdown', press, true); removeEventListener('keydown', key, true); removeEventListener('scroll', moved, true); removeEventListener('resize', turned); };
  }, [open]);
  const act = (run: () => unknown) => () => { close(); void run(); };
  const said = rows.length ? rows.map((r) => `${r.name}: ${r.why}`).join(', ') : 'all good';
  // A wall screen shows, and takes no press.
  if (document.documentElement.classList.contains('kiosk')) return <span class="statebtn" role="img" aria-label={`${of}: ${said}`}><StateMark of={state} /></span>;
  const change = mayChange(), shown = rows.length > most ? rows.slice(0, most - 1) : rows;
  return (
    <>
      <button ref={at} type="button" class="statebtn" aria-label={`${of}: ${said}`} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}><StateMark of={state} /></button>
      {open && (
        <div ref={box} class="statepop" role="dialog" aria-label={`${of}: how it stands`} tabIndex={-1}>
          {rows.length ? (
            <ul>
              {shown.map((r) => (
                <li key={r.key}>
                  {r.app ? <AppMark id={r.app} name={r.name} icon="" small /> : <StateMark of={r.tone || state} />}
                  <span class="statewhat" title={r.tip}>
                    {r.open ? <button type="button" class="linkbtn" onClick={act(r.open)}>{r.name}</button> : <strong>{r.name}</strong>}
                    <span class="muted">{r.why}</span>
                  </span>
                  {change && r.fix && <button type="button" class={(all ? 'btn' : 'primary') + ' small'} onClick={act(r.fix.run)}>{r.fix.label}</button>}
                  {r.hide && <button type="button" class="statehide" aria-label={`Hide: ${r.name}`} title="Hide until something new goes wrong" onClick={act(r.hide)}><Icon name="x" /></button>}
                </li>
              ))}
              {rows.length > shown.length && <li class="muted statemore">{rows.length - shown.length} more</li>}
            </ul>
          ) : <div class="statefine"><StateMark of="ok" /><span class="statewhat"><strong>All good</strong>{good && <span class="muted">{good}</span>}</span></div>}
          {(more || (all && change)) && (
            <div class="statefoot">
              {more && <button type="button" class="linkbtn" onClick={act(more.go)}>{more.label}<Icon name="chevron" /></button>}
              {all && change && <button type="button" class="primary small" onClick={act(all.run)}>{all.label}</button>}
            </div>
          )}
        </div>
      )}
    </>
  );
}
