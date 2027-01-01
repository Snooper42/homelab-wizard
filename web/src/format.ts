// Formatting shared by the screens.

/** A yearly sum in whole dollars: "$3,292". */
export const dollars = (v: number): string => '$' + Math.round(v).toLocaleString('en-US');

const monthFirst = /^12/.test(new Date(2000, 11, 31).toLocaleDateString());
const hourCycle = new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hourCycle;
export const dateLocale = monthFirst ? 'en-US' : 'en-GB';
const hour12 = hourCycle === 'h11' || hourCycle === 'h12';
/** A date in those words: dayText(d, { day: 'numeric', month: 'short' }) is "18 Oct". */
export const dayText = (d: Date, o: Intl.DateTimeFormatOptions): string => d.toLocaleDateString(dateLocale, o);
/** A time of day on the system's clock: "15:25" or "3:25 PM". */
export const clockText = (d: Date): string => d.toLocaleTimeString(dateLocale, { hour: 'numeric', minute: '2-digit', hour12 });
export const dateTimeText = (d: Date): string => d.toLocaleString(dateLocale, { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12 });

/** A time Go left unset ("0001-01-01…"), or none. */
export const never = (t?: string): boolean => !t || t.startsWith('0001-');

/** A disk's size as the Finder and System Settings count it, 1000 to a KB (the owner, Dec 4: Settings said 460 GB where
 * macOS said 494.38 GB, the same disk counted 1024 to a KB): "494 GB", "8.5 GB", "1.2 TB"; as the computer's own words
 * (diskspace.Size). Memory stays in powers of 1024 (bytes), as the machine's spec says it. */
export function diskBytes(n: number): string {
  if (!n || n < 0) return '—';
  if (n >= 1e12) return `${(n / 1e12).toFixed(1)} TB`;
  if (n >= 10e9) return `${Math.floor(n / 1e9)} GB`;
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)} GB`;
  return `${Math.max(1, Math.round(n / 1e6))} MB`;
}

/** What macOS could purge on a disk beyond what's free (iCloud copies, caches), on hover; none under a GB. */
export const purgeableWords = (p?: number): string => (p && p >= 1e9 ? `About ${diskBytes(p)} more macOS can free` : '');

/** "1.2 MB", in powers of 1024 as file sizes are; "—" for none. */
export function bytes(n: number): string {
  if (!n) return '—';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
  return `${n < 10 && i ? n.toFixed(1) : Math.round(n)} ${units[i]}`;
}

/** How long ago t was: "just now", "3 hours ago", "yesterday". */
export function ago(t?: string): string {
  if (never(t)) return 'never';
  const mins = Math.max(0, Math.round((Date.now() - new Date(t!).getTime()) / 60000));
  if (mins < 60) return mins <= 1 ? 'just now' : `${mins} minutes ago`;
  const hours = Math.round(mins / 60);
  if (hours < 36) return hours === 1 ? 'an hour ago' : `${hours} hours ago`;
  const days = Math.round(hours / 24);
  return days === 1 ? 'yesterday' : `${days} days ago`;
}

/** When something started, by the calendar, for "Started …": "at 3:04 AM" today, "yesterday at 3:04 AM",
 * "on Monday at 3:04 AM" this past week, "on 9 Nov at 3:04 AM" before that. */
export function startedText(t: string): string {
  const d = new Date(t), today = new Date();
  const days = Math.round((new Date(today.getFullYear(), today.getMonth(), today.getDate()).getTime() - new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()) / 86400e3);
  const at = `at ${clockText(d)}`;
  if (days <= 0) return at;
  if (days === 1) return `yesterday ${at}`;
  return days < 7 ? `on ${dayText(d, { weekday: 'long' })} ${at}` : `on ${dayText(d, { day: 'numeric', month: 'short' })} ${at}`;
}

/** "in 6 hours", "tomorrow", "in 3 days" for a time ahead. */
export function untilText(t: string): string {
  const mins = Math.round((new Date(t).getTime() - Date.now()) / 60000);
  if (mins <= 1) return 'now';
  if (mins < 60) return `in ${mins} minutes`;
  const hours = Math.round(mins / 60);
  if (hours < 24) return hours === 1 ? 'in an hour' : `in ${hours} hours`;
  const days = Math.round(hours / 24);
  return days === 1 ? 'tomorrow' : `in ${days} days`;
}

/** "Music, Films and TV". */
export const listWords = (w: string[]) => (w.length < 2 ? w.join('') : `${w.slice(0, -1).join(', ')} and ${w[w.length - 1]}`);
