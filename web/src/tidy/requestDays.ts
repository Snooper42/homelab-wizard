// How Requests says a day, and when something is looked for next.
import { clockText, dayText, never } from '../format';

const days = (d: Date) => Math.round((new Date(d).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / 86400_000);
/** A day as it is said: Today, Yesterday, Tomorrow, Monday, Dec 12. */
export function day(t: string): string {
  const d = new Date(t), n = days(d);
  if (n === 0) return 'Today';
  if (n === -1) return 'Yesterday';
  if (n === 1) return 'Tomorrow';
  if (n < 0 && n > -7) return dayText(d, { weekday: 'long' });
  return dayText(d, { day: 'numeric', month: 'short', ...(Math.abs(n) < 180 ? {} : { year: 'numeric' }) });
}
export const inside = (s: string) => (['Today', 'Yesterday', 'Tomorrow'].includes(s) ? s.toLowerCase() : s);

/** When it is looked for next: Looking, Again at 9:40 PM, Again tomorrow. */
export function lookWords(next?: string, look?: boolean): string {
  if (look || never(next) || Date.parse(next!) < Date.now() + 60_000) return 'Looking';
  const n = new Date(next!);
  return `Again ${days(n) === 0 ? `at ${clockText(n)}` : inside(day(next!))}`;
}
