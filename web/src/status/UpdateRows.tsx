// Update apps' rows (the owner, Dec 19: the Fix it sheet's way, not the command's words): one row per app whose
// releases show a newer version than the one it runs, its versions on the left and What's new on the right; the apps
// already on their newest release, and those whose running version isn't known, as one folded count; the held apps in
// a line. An app whose version isn't known has no row (the owner, Dec 21: "that list over time should get smaller but
// it's always every app"): it can't be told from one already on its newest, so a row for it never went. Once it has run, each row says Updated, or Not
// updated with its app's Logs. The words come from homelab update --all --json (app/updateplan.go).
import { AppMark } from '../parts/AppMark';

export interface UpdateRow {
  id: string;
  name: string;
  /** The version it runs; to is the newest release its image's tag can bring. */
  from: string;
  to: string;
  page?: string;
  /** After the run: on a new image; or not, which for an app with a known newer release is worth its Logs. */
  state?: 'working' | 'updated' | 'same';
}

export interface UpdateView {
  rows: UpdateRow[];
  /** The apps on their newest release, and those whose releases aren't known: by name. */
  current: string[];
  unknown: string[];
  held: string[];
  /** How many apps Update all pulls (every one but the held). */
  total: number;
}

export function updateView(p: api.UpdatePlan): UpdateView {
  const v: UpdateView = { rows: [], current: [], unknown: [], held: (p.held || []).map((h) => h.name), total: (p.apps || []).length };
  for (const a of p.apps || []) {
    if (a.news === 'new' && a.running) v.rows.push({ id: a.id, name: a.name, from: a.running, to: a.newest || '', page: a.page });
    else if (a.news === 'current') v.current.push(a.name);
    else v.unknown.push(a.name);
  }
  return v;
}

export function UpdateRows({ view, open, logs }: { view: UpdateView; open: (url: string) => void; logs: (id: string) => void }) {
  const ran = view.rows.some((r) => r.state);
  const rest = [view.current.length ? `${view.current.length} up to date` : '', view.unknown.length ? `${view.unknown.length} not known` : ''].filter(Boolean).join(' · ');
  return (
    <div class="updrows">
      {view.rows.length ? (
        <ul class={'fixrows' + (ran ? ' ran' : '')}>
          {view.rows.map((r) => (
            <li key={r.id} data-key={r.id}>
              <AppMark id={r.id} name={r.name} icon="" small />
              <span class="fixname"><strong>{r.name}</strong><span class="muted">{`${r.from} → ${r.to}`}</span></span>
              <span class="fixdo">
                {r.state === 'updated' ? <span class="ok">Updated ✓</span>
                  : r.state === 'same' ? <><span class="muted">Not updated</span> · <button type="button" class="linkbtn" onClick={() => logs(r.id)}>Logs</button></>
                  : r.state === 'working' ? <span class="muted">Updating…</span>
                  : r.page ? <button type="button" class="linkbtn" onClick={() => open(r.page!)}>What’s new</button> : null}
              </span>
            </li>
          ))}
        </ul>
      ) : view.unknown.length ? <div class="fixclear">No newer release known</div>
        : <div class="fixclear"><span class="fixtick" aria-hidden="true">✓</span>Every app on its newest release</div>}
      {rest && (
        <details class="updrest">
          <summary>{rest}</summary>
          {view.current.length > 0 && <p><span class="muted">Up to date:</span> {view.current.join(', ')}</p>}
          {view.unknown.length > 0 && <p><span class="muted">Not known:</span> {view.unknown.join(', ')}</p>}
        </details>
      )}
      {view.held.length > 0 && <p class="updheld muted">Held: {view.held.join(', ')}</p>}
    </div>
  );
}
