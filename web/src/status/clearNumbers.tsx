// The numbers on Home, Library, Finances and Backups (the owner, Dec 23: "a global one click to run the necessary script
// to fix to have them disappear"). A click on one does what puts it right, and it goes; what no job can put right (a
// drive to plug in) is listed, each with where to see to it, and Hide puts the number away until something new needs a look.
import { useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { Sheet } from '../parts/Sheet';
import { $, $$, go, mayChange, showError } from '../core';
import { navigate } from '../app';
import { hostOnlyJob } from '../mirror';
import { backUpNow, backupTrouble, redrawBackups } from '../screens/backups';
import { financesData, showPaychecks } from '../screens/finances';
import { showSettings } from '../screens/settings';
import { redrawTidy, showNeeds, tidyData } from '../screens/tidy';
import { needsYou, songsShort, swapped } from '../tidy/needsYou';
import { pageOpener, statusById, statusData } from '../screens/status';
import { fixFlow, startStopped } from './commandSheet';
import { drawHealth, healthItems } from './healthCount';
import { isPutAway, putAway, stillThere } from './putAway';

interface Needs { key: string; name: string; why: string; tip?: string; open: () => void }
interface Counted { id: string; name: string; now: () => Needs[]; fix?: () => Promise<unknown>; redraw: () => void }

const payday = (start: string) => new Date(start.slice(0, 10) + 'T12:00').toLocaleDateString(undefined, { month: 'long', day: 'numeric' });
/** Library's and Finances' numbers are drawn by their own screens: put away, one is only not shown. */
const shade = (which: string) => {
  const keys = numbers[which].now().map((x) => x.key);
  if (which === 'tidy' ? tidyData.value : financesData.value) stillThere(which, keys);
  $(numbers[which].id).toggleAttribute('data-away', isPutAway(which, keys));
};

const numbers: Record<string, Counted> = {
  status: {
    id: 'statusCount', name: 'Home', redraw: drawHealth,
    now: () => healthItems().map((x) => ({ key: x.key, name: x.name, why: x.why, open: () => (x.app ? pageOpener.open(x.app) : x.setting ? showSettings([x.setting]) : navigate('status')) })),
    fix: async () => {
      await fixFlow(true);
      const down = healthItems().map((x) => statusById[x.app || '']).filter((a) => a?.state === 'stopped');
      if (down.length) await startStopped(down);
      await statusData.load();
    },
  },
  backups: {
    id: 'backupsCount', name: 'Backups', redraw: redrawBackups,
    now: () => backupTrouble().map((x) => ({ ...x, open: () => navigate('backups') })),
    fix: backUpNow,
  },
  tidy: {
    id: 'tidyCount', name: 'Library', redraw: () => { shade('tidy'); redrawTidy(); },
    // Open leads to Needs you, where each has its own buttons.
    now: () => needsYou(tidyData.value).map((x) => ({ ...x, open: () => { navigate('tidy'); showNeeds(); } })),
    // Looks in the new library for every song of the old one: nothing in either changes. One that came up short already
    // isn't run again for a tap: the same answer would come back.
    fix: async () => {
      const lib = swapped(tidyData.value)[0];
      if (!lib || songsShort(lib) || hostOnlyJob('music', 'verify')) return;
      try { await go().TidyRun('music', 'verify', [], false); } catch (e) {
        // With the old library gone already there was nothing to compare: the clean-up is over, and that is no fault.
        await tidyData.load();
        if (swapped(tidyData.value).some((l) => !songsShort(l))) throw e;
      }
      await tidyData.load();
    },
  },
  finances: {
    id: 'financesCount', name: 'Finances', redraw: () => shade('finances'),
    now: () => (financesData.value?.periods || []).filter((p) => p.left < (financesData.value!.plan.cushion || 0))
      .map((p) => ({ key: p.start, name: `Paycheck of ${payday(p.start)}`, why: 'Under your cushion', open: showPaychecks })),
  },
};

const elements = (which: string): Element[] => [document.getElementById(numbers[which].id), ...(which === 'backups' ? $$('.finmenuitem[data-key="backups"] .count') : [])].filter((e): e is Element => !!e);
const working = new Set<string>();
const mark = (which: string) => elements(which).forEach((e) => { e.classList.toggle('working', working.has(which)); });

/** The numbers that show now, by screen. */
export const numbersShown = () => Object.keys(numbers).filter((w) => { const keys = numbers[w].now().map((x) => x.key); return keys.length > 0 && !isPutAway(w, keys); });

let list: (which: string[]) => void = () => {};
/** Puts right what these numbers count, then lists what is left, if anything. */
export async function clearNumbers(which: string[]) {
  const mine = which.filter((w) => !working.has(w));
  for (const w of mine) {
    const fix = numbers[w].fix;
    if (!fix || !numbers[w].now().length) continue;
    working.add(w);
    mark(w);
    try { await fix(); } catch (e) { showError(e); } finally { working.delete(w); mark(w); }
  }
  const left = mine.filter((w) => numbers[w].now().length);
  // Fix it's sheet, still open over what didn't work, says it itself.
  if (left.length && $('cliPanel').hidden) list(left);
}

function NumbersSheet() {
  const [which, setWhich] = useState<string[]>([]);
  const close = () => { $('numbersSheet').hidden = true; };
  list = (w) => { setWhich(w); $('numbersSheet').hidden = false; };
  const rows = which.flatMap((w) => numbers[w].now().map((x) => ({ w, x })));
  const hide = () => {
    for (const w of which) { putAway(w, numbers[w].now().map((x) => x.key)); numbers[w].redraw(); }
    close();
  };
  return (
    <Sheet id="numbersSheet" titleId="numbersTitle" onClose={() => setWhich([])}>
      <h2 id="numbersTitle">Needs you</h2>
      <ul class="fixrows">{rows.map(({ w, x }) => (
        <li key={w + x.key}>
          <span class="fixname"><strong>{x.name}</strong><span class="muted" title={x.tip || undefined}>{which.length > 1 ? `${numbers[w].name} · ${x.why}` : x.why}</span></span>
          <span class="fixdo"><button type="button" class="linkbtn" aria-label={`Open ${x.name}`} onClick={() => { close(); x.open(); }}>Open</button></span>
        </li>))}</ul>
      <div class="numbersfoot"><button type="button" class="btn" title="Until something new needs a look" onClick={hide}>Hide the number</button>
        <button type="button" class="primary small" data-closes onClick={close}>Done</button></div>
    </Sheet>
  );
}

/** Which number was clicked, in the sidebar, the phone's tab bar, or Home's menu. */
function clicked(e: Event): string {
  const el = (e.target as Element | null)?.closest?.('nav .count');
  return el ? Object.keys(numbers).find((w) => elements(w).includes(el)) || '' : '';
}

/** Wires the numbers, once, from app.ts. */
export function wireNumbers() {
  render(<NumbersSheet />, $('numbersSheetBox'));
  tidyData.watch(() => shade('tidy'));
  financesData.watch(() => shade('finances'));
  document.addEventListener('click', (e) => {
    const which = clicked(e);
    // On a device that only looks the number opens its screen, as the button under it does.
    if (!which || !mayChange()) return;
    e.preventDefault();
    e.stopPropagation();
    void clearNumbers([which]);
  }, true);
}
