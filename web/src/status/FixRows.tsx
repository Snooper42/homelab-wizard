// Fix it's rows (the owner's mock-up, Dec 19): one per app or thing Fix it would fix, why on the left, what it does
// on the right; once it has run, each says Fixed, or Didn't work with its app's Logs. The words come from what
// homelab fix --json says it would do (app/fixplan.go), so the sheet and Fix it never disagree.
import { AppMark } from '../parts/AppMark';
import { NO_DRIVE, updateWhy } from './UpdateRows';

export interface FixRow {
  key: string;
  id?: string;
  name: string;
  why: string;
  what: string;
  /** After the run: fixed, or still needing it; while running, working. */
  state?: 'working' | 'fixed' | 'failed';
  /** While working, in place of Fixing…: Downloading…, or Waiting. */
  doing?: string;
  /** What the command said of one that failed, in full: on hover. */
  said?: string;
}

/** What homelab fix's log says went wrong with an app ("! recreate calibre-web: …"), "" when it says nothing of it. */
export function fixSaid(log: string, id: string): string {
  for (const l of log.split('\n')) {
    const m = /^\s*!\s+(?:(?:recreate|restart) ([a-z0-9-]+(?:, [a-z0-9-]+)*): (.+)|(the dump before .+))$/.exec(l);
    // The plan leaves it out, and says why: "= duplicati  the media drive /Volumes/Media is not mounted".
    const left = /^\s*=\s+([a-z0-9-]+)\s{2,}(.+)$/.exec(l);
    if (left && left[1] === id) return left[2].trim();
    if (m && (m[3] || m[1].split(', ').includes(id))) return m[3] || m[2];
  }
  return '';
}

const kinds: Record<string, { why: string; what: string }> = {
  down: { why: 'Not running', what: 'Start' },
  missing: { why: 'Not installed', what: 'Install' },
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

/** The rows for the apps an amber button names, each with why and what it does (homelab start or restart, which
 * applies new settings). */
export function mendRows(apps: { id: string; name: string; state: string; settingsChanged?: boolean }[]): FixRow[] {
  return apps.map((a) => ({ key: a.id, id: a.id, name: a.name, ...kinds[a.state === 'missing' ? 'missing' : a.settingsChanged ? 'changed' : 'unwell'] }));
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

/** place: opens where the media lives, for an app whose drive isn't there. */
export function FixRows({ rows, page, place }: { rows: FixRow[]; page: (id: string) => void; place?: () => void }) {
  if (!rows.length) {
    return <div class="fixclear"><span class="fixtick" aria-hidden="true">✓</span>All apps running</div>;
  }
  return (
    <ul class={'fixrows' + (rows.some((r) => r.state) ? ' ran' : '')}>
      {rows.map((r) => (
        <li key={r.key} data-key={r.key}>
          {r.id ? <AppMark id={r.id} name={r.name} icon="" small /> : <span class="appmark mini" aria-hidden="true">{r.name.slice(0, 1)}</span>}
          <span class="fixname"><strong>{r.name}</strong><span class="muted" title={r.said || undefined}>{r.said ? updateWhy(r.said) : r.why}</span></span>
          <span class="fixdo">
            {r.state === 'fixed' ? <span class="ok">Fixed ✓</span>
              : r.state === 'failed' ? <><span class="bad">{r.key === 'space' ? 'Still full' : 'Didn’t work'}</span>{place && NO_DRIVE.test(r.said || '') ? <> · <button type="button" class="linkbtn" onClick={place}>Choose folder…</button></> : r.id && <> · <button type="button" class="linkbtn" onClick={() => page(r.id!)}>Open its page</button></>}</>
              : r.state === 'working' ? <span class="muted">{r.doing || 'Fixing…'}</span>
              : <span class="muted">{r.what}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}
