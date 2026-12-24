import type { JSX } from 'preact';
import { useId, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { putAt } from '../../parts/place';
import { toFront } from '../../parts/topLayer';

/** What was typed, looked for in what is known: names starting with it first, then ones with a word starting with it; the same name in full isn't offered. */
export function matching(typed: string, known: string[], most: number): string[] {
  const q = typed.trim().toLowerCase();
  if (!q) return [];
  const starts: string[] = [], within: string[] = [], seen = new Set([q]);
  for (const name of known) {
    const n = name.trim().toLowerCase();
    if (!n || seen.has(n)) continue;
    if (n.startsWith(q)) starts.push(name.trim());
    else if (n.split(/[^\p{L}\p{N}]+/u).some((w) => w.startsWith(q)) || n.includes(' ' + q)) within.push(name.trim());
    else continue;
    seen.add(n);
  }
  return [...starts, ...within].slice(0, most);
}

/**
 * A field that offers what is known as it is typed in, a few at a time, right under it. The browser's own list
 * (datalist) isn't used: an iPhone opens all of it over the form as soon as the field is tapped.
 */
export function Suggest({ value, set, known, ...rest }: { value: string; set: (s: string) => void; known: string[] } & Omit<JSX.IntrinsicElements['input'], 'value' | 'list' | 'ref'>) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState(-1);
  const list = open ? matching(value, known, 5) : [];
  const box = useRef<HTMLUListElement>(null);
  const some = !!list.length;
  // In front of the form, which cuts off what hangs over its edge: under the field, or over it where there's no room
  // (a phone's keyboard takes the window's foot).
  const put = () => {
    const l = box.current, f = l?.parentElement?.querySelector('input')?.getBoundingClientRect();
    if (!l || !f) return;
    const view = window.visualViewport, foot = view ? view.offsetTop + view.height : innerHeight, h = l.getBoundingClientRect().height;
    putAt(l, Math.max(8, Math.min(f.left, innerWidth - l.getBoundingClientRect().width - 8)), f.bottom + 4 + h > foot - 8 && f.top - 4 - h > 8 ? f.top - 4 - h : f.bottom + 4);
  };
  useLayoutEffect(() => {
    if (!some || !box.current) return;
    toFront(box.current);
    document.addEventListener('scroll', put, true);
    window.visualViewport?.addEventListener('resize', put);
    return () => { document.removeEventListener('scroll', put, true); window.visualViewport?.removeEventListener('resize', put); };
  }, [some]);
  useLayoutEffect(put);
  const pick = (s: string) => { set(s); setOpen(false); setAt(-1); };
  return (
    <span class="fx-suggest">
      <input {...rest} type="text" value={value} autocomplete="off" role="combobox" aria-autocomplete="list" aria-expanded={!!list.length} aria-controls={id} aria-activedescendant={list[at] ? `${id}-${at}` : undefined}
        onInput={(e) => { set(e.currentTarget.value); setOpen(true); setAt(-1); }}
        onBlur={() => setOpen(false)}
        onKeyDown={(e) => {
          if (!list.length) return;
          if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); setAt((at + (e.key === 'ArrowDown' ? 1 : list.length) + (at < 0 && e.key === 'ArrowUp' ? 1 : 0)) % list.length); }
          else if (e.key === 'Enter' && list[at]) { e.preventDefault(); pick(list[at]); }
          else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); setOpen(false); }
        }} />
      {some && <ul id={id} ref={box} class="fx-suggestions" role="listbox">
        {/* Pressed, not clicked: the field keeps its place, and the list is still there to be let go of. */}
        {list.map((s, i) => <li key={s} id={`${id}-${i}`} role="option" aria-selected={i === at} class={i === at ? 'on' : undefined} onMouseDown={(e) => e.preventDefault()} onClick={(e) => { e.preventDefault(); pick(s); }}>{s}</li>)}
      </ul>}
    </span>
  );
}
