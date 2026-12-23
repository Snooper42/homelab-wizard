// A list picked shorter leaves the page shorter than where it's scrolled to, and the browser jumps up to fit (the owner,
// Dec 23: "This page jumps around when navigating"). The page keeps just the height it's scrolled over, and gives it
// back as it's scrolled up: what was clicked stays under the pointer.
import { type Ref } from 'preact';
import { useLayoutEffect, useRef } from 'preact/hooks';
import { $1 } from '../core';

const main = () => $1('main') as HTMLElement;

/** Keeps the page where it's scrolled while what it shows (key) changes; its answer goes on the page's element. */
export function useStill(key: string): Ref<HTMLDivElement> {
  const ref = useRef<HTMLDivElement>(null), top = useRef(0), was = useRef(key);
  // As it's scrolled now, before the new list is drawn.
  if (was.current !== key) top.current = main().scrollTop;
  useLayoutEffect(() => {
    const page = ref.current, m = main();
    if (was.current === key || !page) return;
    was.current = key;
    page.style.minHeight = '';
    // Twice: a page shorter than the window says nothing of by how much, until it's made to fill it.
    for (let i = 0; i < 2; i++) {
      const short = top.current + m.clientHeight - m.scrollHeight;
      if (short > 0) page.style.minHeight = `${Math.ceil(page.offsetHeight + short)}px`;
    }
    m.scrollTop = top.current;
  }, [key]);
  useLayoutEffect(() => {
    const m = main();
    // Only what is under the window goes, so the scroll itself is never touched (a finger still moving on an iPad).
    const up = () => {
      const page = ref.current, held = parseFloat(page?.style.minHeight || '');
      if (!page || !held) return;
      const spare = Math.floor(m.scrollHeight - m.clientHeight - Math.max(0, m.scrollTop));
      if (page.offsetHeight > held + 1 || m.scrollTop <= 0) page.style.minHeight = '';
      else if (spare > 0) page.style.minHeight = `${held - spare}px`;
    };
    m.addEventListener('scroll', up, { passive: true });
    return () => m.removeEventListener('scroll', up);
  }, []);
  return ref;
}
