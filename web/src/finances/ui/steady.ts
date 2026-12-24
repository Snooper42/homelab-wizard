// Holds what you click still. A choice that shows a shorter list (Payments' Cards, after All) makes the page shorter
// than it was scrolled to, and the browser scrolls it back up: the choices slid out from under the finger. The page
// keeps the room it needs instead, and gives it up as you scroll away.

const held = '.seg, select, .fx-spentrows, .tidyfoldhead';
/** How long after a click what it drew may still move things. */
const settles = 700;

/** Keeps root's choices where they are on the screen as what is under them changes. */
export function holdStill(root: HTMLElement) {
  const main = root.closest('main');
  if (!main || root.dataset.steady) return;
  root.dataset.steady = 'on';
  let el: HTMLElement | null = null, top = 0, until = 0, tall = 0;
  const scale = () => (el!.offsetHeight && el!.getBoundingClientRect().height / el!.offsetHeight) || 1;
  /** Room under the page, as much as it takes to stay scrolled to at. */
  const room = (at: number) => {
    const short = at + main.clientHeight - main.scrollHeight;
    if (short > 0) { tall = root.offsetHeight + short; root.style.minHeight = `${tall}px`; }
  };
  const keep = () => {
    if (!el || performance.now() > until || !el.isConnected || !el.offsetHeight) { el = null; return; }
    const off = (el.getBoundingClientRect().top - top) / scale();
    if (Math.abs(off) < 1) return;
    const want = Math.max(0, main.scrollTop + off);
    room(want);
    main.scrollTop = want;
  };
  const start = (e: Event) => {
    const c = (e.target as Element | null)?.closest?.<HTMLElement>(held);
    if (!c) return;
    el = c; top = c.getBoundingClientRect().top; until = performance.now() + settles;
    // Before the next picture is drawn, once what was picked is on the page.
    requestAnimationFrame(keep);
  };
  root.addEventListener('click', start, true);
  root.addEventListener('change', start, true);
  // Drawn a moment later (a chart, an answer from the Mac): held through that too.
  new ResizeObserver(keep).observe(root);
  // You scroll: it's yours, and the room goes as the page no longer needs it.
  for (const e of ['wheel', 'touchmove', 'keydown']) main.addEventListener(e, () => { el = null; }, { passive: true });
  main.addEventListener('scroll', () => {
    if (!tall || (el && performance.now() < until)) return;
    const spare = main.scrollHeight - main.clientHeight - main.scrollTop;
    if (spare < 1) return;
    tall -= spare;
    root.style.minHeight = `${Math.max(0, tall)}px`;
    if (root.offsetHeight > tall + 1) { tall = 0; root.style.minHeight = ''; }
  }, { passive: true });
}
