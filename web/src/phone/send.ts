import { go } from '../core';
import { statusById } from '../status/state';
import { logAsked } from '../page/Log';
import { showNote } from '../status/UndoNote';

let targets: app.SendTarget[] = [];
let reading: Promise<void> | null = null;

/** Reads the phones again (the list a menu shows is the last one read). */
export function readTargets(): Promise<void> {
  reading ??= Promise.resolve().then(() => go().SendTargets()).then((t) => { targets = t || []; }, () => {}).finally(() => { reading = null; });
  return reading;
}

/** The phones link can go to: a member's only Status and their own apps, Finances only to a phone that sees them. */
export function targetsFor(link: string): app.SendTarget[] {
  void readTargets();
  const page = link.replace(/^homelab:\/\//, '');
  return targets.filter((t) => {
    if (t.member) return page === 'status' || (page.startsWith('app/') && (!t.apps?.length || t.apps.includes(page.slice(4))));
    return page === 'finances' || page.startsWith('finances/') ? !!t.finances : true;
  });
}

/** Sends link to t; resolves to what to say ("Sent to Sam's iPhone"). */
export async function sendTo(t: app.SendTarget, link: string, title: string): Promise<string> {
  await go().SendToPhone(t.id, link, title);
  return `Sent to ${t.name}`;
}

/** The pages a link can open on the phone's page, by what follows homelab://. */
export function placeOf(link: string): { screen: string; app?: string; tab?: string } | null {
  const page = link.replace(/^homelab:\/\//, '');
  if (page === 'status' || page === 'backups' || page === 'finances') return { screen: page };
  if (page.startsWith('finances/')) return { screen: 'finances', tab: page.slice(9) };
  if (/^app\/[a-z0-9][a-z0-9_-]*$/.test(page)) return { screen: 'app', app: page.slice(4) };
  return null;
}

/** A link opened on this page (an alert's button, a notification tapped): its page, then what the button said. Show Logs
 *  opens the log; Restart and Start wait for a tap here, since a link never changes anything by itself. */
export function followLink(link: string, open: (p: NonNullable<ReturnType<typeof placeOf>>) => void, act: (a: api.AppStatus, verb: 'start' | 'restart') => void) {
  const [page, asked = ''] = link.split('?do=');
  const p = placeOf(page);
  if (!p) return;
  if (p.app && asked === 'logs') logAsked.id = p.app;
  open(p);
  if (!p.app) return;
  if (asked === 'logs') logAsked.open();
  else if ((asked === 'restart' || asked === 'start') && document.documentElement.classList.contains('can-change')) {
    const id = p.app, verb = asked === 'start' ? 'Start' : 'Restart';
    // A page just opened hasn't read its apps yet: asked once it has, if that page is still the one shown.
    const ask = (left: number) => {
      const a = statusById[id];
      if (a) { if (document.querySelector('#app.active')) showNote(`${verb} ${a.name}?`, verb, () => act(a, asked)); }
      else if (left) setTimeout(ask, 300, left - 1);
    };
    ask(50);
  }
}

/** On the phone's page: a page the computer sent, at the bottom, with Open. */
function showSent(o: { link: string; title?: string }, open: (p: NonNullable<ReturnType<typeof placeOf>>) => void) {
  const p = placeOf(o.link);
  if (!p) return;
  showNote(`From the computer: ${o.title || 'a page'}`, 'Open', () => open(p));
}

/** Listens for a page sent from one to the other: on a phone, one the computer sent; on the computer, one a phone asked its window
 * to show (it has come forward already). Reads the phones there are, too, before a menu first asks. */
export function hearSent(open: (p: NonNullable<ReturnType<typeof placeOf>>) => void) {
  window.runtime.EventsOn('phone:open', (o) => showSent(o, open));
  window.runtime.EventsOn('open:link', (o) => { const p = placeOf(o.link); if (p) open(p); });
  void readTargets();
}
