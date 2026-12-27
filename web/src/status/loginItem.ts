// Homelab Wizard switched off in the Mac's Login Items: tried at once, or the list opens, and it's tried again by itself
// as the window comes back from there. No second press.
import { go } from '../core';

let waiting: Promise<boolean> | null = null; // one at a time, from Home and from Settings
/** Whether it is on in the end. */
export const turnOnLoginItem = () => (waiting ||= (async () => {
  if (await go().UseLoginItem(true)) return true;
  await new Promise((back) => window.addEventListener('focus', back, { once: true }));
  return go().UseLoginItem(false);
})().finally(() => { waiting = null; }));
