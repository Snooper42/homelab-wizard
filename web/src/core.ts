// What every part of the frontend uses: the Go methods, finding elements,
// saying an error, and which system this is.

import { toFront } from './parts/topLayer';
import { mirrorApp, mirrored } from './mirror';

export const go = () => (mirrored() ? mirrorApp(window.go.main.App) : window.go.main.App);
/** Whether this page is the phone companion (homelab serve marks it). */
export const onPhone = () => document.documentElement.classList.contains('companion');
/** A screen as narrow as a phone's: style.css's 700px, where the web page's sidebar becomes the bar at the bottom. */
export const narrowScreen = matchMedia('(max-width: 700px)');
/** Whether the web page draws the phone's compact layout (tabs, its own dashboard): on a narrow screen only. On an iPad
 *  or a laptop's browser it draws the desktop app's. What the page may do stays onPhone's. */
export const compact = () => onPhone() && narrowScreen.matches;
/** Whether the page is the app's own size and has its extras (the sidebar's rows to move, the calculator, the menus and
 *  keys): the app always, the web page on an iPad or in a browser; not a phone's width, nor a wall screen. */
export const asApp = () => !onPhone() || (!narrowScreen.matches && !document.documentElement.classList.contains('kiosk'));
/** Whether the web page has a screen: its button in the sidebar shows, or it's Backups (Home's own) or Settings. */
export const hasScreen = (id: string) => id === 'backups' || !!document.querySelector<HTMLElement>(`nav button[data-screen="${id}"]`)?.checkVisibility();
/** Whether the homelab uses a screen: Library and Finances can be off (sections.ts). */
/** Whether this device may open Finances: the computer always, a phone or browser only when it was given them. */
export const financesHere = () => !onPhone() || document.documentElement.classList.contains('finances');
export const sectionOn = (id: string) => !document.documentElement.classList.contains('no-' + id);
/** Whether this window may change the homelab: the app, and a paired device allowed to. */
export const mayChange = () => !onPhone() || (document.documentElement.classList.contains('can-change') && !document.documentElement.classList.contains('kiosk'));
/** Whether the homelab's computer is another one: the phone companion's page, or a mirror of it on another computer
 *  (mirror.ts). What only the host's own window has (its disks read here, its health, its background jobs) isn't asked. */
export const remote = () => onPhone() || mirrored();
/** A method the phone's computer does not serve (companion.js names its 404 so): an older computer's, or one of the
 *  desktop app's own; or one a mirror leaves to someone at the host (HostOnly). */
export const notOnPhone = (e: unknown) => (e as Error | null)?.name === 'NotOnPhone' || (e as Error | null)?.name === 'HostOnly';
/** An element by ID, loosely typed: it may be an input, a button, a details. */
export const $ = (id: string): any => document.getElementById(id);
/** The elements a selector finds, loosely typed like $. */
export const $$ = (sel: string, root: ParentNode = document): any[] => [...root.querySelectorAll(sel)];
/** The first element a selector finds, or null; loosely typed like $. */
export const $1 = (sel: string, root: ParentNode = document): any => root.querySelector(sel);

let errorTimer = 0;
export function showError(e) {
  // What only someone at the host may do: the screen says Only on the Mac where it is, not a line at the top.
  if (e?.name === 'HostOnly') return;
  // The phone away from the homelab (companion.js): the line at the top already says so.
  if (e?.name === 'Away' && document.documentElement.classList.contains('away')) return;
  const el = $('error');
  $('errorText').textContent = String((e && e.message) || e);
  el.hidden = false;
  toFront(el);
  hideErrorIn(errorShown);
}

/** How long an error stays (DEV-07): 6 seconds, held while the pointer or the focus is on it, and 3 more after. */
const errorShown = 6000, errorAfter = 3000;
function hideErrorIn(ms: number) {
  clearTimeout(errorTimer);
  const el = $('error');
  if (el.matches(':hover, :focus-within')) return;
  errorTimer = setTimeout(() => (el.hidden = true), ms);
}
{
  const el = document.getElementById('error');
  if (el) {
    el.addEventListener('mouseenter', () => clearTimeout(errorTimer));
    el.addEventListener('focusin', () => clearTimeout(errorTimer));
    el.addEventListener('mouseleave', () => { if (!el.hidden) hideErrorIn(errorAfter); });
    el.addEventListener('focusout', () => { if (!el.hidden) hideErrorIn(errorAfter); });
    document.getElementById('errorClose')?.addEventListener('click', () => { clearTimeout(errorTimer); el.hidden = true; });
  }
}

// Each platform's conventions (style.css): html.os-mac, os-windows, or os-linux.
const platform = navigator.platform || navigator.userAgent;
export const osName = /Mac/.test(platform) ? 'mac' : /Win/.test(platform) ? 'windows' : 'linux';
document.documentElement.classList.add('os-' + osName);
export const isMac = osName === 'mac';
// The homelab's computer, as its system calls it (.env.example's "This Mac" section): this one, or the one a mirror
// shows (its system as the mirror's page names it: data-host-os, mirror.go).
const hostSystem = mirrored() ? document.documentElement.dataset.hostOs || 'darwin' : osName;
export const thisMachine = hostSystem === 'mac' || hostSystem === 'darwin' ? 'This Mac' : hostSystem === 'windows' ? 'This PC' : 'This machine';
export const mod = isMac ? '⌘' : 'Ctrl+';

/** How old a screen's data may be when it is picked before it is read again (app.ts). */
export const minute = 60000;

/** What an error says, in plain text. */
export const errorText = (e) => String((e && e.message) || e);
