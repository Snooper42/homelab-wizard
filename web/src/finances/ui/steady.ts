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

/** How many more pictures the page is being held through: two shelves in at once are one hold, not two that both scroll. */
let holding = 0;
/** What was read a moment later (Library's Carry on and New shelves) is drawn with the page where it is: scrolled down, what
 *  is under your finger doesn't slide away as a shelf comes in over it. At the top of the page it comes in as it is. */
export function arrive(root: HTMLElement | null, set: () => void) {
  if (holding) { set(); holding = 3; return; }
  const main = root?.closest('main'), at = main?.getBoundingClientRect();
  const mark = main && at && main.scrollTop > 0 ? document.elementFromPoint(at.left + at.width / 2, at.top + at.height / 2)?.closest<HTMLElement>('li, .card') : null;
  const top = mark?.getBoundingClientRect().top ?? 0;
  // Chrome holds a page of its own accord too, sometimes: both at once scrolled it twice as far.
  if (main && mark) main.style.overflowAnchor = 'none';
  const done = () => { holding = 0; main!.style.overflowAnchor = ''; };
  set();
  if (!main || !mark || !root!.contains(mark)) { if (main) done(); return; }
  let scrolled = main.scrollTop;
  holding = 3;
  // Before the next picture, and the two after it: the cards may be packed again once their heights are known.
  const keep = () => {
    if (!mark.isConnected || !mark.offsetHeight) { done(); return; }
    const scale = mark.getBoundingClientRect().height / mark.offsetHeight || 1;
    // What you scrolled meanwhile is yours.
    const off = (mark.getBoundingClientRect().top - top) / scale + main.scrollTop - scrolled;
    if (Math.abs(off) >= 1) { const was = main.scrollTop; main.scrollTop += off; scrolled += main.scrollTop - was; }
    if (--holding) requestAnimationFrame(keep); else done();
  };
  requestAnimationFrame(keep);
}
