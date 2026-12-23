// The Mac's title bar is hidden (app/main.go), so the page answers a double-click on the strip across the window's top,
// over the sidebar and over the page: the window fills the screen, and goes back with another, or does what System
// Settings › Desktop & Dock says instead (app/titlebar.go).
import { go, isMac, onPhone } from '../core';

/** The strip's height: the sidebar's padding above its first row (style.css, html.os-mac nav). */
const strip = 50;

/** Whether e is on the strip itself, not on a button, a field or the page scrolled under it: the same places that drag
 *  the window (--wails-draggable). */
function onTitleBar(e: MouseEvent): boolean {
  return e.clientY < strip && e.target instanceof Element && getComputedStyle(e.target).getPropertyValue('--wails-draggable').trim() === 'drag';
}

export function mountTitleBar(): void {
  if (isMac && !onPhone()) addEventListener('dblclick', (e) => { if (onTitleBar(e)) void go().TitleDoubleClick(); });
}
