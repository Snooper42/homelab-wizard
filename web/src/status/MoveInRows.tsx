// Move apps in: a row per app already running on this machine outside the homelab, ticked where it can come along whole.
// One that would leave something behind stays as it is, and says why. Each is Moved in, or Put back if it doesn't start.
// The words come from homelab adopt --all --json (app/moveinplan.go), and how far it is from its lines.
import { AppMark } from '../parts/AppMark';
import { Hover } from '../parts/Hover';

export type MoveState = 'waiting' | 'moving' | 'in' | 'back';
export interface MoveRow {
  id: string;
  name: string;
  from: string;
  ready: boolean;
  why: string;
  on: boolean;
  state?: MoveState;
}

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** The ready ones first, each ticked. */
export function moveRows(p: api.MoveInPlan): MoveRow[] {
  return p.apps.map((a) => ({ id: a.id, name: a.name, from: a.from.join(', '), ready: a.ready, why: (a.why || []).map(capital).join('. '), on: a.ready }))
    .sort((x, y) => Number(y.ready) - Number(x.ready));
}

/** Where each stands, from what the command has said so far: "✓ Sonarr moved in", "✗ Sonarr: why". The first not said yet is being moved. */
export function moveStates(rows: MoveRow[], log: string, over: boolean): MoveRow[] {
  let moving = over;
  const lines = log.split('\n').map((l) => l.trim());
  return rows.map((r) => {
    if (!r.on) return r;
    if (lines.includes(`✓ ${r.name} moved in`)) return { ...r, state: 'in' as const };
    const bad = lines.find((l) => l.startsWith(`✗ ${r.name}: `));
    if (bad) return { ...r, state: 'back' as const, why: capital(bad.slice(r.name.length + 4).replace(/; not adopted.*$/, '')) };
    if (over) return { ...r, state: 'back' as const, why: '' };
    const state: MoveState = moving ? 'waiting' : 'moving';
    moving = true;
    return { ...r, state };
  });
}

const said = (r: MoveRow, logs: () => void) => {
  if (!r.ready) return <span class="muted">Stays</span>;
  if (r.state === 'in') return <span class="ok">Moved in ✓</span>;
  if (r.state === 'back') return <><span class="muted">Put back</span> · <button type="button" class="linkbtn" onClick={logs}>Details</button></>;
  if (r.state === 'moving') return <span class="muted">Moving…</span>;
  return r.state === 'waiting' && r.on ? <span class="muted">Waiting</span> : null;
};

export function MoveInRows({ rows, others, tick, logs }: { rows: MoveRow[]; others: string[]; tick: (id: string, on: boolean) => void; logs: () => void }) {
  const ran = rows.some((r) => r.state), stay = others.length;
  return (
    <div class="updrows moverows">
      {rows.length ? (
        <ul class={'fixrows' + (ran ? ' ran' : '')}>
          {rows.map((r) => (
            <li key={r.id} data-key={r.id}>
              <AppMark id={r.id} name={r.name} icon="" small />
              <span class="fixname"><strong>{r.name}</strong><span class="muted" title={r.from}>{r.why && (!r.ready || r.state === 'back') ? r.why : r.from}</span></span>
              <span class="fixdo">{said(r, logs) || <input type="checkbox" class="switch" role="switch" aria-label={`Move ${r.name} in`} checked={r.on} disabled={ran} onChange={(e) => tick(r.id, e.currentTarget.checked)} />}</span>
            </li>
          ))}
        </ul>
      ) : <div class="fixclear"><span class="fixtick" aria-hidden="true">✓</span>Every app here is the homelab's</div>}
      {rows.length > 0 && !ran && <p class="updheld muted">Nothing is deleted <Hover label="i" cls="helptip" tip="Each app is stopped, its data copied, then started here. The old one stays, stopped, with its own data, and runs again if the new one doesn't start." /></p>}
      {stay > 0 && !ran && <p class="updheld muted moveothers">{stay} {stay === 1 ? 'other container stays' : 'other containers stay'} as {stay === 1 ? 'it is' : 'they are'} <Hover label="i" cls="helptip" tip={`Not in the Store: ${others.join(', ')}`} /></p>}
    </div>
  );
}
