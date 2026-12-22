// Update apps' rows (the owner, Dec 22: made for someone who has never updated an app; the simple list they picked).
// Only the apps with an update have a row, each with its own Update; What's new opens under it, in the app. The rest
// wait folded under one quiet line. Whether an update brings anything is what the app's registry says of its image, so
// an app whose image names no version is told too (the owner, Dec 21: 13 read "not known"); its releases, where the
// registry didn't answer. Once run, a row says Updated, Already up to date, or what went wrong and what to do.
// The words come from homelab update --all --json (app/updateplan.go).
import { useEffect, useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';

export interface UpdateRow {
  id: string;
  name: string;
  /** The version it runs, and the newest release its image's tag can bring, where its image and its project say. */
  from?: string;
  to?: string;
  page?: string;
  /** After its run: on a new image; already on the newest; or it didn't work, and why. */
  state?: 'updated' | 'same' | 'failed';
  why?: string;
}

export interface UpdateView {
  /** The apps an update would change. */
  rows: UpdateRow[];
  current: UpdateRow[];
  unknown: UpdateRow[];
  held: string[];
}

export function updateView(p: api.UpdatePlan): UpdateView {
  const v: UpdateView = { rows: [], current: [], unknown: [], held: (p.held || []).map((h) => h.name) };
  for (const a of p.apps || []) {
    const newer = a.news === 'new' && !!a.running;
    const row = { id: a.id, name: a.name, page: a.page, from: a.running, to: newer ? a.newest : undefined };
    if (a.image === 'ready' || (!a.image && newer)) v.rows.push(row);
    else if (a.image === 'current' || a.news === 'current') v.current.push({ ...row, to: undefined });
    else v.unknown.push({ ...row, to: undefined });
  }
  return v;
}

/** The rows still to update. */
export const waiting = (v: UpdateView) => v.rows.filter((r) => !r.state || r.state === 'failed');

/** The sheet's title: how many are ready, or how the last run went. */
export function updateTitle(v: UpdateView): string {
  const count = (s: UpdateRow['state']) => v.rows.filter((r) => r.state === s).length;
  const ready = count(undefined), failed = count('failed'), updated = count('updated');
  const apps = (n: number) => `${n} ${n === 1 ? 'app' : 'apps'}`;
  if (failed) return `${apps(failed)} didn’t update`;
  if (ready) return `${ready} ${ready === 1 ? 'update' : 'updates'} ready`;
  if (updated) return `Updated ${apps(updated)}`;
  return v.unknown.length && !v.rows.length ? 'No updates found' : 'Everything is up to date';
}

/** Why an update didn't work, in a few words and what to do, from what the command said. */
export function updateWhy(log: string): string {
  if (/no space left/i.test(log)) return 'The disk is full: free some space first';
  if (/download limit|too ?many ?requests/i.test(log)) return 'Too many downloads today: try again in an hour';
  if (/could not reach|no such host|i\/o timeout|connection refused|network is unreachable/i.test(log)) return 'It couldn’t be downloaded: check the internet connection';
  if (/database is damaged/i.test(log)) return 'Its library’s database is damaged, so it was left as it is';
  if (/changed while it was copied/i.test(log)) return 'It was busy: try again in a minute';
  if (/operation not permitted|permission denied/i.test(log)) return 'Its files couldn’t be read: allow Homelab under Privacy & Security › Files & Folders';
  if (/source path does not exist|no such file or directory/i.test(log)) return 'One of its folders is missing: is its drive plugged in?';
  if (/the dump before/i.test(log)) return 'Its data couldn’t be copied first, so it was left as it is';
  return 'Something went wrong: try again';
}

/** The view once ids ran: each one Updated, Already up to date, or what went wrong; the rest as they were. */
export function afterUpdate(v: UpdateView, ids: string[], moved: string[], failed: string[], why: string, running: (id: string) => boolean): UpdateView {
  const went = (r: UpdateRow) => moved.includes(r.name);
  // One the check couldn't tell, or thought current, that the run moved or failed has its row too.
  const more = [...v.current, ...v.unknown].filter((r) => went(r) || failed.includes(r.id));
  const rows = [...v.rows, ...more].map((r): UpdateRow => {
    if (went(r)) return { ...r, state: 'updated', why: undefined };
    if (failed.includes(r.id)) return { ...r, state: 'failed', why: running(r.id) ? why : 'It stopped: open its page' };
    return ids.includes(r.id) ? { ...r, state: 'same', why: undefined } : r;
  });
  const rest = (l: UpdateRow[]) => l.filter((r) => !more.includes(r));
  return { ...v, rows, current: rest(v.current), unknown: rest(v.unknown) };
}

/** What's new, under its row: the versions, and its newest releases' notes. */
function News({ row, load, open }: { row: UpdateRow; load: (id: string) => Promise<releases.Preview>; open: (url: string) => void }) {
  const [p, setP] = useState<releases.Preview | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let live = true;
    load(row.id).then((x) => live && setP(x), () => live && setFailed(true));
    return () => { live = false; };
  }, []);
  const notes = (p?.releases || []).filter((r) => r.notes).slice(0, 3);
  return (
    <div class="updnews">
      {row.to && <p class="muted">{`Version ${row.from} → ${row.to}`}</p>}
      {!p && !failed && <p class="muted">Loading…</p>}
      {(failed || (p && !notes.length)) && <p class="muted">{failed ? 'The notes can’t be shown right now' : 'No notes published'}</p>}
      {notes.map((r) => <section key={r.tag}><strong>{r.name || r.tag}</strong><pre>{r.notes}</pre></section>)}
      <button type="button" class="linkbtn" onClick={() => open(row.page!)}>Read more online</button>
    </div>
  );
}

export interface UpdateRowsProps {
  view: UpdateView;
  load: (id: string) => Promise<releases.Preview>;
  open: (url: string) => void;
  update: (ids: string[]) => void;
  /** An app's own page, for one an update left stopped. */
  page: (id: string) => void;
}

export function UpdateRows({ view, load, open, update, page }: UpdateRowsProps) {
  const [news, setNews] = useState('');
  const ran = view.rows.some((r) => r.state) ? ' ran' : '';
  const left = waiting(view), single = left.length === 1;
  const summary = [view.current.length ? `${view.current.length} ${view.rows.length ? 'other ' : ''}${view.current.length === 1 ? 'app is' : 'apps are'} up to date` : '',
    view.unknown.length ? `${view.unknown.length} couldn’t be checked` : ''].filter(Boolean).join(' · ');
  const end = (r: UpdateRow) => {
    if (r.state === 'updated') return <span class="ok">Updated ✓</span>;
    if (r.state === 'same') return <span class="muted">Already up to date</span>;
    const stopped = r.state === 'failed' && /^It stopped/.test(r.why || '');
    return <button type="button" class={'small' + (single ? ' primary' : '')} aria-label={`${stopped ? 'Open' : r.state ? 'Try again' : 'Update'} ${r.name}`}
      onClick={() => (stopped ? page(r.id) : update([r.id]))}>{stopped ? 'Open' : r.state ? 'Try again' : 'Update'}</button>;
  };
  return (
    <div class={'updrows' + ran}>
      {left.some((r) => !r.state) && <p class="updsay muted">Each app restarts as it updates</p>}
      {view.rows.length ? (
        <ul class={'fixrows' + ran}>
          {view.rows.map((r) => (
            <li key={r.id} data-key={r.id}>
              <AppMark id={r.id} name={r.name} icon="" small />
              <span class="fixname"><strong>{r.name}</strong>
                {r.state === 'failed' ? <span class="bad">{r.why}</span>
                  : r.page && r.state !== 'same' && <button type="button" class="linkbtn" aria-expanded={news === r.id} onClick={() => setNews(news === r.id ? '' : r.id)}>{news === r.id ? 'Hide' : 'What’s new'}</button>}
              </span>
              <span class="fixdo">{end(r)}</span>
              {news === r.id && r.page && <News row={r} load={load} open={open} />}
            </li>
          ))}
        </ul>
      ) : <div class="updclear">
        {!view.unknown.length && <span class="fixtick" aria-hidden="true">✓</span>}
        <span class="muted">{view.unknown.length ? 'Some apps couldn’t be checked right now' : 'Checked just now'}</span>
      </div>}
      {summary && (
        <details class="updrest">
          <summary>{summary}</summary>
          <ul class={'fixrows' + ran}>
            {[...view.unknown.map((r) => [r, 'Couldn’t be checked'] as const), ...view.current.map((r) => [r, 'Up to date'] as const)].map(([r, words]) => (
              <li key={r.id} data-key={r.id}>
                <AppMark id={r.id} name={r.name} icon="" small />
                <span class="fixname"><strong>{r.name}</strong></span>
                <span class="fixdo"><span class="muted">{words}</span></span>
              </li>
            ))}
          </ul>
        </details>
      )}
      {view.held.length > 0 && <p class="updheld muted">Updates off: {view.held.join(', ')}</p>}
    </div>
  );
}
