// A small box in the window's corner, over any page and under any sheet (Ask, beside the calculator): focused as it
// opens, closed with Escape or its ×.
import { type ComponentChildren } from 'preact';
import { useEffect, useRef } from 'preact/hooks';
import { toFront } from './topLayer';

export function Corner({ cls, name, close, children }: { cls: string; name: string; close: () => void; children: ComponentChildren }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => { if (box.current) { toFront(box.current); box.current.focus(); } }, []);
  return (
    <div class={cls} role="dialog" aria-label={name} tabIndex={-1} ref={box}
      onKeyDown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); e.preventDefault(); close(); } }}>
      <div class="cornertop"><b>{name}</b><button type="button" class="calcclose" aria-label={`Close ${name}`} onClick={close}>×</button></div>
      {children}
    </div>
  );
}
