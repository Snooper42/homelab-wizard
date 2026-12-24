// Home's smokes: Syncthing's and CouchDB's Notes card (homelab notes status), Accept, and what of it the web page has.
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
  // Add a vault on Syncthing's page: homelab notes add --via syncthing; its row shows, the form closes, no Terminal step.
  { name: "Syncthing's page: Add makes a Syncthing vault, and its row shows", screen: 'app:syncthing', mock: { status, notes: notesView }, run: async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    await page.fill('#appNotes .notesname input', '  Garden ');
    await page.press('#appNotes .notesname input', 'Enter');
    await page.waitForSelector('#appNotes .notesvaults li:has-text("Garden")', { timeout: 8000 });
    const added = await page.evaluate(() => window.__MOCK.added || []);
    if (JSON.stringify(added) !== '[["Garden","syncthing"]]') throw new Error('added: ' + JSON.stringify(added));
    if (await page.locator('#appNotes .notesname').count()) throw new Error('the form is still open');
    if (await page.locator('#appNotes :text("setup-uri")').count()) throw new Error("LiveSync's Terminal step shows on Syncthing's page");
  } },
  // On CouchDB's page: --via livesync, then the iPad's Terminal command (never the Setup URI itself), copyable.
  { name: "CouchDB's page: Add makes a LiveSync vault, then says the Terminal command for the iPad", screen: 'app:couchdb', mock: { status, notes: notesView }, run: async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    await page.fill('#appNotes .notesname input', "Mum's notes");
    await page.click('#appNotes .notesadd button:text-is("Add")');
    await page.waitForSelector('#appNotes .notesvaults li:has-text("Mum\'s notes")', { timeout: 8000 });
    const added = await page.evaluate(() => window.__MOCK.added || []);
    if (JSON.stringify(added) !== '[["Mum\'s notes","livesync"]]') throw new Error('added: ' + JSON.stringify(added));
    const cmd = await page.locator('#appNotes .notesadd code').innerText();
    if (cmd !== "homelab notes setup-uri 'Mum'\\''s notes'") throw new Error('the command reads ' + cmd);
    if (/obsidian:\/\/|passphrase/i.test(await page.locator('#appNotes').innerText())) throw new Error('a Setup URI or passphrase on the card');
  } },
  // A name already used, or none, can't be added; Escape closes the form.
  { name: "CouchDB's page: a name already used can't be added, and Escape closes the form", screen: 'app:couchdb', mock: { status, notes: notesView }, run: async (page) => {
    await page.click('#appNotes .notesadd button:text-is("Add…")', { timeout: 5000 });
    if (!(await page.locator('#appNotes .notesadd button:text-is("Add")').isDisabled())) throw new Error('Add works with no name');
    await page.fill('#appNotes .notesname input', 'IDEAS');
    await page.waitForSelector('#appNotes :text("There is one by that name")', { timeout: 3000 });
    if (!(await page.locator('#appNotes .notesadd button:text-is("Add")').isDisabled())) throw new Error('Add works for a name taken');
    await page.press('#appNotes .notesname input', 'Escape');
    await page.waitForSelector('#appNotes .notesadd button:text-is("Add…")', { timeout: 3000 });
    if (await page.evaluate(() => (window.__MOCK.added || []).length)) throw new Error('a vault was added');
  } },
  // The web page reads the vaults (Safari on an iPad says how they sync), and changes nothing: devices join, and vaults are made, at the Mac.
  { name: "The web page: Syncthing's page says how the vaults sync, with no Accept or Add", screen: 'app:syncthing', phone: ['companion', 'can-change'], mock: { status, notes: notesAsked }, run: async (page) => {
    await page.waitForSelector('#appNotes .notesvaults li', { timeout: 5000 });
    await page.waitForSelector('#appNotes .notespending li:has-text("Accept on the Mac")', { timeout: 3000 });
    if (await page.locator('#appNotes button:text-is("Accept")').count()) throw new Error('Accept shows on the web page');
    if (await page.locator('#appNotes button:text-is("Add…")').count() || await page.locator('text="New vault"').count()) throw new Error('Add a vault shows on the web page');
    if (/this computer/i.test(await page.locator('#appNotes').innerText())) throw new Error('the web page calls the Mac this computer');
  } },
  // Over plain http, or with Syncthing stopped, nothing is read: no card with an error in its place.
  { name: "The web page: no Notes card when the vaults can't be read", screen: 'app:syncthing', phone: ['companion', 'can-change'], mock: { status }, run: async (page) => {
    await page.waitForSelector('#appPage .pagehead', { timeout: 5000 });
    await page.waitForTimeout(400);
    if (await page.locator('#appNotes').count()) throw new Error('the Notes card shows with nothing in it');
  } },
  { name: 'The web page: adding someone from an app’s page only where changes are allowed', screen: 'app:syncthing', phone: ['companion'], mock: { status, notes: notesAsked }, run: async (page) => {
    await page.waitForSelector('#appPeople', { timeout: 5000 });
    const add = page.locator('#appPeople button:text-is("Add…")');
    if (await add.isVisible()) throw new Error('a device that only looks is offered Add…');
    await page.evaluate(() => document.documentElement.classList.add('can-change'));
    if (!(await add.isVisible())) throw new Error('no Add… on a device that may make changes');
  } },
];
