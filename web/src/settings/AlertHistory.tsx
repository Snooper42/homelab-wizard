import { render } from '../parts/guard';
import { CardBody } from './Box';
import { useState } from 'preact/hooks';
import { ago, clockText, dayText } from '../format';
import { CardHead } from '../parts/Card';
import { Row, Rows, type Tone } from '../parts/Row';
import { useAlerts } from './alertState';

/** What an alert is about: its kind, or by who sent it for one kept before alerts had kinds. */
/** What an alert is about. One sent before kinds were kept says none, unless its topic or a problem tells. */
export const kindOf = (a: history.Alert) => a.kind || ({ watchtower: 'updates', 'duplicati-alerts': 'backups' } as Record<string, string>)[a.topic] || ((a.priority || 0) >= 4 || a.checks?.length ? 'down' : '');

/** When a snooze ends, in words: "3:40 PM" today, "Sat 9:15 AM" after. */
const wakeText = (t: string) => {
  const d = new Date(t);
  return d.toDateString() === new Date().toDateString() ? clockText(d) : `${dayText(d, { weekday: 'short' })} ${clockText(d)}`;
};

/** What became of a kept alert: when its problem cleared, or who snoozed it until when; "" for neither. */
export function alertFate(a: history.Alert, now = Date.now()): string {
  if (a.clearedAt) return `Cleared at ${wakeText(a.clearedAt)}`;
  if (a.snoozedUntil && new Date(a.snoozedUntil).getTime() > now) return a.snoozedBy ? `Snoozed by ${a.snoozedBy} until ${wakeText(a.snoozedUntil)}` : `Snoozed until ${wakeText(a.snoozedUntil)}`;
  return a.checks?.length ? 'Not cleared yet' : '';
}

/** The checks of an alert that still fail, by the watchdog's last run: those can be snoozed. */
export function snoozable(a: history.Alert, w: health.Summary | null | undefined): string[] {
  if (a.clearedAt || !w) return [];
  const failing = new Set((w.failing || []).map((f) => f.name));
  return (a.checks || []).filter((c) => failing.has(c));
}

function SnoozePick({ check, until, snooze }: { check: string; until?: string; snooze: (check: string, hours: number) => void }) {
  return (
    <select class="snoozepick" aria-label={`Snooze the alerts about ${check}`} value="" onChange={(e) => { const v = e.currentTarget.value; if (v !== '') snooze(check, Number(v)); }}>
      <option value="" disabled>{until ? `Snoozed until ${wakeText(until)}` : 'Snooze…'}</option>
      <option value="1">For an hour</option>
      <option value="24">For a day</option>
      {until && <option value="0">Alert again now</option>}
    </select>
  );
}

/** An alert's title without the "Homelab:" every alert starts with (the page is the homelab's). */
export const alertTitle = (t: string) => { const s = t.replace(/^Homelab:\s*/i, ''); return s.charAt(0).toUpperCase() + s.slice(1); };

/** The event's own weight, whatever became of it since (that's its line under it): red for what broke, yellow for
 * an update put back, green for what recovered, grey for the rest. A cleared "something is down" stays red. */
export function alertTone(a: history.Alert): Tone {
  if ((a.priority || 0) >= 4) return 'bad';
  if (/recovered|answering again|back up\b|working again/i.test(a.title)) return 'ok';
  if (/rolled back|did not finish|failed/i.test(a.title)) return 'warn';
  return '';
}

/** One piece of a message: words, an app (a link to its page), or a list folded behind its count. */
export type Piece = { text: string } | { app: string; name: string; text: string } | { fold: string; items: string };

/** The CLI's own hints (homelab logs …, homelab rollback …) are for Terminal: the page links instead. */
const cliHint = /\s*\((?:check )?homelab \w+[^)]*\)|;?\s*(?:check )?homelab (?:logs|rollback|update) \S+(?: [^.;]*)?(?=[.;]|$)/g;

/** Reads a message into its pieces. name(id) is an app's name when id is one ('' when not). */
export function alertPieces(body: string, name: (id: string) => string): Piece[] {
  const lines = body.split('\n').filter((l) => l.trim());
  // Output (a crash, a log's tail): the first line says what happened; the rest is a log's, and stays out.
  const looksOutput = (l: string) => /^\s{2,}|^\t|^(panic|goroutine|Traceback|Error:|fatal:)|^\s*at\s/.test(l);
  if (lines.length > 2 && lines.slice(1).some(looksOutput)) return alertPieces(lines[0], name);
  const out: Piece[] = [];
  for (const line of lines) {
    const listed = line.match(/^(Updated|Not updated): ([^.]+)\.?/);
    if (listed) {
      const n = listed[2].split(/,\s*/).length;
      out.push(n > 2 ? { fold: `${listed[1]} ${n} apps`, items: listed[2] } : { text: `${listed[1]}: ${listed[2]}` });
      continue;
    }
    const text = line.replace(cliHint, '').replace(/\s+([.;])/g, '$1').trim();
    const said = text.match(/^([a-z0-9][\w .-]*?): (.+)$/i);
    if (said) {
      const id = said[1].trim().toLowerCase();
      const app = name(id) ? id : name(id.replace(/\s+/g, '-')) ? id.replace(/\s+/g, '-') : '';
      const shown = app ? name(app) : said[1].charAt(0).toUpperCase() + said[1].slice(1);
      out.push(app ? { app, name: shown, text: said[2] } : { text: `${shown}: ${said[2]}` });
      continue;
    }
    // A one-line message naming one app (an update put back: "Navidrome").
    const id = text.toLowerCase();
    out.push(name(id) ? { app: id, name: name(id), text: '' } : { text });
  }
  return out;
}

/** A message, piece by piece: a long run of lines shows its first 3 and Show the N more. */
function Message({ body, name, page }: { body: string; name: (id: string) => string; page: (id: string) => void }) {
  const [all, setAll] = useState(false);
  const pieces = alertPieces(body, name);
  const cut = !all && pieces.length > 4;
  return (
    <>
      {(cut ? pieces.slice(0, 3) : pieces).map((p, i) => (
        'fold' in p ? <details key={i} class="alertfold"><summary>{p.fold}</summary><div>{p.items}</div></details>
            : 'app' in p ? <div key={i}><button type="button" class="linkbtn applink" title={`${p.name}’s page`} onClick={() => page(p.app)}>{p.name}</button>{p.text && `: ${p.text}`}</div>
              : <div key={i}>{p.text}</div>
      ))}
      {pieces.length > 4 && <button type="button" class="linkbtn morelines" aria-expanded={all} onClick={() => setAll(!all)}>{all ? 'Show less' : `Show ${pieces.length - 3} more`}</button>}
    </>
  );
}

/** The filter for what went wrong, of any kind. */
const problems = 'problems';
const keeps = (filter: string) => (a: history.Alert) => !filter || (filter === problems ? (a.priority || 0) >= 4 : kindOf(a) === filter);

export interface AlertHistoryProps {
  /** Every alert the computer kept (internal/history), newest first; null while read. */
  alerts: history.Alert[] | null;
  /** Why they could not be read. */
  problem?: string;
  /** The watchdog's last run, for Snooze… on an alert whose check still fails. */
  watch: health.Summary | null;
  /** Snoozes a failing check's alerts for hours (0: alerts again now). */
  snooze: (check: string, hours: number) => void;
  /** An app's name by its id, '' for none: a message's app is said as the app spells it. */
  name: (id: string) => string;
  /** Opens an app's page. */
  page: (id: string) => void;
}

/** How many show at first, and how many more each Show more adds. */
const step = 8;

/** Settings › Alerts: the alerts sent, each saying when it cleared or who snoozed it, with Snooze… on one whose check
 * still fails; a filter by kind over them, a page at a time. */
export function AlertHistory({ alerts, problem, watch, snooze, name, page }: AlertHistoryProps) {
  const [shownCount, setShownCount] = useState(step);
  const [filter, setFilter] = useState('');
  const { view } = useAlerts();
  const kinds = view?.kinds || [];
  const kept = (alerts || []).filter(keeps(filter));
  const shown = kept.slice(0, shownCount);
  // What there is to show, each with its count; the kinds none came of left out.
  const choices = [[problems, 'Problems'], ...kinds.map((k) => [k.id, k.name])].map(([id, name]) => [id!, name!, (alerts || []).filter(keeps(id!)).length] as const).filter(([, , n]) => n);
  return (
    <>
      <CardHead title="Alerts sent">{alerts && alerts.length > 0
        ? <select aria-label="Show" value={filter} onChange={(e) => { setFilter(e.currentTarget.value); setShownCount(step); }}><option value="">All alerts</option>{choices.map(([id, name, n]) => <option key={id} value={id}>{`${name} (${n})`}</option>)}</select>
        : undefined}</CardHead>
      <CardBody>
      {problem ? <p class="muted">{problem}</p>
        : alerts === null ? <p class="muted">Reading…</p>
          : !alerts.length ? <p class="muted">No alerts yet</p>
            : !kept.length ? <p class="muted">None</p>
              : (
                <Rows>
                  {shown.map((a) => {
                    const fate = alertFate(a);
                    return (
                      <Row key={a.id} dot={alertTone(a)} title={alertTitle(a.title)}
                        sub={<>{a.body && <Message body={a.body} name={name} page={page} />}{fate && <div class="fate">{fate}</div>}</>}
                        end={<>{snoozable(a, watch).map((c) => <SnoozePick key={c} check={c} until={watch?.snoozed?.[c]} snooze={snooze} />)}{kinds.some((k) => k.id === kindOf(a)) && <span class="badge">{kinds.find((k) => k.id === kindOf(a))!.name}</span>}</>} when={ago(a.at)} />
                    );
                  })}
                </Rows>
              )}
      {kept.length > shownCount && <button type="button" class="linkbtn more" onClick={() => setShownCount(shownCount + step)}>{`Show ${Math.min(step, kept.length - shownCount)} more`}</button>}
      </CardBody>
    </>
  );
}

export const mountAlertHistory = (el: Element, p: AlertHistoryProps | null) => render(p && <AlertHistory {...p} />, el);
