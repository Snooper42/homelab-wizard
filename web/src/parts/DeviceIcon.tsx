import { Icon } from '../Icon';

/** What a device is, from its name or its system: a phone, a tablet, a laptop, a desktop, a browser, a wall screen.
 * A paired device has only the name it was given ("Anna's iPhone", "Safari on the MacBook"); Tailscale gives the system. */
export function deviceKind(name: string, os = ''): string {
  const n = `${name} ${os}`.toLowerCase();
  if (/wall|screen|\btv\b|kiosk/.test(n)) return 'tv';
  if (/ipad|tablet|galaxy tab|kindle/.test(n)) return 'tablet';
  if (/safari|chrome|firefox|edge|browser|web page/.test(n)) return 'globe';
  if (/iphone|android|pixel|phone|ios\b/.test(n)) return 'phone';
  if (/macbook|laptop|notebook|thinkpad/.test(n)) return 'laptop';
  if (/\bpc\b|desktop|imac|mac mini|mac studio|windows|linux|macos|\bmac\b/.test(n)) return 'monitor';
  return 'phone'; // pairing is for phones first
}

/** The device's icon, in a small round well, before its name. */
export const DeviceIcon = ({ name, os }: { name: string; os?: string }) => (
  <span class={'deviceicon kind-' + deviceKind(name, os)} aria-hidden="true"><Icon name={deviceKind(name, os)} /></span>
);
