// The small bubble a `title` shows, drawn by the app. The system's own stayed on screen after its row had gone from under
// the pointer (the owner, Dec 22: Network's apps over Home's heading). Only for a mouse at rest: the title stays on its
// element until the bubble shows, and goes back as it leaves, so everything that reads titles still does.
import { useEffect, useRef } from 'preact/hooks';
import { render } from './guard';
import { putInside } from './place';

const rest = 450;

/** Shows the titles under the mouse in tip, the page's life long: nothing takes it down. */
function wire(tip: HTMLElement) {
  let on: HTMLElement | null = null, words = '', timer = 0, watch = 0, x = 0, y = 0;

  const hide = () => {
    clearTimeout(timer);
    clearInterval(watch);
    tip.hidden = true;
    // Unless the page has given it a new one meanwhile.
    if (on && words && !on.hasAttribute('title')) on.setAttribute('title', words);
    on = null;
    words = '';
  };
  const show = () => {
    const title = on?.getAttribute('title');
    if (!on || !title || !on.isConnected || !on.matches(':hover')) return;
    words = title;
    on.removeAttribute('title');
    tip.textContent = title;
    tip.hidden = false;
    putInside(tip, x, y + 18, y - 8);
    // A row redrawn, moved or covered sends no event of its own.
    watch = window.setInterval(() => {
      if (!on || !on.isConnected || !on.matches(':hover')) { hide(); return; }
      const now = on.getAttribute('title');
      if (now) { words = now; tip.textContent = now; on.removeAttribute('title'); }
    }, 200);
  };
  document.addEventListener('pointermove', (e) => {
    if (e.pointerType !== 'mouse') return;
    x = e.clientX;
    y = e.clientY;
    const over = e.target instanceof Element ? e.target.closest<HTMLElement>('[title]') : null;
    // One whose title is out for its bubble is still the one under the pointer, unless a part of it has its own.
    const held = on && words && e.target instanceof Node && on.contains(e.target) && !(over && on.contains(over));
    if (held) return;
    if (over !== on || !on) { hide(); on = over; }
    clearTimeout(timer);
    if (on && !words) timer = window.setTimeout(show, rest);
  }, { passive: true });
  for (const gone of ['pointerdown', 'keydown', 'wheel', 'scroll', 'contextmenu', 'dragstart']) document.addEventListener(gone, hide, { capture: true, passive: true });
  document.documentElement.addEventListener('pointerleave', hide);
  addEventListener('blur', hide);
}

function Tip() {
  const tip = useRef<HTMLDivElement>(null);
  useEffect(() => wire(tip.current!), []);
  // Never read out: the element's title, or its label, says the same.
  return <div class="tip" ref={tip} aria-hidden="true" hidden />;
}

export function mountTips() { render(<Tip />, document.getElementById('tips')!); }
