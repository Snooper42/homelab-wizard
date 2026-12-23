import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { putInside } from '../parts/place';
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
  /** A category picked ('' for No category), and whether Always for the payee was ticked. */
  pick: (category: string, always: boolean) => void;
}

/** A transaction's category as a tag: clicked, a search, the categories, and Always for its payee; one click on a category takes it. */
let made = 0;

export function CategoryPick({ category, options, categories, label, always, disabled, pick }: CategoryPickProps) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const [rule, setRule] = useState(false);
  const [id] = useState(() => `fxCatPick${++made}`);
  const btn = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const close = (refocus?: boolean) => { setOpen(false); setQ(''); setRule(false); if (refocus) btn.current?.focus(); };
  const place = () => {
    const m = box.current, b = btn.current?.getBoundingClientRect();
    if (m && b) putInside(m, b.right - m.getBoundingClientRect().width, b.bottom + 6, b.top - 6);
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
    place();
    // The category now in view, at the list's middle.
    const list = m.querySelector<HTMLElement>('.fx-catopts'), on = m.querySelector<HTMLElement>('.fx-catopt.on');
    if (list && on) list.scrollTop = on.offsetTop - list.offsetTop - (list.clientHeight - on.offsetHeight) / 2;
    m.querySelector<HTMLInputElement>('input[type=search]')?.focus();
  }, [open]);
  const words = q.trim().toLowerCase();
  const shown = [...options.filter((c) => !words || c.toLowerCase().includes(words)), ...(!words || 'no category'.includes(words) ? [''] : [])];
  const take = (c: string) => { close(true); pick(c, rule && !!c); };
  const n = categoryHue(category, categories);
  const opts = () => [...(box.current?.querySelectorAll<HTMLButtonElement>('.fx-catopt') || [])];
  return (
    <span class="fx-catpick">
      <button type="button" ref={btn} class={'fx-cattag fx-cattagbtn' + (category ? (n ? ' ' + hue(n) : ' plain') : ' fx-catnone')} disabled={disabled}
        aria-label={`${label}: ${category || 'no category'}`} aria-expanded={open} aria-controls={open ? id : undefined} onClick={() => (open ? close() : setOpen(true))}>
        {!!category && !!n && <span class="fx-cattagdot" aria-hidden="true" />}{category || 'Pick a category'}<span class="drop" aria-hidden="true">▾</span>
      </button>
      {open && (
        <div ref={box} id={id} class="menu fx-catmenu" role="group" aria-label={label}
          onKeyDown={(e) => {
            if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); return; }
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
                {c || 'No category'}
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
