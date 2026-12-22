// Update apps' rows (the owner, Dec 19: the Fix it sheet's way, not the command's words): one row per app, a two-word
// status on its right (Update ready, Up to date, Can't check) and What's new a click away. The apps an update would
// change come first; the rest wait folded under their count. Whether an update brings anything is what the app's
// registry says of its image, so an app whose image names no version is told too (the owner, Dec 21: 13 read "not
// known"); its releases, where the registry didn't answer. Once it has run, each row says Updated, or Not updated with
// its app's Logs. The words come from homelab update --all --json (app/updateplan.go).
import { AppMark } from '../parts/AppMark';

export interface UpdateRow {
  id: string;
  name: string;
  /** The version it runs, and the newest release its image's tag can bring, where its image and its project say. */
  from?: string;
  to?: string;
  page?: string;
  /** After the run: on a new image; or not, which is worth its Logs. */
  state?: 'updated' | 'same';
}

export interface UpdateView {
  /** The apps an update would change. */
  rows: UpdateRow[];
  current: UpdateRow[];
  unknown: UpdateRow[];
  held: string[];
  /** How many apps Update all pulls (every one but the held). */
  total: number;
}

export function updateView(p: api.UpdatePlan): UpdateView {
  const v: UpdateView = { rows: [], current: [], unknown: [], held: (p.held || []).map((h) => h.name), total: (p.apps || []).length };
  for (const a of p.apps || []) {
    const newer = a.news === 'new' && !!a.running;
    const row = { id: a.id, name: a.name, page: a.page, from: a.running, to: newer ? a.newest : undefined };
    if (a.image === 'ready' || (!a.image && newer)) v.rows.push(row);
    else if (a.image === 'current' || a.news === 'current') v.current.push({ ...row, to: undefined });
    else v.unknown.push({ ...row, to: undefined });
  }
  return v;
}

/** The sheet after Update all: every app it moved, whichever part it was in, and the ones it was to move and didn't. */
export function afterUpdate(v: UpdateView, moved: string[]): UpdateView {
  const went = (r: UpdateRow) => moved.includes(r.name);
  const more = [...v.current, ...v.unknown].filter(went);
  return { ...v,
    rows: [...v.rows, ...more].map((r) => ({ ...r, state: went(r) ? 'updated' as const : 'same' as const })),
    current: v.current.filter((r) => !went(r)), unknown: v.unknown.filter((r) => !went(r)) };
}

export function UpdateRows({ view, open, logs }: { view: UpdateView; open: (url: string) => void; logs: (id: string) => void }) {
  const ran = view.rows.some((r) => r.state);
  const rest = [view.current.length ? `${view.current.length} up to date` : '', view.unknown.length ? `${view.unknown.length} can’t check` : ''].filter(Boolean).join(' · ');
  const line = (r: UpdateRow, status: string, tone: string) => (
    <li key={r.id} data-key={r.id}>
      <AppMark id={r.id} name={r.name} icon="" small />
      <span class="fixname"><strong>{r.name}</strong>{r.from && <span class="muted">{r.to ? `${r.from} → ${r.to}` : r.from}</span>}</span>
      <span class="fixdo"><span class={tone}>{status}</span>
        {r.state === 'same' ? <> · <button type="button" class="linkbtn" onClick={() => logs(r.id)}>Logs</button></>
          : tone === 'updready' && r.page ? <> · <button type="button" class="linkbtn" onClick={() => open(r.page!)}>What’s new</button></> : null}
      </span>
    </li>
  );
  return (
    <div class="updrows">
      {view.rows.length ? (
        <ul class={'fixrows' + (ran ? ' ran' : '')}>
          {view.rows.map((r) => (r.state === 'updated' ? line(r, 'Updated ✓', 'ok') : r.state === 'same' ? line(r, 'Not updated', 'muted') : line(r, 'Update ready', 'updready')))}
        </ul>
      ) : view.unknown.length ? <div class="fixclear">No update found</div>
        : <div class="fixclear"><span class="fixtick" aria-hidden="true">✓</span>Every app up to date</div>}
      {rest && (
        <details class="updrest">
          <summary>{rest}</summary>
          <ul class={'fixrows' + (ran ? ' ran' : '')}>
            {view.unknown.map((r) => line(r, 'Can’t check', 'muted'))}
            {view.current.map((r) => line(r, 'Up to date', 'muted'))}
          </ul>
        </details>
      )}
      {view.held.length > 0 && <p class="updheld muted">Held: {view.held.join(', ')}</p>}
    </div>
  );
}
