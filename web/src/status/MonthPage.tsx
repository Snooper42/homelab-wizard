// Home › Analytics › This month: how the homelab did in a month, added up by the computer (internal/monthly).
import { useEffect, useState } from 'preact/hooks';
import { errorText, go, remote } from '../core';
import { dateLocale, dollars } from '../format';
import { AppMark } from '../parts/AppMark';
import { Card } from '../parts/Card';
import { render } from '../parts/guard';
import { Row, Rows } from '../parts/Row';
import { monthPrint } from './monthPrint';

export const monthLabel = (m: string, year = true) => new Date(m + '-01T12:00:00').toLocaleDateString(dateLocale, { month: 'long', ...(year ? { year: 'numeric' } : {}) });
const many = (n: number, one: string, more = one + 's') => `${n} ${n === 1 ? one : more}`;

/** How long something was down: "40 min", "2 h 15 min", "3 days". */
export function downText(minutes: number): string {
  if (minutes < 60) return `${minutes} min`;
  if (minutes < 48 * 60) return `${Math.floor(minutes / 60)} h${minutes % 60 ? ` ${minutes % 60} min` : ''}`;
  return `${Math.round(minutes / 1440)} days`;
}

/** The share of checks that passed, never rounded up to all of them: "99.9", "100". */
export const passedText = (share: number): string => (share >= 1 ? '100' : (Math.floor(share * 1000) / 10).toFixed(1).replace(/\.0$/, ''));

/** What the backups did, in a line each. */
export function backupLines(r: monthly.Report): { title: string; end: string; bad?: boolean }[] {
  return [
    { title: 'Nights backed up', end: `${r.nights} of ${r.nights + r.nightsFailed}`, bad: r.nightsFailed > 0 },
    ...(r.tests ? [{ title: 'Restore tests passed', end: String(r.tests) }] : []),
    ...(r.testsFailed ? [{ title: 'Restore tests failed', end: String(r.testsFailed), bad: true }] : []),
  ];
}

export interface MonthProps {
  nameOf: (id: string) => string;
  icons?: Record<string, string>;
  open: (id: string) => void;
}

export function MonthPage({ nameOf, icons, open }: MonthProps) {
  const [month, setMonth] = useState('');
  const [view, setView] = useState<core.MonthView | null>(null);
  const [error, setError] = useState('');
  const [allDown, setAllDown] = useState(false);
  useEffect(() => {
    let here = true;
    Promise.resolve(go().Month(month)).then((v) => { if (here) { setView(v); setError(''); } }).catch((e) => { if (here) setError(errorText(e)); });
    return () => { here = false; };
  }, [month]);
  const r = view?.report;
  const apps = (ids: string[]) => <ul class="monthapps">{ids.map((id) => <li key={id}><button type="button" onClick={() => open(id)}><AppMark id={id} name={nameOf(id)} icon={icons?.[id] || ''} small />{nameOf(id)}</button></li>)}</ul>;
  const print = async () => { try { await go().PrintMonth(r!.month, monthPrint(r!, nameOf)); setError(''); } catch (e) { setError(errorText(e)); } };
  return (
    <div class="antpage antpart month">
      <div class="row header">
        <div><h1>{r ? monthLabel(r.month) : 'This month'}</h1></div>
        <span class="monthtools antfilters">
          {view && view.months.length > 1 && <select aria-label="Month" value={view.report.month} onChange={(e) => setMonth((e.target as HTMLSelectElement).value)}>
            {view.months.map((m) => <option key={m} value={m}>{monthLabel(m)}</option>)}
          </select>}
          {!remote() && !!r?.days && <button type="button" class="small" onClick={() => { void print(); }}>Print</button>}
        </span>
      </div>
      {error && <p class="bad" role="alert">{error}</p>}
      {r && !r.days && <Card kind="antapps"><p class="muted antwait">Nothing yet. The first backup night starts it.</p></Card>}
      {r && !!r.days && <>
        <Card kind="anthero" id="monthUp">
          <div class="anthead"><h2>Up</h2>{r.days < r.of && <span class="muted">{r.days} of {r.of} days on record</span>}</div>
          {r.checks ? <div class="antfig">{passedText(r.passed)}<small>%</small> <span class="muted">of checks passed</span></div> : <div class="antfig">—</div>}
          {r.down.length > 0 && <Rows>{(allDown ? r.down : r.down.slice(0, 5)).map((d) => <Row key={d.name} title={d.name} sub={d.days > 1 ? `On ${d.days} days` : undefined} when={`${downText(d.minutes)} down`} />)}</Rows>}
          {r.down.length > 5 && <button type="button" class="linkbtn antall" onClick={() => setAllDown(!allDown)}>{allDown ? 'Show 5' : `Show all ${r.down.length}`}</button>}
        </Card>
        {(r.nights + r.nightsFailed + r.tests + r.testsFailed > 0) && <Card kind="antapps" id="monthBackups">
          <div class="anthead"><h2>Backups</h2></div>
          <Rows>{backupLines(r).map((l) => <Row key={l.title} title={l.title} when={<span class={l.bad ? 'bad' : ''}>{l.end}</span>} whenPlain />)}</Rows>
        </Card>}
        {(r.updates > 0 || r.undone.length > 0 || r.healed > 0) && <Card kind="antapps" id="monthUpdates">
          <div class="anthead"><h2>Updates</h2>{r.updates > 0 && <span class="muted">{many(r.updates, 'update')}</span>}</div>
          {apps(r.updated)}
          {r.undone.length > 0 && <><h3>Put back</h3>{apps(r.undone)}</>}
          {r.healed > 0 && <Rows><Row title="Restarted after it stopped answering" when={r.healed === 1 ? 'Once' : `${r.healed} times`} whenPlain /></Rows>}
        </Card>}
        {r.saved >= 1 && <Card kind="antapps" id="monthSaved">
          <div class="anthead"><h2>Saved</h2></div>
          <div class="antfig">{dollars(r.saved)} <span class="muted">instead of subscriptions</span></div>
        </Card>}
      </>}
    </div>
  );
}

export const mountMonth = (el: Element, props: MonthProps | null) => render(props && <MonthPage {...props} />, el);
