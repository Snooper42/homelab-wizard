// Home's More… menu (#statusMore, #statusMenu): opened by click or the arrow keys, walked with the arrow keys, Home
// and End, closed by a pick, a click outside, Escape (the focus back on More…), or the focus moving on.
import { $ } from '../core';
import { fitMenu } from '../parts/place';

const menuItems = () => ([...$('statusMenu').querySelectorAll('[role=menuitem]')] as HTMLButtonElement[]).filter((b) => !b.hidden && !b.disabled && b.getClientRects().length > 0);
export function closeMenu() { $('statusMenu').hidden = true; $('statusMore').setAttribute('aria-expanded', 'false'); }
function openMenu(at?: 'first' | 'last') {
  $('statusMenu').hidden = false;
  $('statusMore').setAttribute('aria-expanded', 'true');
  fitMenu($('statusMenu'), $('statusMore'));
  const items = menuItems();
  if (at && items.length) items[at === 'first' ? 0 : items.length - 1].focus();
}
/** Sets the menu's button and keys going (once, as Home's screen loads). */
export function wireMoreMenu() {
  $('statusMore').onclick = (e) => {
    e.stopPropagation();
    // A click from the keyboard (Enter, Space) has no pointer: it opens on the first item.
    if ($('statusMenu').hidden) openMenu(e.detail === 0 ? 'first' : undefined); else closeMenu();
  };
  $('statusMore').addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); openMenu(e.key === 'ArrowDown' ? 'first' : 'last'); }
  });
  $('statusMenu').addEventListener('keydown', (e) => {
    const items = menuItems(), at = items.indexOf(document.activeElement as HTMLButtonElement);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: items.length - 1 }[e.key];
    if (to === undefined || !items.length) return;
    e.preventDefault();
    items[(to + items.length) % items.length].focus();
  });
  // A pick closes it before its action runs (capture, so a sheet the action opens is never under the menu: the owner,
  // Dec 18). Not on the press: the Mac's WebKit drops a click whose button went down on an item hidden before it came
  // up, so a held click on Connect apps, Clean up or Pause updates did nothing at all (the owner, Dec 19).
  $('statusMenu').addEventListener('click', closeMenu, true);
  addEventListener('blur', () => { if (!$('statusMenu').hidden) closeMenu(); });
  document.addEventListener('click', (e) => { if (!$('statusMenu').hidden && !(e.target as Element).closest('.menuwrap')) closeMenu(); });
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || $('statusMenu').hidden) return;
    const inside = $('statusMenu').contains(document.activeElement);
    closeMenu();
    if (inside) $('statusMore').focus();
  });
  // The focus moving on (Tab, or a click elsewhere) closes it; the window
  // losing the focus to another app does not.
  $('statusMore').closest('.menuwrap')!.addEventListener('focusout', () => setTimeout(() => {
    if (!$('statusMenu').hidden && document.hasFocus() && !$('statusMore').closest('.menuwrap')!.contains(document.activeElement)) closeMenu();
  }));
}
