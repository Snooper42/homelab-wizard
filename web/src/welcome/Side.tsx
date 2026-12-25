// The sidebar on the Welcome: what this homelab will have, one more line with each pick, ticked off as it starts (the owner,
// Dec 24: "the side bar looks empty… that should populate as the app is setting up").
import { render } from '../parts/guard';
import { starterLooks } from '../choose/Choose';
import { Icon } from '../Icon';

export type SideState = 'pick' | 'waiting' | 'now' | 'done';
export interface SideLine { id: string; name: string; icon: string; tint: string; state: SideState }

/** Every homelab's own, before anything is picked. */
const own: [string, string, string, string][] = [['backups', 'Backups', 'archive', 'var(--tint-green)'], ['updates', 'Updates', 'update', 'var(--tint-orange)'], ['alerts', 'Alerts', 'bell', 'var(--tint-red)']];

/** The lines: the homelab's own, then the picks. ran is what has started, starting what is now; none while picking. */
export function sideLines(picked: api.Preset[], uses: { library: boolean; finances: boolean }, at: { own: SideState; ran: Set<string>; starting: Set<string>; all?: boolean } | null): SideLine[] {
  const of = (p: api.Preset): SideState => (!at ? 'pick' : at.all || p.apps.every((a) => at.ran.has(a)) ? 'done' : p.apps.some((a) => at.starting.has(a) || at.ran.has(a)) ? 'now' : 'waiting');
  return [
    ...own.map(([id, name, icon, tint]) => ({ id, name, icon, tint, state: at ? at.own : 'pick' as const })),
    ...picked.map((p) => { const [icon, tint] = starterLooks[p.id] || ['folder', 'var(--tint-blue)']; return { id: p.id, name: p.name, icon, tint, state: of(p) }; }),
    ...([['library', 'Library', 'var(--tint-blue)'], ['finances', 'Finances', 'var(--tint-green)']] as const).filter(([id]) => uses[id])
      .map(([id, name, tint]) => ({ id, name, icon: id, tint, state: (!at ? 'pick' : at.all ? 'done' : 'waiting') as SideState })),
  ];
}

const said = { pick: '', waiting: 'Waiting', now: 'Starting', done: 'Ready' };

export function mountWelcomeSide(el: HTMLElement, lines: SideLine[]) {
  render(<>
    <h2 class="navhead">Your homelab</h2>
    <ul aria-label="Your homelab">
      {lines.map((l) => <li key={l.id} class={l.state} title={[l.name, said[l.state]].filter(Boolean).join(' · ')}>
        <span class="sq" style={`--tint:${l.tint}`}><Icon name={l.icon} /></span><span class="grow">{l.name}</span>
        {l.state === 'now' ? <span class="spinner" role="img" aria-label="Starting" /> : l.state === 'done' && <span class="ready" role="img" aria-label="Ready"><Icon name="check" /></span>}
      </li>)}
    </ul>
  </>, el);
}
