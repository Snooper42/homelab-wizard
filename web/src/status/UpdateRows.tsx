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
  /** After its run: on a new image; already on the newest; or it didn't work, and why. Before it: couldn't be checked. */
  state?: 'updated' | 'same' | 'failed' | 'unknown';
  why?: string;
  /** How many critical security holes its update closes, where the daily image check knows. */
  holes?: number;
}

export interface UpdateView {
  /** The apps an update would change. */
  rows: UpdateRow[];
  current: UpdateRow[];
  unknown: UpdateRow[];
  /** The apps whose nightly updates a person turned off, by name; and the ones an update that failed turned off. */
  held: string[];
  off: { id: string; name: string; on?: boolean }[];
  /** The app's name, in its own sheet. */
  one?: string;
}

export function updateView(p: api.UpdatePlan): UpdateView {
  const v: UpdateView = { rows: [], current: [], unknown: [], held: (p.held || []).filter((h) => !h.byUpdate).map((h) => h.name),
    off: (p.held || []).filter((h) => h.byUpdate).map(({ id, name }) => ({ id, name })) };
  for (const a of p.apps || []) {
    const newer = a.news === 'new' && !!a.running;
    const row = { id: a.id, name: a.name, page: a.page, from: a.running, to: newer ? a.newest : undefined, holes: a.fixes?.length || undefined };
    if (a.image === 'ready' || (!a.image && newer)) v.rows.push(row);
    else if (a.image === 'current' || a.news === 'current') v.current.push({ ...row, to: undefined });
    else v.unknown.push({ ...row, to: undefined });
  }
  // The ones that close a security hole first.
  v.rows.sort((a, b) => (b.holes || 0) - (a.holes || 0));
  return v;
}

/** The rows still to update. */
export const waiting = (v: UpdateView) => v.rows.filter((r) => !r.state || r.state === 'failed' || r.state === 'unknown');

/** One app's own view, from its page: always its row, with Update even when the check couldn't tell. */
export function oneView(p: api.UpdatePlan, id: string, name: string): UpdateView {
  const v = updateView(p);
  if (v.rows.length || v.current.length) return { ...v, held: [], off: [], one: name };
  return { rows: [{ ...(v.unknown[0] || { id, name }), state: 'unknown' }], current: [], unknown: [], held: [], off: [], one: name };
}

/** The sheet's title: how many are ready, or how the last run went. */
export function updateTitle(v: UpdateView): string {
  if (v.one) {
    const r = v.rows[0];
    if (!r || r.state === 'same') return `${v.one} is up to date`;
    return r.state === 'updated' ? `Updated ${v.one}` : r.state === 'failed' ? `${v.one} didn’t update` : `Update ${v.one}`;
  }
  const count = (s: UpdateRow['state']) => v.rows.filter((r) => r.state === s).length;
  const ready = count(undefined), failed = count('failed'), updated = count('updated');
  const apps = (n: number) => `${n} ${n === 1 ? 'app' : 'apps'}`;
  if (failed) return `${apps(failed)} didn’t update`;
  if (ready) return `${ready} ${ready === 1 ? 'update' : 'updates'} ready`;
  if (updated) return `Updated ${apps(updated)}`;
  return v.unknown.length && !v.rows.length ? 'No updates found' : 'Everything is up to date';
}

/** What homelab up says of an app whose media drive isn't there. */
export const NO_DRIVE = /media drive .* is not mounted/i;

/** Why an update didn't work, in a few words and what to do, from what the command said. */
export function updateWhy(log: string): string {
  if (/no space left/i.test(log)) return 'The disk is full: free some space first';
  if (/download limit|too ?many ?requests/i.test(log)) return 'Too many downloads today: try again in an hour';
  if (/gluetun isn['’]t connected|gluetun\S* is unhealthy/i.test(log)) return 'The VPN isn’t connected: fix Gluetun first';
  if (/dependency failed to start/i.test(log)) return 'An app it needs isn’t running: fix that one first';
  if (/could not reach|no such host|i\/o timeout|connection refused|network is unreachable/i.test(log)) return 'It couldn’t be downloaded: check the internet connection';
  if (/database is damaged/i.test(log)) return 'Its library’s database is damaged, so it was left as it is';
  if (/changed while it was copied/i.test(log)) return 'It was busy: try again in a minute';
  if (/operation not permitted|permission denied/i.test(log)) return 'Its files couldn’t be read: allow Homelab under Privacy & Security › Files & Folders';
  if (NO_DRIVE.test(log)) return 'Its folders are on a drive that isn’t here';
  if (/source path does not exist|no such file or directory/i.test(log)) return 'One of its folders is missing: is its drive plugged in?';
  if (/the dump before/i.test(log)) return 'Its data couldn’t be copied first, so it was left as it is';
  return 'Something went wrong: try again';
}

/** Why one app of several didn't update: what the command said of it ("✗ mealie, ntfy: …"), or of no app by name;
 * never what it said of another. */
export function whyOf(log: string, id: string): string {
  let whose: string[] = [], own = '', shared = '';
  for (const l of log.split('\n')) {
    // Its own line, or the step it's in ("Updating mealie, ntfy"): what Docker says until the next is about those.
    const m = /^\s*[✗!]\s+([a-z0-9-]+(?:, [a-z0-9-]+)*): /.exec(l) || /\bUpdating ([a-z0-9-]+(?:, [a-z0-9-]+)*)$/.exec(l.trimEnd());
    if (m) whose = m[1].split(', ');
    else if (/^\s*(✓|Updated: |not updated: )/.test(l)) whose = [];
    if (whose.includes(id)) own += l + '\n';
    else if (!whose.length) shared += l + '\n';
  }
  const why = updateWhy(own);
  return why === updateWhy('') ? updateWhy(shared) : why;
}

/** The view once ids ran: each one Updated, Already up to date, or what went wrong; the rest as they were. */
export function afterUpdate(v: UpdateView, ids: string[], moved: string[], failed: string[], why: (id: string) => string, running: (id: string) => boolean): UpdateView {
  const went = (r: UpdateRow) => moved.includes(r.name);
  // One the check couldn't tell, or thought current, that the run moved or failed has its row too.
  const more = [...v.current, ...v.unknown].filter((r) => went(r) || failed.includes(r.id));
  const rows = [...v.rows, ...more].map((r): UpdateRow => {
    if (went(r)) return { ...r, state: 'updated', why: undefined };
    if (failed.includes(r.id)) return { ...r, state: 'failed', why: running(r.id) ? why(r.id) : 'It stopped: open its page' };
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
  /** Turns an app's nightly updates back on. */
  turnOn: (id: string) => void;
  /** An app's own page, for one an update left stopped. */
  page: (id: string) => void;
}

export function UpdateRows({ view, load, open, update, turnOn, page }: UpdateRowsProps) {
  // In an app's own sheet, what's new is open from the start.
  const [news, setNews] = useState(view.one && view.rows[0]?.page && !view.rows[0].state ? view.rows[0].id : '');
  const ran = view.rows.some((r) => r.state && r.state !== 'unknown') ? ' ran' : '';
  const left = waiting(view), single = left.length === 1;
  const summary = [view.current.length ? `${view.current.length} ${view.rows.length ? 'other ' : ''}${view.current.length === 1 ? 'app is' : 'apps are'} up to date` : '',
    view.unknown.length ? `${view.unknown.length} couldn’t be checked` : ''].filter(Boolean).join(' · ');
  const end = (r: UpdateRow) => {
    if (r.state === 'updated') return <span class="muted">Updated</span>;
    if (r.state === 'same') return <span class="muted">Already up to date</span>;
    const stopped = r.state === 'failed' && /^It stopped/.test(r.why || '');
    return <button type="button" class={'small' + (single ? ' primary' : '')} aria-label={`${stopped ? 'Open' : r.state === 'failed' ? 'Try again' : 'Update'} ${r.name}`}
      onClick={() => (stopped ? page(r.id) : update([r.id]))}>{stopped ? 'Open' : r.state === 'failed' ? 'Try again' : 'Update'}</button>;
  };
  return (
    <div class={'updrows' + ran}>
      {left.some((r) => r.state !== 'failed') && <p class="updsay muted">{view.one ? 'It restarts as it updates' : 'Each app restarts as it updates'}</p>}
      {view.rows.length ? (
        <ul class={'fixrows' + ran}>
          {view.rows.map((r) => (
            <li key={r.id} data-key={r.id}>
              <AppMark id={r.id} name={r.name} icon="" small />
              <span class="fixname"><strong>{r.name}</strong>
                {!!r.holes && !r.state && <span class="updholes">{r.holes === 1 ? 'Closes a critical security hole' : `Closes ${r.holes} critical security holes`}</span>}
                {r.state === 'failed' ? <span class="bad">{r.why}</span> : r.state === 'unknown' ? <span class="muted">Couldn’t be checked</span>
                  : r.page && r.state !== 'same' && <button type="button" class="linkbtn" aria-expanded={news === r.id} onClick={() => setNews(news === r.id ? '' : r.id)}>{news === r.id ? 'Hide' : 'What’s new'}</button>}
              </span>
              <span class="fixdo">{end(r)}</span>
              {news === r.id && r.page && <News row={r} load={load} open={open} />}
            </li>
          ))}
        </ul>
      ) : <div class="updclear">
        <span class="muted">{view.unknown.length ? 'Some apps couldn’t be checked right now' : view.one ? 'Checked just now' : 'Checked in the last hour'}</span>
      </div>}
      {summary && !view.one && (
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
      {view.off.length > 0 && (
        <section class="updoff">
          <h3>Nightly updates off after a failed update</h3>
          <p class="muted">Any of them may fail again</p>
          <ul class="fixrows">
            {view.off.map((a) => (
              <li key={a.id} data-key={a.id}>
                <AppMark id={a.id} name={a.name} icon="" small />
                <span class="fixname"><strong>{a.name}</strong></span>
                <span class="fixdo">{a.on ? <span class="muted">On</span>
                  : <button type="button" class="small" aria-label={`Turn on ${a.name}’s nightly updates`} onClick={() => turnOn(a.id)}>Turn on</button>}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {view.held.length > 0 && <p class="updheld muted">Updates off: {view.held.join(', ')}</p>}
    </div>
  );
}
