// The sidebar, customized in place (the owner's pick, Dec 22): a small button at its foot turns the rows of the screen
// shown into rows to drag, each with an eye to hide it; Left or Right, Reset and Done sit under them. Every change
// shows and is kept at once (sideOrder.ts); Done or Escape only closes it.
import { render } from './guard';
import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Segmented } from './Segmented';
import { applySide, editingSide, editSide, hideRow, isArranged, isHidden, moveRow, onRight, resetRows, setRight, sideGroups, useSideKept, type SideRow, type SideSection } from './sideOrder';

const screens: Record<string, [SideSection, string]> = { status: ['home', 'Home'], tidy: ['library', 'Library'], finances: ['finances', 'Finances'], settings: ['settings', 'Settings'] };
/** The screen whose rows the sidebar shows. */
const shown = () => screens[document.querySelector<HTMLElement>('nav[aria-label="Screens"] > button.active')?.dataset.screen || ''] || screens.status;

const Svg = ({ d }: { d: string }) => <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>;
const sliders = 'M3 7h10M19 7h2M3 17h2M11 17h10M16 4a3 3 0 1 0 0 6 3 3 0 1 0 0-6zM8 14a3 3 0 1 0 0 6 3 3 0 1 0 0-6z';
const grip = 'M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01';
const eye = 'M1 12s4-8 11-8 11 8 11 8-4 8-11 8S1 12 1 12zM12 9a3 3 0 1 0 0 6 3 3 0 1 0 0-6z';
const eyeOff = 'M17.94 17.94A10.07 10.07 0 0 1 12 20C5 20 1 12 1 12a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19M14.12 14.12a3 3 0 1 1-4.24-4.24M1 1l22 22';

function Rows() {
  useSideKept();
  const box = useRef<HTMLDivElement>(null);
  const [held, setHeld] = useState('');
  const [said, setSaid] = useState('');
  const refocus = useRef('');
  const letGo = useRef<(() => void) | null>(null);
  const [section, name] = shown();
  const handle = (key: string) => [...(box.current?.querySelectorAll<HTMLElement>('.sidehandle') || [])].find((b) => b.dataset.key === key);
  // A row moved by a key is put elsewhere in the page, which drops the focus: back on its handle.
  useLayoutEffect(() => { if (refocus.current) { handle(refocus.current)?.focus(); refocus.current = ''; } });
  // Before the first paint: later, it would take the focus from a row picked at once, and its arrow key with it.
  useLayoutEffect(() => { box.current?.querySelector<HTMLElement>('.sidehandle')?.focus({ preventScroll: true }); return () => letGo.current?.(); }, []);

  const drag = (e: PointerEvent, head: string, row: SideRow) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const list = (e.currentTarget as HTMLElement).closest('ul')!, scroller = list.closest<HTMLElement>('.navbody');
    setHeld(row.key);
    // On the window: the row moves in the page as it is dragged, which would drop a capture of its own.
    const move = (ev: PointerEvent) => {
      if (scroller) {
        const r = scroller.getBoundingClientRect();
        if (ev.clientY < r.top + 24) scroller.scrollTop -= 8; else if (ev.clientY > r.bottom - 24) scroller.scrollTop += 8;
      }
      const lines = [...list.children] as HTMLElement[];
      const to = lines.filter((l) => l.dataset.key !== row.key).filter((l) => { const r = l.getBoundingClientRect(); return r.top + r.height / 2 < ev.clientY; }).length;
      if (lines.findIndex((l) => l.dataset.key === row.key) !== to) moveRow(section, head, row.key, to);
    };
    const end = () => {
      removeEventListener('pointermove', move); removeEventListener('pointerup', end); removeEventListener('pointercancel', end);
      letGo.current = null;
      setHeld('');
    };
    letGo.current = end;
    addEventListener('pointermove', move); addEventListener('pointerup', end); addEventListener('pointercancel', end);
  };
  const byKey = (e: KeyboardEvent, head: string, rows: SideRow[], i: number) => {
    const to = e.key === 'ArrowUp' ? i - 1 : e.key === 'ArrowDown' ? i + 1 : -1;
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
    e.preventDefault();
    if (to < 0 || to >= rows.length) return;
    refocus.current = rows[i].key;
    moveRow(section, head, rows[i].key, to);
    setSaid(`${rows[i].label}, ${to + 1} of ${rows.length}`);
  };
  return (
    <div ref={box} class="siderows" role="group" aria-label={`Customize ${name}’s sidebar`}>
      {sideGroups(section).map((g) => (
        <div class="siderowgroup" key={section + ':' + g.head}>
          {g.head && <p class="siderowhead">{g.head}</p>}
          <ul>
            {g.rows.map((r, i) => {
              const off = !r.keep && isHidden(section, r.key);
              return (
                <li key={r.key} data-key={r.key} class={'siderow' + (off ? ' off' : '') + (held === r.key ? ' held' : '')}>
                  <button type="button" class="sidehandle" data-key={r.key} aria-label={`Move ${r.label}`} title="Drag, or ↑ ↓" onPointerDown={(e) => drag(e, g.head, r)} onKeyDown={(e) => byKey(e, g.head, g.rows, i)}><Svg d={grip} /></button>
                  <span class="siderowname" title={r.label} onPointerDown={(e) => drag(e, g.head, r)}>{r.icon && <Svg d={r.icon} />}<span>{r.label}</span></span>
                  {!r.keep && <button type="button" class="sideeye" aria-pressed={!off} aria-label={`Show ${r.label}`} title={off ? 'Show' : 'Hide'} onClick={() => hideRow(section, r.key, !off)}><Svg d={off ? eyeOff : eye} /></button>}
                </li>
              );
            })}
          </ul>
        </div>
      ))}
      <span class="sr" role="status">{said}</span>
    </div>
  );
}

const done = () => editSide(false);

function Foot() {
  useSideKept();
  const [section, name] = shown();
  return (
    <div class="sideeditfoot">
      <Segmented label="Sidebar’s side" value={onRight() ? 'right' : 'left'} options={[['left', 'Left'], ['right', 'Right']]} pick={(v) => setRight(v === 'right')} />
      <div class="sideeditdone">
        <button type="button" class="sidereset" disabled={!isArranged(section)} title={`${name}’s rows as they come`} onClick={() => resetRows(section)}>Reset</button>
        <button type="button" class="sidedone" onClick={done}>Done</button>
      </div>
    </div>
  );
}

const Rowed = () => { useSideKept(); return editingSide() ? <Rows /> : null; };
const Footed = () => { useSideKept(); return editingSide() ? <Foot /> : null; };
const Opener = () => {
  useSideKept();
  const open = editingSide(), was = useRef(false), box = useRef<HTMLButtonElement>(null);
  // Closed: the focus goes back to the button that opened it.
  useLayoutEffect(() => { if (was.current && !open) box.current?.focus({ preventScroll: true }); was.current = open; }, [open]);
  return open ? null : <button ref={box} type="button" class="sideeditbtn" title="Customize sidebar" aria-label="Customize sidebar" onClick={() => editSide(true)}><Svg d={sliders} /></button>;
};

/** Puts the editor's parts into the sidebar, and the sidebar on the side kept. */
export function mountSideEdit(rows: Element, foot: Element, opener: Element) {
  applySide();
  render(<Rowed />, rows);
  render(<Footed />, foot);
  render(<Opener />, opener);
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && editingSide() && !e.defaultPrevented && (e.target as Element).closest?.('nav[aria-label="Screens"]')) { e.preventDefault(); done(); }
  });
}
