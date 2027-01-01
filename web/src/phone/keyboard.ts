// The web page opened from the Home Screen, where iOS can go on giving the page the height the keyboard left it after
// the keyboard has gone: the bar at the foot then stood in the middle of the screen, over nothing (the owner's iPhone,
// Jan 1, 2027). The height from before the typing is put back, until the phone gives another. Only there: in Safari the
// toolbar comes and goes, and what it shows now (100dvh) is the height.

const fields = 'textarea, select, [contenteditable="true"], input:not([type=checkbox], [type=radio], [type=button], [type=submit], [type=range], [type=file], [type=color])';
const typing = () => !!document.activeElement?.matches(fields);
const fromHome = () => matchMedia('(display-mode: standalone)').matches || !!(navigator as Navigator & { standalone?: boolean }).standalone;
/** How long iOS may take to settle once the keyboard goes: a size that comes later is the page's own. */
const settles = 2000;

export function wireKeyboard() {
  let before: { width: number; height: number } | null = null; // what the page had before the typing
  let gone = 0;                                                // when the typing ended
  const put = (height: string) => { for (const e of [document.documentElement, document.body]) e.style.height = height; };
  const tall = () => parseFloat(getComputedStyle(document.body).height); // in the page's own pixels, whatever its text size
  const check = () => {
    if (!before || typing()) return;
    put('');
    if (innerWidth !== before.width) { before = null; return; } // turned
    if (scrollY) scrollTo(0, 0); // iOS slides the page up to the field, and can leave it there
    if (tall() < before.height - 1) put(`${before.height}px`);
  };
  document.addEventListener('focusin', (e) => {
    if (!fromHome() || !(e.target as Element).matches?.(fields)) return;
    // From one field to the next, or back before it settled: the keyboard never went, and the first height stands.
    if (!before || Date.now() - gone > settles) before = { width: innerWidth, height: tall() };
    gone = Infinity;
    put('');
  });
  document.addEventListener('focusout', () => {
    if (!before) return;
    gone = Date.now();
    for (const wait of [300, 700, settles - 100]) setTimeout(check, wait);
  });
  addEventListener('resize', () => {
    if (!before || typing()) return;
    if (gone === Infinity) gone = Date.now(); // the field went with its page, and said nothing
    if (Date.now() - gone < settles) { check(); return; }
    before = null;
    put('');
  });
}
