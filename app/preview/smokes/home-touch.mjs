// Home's smokes on a real touch screen: what a finger reaches on the web page of an iPhone and an iPad.
import { toStatusPart } from '../fixtures/steps.mjs';
import { finTab } from '../fixtures/steps-finances.mjs';
import { tidyTab } from '../fixtures/steps-library.mjs';

/** What a tap reaches of each control named: at least 36 px up and down, and never past 16 px outside it. */
const reach = (sel) => {
  const bad = [], seen = [...document.querySelectorAll(sel)].filter((e) => e.checkVisibility({ visibilityProperty: true }));
  let measured = 0;
  for (const e of seen) {
    const r = e.getBoundingClientRect(), x = r.left + r.width / 2, y = r.top + r.height / 2, name = (e.getAttribute('aria-label') || e.textContent).trim().slice(0, 24);
    const at = (px, py) => { const h = document.elementFromPoint(px, py); return !!h && (h === e || e.contains(h)); };
    if (y < 30 || y > innerHeight - 100 || !at(x, y)) continue; // under the bar, or scrolled out of sight
    measured++;
    let up = 0, down = 0;
    while (up < 60 && at(x, y - up - 1)) up++;
    while (down < 60 && at(x, y + down + 1)) down++;
    if (up + down + 1 < 36) bad.push(`${name}: ${up + down + 1}px tall to a finger`);
    if (up > r.height / 2 + 16 || down > r.height / 2 + 16 || at(r.left - 20, y) || at(r.right + 20, y)) bad.push(`${name}: takes taps from beside it`);
  }
  return { bad, measured };
};

const cases = [
  ['Backups', 'status', (p) => toStatusPart(p, 'backups'), 'table.copies .sorthead, main summary'],
  ['an app’s page', 'app:vikunja', async () => {}, '.apppage .seg button, .apppage .sub > a, .apppage .actions > a'],
  ['Finances', 'finances', async () => {}, '.fx-balance, .fx-balacct, .fx-balfold, .fx-icon, .seg button'],
  ['Transactions', 'finances', (p) => finTab(p, 'Transactions'), 'main select'],
  ['Movies', 'tidy', (p) => tidyTab(p, 'Movies'), '.tidyth > button, main select, .seg button'],
];
export const homeTouchSmokes = cases.map(([name, screen, go, sel]) => ({
  name: `On a touch screen, ${name}: every control is a finger's size, and none takes a tap meant for another`, screen, touch: true, phone: ['companion', 'can-change', 'finances'],
  run: async (page) => {
    await go(page);
    let measured = 0;
    for (const [width, height] of [[820, 1180], [390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.waitForTimeout(400);
      const r = await page.evaluate(reach, sel);
      measured += r.measured;
      if (r.bad.length) throw new Error(`at ${width}: ` + [...new Set(r.bad)].slice(0, 10).join('; '));
    }
    if (!measured) throw new Error('nothing to measure');
  },
}));
