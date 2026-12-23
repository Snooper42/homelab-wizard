import type { JSX } from 'preact';
import { useId, useState } from 'preact/hooks';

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
      {!!list.length && <ul id={id} class="fx-suggestions" role="listbox">
        {/* Pressed, not clicked: the field keeps its place, and the list is still there to be let go of. */}
        {list.map((s, i) => <li key={s} id={`${id}-${i}`} role="option" aria-selected={i === at} class={i === at ? 'on' : undefined} onMouseDown={(e) => e.preventDefault()} onClick={(e) => { e.preventDefault(); pick(s); }}>{s}</li>)}
      </ul>}
    </span>
  );
}
