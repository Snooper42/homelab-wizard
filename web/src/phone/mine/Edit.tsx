// Edit, on a member's Home: which apps show and in what order, their colour and look, the page it opens on, and this
// device's own lock and notifications. Kept as it is picked, on every phone of theirs.
import { AppMark } from '../../parts/AppMark';
import { Segmented } from '../../parts/Segmented';
import { Sheet } from '../../parts/Sheet';
import { ownPurple, swatches } from '../../settings/Appearance';
import { Box, BoxRow } from '../../settings/Box';
import { Lock } from '../../settings/Lock';
import { Push } from '../../settings/Push';
import { theirApps, words, type Home, type Mine } from './data';

const arrow = (up: boolean) => <svg viewBox="0 0 24 24" aria-hidden="true"><polyline points={up ? '6 15 12 9 18 15' : '6 9 12 15 18 9'} /></svg>;

export function Edit({ me, apps, finances, set, close }: { me: Mine; apps: api.AppStatus[]; finances: boolean; set: (home: Home) => void; close: () => void }) {
  const h = me.home, all = theirApps(apps, h), hidden = new Set(h.hidden || []), ids = all.map((a) => a.id);
  const move = (i: number, by: number) => { const order = [...ids]; [order[i], order[i + by]] = [order[i + by], order[i]]; set({ ...h, order }); };
  const pages: [string, string][] = [['', 'Home'], ['library', 'Library'], ...(finances ? [['finances', 'Finances'] as [string, string]] : [])];
  return (
    <Sheet id="mineEditSheet" titleId="mineEditTitle" x onClose={close}>
      <div class="minetop"><h2 id="mineEditTitle">Your Homelab</h2></div>
      <div class="minebody">
      <Box head="Apps">
        {all.map((a, i) => { const [title, sub] = words(a); return (
          <BoxRow key={a.id} name={<span class="minerow"><AppMark id={a.id} name={a.name} icon="" small /><span>{title}</span></span>} end={<span class="minemove">
            <button type="button" class="iconbtn" aria-label={`Move ${sub || title} up`} disabled={!i} onClick={() => move(i, -1)}>{arrow(true)}</button>
            <button type="button" class="iconbtn" aria-label={`Move ${sub || title} down`} disabled={i === all.length - 1} onClick={() => move(i, 1)}>{arrow(false)}</button>
            <input type="checkbox" class="switch" role="switch" aria-label={`${sub || title} on Home`} checked={!hidden.has(a.id)}
              onChange={(e) => set({ ...h, hidden: e.currentTarget.checked ? [...hidden].filter((x) => x !== a.id) : [...hidden, a.id] })} />
          </span>} />); })}
      </Box>
      <Box head="Look">
        <BoxRow name="Theme" end={<Segmented label="Theme" value={h.look || ''} options={[['', 'System'], ['light', 'Light'], ['dark', 'Dark']]} pick={(look) => set({ ...h, look })} />} />
        <BoxRow name="Color" end={<div class="swatches" role="radiogroup" aria-label="Color">
          <button type="button" role="radio" aria-checked={!h.colour} title="Purple" style={{ '--c': ownPurple }} class={'swatch system' + (!h.colour ? ' on' : '')} onClick={() => set({ ...h, colour: '' })}><span class="sr">Purple</span></button>
          {swatches.map(([n, c]) => <button key={c} type="button" role="radio" aria-checked={h.colour === c} title={n} class={'swatch' + (h.colour === c ? ' on' : '')} style={{ '--c': c }} onClick={() => set({ ...h, colour: c })}><span class="sr">{n}</span></button>)}
        </div>} />
        <BoxRow name="Opens on" end={<Segmented label="Opens on" value={h.start || ''} options={pages} pick={(start) => set({ ...h, start })} />} />
      </Box>
      {!!window.phoneLock && <Lock />}
      <Push />
      </div>
      <div class="minefoot"><button type="button" class="btn primary" data-closes onClick={() => { document.getElementById('mineEditSheet')!.hidden = true; }}>Done</button></div>
    </Sheet>
  );
}
