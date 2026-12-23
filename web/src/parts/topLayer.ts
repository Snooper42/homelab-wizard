/**
 * In front of everything: the browser's own top layer, which nothing in the page can cover. A z-index is only counted
 * within its own section where the browser stacks each on its own: Safari does for every query container (#finances, the
 * body), so a sheet there was drawn under its own dimmed screen, and the phone's tab bar over its buttons (the owner's
 * iPhone, Dec 23). Shown again, it comes to the front of the others. A browser without it keeps the z-index.
 */
export function toFront(el: HTMLElement) {
  if (!el.showPopover) return;
  el.popover = 'manual';
  try { if (el.matches(':popover-open')) el.hidePopover(); el.showPopover(); } catch { /* not in the page any more */ }
}
export function fromFront(el: HTMLElement) {
  try { if (el.popover && el.matches(':popover-open')) el.hidePopover(); } catch { /* as above */ }
}
