// Fix it's rows (the owner's mock-up, Dec 19): one per app or thing Fix it would fix, why on the left, what it does
// on the right; once it has run, each says Fixed, or Didn't work with its app's Logs. The words come from what
// homelab fix --json says it would do (app/fixplan.go), so the sheet and Fix it never disagree.
import { AppMark } from '../parts/AppMark';

export interface FixRow {
  key: string;
  id?: string;
  name: string;
  why: string;
  what: string;
  /** After the run: fixed, or still needing it; while running, working. */
  state?: 'working' | 'fixed' | 'failed';
}

const kinds: Record<string, { why: string; what: string }> = {
  down: { why: 'Not running', what: 'Start' },
  unwell: { why: 'Not answering', what: 'Restart' },
  changed: { why: 'Settings changed', what: 'Restart with new settings' },
};

/** The rows for a plan: an app's for each app, then the homelab's own (CrowdSec, space, jobs). */
export function fixRows(p: api.FixPlan): FixRow[] {
  if (!p.runtime) return [{ key: 'runtime', name: 'Containers', why: 'Not running', what: 'Start them' }];
  const rows: FixRow[] = [];
  for (const it of p.items || []) {
    const k = kinds[it.kind];
    if (k) for (const a of it.apps || []) rows.push({ key: `${it.kind}:${a.id}`, id: a.id, name: a.name, ...k });
    else if (it.kind === 'bouncer') rows.push({ key: 'bouncer', name: 'CrowdSec', why: 'Bans not enforced', what: 'Reconnect the proxy' });
    else if (it.kind === 'space') rows.push({ key: 'space', name: 'Disk space', why: 'Getting full', what: 'Remove unused images' });
    else if (it.kind === 'jobs') rows.push({ key: 'jobs', name: 'Scheduled jobs', why: `${(it.jobs || []).length} missing`, what: 'Install' });
  }
  return rows;
}

/** What the button and title say: Fix 2 apps, or Fix 3 things when one isn't an app. */
export function fixLabel(rows: FixRow[]): string {
  const n = rows.length, apps = rows.every((r) => r.id);
  return `Fix ${n} ${apps ? (n === 1 ? 'app' : 'apps') : n === 1 ? 'thing' : 'things'}`;
}

/** The title once it has run: Fixed 3 apps, Fixed 3 of 4, or Nothing fixed. */
export function fixedTitle(rows: FixRow[]): string {
  const n = rows.filter((r) => r.state === 'fixed').length;
  return !n ? 'Nothing fixed' : n < rows.length ? `Fixed ${n} of ${rows.length}` : fixLabel(rows).replace('Fix', 'Fixed');
}

export function FixRows({ rows, logs }: { rows: FixRow[]; logs: (id: string) => void }) {
  if (!rows.length) {
    return <div class="fixclear"><span class="fixtick" aria-hidden="true">✓</span>All apps running</div>;
  }
  return (
    <ul class={'fixrows' + (rows.some((r) => r.state) ? ' ran' : '')}>
      {rows.map((r) => (
        <li key={r.key} data-key={r.key}>
          {r.id ? <AppMark id={r.id} name={r.name} icon="" small /> : <span class="appmark mini" aria-hidden="true">{r.name.slice(0, 1)}</span>}
          <span class="fixname"><strong>{r.name}</strong><span class="muted">{r.why}</span></span>
          <span class="fixdo">
            {r.state === 'fixed' ? <span class="ok">Fixed ✓</span>
              : r.state === 'failed' ? <><span class="bad">{r.key === 'space' ? 'Still full' : 'Didn’t work'}</span>{r.id && <> · <button type="button" class="linkbtn" onClick={() => logs(r.id!)}>Logs</button></>}</>
              : r.state === 'working' ? <span class="muted">Fixing…</span>
              : <span class="muted">{r.what}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}
