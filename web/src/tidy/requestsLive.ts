// What Requests shows, kept in step with the homelab while it is looked at: "anything since the version I have?" every
// few seconds (a few bytes back when there isn't), at once when the page is opened, comes back to the front or finds the
// network again, and never while it is hidden. Nothing says Requested before the homelab wrote it down.
import { useEffect, useState } from 'preact/hooks';
import { $, errorText, go } from '../core';

const EVERY = 4000;
/** sent and taken: which reading or change went out last, and which was shown, so a late answer can’t put back what was. */
let list: requests.List | null = null, unread = false, sent = 0, taken = 0;
const heard = new Set<() => void>();
const say = () => heard.forEach((f) => f());

function take(l: requests.List | null | undefined, mine: number) {
  if (!l || mine < taken) return;
  taken = mine;
  unread = false;
  if (!l.same) list = { ...l, rows: l.rows || [] };
  say();
}

/** Reads what changed. One that fails keeps what was shown. */
export async function readRequests() {
  const mine = ++sent;
  try { take(await go().Requests(list?.version || ''), mine); } catch { if (mine === sent && !list) { unread = true; say(); } }
}

/** Asks, removes or looks: resolves to why it wasn't taken, '' when it was. */
export async function changeRequests(call: () => Promise<requests.List>): Promise<string> {
  try {
    const l = await call();
    take(l, ++sent);
    return '';
  } catch (e) { return errorText(e); }
}

const inView = () => !document.hidden && $('tidy').classList.contains('active');

/** The list, followed while the page that asks is up and in view; with once, only read as it opens. */
export function useRequests(once = false): { list: requests.List | null; unread: boolean } {
  const [, draw] = useState(0);
  useEffect(() => {
    const f = () => draw((n) => n + 1);
    heard.add(f);
    void readRequests();
    const back = () => { if (inView()) void readRequests(); };
    const timer = once ? undefined : window.setInterval(back, EVERY);
    document.addEventListener('visibilitychange', back);
    addEventListener('pageshow', back);
    addEventListener('online', back);
    return () => { heard.delete(f); clearInterval(timer); document.removeEventListener('visibilitychange', back); removeEventListener('pageshow', back); removeEventListener('online', back); };
  }, []);
  return { list, unread };
}

// The small pictures, each asked for once it is scrolled near, the last few hundred kept.
const KEEP = 300;
const pictures = new Map<string, Promise<string>>();
export function picture(name: string): Promise<string> {
  let p = pictures.get(name);
  if (!p) {
    p = Promise.resolve(go().RequestsPoster(name)).catch(() => '').then((x) => { if (!x) pictures.delete(name); return x; });
    pictures.set(name, p);
    if (pictures.size > KEEP) pictures.delete(pictures.keys().next().value!);
  }
  return p;
}
