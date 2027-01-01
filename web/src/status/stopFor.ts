import { clockText, dayText } from '../format';

export interface StopChoice {
  /** For an hour, Until 9:00 PM tonight, Until 8:00 AM tomorrow. */
  label: string;
  /** When it starts again, as homelab stop --until takes it. */
  until: string;
}

const iso = (d: Date) => d.toISOString().replace(/\.\d{3}Z$/, 'Z');
const at = (now: Date, days: number, hour: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, hour);

/** The times Stop for a while offers: an hour from now, 9 PM tonight while
 * that is over an hour away, and 8 AM (this morning when it is still early). */
export function stopChoices(now = new Date()): StopChoice[] {
  const hour = new Date(now.getTime() + 36e5);
  hour.setSeconds(0, 0);
  const out: StopChoice[] = [{ label: 'For an hour', until: iso(hour) }];
  const tonight = at(now, 0, 21);
  if (tonight.getTime() - now.getTime() > 36e5) out.push({ label: `Until ${clockText(tonight)} tonight`, until: iso(tonight) });
  const early = now.getHours() < 6;
  const morning = at(now, early ? 0 : 1, 8);
  out.push({ label: `Until ${clockText(morning)}${early ? '' : ' tomorrow'}`, until: iso(morning) });
  return out;
}

/** Stopped by the watchdog, after Docker restarted it over and over: unlike
 * one stopped by you, it needs a look (its page's Problems may say why). */
const keptRestarting = (s?: stopped.Stop) => s?.why === 'restarting';

/** Its roll back was cut short (the power, a crash): its data is half of each day, and nothing starts it. */
const halfPutBack = (s?: stopped.Stop) => s?.why === 'half';
/** Stopped, and it needs a look: not one stopped by you. */
export const stopNeedsLook = (s?: stopped.Stop) => keptRestarting(s) || halfPutBack(s);

/** Stopped by the homelab for a moment (the copy before its update). */
const forAJob = (s: stopped.Stop) => s.why === 'job';

/** What a row says of an app stopped on purpose: "Stopped by you", or
 * "Stopped until 9:00 PM", "until tomorrow, 8:00 AM", "until Fri, 8:00 AM";
 * one the watchdog stopped, "Stopped: it restarted 5 times in an hour". */
export function stoppedWords(s: stopped.Stop, now = new Date()): string {
  if (keptRestarting(s)) return `Stopped: it restarted ${s.restarts || 'many'} times in an hour`;
  if (halfPutBack(s)) return 'Stopped: its roll back was cut short';
  if (forAJob(s)) return 'Back in a moment';
  if (s.why === 'idle') return 'Asleep';
  if (s.why === 'tidy') return 'Resting';
  if (!s.until) return 'Stopped by you';
  const t = new Date(s.until);
  const days = Math.round((at(t, 0, 0).getTime() - at(now, 0, 0).getTime()) / 864e5);
  const day = days <= 0 ? '' : days === 1 ? 'tomorrow, ' : dayText(t, { weekday: 'short' }) + ', ';
  return `Stopped until ${day}${clockText(t)}`;
}

export function stoppedByItself(a: { stoppedAt?: string; stoppedWhy?: string }, now = new Date()): string {
  let when = '';
  if (a.stoppedAt) {
    const t = new Date(a.stoppedAt);
    const days = Math.round((at(now, 0, 0).getTime() - at(t, 0, 0).getTime()) / 864e5);
    when = days <= 0 ? ` at ${clockText(t)}` : days === 1 ? ` yesterday, ${clockText(t)}` : days < 7 ? ` ${dayText(t, { weekday: 'short' })}, ${clockText(t)}` : ` ${dayText(t, { month: 'short', day: 'numeric' })}`;
  }
  return `Stopped${when}${a.stoppedWhy ? ': ' + a.stoppedWhy : ''}`;
}

export function stoppedNext(a: { state: string; stoppedWhy?: string; waitingFor?: string }, held?: stopped.Stop, paused = false, now = new Date()): [why: string, todo: string] {
  if (a.state !== 'stopped') return ['', ''];
  if (held && keptRestarting(held)) return ['The watchdog stopped it after Docker restarted it again and again. Problems below may say why.', 'Once that is put right, Start tries again.'];
  if (halfPutBack(held)) return ['Its roll back was cut short, so its data is half old and half new.', 'Undo the roll back puts back what it held before.'];
  if (held && forAJob(held)) return ['The homelab is changing it: it starts again by itself.', ''];
  if (held?.why === 'idle') return ['Nobody was using it. Opening it wakes it.', ''];
  if (held?.why === 'tidy') return ['Library has nothing for it to do: it starts again by itself when there is.', ''];
  if (held?.until) return [`You stopped it until ${stoppedWords(held, now).replace(/^Stopped until /, '')}: it starts again by itself then.`, 'Or Start it now.'];
  if (held) return ['You stopped it, so nothing starts it by itself.', 'Start starts it again.'];
  if (paused) return ['Paused while this computer is on battery: it starts again by itself once it is plugged in.', ''];
  if (a.waitingFor) return [`Its folders are on the ${a.waitingFor.replace(/^\/Volumes\//, '')} drive: plug it in and it starts by itself.`, ''];
  const port = a.stoppedWhy?.match(/port (\d+)$/)?.[1];
  if (port) return [`Another program has port ${port}.`, 'Quit it, then Start.'];
  switch (a.stoppedWhy) {
    case 'it ran out of memory': return ["If it runs out again, stop an app you aren't using, or give Docker more memory.", 'Start tries again.'];
    case "Docker couldn't start it": return ['Problems below may say why.', 'Start tries again.'];
    case 'it quit with an error': return ['If it stops again, Problems below may say why.', 'Start tries again.'];
  }
  return ['It was stopped outside the homelab (by Docker, or a shutdown).', 'Start starts it again.'];
}

/** What another device may reach the homelab through (Go's wayIn, which refuses it): stopped from there for good, it
 * locks that device out (the owner, Jan 1). Restart and Stop for a while stay. */
export const keepsYouIn = (id: string): boolean => ['nginx-proxy-manager', 'adguard-home', 'tailscale'].includes(id)
  && ['companion', 'mirror'].some((c) => document.documentElement.classList.contains(c));
