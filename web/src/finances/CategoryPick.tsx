import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { putInside } from '../parts/place';
import { toFront } from '../parts/topLayer';
import { hue } from './ui/Legend';
import { categoryHue } from './hues';

export interface CategoryPickProps {
  /** The category now; none: Pick a category. */
  category?: string;
  /** The categories it offers, in order. */
  options: string[];
  categories?: finance.Category[];
  /** What a screen reader calls the tag and its pop-up: "Category for Kroger on Oct 30". */
  label: string;
  /** The payee Always is for; none, Always isn't offered. */
  always?: string;
  disabled?: boolean;
  /** What none is called (Everything else); false: one has to be picked. */
  none?: string | false;
  /** A category picked ('' for No category), and whether Always for the payee was ticked. */
  pick: (category: string, always: boolean) => void;
}

/** A transaction's category as a tag: clicked, a search, the categories, and Always for its payee; one click on a category takes it. */
let made = 0;

export function CategoryPick({ category, options, categories, label, always, disabled, none = 'No category', pick }: CategoryPickProps) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const [rule, setRule] = useState(false);
  const [id] = useState(() => `fxCatPick${++made}`);
  const btn = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const close = (refocus?: boolean) => { setOpen(false); setQ(''); setRule(false); if (refocus) btn.current?.focus(); };
  const place = () => {
    const m = box.current, b = btn.current?.getBoundingClientRect();
    if (!m || !b) return;
    // From the tag's own left edge; where there's no room that way (a list's right side), ending at its right.
    const w = m.getBoundingClientRect().width;
    putInside(m, b.left + w <= innerWidth - 8 ? b.left : b.right - w, b.bottom + 6, b.top - 6);
  };
  useEffect(() => {
    if (!open) return;
    const outside = (e: Event) => { if (!box.current?.contains(e.target as Node) && !btn.current?.contains(e.target as Node)) close(); };
    // Fixed in the window: it goes along with a scroll (a phone's keyboard opening makes one), and closes once its tag is out of sight.
    const scrolled = (e: Event) => {
      if (box.current?.contains(e.target as Node)) return;
      const b = btn.current?.getBoundingClientRect();
      if (!b || b.bottom < 0 || b.top > innerHeight) close();
      else place();
    };
    document.addEventListener('mousedown', outside, true);
    document.addEventListener('scroll', scrolled, true);
    return () => { document.removeEventListener('mousedown', outside, true); document.removeEventListener('scroll', scrolled, true); };
  }, [open]);
  useLayoutEffect(() => {
    const m = box.current;
    if (!open || !m) return;
    toFront(m); // out of the form it is in, which cuts off what hangs over its edge
    place();
    // The category now in view, at the list's middle; none yet, the list from its start.
    const list = m.querySelector<HTMLElement>('.fx-catopts'), on = m.querySelector<HTMLElement>('.fx-catopt.on');
    if (list && on && category) list.scrollTop = on.offsetTop - list.offsetTop - (list.clientHeight - on.offsetHeight) / 2;
    // By touch the list is what's wanted: its search would open the keyboard over it.
    (matchMedia('(pointer: coarse)').matches ? m : m.querySelector<HTMLInputElement>('input[type=search]'))?.focus({ preventScroll: true });
  }, [open]);
  const words = q.trim().toLowerCase();
  const shown = [...options.filter((c) => !words || c.toLowerCase().includes(words)), ...(none && (!words || none.toLowerCase().includes(words)) ? [''] : [])];
  const take = (c: string) => { close(true); pick(c, rule && !!c); };
  const n = categoryHue(category, categories);
  const opts = () => [...(box.current?.querySelectorAll<HTMLButtonElement>('.fx-catopt') || [])];
  return (
    <span class="fx-catpick">
      <button type="button" ref={btn} class={'fx-cattag fx-cattagbtn' + (category ? (n ? ' ' + hue(n) : ' plain') : ' fx-catnone')} disabled={disabled}
        aria-label={`${label}: ${category || 'no category'}`} aria-expanded={open} aria-controls={open ? id : undefined} onClick={() => (open ? close() : setOpen(true))}>
        {!!category && !!n && <span class="fx-cattagdot" aria-hidden="true" />}{category || (none && none !== 'No category' ? none : 'Pick a category')}<span class="drop" aria-hidden="true">▾</span>
      </button>
      {open && (
        <div ref={box} id={id} class="menu fx-catmenu" tabIndex={-1} role="group" aria-label={label}
          onKeyDown={(e) => {
            if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); return; }
            // An iPad's own keyboard: what is typed goes to the search, whatever in the list has the focus.
            const find = box.current?.querySelector<HTMLInputElement>('input[type=search]');
            if (e.key.length === 1 && e.key !== ' ' && !e.metaKey && !e.ctrlKey && !e.altKey && e.target !== find) { find?.focus({ preventScroll: true }); return; }
            if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
            const m = opts(), at = m.indexOf(document.activeElement as HTMLButtonElement);
            if (!m.length) return;
            e.preventDefault();
            m[at < 0 ? (e.key === 'ArrowDown' ? 0 : m.length - 1) : (at + (e.key === 'ArrowDown' ? 1 : -1) + m.length) % m.length].focus();
          }}>
          <input type="search" class="fx-catsearch" placeholder="Search categories" aria-label="Search categories" value={q}
            onInput={(e) => setQ((e.target as HTMLInputElement).value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && shown.length) { e.preventDefault(); take(shown[0]); } }} />
          <div class="fx-catopts">
            {shown.map((c) => (
              <button key={c || '-'} type="button" class={'fx-catopt' + (c === (category || '') ? ' on' : '')} aria-pressed={c === (category || '')} onClick={() => take(c)}>
                {c || none}
              </button>
            ))}
            {!shown.length && <p class="menufoot muted">None match</p>}
          </div>
          {always && <label class="fx-catalways"><input type="checkbox" checked={rule} onChange={(e) => setRule((e.target as HTMLInputElement).checked)} />Always for {always}</label>}
        </div>
      )}
    </span>
  );
}
