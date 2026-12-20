// Remove old containers' rows (the owner's yes to the mock-up, Dec 19: the Update apps sheet's way, not the command's
// words): a row per stopped container an older setup left behind whose app the homelab now runs, its logo, the app and
// the image it ran, then Removed ✓ once run. Volumes and folders stay, said once with the why behind ⓘ. The words come
// from homelab cleanup --json (app/cleanupplan.go).
import { AppMark } from '../parts/AppMark';
import { Hover } from '../parts/Hover';

export interface CleanupRow {
  name: string;
  app: string;
  appName: string;
  image: string;
  /** After the run: gone, or still there (a removal Docker refused). */
  state?: 'removed' | 'kept';
}

export function cleanupRows(p: api.CleanupPlan): CleanupRow[] {
  return (p.containers || []).map((c) => ({ name: c.name, app: c.app, appName: c.appName || c.name, image: c.image }));
}

/** The rows after a run: each container the plan read again still names was kept, the rest removed. */
export function afterCleanup(rows: CleanupRow[], again: api.CleanupPlan | null): CleanupRow[] {
  const left = new Set((again?.containers || []).map((c) => c.name));
  return rows.map((r) => ({ ...r, state: again && !left.has(r.name) ? 'removed' : 'kept' }));
}

export function CleanupRows({ rows, logs }: { rows: CleanupRow[]; logs: () => void }) {
  const ran = rows.some((r) => r.state);
  return (
    <div class="updrows cleanrows">
      {rows.length ? (
        <ul class={'fixrows' + (ran ? ' ran' : '')}>
          {rows.map((r) => (
            <li key={r.name} data-key={r.name}>
              <AppMark id={r.app} name={r.appName} icon="" small />
              <span class="fixname"><strong>{r.appName}</strong><span class="muted">{r.image}</span></span>
              <span class="fixdo">
                {r.state === 'removed' ? <span class="ok">Removed ✓</span>
                  : r.state === 'kept' ? <><span class="muted">Not removed</span> · <button type="button" class="linkbtn" onClick={logs}>Details</button></>
                  : <span class="muted">Stopped</span>}
              </span>
            </li>
          ))}
        </ul>
      ) : <div class="fixclear"><span class="fixtick" aria-hidden="true">✓</span>No old containers left behind</div>}
      {rows.length > 0 && !ran && <p class="updheld muted">Volumes and folders stay <Hover label="i" cls="helptip" tip="Only the stopped containers go. Their volumes stay unless you run homelab cleanup --volumes on this computer; the folders they used are never touched." /></p>}
    </div>
  );
}
