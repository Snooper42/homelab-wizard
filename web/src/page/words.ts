// An app's page in words: how long it has been up, its week, when it was last down, its reach, its update days.
import { ago, bytes, clockText, dayText } from '../format';
import { lasted } from '../status/AppList';
import { Day } from './types';

/** How long it has been up: "up 8 hours", "up 3 days". */
export function uptime(since?: string): string {
  if (!since) return '';
  const mins = Math.max(0, Math.round((Date.now() - new Date(since).getTime()) / 60000)), hours = Math.round(mins / 60);
  return mins < 60 ? (mins <= 1 ? 'up a minute' : `up ${mins} minutes`) : hours < 48 ? (hours === 1 ? 'up an hour' : `up ${hours} hours`) : `up ${Math.round(hours / 24)} days`;
}

/** docker stats' memory ("182MiB", "1.4GiB") as a file size ("182 MB"). */
export function memory(mem: string): string {
  const m = /^([\d.]+)\s*([KMGT]?)i?B$/i.exec(mem.trim());
  if (!m) return mem;
  return bytes(Number(m[1]) * 1024 ** ' KMGT'.indexOf((m[2] || ' ').toUpperCase()));
}

/** When a backup ran, as a calendar says it: "Today, 03:12", "Yesterday, 03:12", "Mon 20 Oct". */
export function when(t: string, now = new Date()): string {
  const d = new Date(t);
  const clock = clockText(d);
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((day(now) - day(d)) / 864e5);
  if (days === 0) return `Today, ${clock}`;
  if (days === 1) return `Yesterday, ${clock}`;
  return dayText(d, { weekday: 'short', day: 'numeric', month: 'short' });
}

/** The tone of a day's bar: every check passed, some, none, or none run. */
export const dayTone = (d: Day) => (!d.all ? '' : d.ok === d.all ? 'ok' : d.ok ? 'warn' : 'bad');

/** The share of the week's checks it passed, 0 to 1 (1 with none run). */
export function weekShare(days: Day[]): number {
  const ok = days.reduce((n, d) => n + d.ok, 0), all = days.reduce((n, d) => n + d.all, 0);
  return all ? ok / all : 1;
}

/** The week's last time down in words: "Last down Tue at 3:10 AM for 45
 * minutes: HTTP 502", or "Down since Tue at 3:10 AM: HTTP 502" while it is,
 * and "· 2 outages" when it was down more than once. */
export function lastDown(outages: health.Outage[], weekFrom: number, now = Date.now()): string {
  const shown = outages.filter((o) => (o.to ? new Date(o.to).getTime() : now) > weekFrom);
  if (!shown.length) return '';
  const o = shown.reduce((a, b) => (new Date(b.from) > new Date(a.from) ? b : a));
  const from = new Date(o.from), at = `${dayText(from, { weekday: 'short' })} at ${clockText(from)}`;
  const line = o.to ? `Down ${at} for ${lasted(new Date(o.to).getTime() - from.getTime())}` : `Down since ${at}`;
  return shown.length > 1 ? `${line} · ${shown.length} outages` : line;
}

/** The week in words: its tile's value and the line under it. With the
 * watchdog's outages (none from an older agent), the last time it was down
 * and why; without, how many checks it didn't answer, and when. */
export function weekWords(days: Day[], outages?: health.Outage[], now = Date.now(), seen: { watching?: boolean; stopped?: boolean } = {}): [string, string] {
  const ok = days.reduce((n, d) => n + d.ok, 0), all = days.reduce((n, d) => n + d.all, 0);
  if (!all) {
    // Not "once Setup turns it on" while the watchdog runs: Status's header says checks are on.
    if (seen.watching && seen.stopped) return ['Not checked', "The watchdog doesn't check it while it's stopped"];
    if (seen.watching) return ['Not checked yet', 'The watchdog checks it every 15 minutes, from its next run'];
    return ['Not checked yet', 'The watchdog checks it every 15 minutes once Setup turns it on'];
  }
  const missed = days.filter((d) => d.all && d.ok < d.all);
  if (!missed.length) return ['Up all week', ''];
  const share = Math.floor((ok / all) * 1000) / 10;
  const first = new Date(now);
  const weekFrom = new Date(first.getFullYear(), first.getMonth(), first.getDate() - 6).getTime();
  if (outages) return [`Up ${share}%`, lastDown(outages, weekFrom, now)];
  const n = missed.reduce((k, d) => k + d.all - d.ok, 0);
  return [`Up ${share}%`, `It didn't answer ${n} of its checks on ${missed.map((d) => d.weekday).join(', ')}`];
}

/** An entry's line under its title: when, and who did it. */
export function doneSub(e: history.Entry): string {
  const when = ago(e.at);
  return `${when.charAt(0).toUpperCase()}${when.slice(1)}, by ${e.who}`;
}

/** What was done to an app, for its own page: without the app's name, and the same thing done several times in a row by
 * the same one as one row with how many ("Updated AdGuard Home" stood there five times: the owner's iPad, Dec 31, 2026). Newest first. */
export function doneRows(list: history.Entry[], app: string): { id: number; text: string; sub: string }[] {
  const out: { id: number; text: string; first: history.Entry; times: number }[] = [];
  for (const e of list) {
    const at = e.text.indexOf(' ' + app), after = at < 0 ? '' : e.text.slice(at + 1 + app.length);
    const text = at > 0 && /^($|[:,.(]| \()/.test(after) ? e.text.slice(0, at) + after : e.text;
    const last = out[out.length - 1];
    if (last?.text === text && last.first.who === e.who) last.times++; else out.push({ id: e.id, text, first: e, times: 1 });
  }
  return out.map(({ id, text, first, times }) => ({ id, text, sub: times === 1 ? doneSub(first) : `${times} times, last ${ago(first.at)}, by ${first.who}` }));
}

export const dayWords: Record<string, string> = { mon: 'Mondays', tue: 'Tuesdays', wed: 'Wednesdays', thu: 'Thursdays', fri: 'Fridays', sat: 'Saturdays', sun: 'Sundays' };

/** "Sundays", "Saturdays and Sundays", as the CLI says them. */
export function weekdaysText(days: string[]): string {
  const w = days.map((d) => dayWords[d] || d);
  return w.length < 2 ? w.join('') : `${w.slice(0, -1).join(', ')} and ${w[w.length - 1]}`;
}

/** The version an app runs, from its image: its tag ("Latest" for one that only follows the newest), and on hover the
 * image, with its short ID when the tag says little. */
export function versionOf(image?: string, id?: string): [string, string] {
  if (!image) return ['', ''];
  const tail = image.slice(image.lastIndexOf('/') + 1);
  const at = tail.indexOf('@');
  const tag = at >= 0 ? '' : tail.includes(':') ? tail.slice(tail.lastIndexOf(':') + 1) : 'latest';
  const loose = !tag || /^(latest|stable|release|main|develop|nightly|\d+)$/.test(tag);
  const word = !tag ? 'Pinned' : /^[a-z]/.test(tag) && loose ? tag[0].toUpperCase() + tag.slice(1) : tag;
  return [word, [image, loose ? id : ''].filter(Boolean).join(' · ')];
}

