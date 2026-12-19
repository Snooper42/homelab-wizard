// Which apps a running job is updating right now (the owner, Dec 19: Home "all jumpy too while it's updating in the
// background"). Each app restarts as it is updated: for a moment it is stopped, and Home grew a stopped line, an amber
// pill and a Fix button, then took them back. An app the job is building, replacing or starting is updating, not stopped.

/** The stages of an app being downloaded, built, replaced and started (internal/progress), and just started. */
const building = new Set(['waiting', 'downloading', 'downloaded', 'building', 'setting-up', 'replacing', 'starting', 'running']);

/** How long after its last word from the job an app still counts as updating: its restart can show a poll later. */
export const busyFor = 2 * 60 * 1000;

let rows: Record<string, { stage: string; failed: boolean; at: number }> = {};

/** A job's word about an app (jobs.ts' jobApp). */
export function noteBusy(u: progress.Update, now = Date.now()) {
  rows[u.app] = { stage: u.stage, failed: !!u.failed, at: now };
}

/** A new job: none of the last one's apps is updating any more. */
export function resetBusy() { rows = {}; }

/** Whether the job is updating id now: building, replacing or starting it, or just started it, not failed or stopping. */
export function busy(id: string, now = Date.now()): boolean {
  const r = rows[id];
  return !!r && !r.failed && building.has(r.stage) && now - r.at < busyFor;
}

/** Status as Home shows it while a job updates apps: an app it is updating counts as running (Updating on its row), so
 * no stopped line, no amber, no Fix for it. The same status back when the job updates none of its apps. */
export function steady(st: api.Status, now = Date.now()): api.Status {
  const ids = st.apps.filter((a) => busy(a.id, now) && unsteady(a)).map((a) => a.id);
  if (!ids.length) return st;
  // The same status gives the same answer while the same apps are updating: Home compares statuses by identity.
  const key = ids.join(' ');
  if (last && last.from === st && last.key === key) return last.to;
  const to = { ...st, apps: st.apps.map((a) => (ids.includes(a.id) ? { ...a, state: 'running', health: '', notAnswering: '' } : a)) };
  last = { from: st, key, to };
  return to;
}
let last: { from: api.Status; key: string; to: api.Status } | null = null;

const unsteady = (a: api.AppStatus) => a.state !== 'running' || a.health === 'restarting' || a.health === 'unhealthy' || !!a.notAnswering;
