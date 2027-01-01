// The mirror's smokes: a computer without a homelab, and a mirror of the Mac's.
import { host } from './home.mjs';
import { mirrorTidyBusy } from './library.mjs';
import { settingsPage, toStatusPart } from './steps.mjs';
import { tidyHistory, tidyTab } from './steps-library.mjs';
const mirrorFound = [{ name: 'Mac mini', url: 'https://homelab.example.com', via: 'wifi', version: '0.52.0' }, { name: 'Mac mini', url: 'https://homelab.tail0000.ts.net:8099', via: 'tailscale', version: '0.52.0' }];
const noHomelab = { host: { ...host, rootOK: false, kit: true, root: '', newRoot: '/Users/you/Homelab' }, mirrorFound };
const mirrorMock = { mirror: { host: 'Mac mini', os: 'darwin' } };
// The mirror (app/mirror.go, the owner, Dec 3: "a 1:1 mirror of the Mac app running"): a computer without a homelab
// first offers the ones found, then the Mac's code; a mirror's every call goes to the Mac, and what only someone at the
// Mac may do says Only on the Mac where its button would be, never a call that fails.
const mirrorSmokes = [
  { name: 'Open a homelab: a computer without one offers the Macs found, then This computer', screen: 'setup', mock: noHomelab, run: async (page) => {
    await page.waitForSelector('#mirrorSheet:not([hidden]) #mirrorFound .mirrorrow[data-via]', { timeout: 5000 });
    const rows = await page.$$eval('#mirrorFound .mirrorrow', (rs) => rs.map((r) => r.querySelector('.mirrorname')?.textContent));
    if (JSON.stringify(rows) !== JSON.stringify(['Mac miniSame Wi-Fi', 'Mac miniTailscale', 'This computerMake a new homelab here'])) throw new Error('Open a homelab lists ' + JSON.stringify(rows));
    if ((await page.locator('#mirrorSheet button.primary').count()) !== 1) throw new Error('Open a homelab has more than one main button');
    await page.click('#mirrorFound .mirrorrow[data-via="wifi"] button');
    await page.waitForSelector('#mirrorSheet [data-step="code"]', { timeout: 3000 });
    if ((await page.textContent('#mirrorTitle')) !== 'Connect to Mac mini') throw new Error('the code step says ' + await page.textContent('#mirrorTitle'));
    if (!(await page.isDisabled('#mirrorConnect'))) throw new Error('Connect works before the code is typed');
    // It goes back to the list: Back, not a Cancel beside Close.
    if (await page.locator('#mirrorSheet button:text-is("Cancel")').count()) throw new Error('Cancel, beside Close');
    await page.locator('#mirrorSheet .mirroractions button:text-is("Back")').waitFor({ timeout: 3000 });
    await page.fill('#mirrorCode', 'abcd2345');
    await page.click('#mirrorConnect');
    await page.waitForFunction(() => window.__MOCK.paired, null, { timeout: 3000 });
    const paired = await page.evaluate(() => window.__MOCK.paired);
    if (paired.url !== 'https://homelab.example.com' || paired.code !== 'ABCD2345' || paired.via !== 'wifi') throw new Error('paired with ' + JSON.stringify(paired));
  } },
  { name: 'Open a homelab: a code the Mac refuses says why; This computer sets up here', screen: 'setup', mock: { ...noHomelab, pairError: 'that code is not one the computer made, or it ran out' }, run: async (page) => {
    await page.waitForSelector('#mirrorFound .mirrorrow[data-via]', { timeout: 5000 });
    await page.click('#mirrorFound .mirrorrow[data-via="tailscale"] button');
    await page.fill('#mirrorCode', 'ZZZZ2222');
    await page.click('#mirrorConnect');
    await page.waitForSelector('#mirrorError', { timeout: 3000 });
    if (!/ran out/.test(await page.textContent('#mirrorError'))) throw new Error('the refusal says ' + await page.textContent('#mirrorError'));
    await page.click('#mirrorSheet button:text-is("Back")');
    await page.click('#mirrorHere button');
    if (await page.isVisible('#mirrorSheet')) throw new Error('This computer left the sheet open');
    await page.waitForSelector('#createHomelab', { timeout: 3000 });
  } },
  { name: 'Open a homelab: none found, it waits behind On another computer…', screen: 'setup', mock: { ...noHomelab, mirrorFound: [] }, run: async (page) => {
    // Nothing found: Start your homelab as before, no sheet over it.
    await page.waitForSelector('#createHomelab', { timeout: 5000 });
    await page.waitForTimeout(600);
    if (await page.isVisible('#mirrorSheet')) throw new Error('Open a homelab opened over Start your homelab with nothing found');
    await page.click('#openMirror');
    await page.waitForSelector('#mirrorNone button:text-is("Look again")', { timeout: 5000 });
    await page.click('#mirrorAddress');
    await page.fill('#mirrorAddressField', 'homelab.example.com');
    await page.click('#mirrorSheet button:text-is("Next")');
    if ((await page.textContent('#mirrorTitle')) !== 'Connect to homelab.example.com') throw new Error('the code step says ' + await page.textContent('#mirrorTitle'));
  } },
  { name: 'A computer with its own homelab never offers Open a homelab, and shows no mirror', screen: 'status', run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    await page.waitForTimeout(400);
    if (await page.isVisible('#mirrorSheet')) throw new Error('Open a homelab on a computer that has one');
    if (await page.locator('#footMirror, #genMirror, #uninstallHostOnly, #moveHostOnly').count()) throw new Error('mirror parts on the Mac itself');
    if (await page.evaluate(() => document.documentElement.classList.contains('mirror'))) throw new Error('marked a mirror');
  } },
  { name: 'The mirror: Home is the Mac\'s, every call goes there, the foot says Mac mini · connected', screen: 'status', mock: mirrorMock, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    await page.waitForFunction(() => document.querySelector('#footMirror')?.textContent === 'Mac mini · connected', null, { timeout: 3000 });
    await page.waitForSelector('#statusMachine', { timeout: 5000 });
    if (!(await page.locator('#statusMachine :text-is("This Mac")').count())) throw new Error('the Mac\'s card on the mirror is not This Mac: ' + (await page.textContent('#statusMachine')).slice(0, 40));
    const M = await page.evaluate(() => ({ calls: window.__MOCK.mirrorCalls || [], local: window.__MOCK.mirrorLocal || [], all: window.__MOCK.calls }));
    if (!M.calls.includes('StatusBoard') && !M.calls.includes('Status')) throw new Error('Home did not ask the Mac: ' + M.calls.join(', '));
    const hostOnly = await page.evaluate(() => window.__MOCK.hostOnly);
    const leaked = M.calls.filter((c) => hostOnly.includes(c));
    if (leaked.length) throw new Error('asked the Mac for what only someone at it may do: ' + leaked.join(', '));
    if (!M.local.includes('Appearance')) throw new Error('the look is this computer\'s own, but was not read here: ' + M.local.join(', '));
    if (M.calls.includes('Appearance')) throw new Error('asked the Mac for this computer\'s look');
    if (await page.isVisible('#error')) throw new Error('a failure on the mirror\'s Home: ' + await page.textContent('#error'));
  } },
  { name: 'The mirror: Take off, Move and the report say Only on the Mac where their buttons were', screen: 'settings', mock: mirrorMock, run: async (page) => {
    await settingsPage(page, 'This Mac');
    if ((await page.textContent('#uninstallHostOnly')) !== 'Only on the Mac') throw new Error('Take off on the mirror: ' + await page.textContent('#uninstallCard'));
    if (await page.locator('#uninstallOpen').count()) throw new Error('Take off… is still on the mirror');
    await page.click('#report');
    await page.waitForSelector('#reportHostOnly', { timeout: 5000 });
    if (await page.locator('#reportActions button').count()) throw new Error('Show in Finder or Email on the mirror');
    await page.click('nav button[data-screen="status"]');
    await toStatusPart(page, 'backups');
    await page.click('#moveCard summary', { timeout: 5000 });
    await page.waitForSelector('#moveHostOnly', { timeout: 5000 });
    if (await page.locator('#moveOut, #moveIn').count()) throw new Error('Move out or Move in still on the mirror');
    if (await page.isVisible('#error')) throw new Error('a failure: ' + await page.textContent('#error'));
  } },
  // Library on the mirror (the owner, Dec 4): the Mac's own screen, each read and job asked of the Mac; what removes media,
  // every Undo, and the Mac window's own (its pickers, Show in Finder, drops) say Only on the Mac in place, or are left out of a list.
  { name: 'The mirror: Library is the Mac\'s, its jobs run there, its removals, big jobs and Undo stay there; General has Disconnect', screen: 'tidy', mock: mirrorMock, run: async (page) => {
    await page.waitForSelector('#tidyRoot h1:text-is("Library")', { timeout: 5000 });
    if (await page.locator('#mirrorTidy').count()) throw new Error('the Only on the Mac stand-in is still there');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    // Free the old music library removes the old one: Only on the Mac where Free it… was.
    if (await page.locator('#tidyRoot .tidyswapbar .hostonly').textContent() !== 'Only on the Mac') throw new Error('Free the old music library on the mirror says otherwise');
    if (await page.locator('#tidyRoot button:text-is("Free it…")').count()) throw new Error('Free it… is on the mirror');
    // Recently done keeps its lines, without Undo.
    await page.waitForSelector('#tidyRoot .tidydone li', { timeout: 3000 });
    if (await page.locator('#tidyRoot .tidydone button:text-is("Undo")').count()) throw new Error('Undo on the mirror');
    if (await page.locator('#tidy button:text-is("Choose files…")').count()) throw new Error('Choose files… on the mirror');
    await tidyTab(page, 'Overview');
    await tidyHistory(page);
    await page.waitForSelector('#tidyDone li .hostonly', { timeout: 3000 });
    if (await page.locator('#tidyRoot button:text-is("Undo")').count()) throw new Error('Undo in History on the mirror');
    await page.click('#tidy .tidypastdone');
    await page.click('#tidy .tidyfoldersbtn');
    await page.waitForSelector('#tidy .tidyinbox li:has(strong:text-is("Your libraries"))', { timeout: 3000 });
    // A folder can't be picked from here: no button for it, and no line that says so.
    if (await page.locator('#tidy .tidyinbox li:has-text("Another folder"), #tidy .tidyinbox .hostonly').count()) throw new Error('Another folder is offered on the mirror');
    // What changes many files at once is the Mac's: no Tidy up now, and no button on a row that would.
    await page.click('#tidy .tidyfoldersbtn');
    for (const tab of ['Overview', 'Movies', 'TV', 'Audiobooks']) {
      await tidyTab(page, tab);
      for (const gone of ['Tidy up now', 'Shrink', 'Merge']) if (await page.locator(`#tidy button:text-is("${gone}")`).count()) throw new Error(`${gone} is on the mirror`);
    }
    // A job the mirror may run, which only looks: asked of the Mac, its card shown here.
    await tidyTab(page, 'Music');
    await page.locator('#tidy button').filter({ hasText: /^Check (genres|again|lyrics)$/ }).first().click();
    await page.waitForSelector('#tidyJob', { timeout: 5000 });
    const M = await page.evaluate(() => ({ calls: window.__MOCK.mirrorCalls || [], hostOnly: window.__MOCK.hostOnly }));
    for (const c of ['TidyUp', 'TidyRun']) if (!M.calls.includes(c)) throw new Error(`${c} was not asked of the Mac: ${M.calls.join(', ')}`);
    const leaked = M.calls.filter((c) => M.hostOnly.includes(c));
    if (leaked.length) throw new Error('asked the Mac for what only someone at it may do: ' + leaked.join(', '));
    if (await page.isVisible('#error')) throw new Error('a failure: ' + await page.textContent('#error'));
    await page.click('nav button[data-screen="settings"]');
    await settingsPage(page, 'General');
    await page.click('#mirrorForget');
    await page.waitForFunction(() => window.__MOCK.forgot, null, { timeout: 3000 });
    if (await page.isVisible('#error')) throw new Error('a failure: ' + await page.textContent('#error'));
  } },
  // A figure and its unit on one line in the drive's legend (12 GB, never 12 / GB), at the window's
  // narrowest size.
  { name: 'Library\'s drive keeps each figure with its unit at 1024', screen: 'tidy', run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 720 });
    await page.waitForSelector('#tidyRoot .tidydrivecard .dsize', { timeout: 5000 });
    const split = await page.evaluate(() => {
      const out = [];
      for (const el of document.querySelectorAll('#tidyRoot .tidydrivecard .dsize, #tidyRoot .tidydrivehead .muted')) {
        const node = el.firstChild;
        if (!node || node.nodeType !== 3) continue;
        for (const m of node.data.matchAll(/(\d[\d.,]*)[\s\u00a0]+([A-Za-z]+)/g)) {
          const top = (a, b) => { const r = document.createRange(); r.setStart(node, a); r.setEnd(node, b); return r.getClientRects()[0]?.top; };
          const at = m.index, unit = at + m[0].length - m[2].length;
          if (top(at, at + m[1].length) !== top(unit, unit + m[2].length)) out.push(m[0]);
        }
      }
      return out;
    });
    if (split.length) throw new Error('a unit on a line of its own: ' + split.join(', '));
  } },
  { name: 'The mirror: Library\'s lists leave out Trash it, Show in Finder and Undo; Books says Only on the Mac for its Undo', screen: 'tidy', mock: mirrorTidyBusy, run: async (page) => {
    await tidyTab(page, 'Inbox');
    const row = '#tidy .tidyneedslook li:has(strong:text-is("01. Mustard - Intro.mp3"))';
    await page.waitForSelector(`${row} button:text-is("Keep both")`, { timeout: 5000 });
    if (await page.locator(`${row} button:text-is("Trash it"), ${row} button:has-text("Show in")`).count()) throw new Error('Trash it or Show in Finder on the mirror: ' + await page.textContent(row));
    await tidyHistory(page);
    await page.waitForSelector('#tidy .tidytoday li:has(strong:text-is("Heat (1995)"))', { timeout: 3000 });
    if (await page.locator('#tidy .tidytoday button:text-is("Undo")').count()) throw new Error('What I did today has Undo on the mirror');
    await tidyTab(page, 'Books');
    await page.waitForSelector('#tidyReview .hostonly:text-is("Undo the last apply · Only on the Mac")', { timeout: 5000 });
    if (await page.locator('#tidyReview button:text-is("Undo the last apply")').count()) throw new Error('Undo the last apply on the mirror');
  } },
  { name: 'Library on the Mac itself keeps Free it…, Undo, Add… and Choose files…', screen: 'tidy', run: async (page) => {
    await page.waitForSelector('#tidyRoot .tidyneeds li', { timeout: 5000 });
    if (!(await page.locator('#tidy button:text-is("Choose files…")').count())) throw new Error('Choose files… is gone on the Mac');
    await tidyTab(page, 'Music');
    await page.waitForSelector('#tidyTodo li', { timeout: 5000 });
    if (!(await page.locator('#tidyRoot button:text-is("Free it…")').count())) throw new Error('Free it… is gone on the Mac');
    if (!(await page.locator('#tidyRoot .tidydone button:text-is("Undo")').count())) throw new Error('Undo is gone on the Mac');
    if (!(await page.locator('#tidy button:text-is("Choose files…")').count())) throw new Error('Choose files… is gone on the Mac');
    if (await page.locator('#tidy .hostonly').count()) throw new Error('Only on the Mac on the Mac itself');
    await tidyTab(page, 'Overview');
    await page.click('#tidy .tidyfoldersbtn');
    await page.waitForSelector('#tidy .tidyinbox button:text-is("Add…")', { timeout: 3000 });
  } },
  { name: 'The mirror: the foot says not connected when the Mac stops answering', screen: 'status', mock: { mirror: { ...mirrorMock.mirror, reachable: false } }, run: async (page) => {
    await page.waitForFunction(() => document.querySelector('#footMirror')?.textContent === 'Mac mini · not connected', null, { timeout: 3000 });
    if (!(await page.locator('#footMirror .dot.bad').count())) throw new Error('not connected without its red dot');
  } },
];

export { mirrorFound, mirrorMock, mirrorSmokes, noHomelab };
