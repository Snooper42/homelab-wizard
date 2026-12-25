// The app's page against a real homelab, as a phone sees it: the phone
// companion (homelab serve) in front of real containers, not the fake
// backend. The real-Docker run (test/realdocker) starts the server, makes
// a pairing code, and runs this with the names of the apps it installed:
//
//   node app/preview/real.mjs <address> <pairing code> <screenshots folder> <app name>...
//
// It pairs with the code, then: All apps shows every app installed, Backups shows the
// nightly backup's copies fresh (none stale), and Back up now runs to the
// end in its job window. A failing step keeps a screenshot.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { chromium } from 'playwright';

const [address, code, shots, ...names] = process.argv.slice(2);
if (!address || !code || !shots || !names.length) {
  console.error('usage: node app/preview/real.mjs <address> <pairing code> <screenshots folder> <app name>...');
  process.exit(2);
}
mkdirSync(shots, { recursive: true });

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
const errors = [];
page.on('pageerror', (e) => errors.push(String(e)));
let failed = 0;
async function step(what, fn) {
  try {
    await fn();
    if (errors.length) throw new Error(errors.splice(0).join('; '));
    console.log('ok  ', what);
  } catch (e) {
    failed++;
    console.log('FAIL', `${what}:`, String(e.message || e).split('\n')[0]);
    await page.screenshot({ path: join(shots, what.replace(/[^\w.-]+/g, '-').slice(0, 80) + '.png'), fullPage: true }).catch(() => {});
  }
}

// Backups is one of Status' pages (#921): the sidebar's button on a wide
// window, Status' dropdown on a phone (as app/preview/shoot.mjs's toBackups).
async function toBackups() {
  if (!(await page.isVisible('nav > button[data-screen="status"].active'))) await page.click('nav > button[data-screen="status"]', { timeout: 10000 });
  await page.waitForFunction(() => [document.querySelector('#statusSide button[data-key="backups"]'), document.querySelector('#statusChips .sidedropbtn')].some((e) => e?.checkVisibility()), null, { timeout: 10000 });
  if (await page.isVisible('#statusSide button[data-key="backups"]')) {
    await page.click('#statusSide button[data-key="backups"]');
  } else {
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="backups"]');
  }
  await page.waitForSelector('#backups.screen.active', { timeout: 10000 });
}

await step('paired with a one-time code', async () => {
  await page.goto(`${address}/#pair=${code}`);
  await page.fill('#pairName', 'Nightly run', { timeout: 30000 });
  await page.click('#pairBtn');
  // Paired, the page opens on Status (its Overview since #914).
  await page.waitForSelector('#status.screen.active', { timeout: 60000 });
});

// Every app is on All apps since #1065 (Home's list of every app gone): the sidebar's button on a wide window, Status'
// dropdown on a phone; an installed app's tile is one not offered to add (.toadd).
async function toAllApps() {
  await page.waitForFunction(() => [document.querySelector('#statusSide button[data-key="find"]'), document.querySelector('#statusChips .sidedropbtn')].some((e) => e?.checkVisibility()), null, { timeout: 10000 });
  if (await page.isVisible('#statusSide button[data-key="find"]')) {
    await page.click('#statusSide button[data-key="find"]');
  } else {
    await page.click('#statusChips .sidedropbtn');
    await page.click('#statusChips .sidemenulist button[data-key="find"]');
  }
  await page.waitForSelector('#statusPart .catpage h1:text-is("All apps")', { timeout: 10000 });
}

await step('Status lists every app the run installed', async () => {
  await toAllApps();
  for (const name of names) {
    await page.waitForSelector(`#statusPart .cattile:not(.toadd):has(.catname:text-is(${JSON.stringify(name)}))`, { state: 'attached', timeout: 60000 });
  }
});

// An app with no database yet (Uptime Kuma before its first monitor) is
// under "Not copied yet", as it would be on a new homelab; none may be stale.
await step("Backups shows the nightly backup's copies, fresh", async () => {
  await toBackups();
  // On a phone the copies that are fine are folded under one line: opened as a person would.
  await page.click('#backupRows tr.copygroup.fresh:not(.open) .foldbtn', { timeout: 60000 });
  await page.waitForSelector('#backupRows tr.copy.fresh', { timeout: 60000 });
  const rows = await page.$$eval('#backupRows tr.copy', (trs) => trs.map((r) => [r.querySelector('.name')?.textContent, r.className.replace(/^copy /, '')]));
  console.log('     ', rows.map(([name, state]) => `${name}: ${state}`).join('; '));
  const stale = rows.filter(([, state]) => state === 'stale').map(([name]) => name);
  if (stale.length) throw new Error(`stale: ${stale.join(', ')}`);
});

await step('Back up now runs to the end in its window', async () => {
  await page.click('#backupNow', { timeout: 10000 });
  await page.waitForSelector('#backupPanel:not([hidden])', { timeout: 10000 });
  await page.waitForFunction(() => !/…$/.test(document.getElementById('backupTitle').textContent), null, { timeout: 15 * 60000 });
  const title = await page.textContent('#backupTitle');
  if (title !== 'Backup done') throw new Error(`the window says "${title}": ${(await page.textContent('#backupLog')).trim().split('\n').slice(-5).join(' | ')}`);
});

await browser.close();
process.exit(failed ? 1 : 0);
