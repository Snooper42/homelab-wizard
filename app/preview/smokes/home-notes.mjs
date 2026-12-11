// Home's smokes: Syncthing's and CouchDB's Notes card (homelab notes status), Accept, and none of it on the web page.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { notesAsked, notesView, runningToo } from '../fixtures/home.mjs';

const status = runningToo('syncthing', 'couchdb');

export const homeNotesSmokes = [
  // A device that asked to join: Accept runs homelab notes accept for it, and its row goes once the card reads again.
  { name: "Syncthing's page: Accept adds a device that asked, and its row goes", screen: 'app:syncthing', mock: { status, notes: notesAsked }, run: async (page) => {
    const row = '#appNotes .notespending li:has-text("Cleo\'s iPad wants to join")';
    await page.click(`${row} button:text-is("Accept")`, { timeout: 5000 });
    await page.waitForSelector(row, { state: 'detached', timeout: 8000 });
    const accepted = await page.evaluate(() => window.__MOCK.accepted || []);
    if (accepted.length !== 1 || !accepted[0].startsWith('CLEOIPA')) throw new Error('accepted: ' + JSON.stringify(accepted));
    if (await page.locator('#appNotes button:text-is("Accept")').count()) throw new Error('an Accept is still on the card');
  } },
  // Details on demand: the vault's devices and the conflicts are in its word's hover card, not under it.
  { name: "Syncthing's page: a vault's details are on hover, not on the card", screen: 'app:syncthing', mock: { status, notes: notesView }, run: async (page) => {
    await page.waitForSelector('#appNotes .notesvaults', { timeout: 5000 });
    const before = await page.locator('#appNotes').innerText();
    if (/sync-conflict|last seen|homelab notes/.test(before)) throw new Error('details on the card: ' + before);
    await page.hover('#appNotes .notesvaults li:has-text("Recipes") .hovers');
    await page.waitForSelector('#appNotes :text("sync-conflict")', { state: 'visible', timeout: 3000 });
    await page.hover('#appNotes .notesvaults li:has-text("Work") .hovers');
    await page.waitForSelector('#appNotes :text("last seen")', { state: 'visible', timeout: 3000 });
  } },
  // The web page (and a phone) have no Notes call: no card, so no vault, ID or Accept there.
  { name: "The web page: Syncthing's page has no Notes card", screen: 'app:syncthing', phone: ['companion', 'can-change'], mock: { status, notes: notesAsked }, run: async (page) => {
    await page.waitForSelector('#appPage .pagehead', { timeout: 5000 });
    await page.waitForTimeout(400);
    if (await page.locator('#appNotes').count()) throw new Error('the Notes card shows on the web page');
    if (await page.locator('button:text-is("Accept")').count()) throw new Error('Accept shows on the web page');
  } },
];
