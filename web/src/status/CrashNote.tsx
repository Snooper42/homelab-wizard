import { render } from '../parts/guard';
import { Card } from '../parts/Card';
import { dayText } from '../format';

export interface CrashNoteProps {
  crash: crash.Crash | null;
  send: () => void;
  hide: () => void;
}

/** "today", "yesterday", "on Thursday", or "on 12 October". */
export function day(when: string, now = new Date()): string {
  const d = new Date(when);
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((start(now) - start(d)) / 864e5);
  if (days <= 0) return 'today';
  if (days === 1) return 'yesterday';
  if (days < 7) return 'on ' + dayText(d, { weekday: 'long' });
  return 'on ' + dayText(d, { day: 'numeric', month: 'long' });
}

export function CrashNote({ crash, send, hide }: CrashNoteProps) {
  if (!crash) return null;
  const who = crash.who.charAt(0).toUpperCase() + crash.who.slice(1);
  return (
    <Card kind="notice crashnote" role="status">
      <strong>{who} stopped unexpectedly {day(crash.when)}</strong>
      <div class="muted">
        {/* A phone isn't told the log's name. */}
        The report says what happened{crash.file ? ` (${crash.file})` : ''}, with passwords and tokens taken out.
      </div>
      <div class="actions">
        <button class="small tint" onClick={send}>Send the report</button>
        <button class="small" onClick={hide}>Hide</button>
      </div>
    </Card>
  );
}

export function mountCrashNote(el: HTMLElement, props: CrashNoteProps) {
  el.hidden = !props.crash;
  render(<CrashNote {...props} />, el);
}
