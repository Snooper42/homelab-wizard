// Memory's Running now (the owner, Dec 28): every app running and what it holds, its database and cache with it, sorted by
// either, alone or by group; one, several, a group or all of them stopped at once, with Undo after (actions.ts).
import { keepsYouIn } from './stopFor';
import { useEffect, useState } from 'preact/hooks';
import { catLabel } from '../choose/InstallSheet';
import { AppMark } from '../parts/AppMark';
import { Card } from '../parts/Card';
import { Segmented } from '../parts/Segmented';
import { readings, type AnalyticsProps } from './Analytics';
import { heldText, partsOf, upForWords } from './memory';

type Key = 'app' | 'mem';
interface Group { id: string; name: string; ids: string[] }

export function Running({ p }: { p: AnalyticsProps }) {
  const { byId, info, nameOf, mem } = readings(p), pending = p.pending || {}, parts = partsOf(p.stats, p.catalog);
  const [by, setBy] = useState('apps'), [sort, setSort] = useState<{ key: Key; down: boolean }>({ key: 'mem', down: true });
  const [on, setOn] = useState<string[]>([]), [sure, setSure] = useState('');
  const ids = Object.keys(mem).filter((id) => byId[id]?.state === 'running' || pending[id]?.action === 'stop');
  // What an app at rest or stopped still has up (a database another app needs): in the sum, so in the list too. A reading
  // with the app itself in it is from before it stopped.
  const only = Object.keys(mem).filter((id) => byId[id] && !ids.includes(id) && mem[id] >= 2 ** 20 && !p.stats.some((x) => x.name === id));
  // One that stopped, or is stopping, is no longer picked.
  const doing = (id: string) => !!pending[id] && !pending[id].failed;
  const picked = on.filter((id) => ids.includes(id) && !doing(id));
  const sum = (l: string[]) => l.reduce((s, id) => s + (mem[id] || 0), 0);
  // A second press that never comes is no longer waited for.
  useEffect(() => { if (!sure) return; const t = setTimeout(() => setSure(''), 5000); return () => clearTimeout(t); }, [sure]);
  const order = (name: (x: string) => string, held: (x: string) => number) => (a: string, b: string) => {
    const n = sort.key === 'mem' ? held(a) - held(b) : name(a).localeCompare(name(b));
    return (sort.down ? -n : n) || name(a).localeCompare(name(b));
  };
  const sorted = [...ids, ...only].sort(order(nameOf, (id) => mem[id] || 0));
  const cats: Record<string, Group> = {};
  for (const id of sorted) {
    const c = info(id)?.category || '', known = p.catalog?.categories.find((x) => x.id === c);
    (cats[c] ||= { id: c, name: known ? catLabel(known.id, known.label) : 'Other', ids: [] }).ids.push(id);
  }
  const groups = by === 'groups' ? Object.keys(cats).sort(order((c) => cats[c].name, (c) => sum(cats[c].ids))).map((c) => cats[c]) : [{ id: '', name: '', ids: sorted }];
  const most = Math.max(1, ...sorted.map((id) => mem[id] || 0));
  const free = (l: string[]) => l.filter((id) => ids.includes(id) && !doing(id) && !keepsYouIn(id));
  const toggle = (l: string[], add: boolean) => { setSure(''); setOn(add ? [...new Set([...picked, ...l])] : picked.filter((id) => !l.includes(id))); };
  // Pressed twice, as Stop is in an app's menu.
  const stop = (key: string, l: string[]) => {
    if (sure !== key) { setSure(key); return; }
    setSure(''); setOn(picked.filter((id) => !l.includes(id)));
    p.stopApps!(l.map((id) => byId[id]));
  };
  const stopButton = (key: string, l: string[], what: string) => (
    <button type="button" class={'small antstop' + (sure === key ? ' danger' : '')} disabled={!l.length} aria-label={sure === key ? `Really stop ${what}` : `Stop ${what}`} onClick={() => stop(key, l)}>{sure === key ? 'Really stop?' : 'Stop'}</button>
  );
  const box = (label: string, l: string[]) => {
    const n = l.filter((id) => picked.includes(id)).length;
    return <input type="checkbox" aria-label={label} disabled={!l.length} checked={!!n && n === l.length} ref={(e) => { if (e) e.indeterminate = n > 0 && n < l.length; }} onChange={(e) => toggle(l, (e.target as HTMLInputElement).checked)} />;
  };
  const head = (key: Key, label: string) => (
    <th class={key === 'mem' ? 'num' : undefined} aria-sort={sort.key === key ? (sort.down ? 'descending' : 'ascending') : 'none'}>
      <button type="button" class="antsort" onClick={() => setSort({ key, down: sort.key === key ? !sort.down : key === 'mem' })}>{label}{sort.key === key ? (sort.down ? ' ↓' : ' ↑') : ''}</button>
    </th>
  );
  const may = !!p.stopApps, counted = (n: number) => `${n} ${n === 1 ? 'app' : 'apps'}`;
  return (
    <Card kind="antapps" id="antRunning">
      <div class="anthead">
        <h2>Running now</h2>
        {sorted.length > 0 && <Segmented label="Show" value={by} options={[['apps', 'Apps'], ['groups', 'Groups']]} pick={(v) => { setBy(v); setSure(''); }} />}
      </div>
      {sorted.length ? <>
        <div class="antpicked"><span class="muted" id="antPicked">{picked.length ? `${picked.length} selected · ${heldText(sum(picked))}` : `${counted(ids.length)} · ${heldText(sum(sorted))}`}</span>
          {picked.length > 0 && <span class="antpickedacts">{picked.includes('adguard-home') && <span class="warn">The house's internet needs AdGuard Home</span>}
            <button type="button" class="small" onClick={() => { setOn([]); setSure(''); }}>Clear</button>
            <button type="button" id="antStopPicked" class={'small ' + (sure === 'picked' ? 'danger' : 'primary')} onClick={() => stop('picked', picked)}>{sure === 'picked' ? `Really stop ${counted(picked.length)}?` : `Stop ${counted(picked.length)}`}</button></span>}
        </div>
        <table class={'antruns' + (may ? ' may' : '')}>
          <thead><tr>{may && <th class="pick">{box('Select every app', free(ids))}</th>}{head('app', 'App')}{head('mem', 'Memory')}{may && <th class="act"><span class="sr">Stop</span></th>}</tr></thead>
          {groups.map((g) => (
            <tbody key={g.id} data-group={g.id || undefined}>
              {g.name && <tr class="antgroup">{may && <td class="pick">{box(`Select ${g.name}`, free(g.ids))}</td>}<th scope="rowgroup">{g.name}</th><td class="num">{heldText(sum(g.ids))}</td>
                {may && <td class="act">{stopButton('group:' + g.id, free(g.ids), g.name)}</td>}</tr>}
              {g.ids.map((id) => (
                <tr key={id} data-app={id}>
                  {may && <td class="pick">{!only.includes(id) && box(`Select ${nameOf(id)}`, free([id]))}</td>}
                  <td><button type="button" class="antname" onClick={() => p.page(byId[id])}><AppMark id={id} name={nameOf(id)} icon={p.icons?.[id] || ''} small /><span class="antappname">{nameOf(id)}</span>{only.includes(id) && <span class="muted antwhy">Helpers only</span>}{upForWords[byId[id]?.upFor || ''] && <span class="muted antwhy">{upForWords[byId[id].upFor!]}</span>}</button></td>
                  <td class="num" title={parts[id]?.length > 1 || only.includes(id) && parts[id] ? parts[id].map((x) => `${x.name} ${heldText(x.bytes)}`).join('\n') : undefined}><span class="antmem"><span class="antbar" aria-hidden="true"><span style={{ width: `${Math.max(2, Math.round(((mem[id] || 0) / most) * 100))}%` }} /></span>{pending[id]?.failed ? <span class="bad" title={pending[id].failed}>Didn't stop</span> : <span class="antmemfig">{pending[id] ? pending[id].note || 'Stopping…' : heldText(mem[id] || 0)}</span>}</span></td>
                  {may && <td class="act">{!only.includes(id) && !keepsYouIn(id) && (!pending[id] || pending[id].failed) && stopButton(id, [id], nameOf(id))}</td>}
                </tr>
              ))}
            </tbody>
          ))}
        </table>
      </> : <p class="muted antwait">{p.stats.length ? 'No app is running' : 'Not read yet'}</p>}
    </Card>
  );
}
