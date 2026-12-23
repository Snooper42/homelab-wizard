import { go } from '../core';

// The homelab's alerts on this device, by its browser (web/dist/sw.js shows them), beside ntfy or without it.
// Turned on and off on Settings › Alerts; what each device may hear is the computer's to say (internal/cli/push.go).

interface PushState { on: boolean; key?: string }
/** Where a browser takes notifications, and its keys to seal them with (internal/webpush's Subscription). */
interface Address { endpoint: string; p256dh?: string; auth?: string }
const address = (s: PushSubscription): Address => ({ endpoint: s.endpoint, ...s.toJSON().keys });
const calls = () => go() as unknown as { Push(make?: boolean): Promise<PushState>; SetPush(sub: Address | null, quiet?: boolean): Promise<void> };

/** Where the browser last took them, so a changed address is sent on. */
const kept = 'homelab.companion.push';

/** An iPhone or iPad (an iPad says it's a Mac, but one with touch). */
const apple = () => /iPhone|iPad|iPod/.test(navigator.userAgent) || (/Mac/.test(navigator.platform) && navigator.maxTouchPoints > 1);

/** This device, by its kind: "this iPad". */
export const thisDevice = () => (/iPhone|iPod/.test(navigator.userAgent) ? 'this iPhone' : apple() ? 'this iPad' : /Android/.test(navigator.userAgent) ? 'this phone' : 'this browser');

/** Why they can't be turned on here: a few words, and what to do behind ⓘ; '' when they can. */
export function pushProblem(): { say: string; how: string } | null {
  if (!window.isSecureContext) return { say: 'Needs the https address', how: 'A browser takes notifications only from an https page. Open the homelab at its Tailscale or domain address.' };
  if (!('PushManager' in window) || !('Notification' in window)) {
    return apple() ? { say: 'Add to the Home Screen first', how: 'In Safari, tap Share, then Add to Home Screen. Open the homelab from its icon there, and turn this on.' }
      : { say: 'Not in this browser', how: 'This browser takes no notifications from a page. Safari, Chrome, Edge and Firefox do.' };
  }
  if (Notification.permission === 'denied') return { say: 'Turned off for this page', how: apple() ? 'Turn them on in Settings › Notifications › Homelab.' : "Allow notifications for this page in the browser's own settings." };
  return null;
}

const bytes = (key: string) => Uint8Array.from(atob(key.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0));
const sub = async () => (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription();
const note = (endpoint: string) => { try { if (endpoint) localStorage.setItem(kept, endpoint); else localStorage.removeItem(kept); } catch { /* this visit only */ } };

/** Whether this device hears the alerts: its browser takes them and the homelab sends them. */
export async function pushOn(): Promise<boolean> {
  if (pushProblem() || Notification.permission !== 'granted') return false;
  return (await calls().Push()).on && !!(await sub());
}

/** Turns them on; the homelab sends the first at once. Called from the tap itself, which the browser's question needs. */
export async function turnPushOn(): Promise<void> {
  if ((await Notification.requestPermission()) !== 'granted') return;
  const { key } = await calls().Push(true);
  const manager = (await navigator.serviceWorker.ready).pushManager;
  await (await manager.getSubscription())?.unsubscribe(); // one for an earlier key can't be used
  const s = await manager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(key || '') });
  await calls().SetPush(address(s));
  note(s.endpoint);
}

export async function turnPushOff(): Promise<void> {
  await calls().SetPush(null);
  note('');
  await (await sub())?.unsubscribe();
}

/** As the page opens: a browser that changed its address on its own is sent on, so the alerts keep coming. */
export async function keepPush(): Promise<void> {
  let was = '';
  try { was = localStorage.getItem(kept) || ''; } catch { /* nothing kept */ }
  if (!was || pushProblem() || Notification.permission !== 'granted') return;
  const now = await sub();
  if (!now || now.endpoint === was) return;
  await calls().SetPush(address(now), true);
  note(now.endpoint);
}

/** A notification tapped: its link, from the address a new window opened at or from the service worker to one that's open. */
export function onPushOpened(open: (link: string) => void): void {
  const m = /(?:^#|&)open=([^&]+)/.exec(location.hash);
  if (m) { history.replaceState(history.state, '', location.pathname); open(decodeURIComponent(m[1])); }
  navigator.serviceWorker?.addEventListener('message', (e) => { if (e.data?.open) open(e.data.open); });
}
