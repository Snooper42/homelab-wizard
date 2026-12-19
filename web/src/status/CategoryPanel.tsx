import { render } from '../parts/guard';
import { AppMark } from '../parts/AppMark';
import { Card } from '../parts/Card';
import { Icon } from '../Icon';
import { attention, fixAction } from './Tiles';
import { dismiss } from './dismissed';

export interface PanelRow { id: string; label: string; apps: api.AppStatus[]; stopped: string[];
  /** What its line says in place of its apps' names while none stopped (Media automation's, arr item 8). */
  summary?: string }

/** How many letters two names may have together and still fit on a row beside the logos, on a phone too (the iPhone's StatusCategory.line). */
const lineFits = 18;

/** still: a wall screen's, where nothing is pressed: each row is its words, no button (its buttons are never shown). */
export function CategoryPanel({ rows, icons, open, fix, still }: PanelProps) {
  const act = fix;
  if (!rows.length) return null;
  return (
    <Card kind="ovpanel" id="statusPanelCard">
      <ul class="ovrows">
        {rows.map((r) => {
          const running = r.apps.filter((a) => a.state === 'running').length;
          const names = r.apps.map((a) => a.name);
          // A stopped app named first, then the others: two while they fit on the row, else one, and a count.
          const lead = r.stopped.length ? [`${r.stopped.join(', ')} stopped`, ...names.filter((n) => !r.stopped.includes(n))] : names;
          const shown = lead.length > 1 && lead[0].length + lead[1].length <= lineFits ? 2 : 1;
          // Its apps' names only when one stopped: the row is its name otherwise (the owner, Dec 1: "way less words").
          const line = r.stopped.length ? lead.slice(0, shown).join(' · ') + (lead.length > shown ? ` +${lead.length - shown}` : '') : '';
          const warn = r.stopped.length > 0;
          // Those Fix repairs, said on their row: an amber pill beside the running count, so "Fix 3 apps" up top
          // matches what the rows show, with × to close it until something new goes wrong (the owner, Dec 1). The ×
          // and the chevron sit beside the row's button, never in it: a button can't hold another.
          const fix = r.apps.filter(attention);
          const inside = <>
            <span class="ovlogos" aria-hidden="true">{r.apps.slice(0, 3).map((a) => <AppMark key={a.id} id={a.id} name={a.name} icon={icons?.[a.id] || ''} small />)}</span>
            <span class="ovname"><strong>{r.label}</strong>{line && <span class="muted">{line}</span>}</span>
            <span class={'pill ' + (warn ? 'warn' : 'ok')}>{!warn && <Icon name="check" />}<span>{warn ? `${running} of ${r.apps.length}` : running}<span class="pillword"> running</span></span></span>
          </>;
          return (
            <li key={r.id} class="ovli">
              {still ? <div class="ovrow" data-key={r.id}>{inside}</div>
                : <button type="button" class="ovrow" data-key={r.id} title={names.join(', ')} onClick={() => open(r.id)}>{inside}</button>}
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

interface PanelProps { rows: PanelRow[]; icons?: Record<string, string>; open: (id: string) => void; fix?: (apps: api.AppStatus[]) => void; still?: boolean }
export const mountCategoryPanel = (el: Element, p: PanelProps | null) => render(p && <CategoryPanel {...p} />, el);
