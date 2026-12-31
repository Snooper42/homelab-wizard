import { render } from '../parts/guard';
import { AppMark } from '../parts/AppMark';
import { Card } from '../parts/Card';
import { Icon } from '../Icon';
import { attention, fixAction, troubleLine } from './Tiles';
import { dismiss } from './dismissed';
import { openSite, OtherMark, othersLine, othersWrong } from './Others';

export interface PanelRow { id: string; label: string; apps: api.AppStatus[]; stopped: string[];
  /** What its line says in place of its apps' names while none stopped (Media automation's, arr item 8). */
  summary?: string;
  /** The other containers it watches (Your own apps): counted, and said when one stopped. No Fix: it only looks. */
  others?: outside.Other[] }

/** still: a wall screen's, where nothing is pressed: each row is its words, no button (its buttons are never shown). */
/** Your own sites, one press away. */
const Links = ({ links }: { links: outside.Other[] }) => (
  <Card kind="ovlinks" id="statusLinks">
    <ul>{links.map((o) => <li key={o.name}><button type="button" title={o.address} onClick={() => openSite(o.address!)}><OtherMark o={o} /><span>{o.name}</span></button></li>)}</ul>
  </Card>
);

export function CategoryPanel({ rows, icons, open, fix, still }: PanelProps) {
  const act = fix;
  if (!rows.length) return null;
  return (
    <Card kind="ovpanel" id="statusPanelCard">
      <ul class="ovrows">
        {rows.map((r) => {
          const others = r.others || [], wrong = othersWrong(others), total = r.apps.length + others.length;
          const running = r.apps.filter((a) => a.state === 'running').length + others.length - wrong.length;
          const names = [...r.apps, ...others].map((a) => a.name);
          // What needs a look, in the Apps card's words (a running app that doesn't answer never stopped), and only that:
          // "Mealie stopped +1" counted an app that was fine, and read as two stopped. None: the row is its name otherwise
          // (the owner, Dec 1: "way less words"), and every app's is on hover.
          const line = [r.stopped.length ? troubleLine(r.apps.filter((a) => r.stopped.includes(a.name))) : '', othersLine(wrong)].filter(Boolean).join(' · ');
          const warn = r.stopped.length + wrong.length > 0;
          // Its apps all run outside the homelab: "0 running" beside a green dot said the opposite.
          const away = !running && !others.length && r.apps.every((a) => a.state === 'elsewhere');
          // None runs and nothing is wrong: they rest until opened, so not a green "0 running" (the owner, Dec 26).
          const rest = !running && !warn && !away && r.apps.some((a) => a.asleep);
          // Those Fix repairs, said on their row: an amber pill beside the running count, so "Fix 3 apps" up top
          // matches what the rows show, with × to close it until something new goes wrong (the owner, Dec 1). The ×
          // and the chevron sit beside the row's button, never in it: a button can't hold another.
          const fix = r.apps.filter(attention);
          const inside = <>
            <span class="ovlogos" aria-hidden="true">{r.apps.slice(0, 3).map((a) => <AppMark key={a.id} id={a.id} name={a.name} icon={icons?.[a.id] || ''} small />)}
              {others.slice(0, Math.max(0, 3 - r.apps.length)).map((o) => <OtherMark key={'other:' + o.name} o={o} />)}</span>
            <span class="ovname"><strong>{r.label}</strong>{line && <span class="muted">{line}</span>}</span>
            {/* Quiet while all is well (eight green pills said nothing): a small dot and the count; amber only for trouble. */}
            {(away || rest) && !warn ? <span class="ovrun muted">{rest ? 'Asleep' : 'Runs elsewhere'}</span> : <span class={warn ? 'pill warn' : 'ovrun'}>{!warn && <i class={'dot' + (running ? ' ok' : '')} aria-hidden="true" />}<span>{running < total && warn ? `${running} of ${total}` : running}<span class="pillword"> running</span></span></span>}
          </>;
          return (
            <li key={r.id} class="ovli">
              {still ? <div class="ovrow" data-key={r.id}>{inside}</div>
                : <button type="button" class="ovrow" data-key={r.id} onClick={() => open(r.id)}>{inside}</button>}
              {!still && fix.length > 0 && (
                <span class="pill warn ovfix" title={(({ verb, more }) => `${verb}${more}: `)(fixAction(fix)) + fix.map((a) => a.name).join(', ')}>
                  {/* The yellow is the action (the owner, Dec 1): it restarts the apps it names, applying new settings. */}
                  {act ? <button type="button" class="pillgo" onClick={() => act(fix)}>{fixAction(fix).verb} ({fix.length})</button>
                    : <span>⚠ {fix.length}<span class="pillword"> need{fix.length === 1 ? 's' : ''} attention</span></span>}
                  <button type="button" class="pillx" aria-label={`Hide the warning on ${r.label}`} title="Hide this warning until something new goes wrong" onClick={() => dismiss(fix)}><Icon name="x" /></button>
                </span>
              )}
              {!still && <button type="button" class="ovchev" tabIndex={-1} aria-hidden="true" onClick={() => open(r.id)}><Icon name="chevron" /></button>}
            </li>
          );
        })}
      </ul>
    </Card>
  );
}

interface PanelProps { rows: PanelRow[]; icons?: Record<string, string>; open: (id: string) => void; fix?: (apps: api.AppStatus[]) => void; still?: boolean; links?: outside.Other[] }
export const mountCategoryPanel = (el: Element, p: PanelProps | null) => render(p && <><CategoryPanel {...p} />{!p.still && !!p.links?.length && <Links links={p.links} />}</>, el);
