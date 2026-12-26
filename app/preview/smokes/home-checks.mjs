// Home's smokes: a disk getting full, and Check now.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { hoursAgo } from '../fixtures/base.mjs';
import { dnsUnreached, fillingDisks, host, watchdog } from '../fixtures/home.mjs';
import { cardMark, cardSays, toStatusPart } from '../fixtures/steps.mjs';

export const homeChecksSmokes = [
  // Two across (the app's smallest window), Power was stepped in behind a line, under Looks after the homelab at the edge.
  { name: 'Setup’s facts start at the page’s edge, two across and four', screen: 'setup', run: async (page) => {
    for (const [width, across] of [[860, 2], [1280, 4]]) {
      await page.setViewportSize({ width, height: 800 });
      await page.waitForFunction((n) => { const t = document.querySelector('#healthTiles'); return t && !t.hidden && t.children.length > n / 2 && getComputedStyle(t).gridTemplateColumns.split(' ').length === n; }, across, { timeout: 5000 });
      const off = await page.$$eval('#healthTiles > .tile', (ts, n) => ts.map((t, i) => { const c = getComputedStyle(t); return [i % n === 0, parseFloat(c.borderLeftWidth) > 0, t.querySelector('.label').textContent]; })
        .filter(([first, line]) => line === first).map((x) => x[2]), across);
      if (off.length) throw new Error(`${width} wide, ${across} across: ${off.join(', ')}`);
    }
  } },
  // A disk down to 15% free: a few words in yellow in This Mac's card, the details on hover; no banner across the
  // top (the owner, Dec 2: "more subtle", as System Settings says it). The red stays for under 5%.
  { name: 'Home says a disk is getting full in yellow, which one a press away', screen: 'status', mock: { host: { ...host, disks: fillingDisks } }, run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac .antfig.warn', { timeout: 5000 });
    await page.waitForSelector('#statusMac .statemark.warn', { timeout: 5000 });
    const [own, drive, ...rest] = await cardSays(page, '#statusMac');
    if (own?.name !== 'Storage' || own.why !== 'Getting full') throw new Error("this Mac's own disk isn't said: " + JSON.stringify(own));
    if (drive?.name !== 'Hobbies' || drive.why !== 'Getting full' || rest.length) throw new Error('the drive: ' + JSON.stringify([drive, ...rest]));
    if (drive.tip !== '97 GB free of 931 GB (10%). Grew this week: TV +12 GB, Music +3.0 GB') throw new Error('on hover: ' + drive.tip);
    if (/full/.test(await page.textContent('#statusMac'))) throw new Error('words beside the mark');
    // Gone from where it was: no banner across the top, no button.
    if (await page.locator('[id^="statusDiskFull"], #tiles .warnbanner').count()) throw new Error('a getting-full banner across the top');
    if (await page.locator('#statusMac .antfig.bad').count()) throw new Error('10% free is yellow, not red');
    if ((await page.textContent('#tiles')).includes('Grew')) throw new Error('what grew is said on the page, not on hover');
  } },
  // Space freed: Home reads the disks again within 5 minutes, and the yellow goes by itself (no × to press).
  { name: 'Home drops the yellow once the disk has room again', screen: 'status', mock: { host: { ...host, disks: fillingDisks } }, run: async (page) => {
    await page.clock.install();
    await page.reload();
    await toStatusPart(page, 'overview');
    await cardMark(page, '#statusMac', 'Hobbies: Getting full');
    await page.evaluate((disks) => { window.__MOCK.host = { ...window.__MOCK.host, disks }; }, [fillingDisks[0], { ...fillingDisks[1], space: '300 GB free of 931 GB (32%)', free: 300e9, filling: false, grew: '' }]);
    await page.clock.runFor(6 * 60000);
    await page.waitForSelector('#statusMac .statebtn[aria-label*="Hobbies"]', { state: 'detached', timeout: 5000 });
    if (!(await page.locator('#statusMac .statebtn[aria-label*="Storage: Getting full"]').count())) throw new Error("this Mac's disk, still at 10%, lost its words");
  } },
  // Room on every disk, or the heads-up switched off (Settings › Storage, 0): no yellow, and none of its words.
  { name: 'Home says nothing of a disk with room', screen: 'status', run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac', { timeout: 5000 });
    await cardMark(page, '#statusMac', 'all good');
    if (await page.locator('#statusMac .statemark:not(.ok), [id^="statusDiskFull"]').count()) throw new Error('getting full said with room on the disks');
    if (await page.locator('#statusMac .antfig.warn, #statusMac .antfig.bad').count()) throw new Error('the free space coloured with room');
    if ((await page.textContent('#tiles')).includes('getting full')) throw new Error('getting full said with room');
  } },
  // Its word as Analytics and Settings › Storage say it (one disk, one colour and one word everywhere: the Settings handoff).
  { name: 'Home keeps the red for a disk under 5%, without the yellow, and says Nearly full as everywhere', screen: 'status', mock: { host: { ...host, disks: [{ ...fillingDisks[0], space: '6.0 GB free of 460 GB (1%)', free: 6e9, filling: false, low: true }, host.disks[1]] } }, run: async (page) => {
    await toStatusPart(page, 'overview');
    await page.waitForSelector('#statusMac .antfig.bad', { timeout: 5000 });
    if (await page.locator('#statusMac .warn').count()) throw new Error('the yellow beside the red');
    await page.waitForSelector('#statusMac .statemark.bad', { timeout: 5000 });
    await cardMark(page, '#statusMac', 'Storage: Nearly full');
  } },
  // The same disk getting full is yellow on Setup's tile too, its bar included, not a green dot and a blue bar.
  { name: 'Setup says a disk getting full in yellow, as Home does', screen: 'setup', mock: { host: { ...host, disks: fillingDisks } }, run: async (page) => {
    await page.waitForSelector('#health-disk.warn', { timeout: 5000 });
    if (await page.locator('#health-disk .dot.ok').count()) throw new Error('a green dot on a disk getting full');
    await page.waitForSelector('#health-disk .sub:has-text("Getting full")');
    const bar = await page.$eval('#health-disk .storagebar span', (s) => getComputedStyle(s).backgroundImage === 'none' ? getComputedStyle(s).backgroundColor : getComputedStyle(s).backgroundImage);
    const warn = await page.evaluate(() => { const t = document.createElement('span'); t.style.color = 'var(--warn)'; document.body.appendChild(t); const c = getComputedStyle(t).color; t.remove(); return c; });
    if (bar !== warn) throw new Error(`the bar is ${bar}, not the warning's ${warn}`);
  } },
  // Check now (the owner, Dec 2: "why isn't there like a global refresh button to help sync the app"): every check at
  // once, and Home read again, so a warning fixed since the last run goes in seconds, not 15 minutes. A small icon
  // beside Find an app (the owner, Dec 3: "can't it be a bit more subtle?"), no words, and no Check again on the warning.
  { name: 'Check now clears a warning fixed since the last run', screen: 'status', mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] }, checkNow: { ...watchdog, failing: [] }, checkNowMs: 1200 }, run: async (page) => {
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    if ((await page.textContent('#checkNow')).trim()) throw new Error('Check now has words: ' + (await page.textContent('#checkNow')));
    if ((await page.getAttribute('#checkNow', 'aria-label')) !== 'Check now') throw new Error('Check now has no name');
    if (await page.locator('#statusDNS button:text-is("Check again"), #dnsRecheck').count()) throw new Error('Check again is still on the warning');
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow.checking:disabled[aria-label="Checking…"]', { timeout: 2000 });
    await page.click('#checkNow', { force: true }); // a second press while it runs: nothing more
    await page.waitForSelector('#checkNow:enabled:not(.checking)[aria-label="Check now"]', { timeout: 8000 });
    await page.waitForSelector('#statusDNS', { state: 'detached', timeout: 5000 });
    if ((await page.locator('#statusDNS').count()) !== 0) throw new Error('the fixed warning is still across the top');
    const ran = await page.evaluate(() => window.__MOCK.checkNowRan);
    if (ran !== 1) throw new Error(`Check now ran ${ran} times`);
  } },
  { name: 'Check now leaves a warning still failing', screen: 'status', mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow:enabled:not(.checking)', { timeout: 8000 });
    await page.waitForSelector('#statusDNS', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.checkNowRan)) !== 1) throw new Error('the checks did not run');
  } },
  // Nothing pops up (the owner, Dec 3): checks that couldn't run turn the icon yellow, with why on hover.
  { name: 'Check now turns its icon yellow when the checks could not run, with no message bar', screen: 'status', mock: { checkNowError: 'the checks took too long: try again', checkNowMs: 100 }, run: async (page) => {
    await page.waitForSelector('#checkNow:visible', { timeout: 8000 });
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow.failed:enabled:not(.checking)', { timeout: 5000 });
    const why = await page.getAttribute('#checkNow', 'title');
    if (why !== 'Couldn’t check: the checks took too long: try again') throw new Error('on hover: ' + why);
    if (await page.locator('#error:visible').count()) throw new Error('a message bar popped up');
    // The next press that works puts it back.
    await page.evaluate(() => { window.__MOCK.checkNowError = ''; });
    await page.click('#checkNow');
    await page.waitForSelector('#checkNow:not(.failed):not(.checking)[title="Check now"]', { timeout: 5000 });
  } },
  { name: 'Check now shows a new problem at once', screen: 'status', mock: { homeDNS: dnsUnreached, checkNow: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0), problem: dnsUnreached.problem + '.', found: true }] }, checkNowMs: 300 }, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    if (await page.locator('#statusDNS').count()) throw new Error('the warning was there before the check');
    await page.click('#checkNow');
    await page.waitForSelector('#statusDNS', { timeout: 5000 });
    if (await page.locator('#error:visible, .sheet:visible, dialog[open]').count()) throw new Error('a screen opened');
  } },
  // The iPad's and the iPhone's web page, paired to make changes (the owner, Dec 3, by pop-up: "Yes, on the iPad too"):
  // the same small icon, and a warning fixed since the last run goes, through the computer's checks (CheckNow).
  ...[[820, 1180], [390, 844]].map(([w, h]) => ({ name: `Check now on the web page, at ${w}×${h}`, screen: 'status', phone: ['companion', 'can-change'], mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '.' }] }, checkNow: { ...watchdog, failing: [] }, checkNowMs: 600 }, run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    await page.click('#checkNow', { timeout: 5000 });
    await page.waitForSelector('#statusDNS', { state: 'detached', timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.checkNowRan);
    if (ran !== 1) throw new Error(`Check now ran ${ran} times`);
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } })),
];
