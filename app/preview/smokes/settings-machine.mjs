// Settings' smokes: This Mac (this machine): disks, updates, going back, the tray, background jobs, taking the homelab off.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { join } from 'node:path';
import { assertCleanLayout } from '../fixtures/layout.mjs';
import { hoursAgo } from '../fixtures/base.mjs';
import { host, lastUpdate, status, update, upgrade, watchdog } from '../fixtures/home.mjs';
import { cardSays, homeCount, settingsPage, thisMachinePage, webSettingsPage } from '../fixtures/steps.mjs';

export const settingsMachineSmokes = [
  // It was a box for codes: "English" typed there matched no track, so Tdarr took every subtitle.
  ...[['', undefined], [' on the phone', ['companion', 'can-change']]].map(([where, phone]) => ({ name: `Languages to keep${where}: picked by name, and the last one stays`, screen: 'settings', phone, run: async (page) => {
    await (phone ? webSettingsPage : settingsPage)(page, 'Library');
    const box = page.locator('#setting-TIDY_KEEP_LANGUAGES');
    const names = () => box.locator('.langchip').evaluateAll((l) => l.map((e) => e.firstChild.textContent));
    await box.locator('.langchip').first().waitFor({ timeout: 5000 });
    if (await box.locator('input').count()) throw new Error('codes are still typed');
    if (String(await names()) !== 'English') throw new Error(`kept: ${await names()}`);
    if (await box.locator('.langchip button').count()) throw new Error('the last language can be taken out');
    const add = box.locator('select[aria-label="Add a language"]');
    await add.selectOption({ label: 'French' });
    await add.selectOption({ label: 'Japanese' });
    if (String(await names()) !== 'English,French,Japanese') throw new Error(`added: ${await names()}`);
    if (await add.locator('option:text-is("French")').count()) throw new Error('one kept already is offered again');
    await box.locator('button[aria-label="Take English out"]').click();
    await page.click('#saveSettings', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.saved?.TIDY_KEEP_LANGUAGES, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.saved.TIDY_KEEP_LANGUAGES);
    if (saved !== 'fre,jpn') throw new Error(`saved: ${saved}`);
  } })),
  // A bar came in over the page: it went down 52px as a switch was clicked, and half the title was under the bar.
  ...[['the app', 1280, 800], ['the app, small', 860, 560], ['a tablet', 1180, 820, ['companion', 'can-change']], ['a phone', 390, 844, ['companion', 'can-change']], ['the smallest phone', 320, 568, ['companion', 'can-change']]].map(([on, width, height, phone]) => ({
    name: `Settings holds still as something changes, with Save level with the title or the way back, on ${on}`, screen: 'settings', phone, run: async (page) => {
      await page.setViewportSize({ width, height });
      await (phone ? webSettingsPage : settingsPage)(page, 'Library');
      const flip = page.locator('#settings .settingsmain input[type=checkbox]:visible, #settings .settingsmain [role=switch]:visible').first();
      await flip.waitFor({ timeout: 5000 });
      const at = async () => [(await page.locator('#settingsTitle').boundingBox()).y, (await flip.boundingBox()).y].map(Math.round).join();
      const before = await at();
      await flip.click();
      await page.waitForSelector('#saveSettings', { state: 'visible', timeout: 5000 });
      if (await at() !== before) throw new Error(`the page moved: ${before} to ${await at()}`);
      // On a phone, across from the way back.
      const beside = async () => page.evaluate((small) => {
        const t = document.createRange(); t.selectNodeContents(small ? [...document.querySelectorAll('.shellnav .backlabel')].find((e) => e.offsetParent) : document.getElementById('settingsTitle'));
        const a = t.getBoundingClientRect(), b = document.getElementById('saveSettings').getBoundingClientRect();
        return { apart: Math.round(b.left - a.right), level: Math.round(Math.abs((a.top + a.bottom) / 2 - (b.top + b.bottom) / 2)), top: Math.round(b.top) };
      }, width < 700);
      const m = await beside();
      if (m.apart < 8 || m.level > 4) throw new Error('Save and the title: ' + JSON.stringify(m));
      // It stays in sight as the page scrolls.
      await page.mouse.move(width / 2, height / 2);
      await page.mouse.wheel(0, 400);
      await page.waitForTimeout(300);
      const { top } = await beside();
      if (Math.abs(top - m.top) > 2) throw new Error(`Save went from ${m.top} to ${top} as the page scrolled`);
      if (height < 600 && (await at()) === before) throw new Error('the page did not scroll, so nothing was shown to stay');
      await page.click('#saveSettings', { timeout: 5000 });
      await page.waitForFunction(() => window.__MOCK.saved, null, { timeout: 5000 });
    },
  })),
  { name: 'Hidden libraries are picked by name, and None says none is', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Library');
    await page.evaluate(() => document.getElementById('setting-TIDY_HIDDEN')?.closest('details:not([open])')?.setAttribute('open', ''));
    const box = page.locator('#setting-TIDY_HIDDEN');
    if (!(await box.isVisible())) await page.fill('#settingsSearch', 'Hidden libraries');
    await box.waitFor({ timeout: 5000 });
    if (await box.locator('input').count() || !/None/.test(await box.textContent())) throw new Error('still typed, or not said to be none: ' + (await box.textContent()));
    await box.locator('select').selectOption({ label: 'Comics' });
    await box.locator('select').selectOption({ label: 'TV' });
    await box.locator('button[aria-label="Take Comics out"]').click();
    await page.click('#saveSettings', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.saved?.TIDY_HIDDEN === 'tv', null, { timeout: 5000 });
  } },
  // Gluetun won't start on a country it doesn't know, and Paperless stops at a language it hasn't got.
  { name: 'VPN countries and Paperless’ languages are picked from a list, written as each app reads them', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Apps');
    const open = async (key) => {
      const box = page.locator(`#setting-${key}`);
      await page.evaluate((k) => { const row = document.getElementById(`setting-${k}`); row?.closest('details:not([open])')?.setAttribute('open', ''); }, key);
      if (!(await box.isVisible())) { await page.fill('#settingsSearch', key === 'PAPERLESS_OCR_LANGUAGE' ? 'Paperless' : 'ProtonVPN server'); await box.waitFor({ timeout: 5000 }); }
      if (await box.locator('input').count()) throw new Error(`${key} is still typed`);
      return box;
    };
    const vpn = await open('PROTONVPN_SERVER_COUNTRIES');
    if (!/Any country/.test(await vpn.textContent())) throw new Error('nothing says any country will do');
    await vpn.locator('select').selectOption({ label: 'Netherlands' });
    await vpn.locator('select').selectOption({ label: 'United States' });
    const paper = await open('PAPERLESS_OCR_LANGUAGE');
    await paper.locator('select').selectOption({ label: 'German' });
    await page.click('#saveSettings', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.saved?.PAPERLESS_OCR_LANGUAGE, null, { timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.saved);
    if (saved.PROTONVPN_SERVER_COUNTRIES !== 'Netherlands,United States' || saved.PAPERLESS_OCR_LANGUAGE !== 'eng+deu') throw new Error(JSON.stringify(saved));
  } },
  // In the app's smallest window (app/window.go): the last
  // accent dropped under the others, and a name's ⓘ went on to a line by itself.
  { name: 'Settings in the smallest window: a device’s gear, the accents, and a name with its ⓘ each stay together', screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    const mid = (sel) => page.$$eval(sel, (es) => es.map((e) => { const r = e.getBoundingClientRect(); return Math.round(r.top + r.height / 2); }));
    const oneLine = (ys) => ys.length > 1 && Math.max(...ys) - Math.min(...ys) <= 3;
    await settingsPage(page, 'Devices');
    await page.waitForSelector('#phonesCard .devicegear', { timeout: 5000 });
    const row = await mid('#phonesCard .alertlist > li:first-child > :is(.grow, button)');
    if (row.length !== 2 || !oneLine(row)) throw new Error('a device’s name and gear, at ' + row.join(', '));
    for (const g of await page.locator('#phonesCard .devicegear').all()) await g.click();
    await page.waitForSelector('#phonesCard .deviceset select', { timeout: 3000 });
    // In dark a pop-up's outline was black on a near-black card, so it read as plain words.
    const faint = await page.$$eval('#phonesCard select', (es) => es.filter((e) => e.offsetParent).filter((e) => {
      const c = getComputedStyle(e); const rgb = (v) => (v.match(/[\d.]+/g) || []).map(Number);
      const [b, g] = [rgb(c.borderTopColor), rgb(c.backgroundColor)]; const alpha = b[3] ?? 1;
      return Math.max(...[0, 1, 2].map((i) => Math.abs(b[i] - g[i]) * alpha)) < 16;
    }).map((e) => e.className || e.id));
    if (faint.length) throw new Error('no outline to be seen: ' + faint.join(', '));
    await settingsPage(page, 'Appearance');
    await page.waitForSelector('#appearanceCard .swatches', { timeout: 5000 });
    const dots = await page.$$eval('#appearanceCard .swatches', (gs) => gs.filter((g) => g.offsetParent).map((g) => [...g.children].map((e) => Math.round(e.getBoundingClientRect().top + e.getBoundingClientRect().height / 2))));
    if (!dots.length || !dots.every(oneLine)) throw new Error('the accents: ' + JSON.stringify(dots));
    for (const name of ['Library', 'Storage', 'Access', 'Other apps']) {
      await settingsPage(page, name);
      const alone = await page.$$eval('#settings .setting .key > .helptip:last-child', (tips) => tips.filter((t) => t.offsetParent && t.previousElementSibling).filter((t) => {
        const words = document.createRange(); words.selectNodeContents(t.previousElementSibling);
        const last = [...words.getClientRects()].filter((r) => r.width).pop(); const tip = t.getBoundingClientRect();
        return !last || tip.top > last.bottom;
      }).map((t) => t.previousElementSibling.textContent));
      if (alone.length) throw new Error(`Settings › ${name}: the ⓘ alone under ` + alone.join(', '));
    }
  } },
  // Under 5%: the red as before, and no yellow banner beside it.
  // The owner, Dec 4: Settings said 53 GB free of 460 GB where macOS said 99.22 GB of 494.38 GB. Disks are counted as the
  // Finder counts them (1000 to a KB), and what macOS could purge besides is said on hover, not on the page.
  { name: 'Settings and Home count a disk as macOS does, with what macOS can purge on hover', screen: 'settings', mock: {
    host: { ...host, disks: [{ ...host.disks[0], space: '53 GB free of 494 GB (10%)', free: 53e9, total: 494.38e9, purgeable: 46e9 }, host.disks[1]] } }, run: async (page) => {
    await settingsPage(page, 'Storage');
    const row = page.locator('#storageDisks #diskSpace .disk').first();
    await row.waitFor({ timeout: 5000 });
    if ((await row.getAttribute('title')) !== 'About 46 GB more macOS can free') throw new Error('the hover: ' + await row.getAttribute('title'));
    // What's used of what, as the owner's iPad says it (Dec 20), and what's free beside it when its part is too narrow to hold it.
    if (!(await row.locator('.dhead').textContent()).includes('441 GB of 494 GB used · 53 GB free')) throw new Error('the row: ' + await row.textContent());
    if ((await page.locator('#diskSpace .disk').nth(1).getAttribute('title')) !== '') throw new Error('a disk macOS purges nothing on has a hover');
    if (await page.locator('#settings :text("purge"), #settings :text("more macOS can free")').count()) throw new Error('the purgeable space is said on the page, not on hover');
    await page.evaluate(() => window.__emit('navigate', 'status'));
    const fig = page.locator('#statusMac .antfig');
    await fig.waitFor({ timeout: 5000 });
    if ((await fig.getAttribute('title')) !== 'About 46 GB more macOS can free') throw new Error("Home's hover: " + await fig.getAttribute('title'));
    const used = (await cardSays(page, '#statusMac'))[0].why;
    if (!used.includes('of 494 GB used')) throw new Error('This Mac counts 1024 to a KB: ' + used);
  } },
  // What the tray needs on each system is in Start at login's ⓘ (General), not under it.
  { name: 'Setup on Windows: the tray icon\'s dot', screen: 'settings', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11 24H2', machine: 'this PC' } }, run: async (page) => {
    await settingsPage(page, 'General');
    await page.waitForSelector('#genBasics .boxrow:has(#trayAtLogin) .helptip .hovercard:has-text("orange dot on the tray icon")', { state: 'attached', timeout: 5000 });
  } },
  { name: 'Setup on GNOME: the tray icon needs AppIndicator', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine', desktop: 'gnome' } }, run: async (page) => {
    await settingsPage(page, 'General');
    await page.waitForSelector('#genBasics .boxrow:has(#trayAtLogin) .helptip .hovercard:has-text("AppIndicator extension")', { state: 'attached', timeout: 5000 });
  } },
  { name: 'Setup on KDE: no tray note', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde' } }, run: async (page) => {
    await settingsPage(page, 'General');
    await page.waitForSelector('#trayAtLogin', { timeout: 5000 });
    const tip = await page.textContent('#genBasics .boxrow:has(#trayAtLogin) .helptip .hovercard');
    if (/AppIndicator|orange dot/.test(tip)) throw new Error('a tray note on KDE, where the tray works as on the others: ' + tip);
  } },
  { name: 'The diagnostics report, from Settings › This Mac', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#thisMacCard #hostInfo:has-text("Homelab folder")', { timeout: 5000 });
    await page.click('#report');
    await page.waitForSelector('#reportActions button', { timeout: 5000 });
    if (await page.locator('#thisMacCard pre').count()) throw new Error('its log is on the page');
  } },
  { name: 'Remove homelab: the plan, typed out, then the run', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    // One row of its own at the page's foot, apart from Help (the Settings handoff); its ticks in a sheet behind Remove…
    // (the owner's pick, Dec 3), not on the page.
    await page.waitForSelector('#uninstallGroup:not([hidden]):not(.offpage) #uninstallOpen:text-is("Remove…")', { timeout: 5000 });
    if (await page.locator('#thisMacCard .setbox:has(.reportrow) #uninstallOpen').count()) throw new Error('Remove homelab is still in the Help box');
    const [formEnd, dangerTop] = await page.evaluate(() => [document.getElementById('settingsForm').getBoundingClientRect().bottom, document.getElementById('uninstallGroup').getBoundingClientRect().top]);
    if (dangerTop < formEnd) throw new Error(`Remove homelab is not at the page's foot: ${dangerTop} over the settings ending at ${formEnd}`);
    const [removeInk, badInk] = await page.evaluate(() => { const probe = document.createElement('span'); probe.style.color = 'var(--bad)'; document.body.append(probe); const bad = getComputedStyle(probe).color; probe.remove(); return [getComputedStyle(document.getElementById('uninstallOpen')).color, bad]; });
    if (removeInk !== badInk) throw new Error(`Remove… is not in red: ${removeInk}, red is ${badInk}`);
    if (await page.isVisible('#uninstall-data')) throw new Error('the ticks show on the page before Remove…');
    await page.click('#uninstallOpen');
    await page.waitForSelector('#uninstallSheet:not([hidden]) #uninstall', { timeout: 5000 });
    await page.check('#uninstall-folder');
    if (!(await page.isChecked('#uninstall-data')) || !(await page.isDisabled('#uninstall-data'))) throw new Error('the folder does not take the data with it');
    await page.check('#uninstall-backups');
    await page.click('#uninstallReview');
    await page.waitForSelector('#uninstallPlan:has-text("it is in Proton Drive")', { timeout: 5000 });
    // A row for each thing, what goes for good in red.
    const goes = await page.$$eval('#uninstallPlan li.bad', (l) => l.map((x) => x.textContent));
    if (goes.length !== 2 || !goes[0].startsWith('Delete the homelab folder')) throw new Error(JSON.stringify(goes));
    await assertCleanLayout(page);
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `uninstall-plan-${process.env.THEME || ''}.png`) });
    if (!(await page.isDisabled('#uninstallGo'))) throw new Error('Uninstall goes ahead before the word is typed');
    await page.fill('#uninstallTyped', 'uninstall');
    await page.click('#uninstallGo');
    await page.waitForSelector('#uninstallDone', { timeout: 5000 });
    const o = await page.evaluate(() => window.__MOCK.uninstalled);
    if (!o?.folder || !o.data || !o.backups || o.app || o.everythingElse) throw new Error(`ran with ${JSON.stringify(o)}`);
    // What is left for a person is said, the command's own lines are not.
    if (!/^Left for you: OrbStack itself \(drag it to the Trash\), and anything outside/.test(await page.textContent('#uninstallLeft'))) throw new Error(await page.textContent('#uninstallLeft'));
    if (await page.locator('#uninstall :is(pre, details, [role=log])').count() || /removed homelab_core|\$ homelab/.test(await page.innerText('#uninstall'))) throw new Error('its log is on the sheet');
  } },
  { name: 'Everything else in the runtime asks for delete everything', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.click('#uninstallGroup #uninstallOpen', { timeout: 5000 });
    await page.check('#uninstall-everythingElse');
    await page.click('#uninstallReview');
    await page.fill('#uninstallTyped', 'uninstall', { timeout: 5000 });
    if (!(await page.isDisabled('#uninstallGo'))) throw new Error('uninstall is enough for everything else');
    await page.fill('#uninstallTyped', 'delete everything');
    if (await page.isDisabled('#uninstallGo')) throw new Error('delete everything is not accepted');
  } },
  // The owner, Nov 27, 2026: a phone or the web page never takes the homelab off, nor deletes its data or backups.
  { name: 'On a phone that may change things, This machine has no Take the homelab off this machine', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    // The card is made when Settings loads, whichever page shows, so it is looked for in the whole page.
    await page.waitForSelector('#uninstallCard', { state: 'attached', timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.$('#uninstall, #uninstallOpen, #uninstallReview, #uninstallGo')) throw new Error('the web page offers to take the homelab off');
    if (await page.isVisible('#uninstallGroup')) throw new Error('the web page shows the danger row');
  } },
  { name: 'A finished Go back stays on Setup until Clear', screen: 'settings', mock: { upgrade: { ...upgrade, previous: { commit: 'abc1234', version: '0.13.0', when: new Date(Date.now() - 864e5).toISOString() } }, jobApps: { 'upgrade-back': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await thisMachinePage(page);
    await page.click('#upgradeBack', { timeout: 5000 });
    await page.click('#upgradeBack:text-is("Roll back to 0.13.0")');
    // The owner's report (28 Oct): after a job the apps' rows stayed on
    // Setup with nothing to take them off.
    await page.waitForSelector('#setupApps li:has-text("Vikunja")', { timeout: 5000 });
    await page.click('#setupClear', { timeout: 8000 });
    const left = await page.evaluate(() => ({
      rows: document.querySelectorAll('#setupApps li').length,
      bar: !document.querySelector('#setupProgress').hidden,
      clear: !document.querySelector('#setupClear').hidden,
    }));
    if (left.rows || left.bar || left.clear) throw new Error(`Clear left ${JSON.stringify(left)}`);
  } },
  { name: 'Update now for a newer app build alone', screen: 'settings', mock: { update: { ...update, files: 0 } }, run: async (page) => {
    await page.click('#updateNow', { timeout: 5000 });
    await page.waitForFunction(() => window.__MOCK.appInstalled === true, null, { timeout: 5000 });
  } },
  // The update line above Settings is whole: its title and buttons are what a click lands on, not the sticky header's
  // blurred backdrop, which reaches up over what is above it on the desktop layout.
  { name: 'The update line above Settings is whole, not under its header', screen: 'settings', mock: { update }, run: async (page) => {
    await page.waitForSelector('#updateLine:not([hidden]) #updateNow', { timeout: 5000 });
    await page.waitForTimeout(300);
    const covered = await page.$$eval('#updateLine .head, #updateLine button, #updateLine a', (els) => els.filter((e) => {
      const r = e.getBoundingClientRect();
      return [[0.5, 0.5], [0.5, 0.85]].some(([fx, fy]) => { const at = document.elementFromPoint(r.left + r.width * fx, r.top + r.height * fy); return !at || !e.contains(at); });
    }).map((e) => e.textContent.trim()));
    if (covered.length) throw new Error(`covered: ${covered.join(', ')}`);
  } },
  { name: 'Install on quit is on until turned off, and not offered where installing asks for a password', screen: 'settings', mock: { update: { ...update, canInstallOnQuit: true } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#updatesSettings #installOnQuit:checked', { timeout: 5000 });
    await page.click('#updatesSettings #installOnQuit');
    await page.waitForFunction(() => window.__MOCK.installOnQuit === false);
    await page.waitForSelector('#updatesSettings #lookedWhen:text-is("Checked 3 minutes ago")');
    if (await page.locator('#updatesSettings :text("Look"), #updatesSettings :text("looked")').count()) throw new Error('the old words: Look for updates, Last looked, Look now');
    await page.waitForSelector('#lookNow:text-is("Check now")');
    await page.click('#lookNow');
    await page.waitForFunction(() => window.__MOCK.looksNow === 1);
  } },
  { name: 'No install on quit where installing asks for a password', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine' }, update: { ...update, canInstallOnQuit: false } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#updatesSettings:has-text("Check for updates")', { timeout: 5000 });
    if (await page.$('#installOnQuit')) throw new Error('install on quit offered where installing asks for a password');
  } },
  // Version and Updates are one card (the Settings handoff): the version is its first row, no Version fact in the list above.
  { name: 'Version says up to date once, in the Updates card', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#thisMacCard .setgroup:has(.boxhead:text-is("Updates")) #versionRows #versionInfo:has-text("Up to date")', { timeout: 5000 });
    if (await page.locator('#hostInfo dt:text-is("Version"), #hostInfo dt:text-is("Storage"), #hostInfo dt:text-is("Menu bar item")').count()) throw new Error('This Mac still lists Version, Storage or the menu bar item');
    // Check again (on Setup) reads the machine and the update again.
    await page.evaluate(() => document.getElementById('recheck').click());
    await page.waitForTimeout(800);
    const text = await page.textContent('#versionInfo');
    if (text.split('Up to date').length !== 2) throw new Error(`version line: ${text}`);
  } },
  { name: 'No app menu row outside the AppImage', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#hostInfo:has-text("Homelab folder")', { timeout: 5000 });
    if (await page.$('#menuEntry')) throw new Error('the app menu row shows outside the AppImage');
  } },
  { name: 'AppImage: add to the app menu', screen: 'settings', mock: { menuEntry: { added: false }, host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine' } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#hostInfo:has-text("opened from its file")', { timeout: 5000 });
    await page.click('#menuEntry');
    await page.waitForSelector('#hostInfo:has-text("in the app menu")', { timeout: 5000 });
  } },
  { name: 'A low disk in Settings › Storage', screen: 'settings', mock: { host: { ...host, disks: [{ ...host.disks[0], space: '6.0 GB free of 994 GB (0%)', free: 6e9, low: true, hint: 'Under 49 GB: unused images (docker image prune -a), finished downloads, and Immich\'s trash are the usual places to free some' }, host.disks[1]] } }, run: async (page) => {
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#diskSpace .disk.bad .dhead .bad:text-is("Nearly full")', { timeout: 5000 });
    // What to free is on hover, not a paragraph under the bar.
    if (!(await page.getAttribute('#diskSpace .disk.bad', 'title')).includes('docker image prune')) throw new Error('the low disk has no hint on hover');
    if (await page.locator('#diskSpace :text("docker image prune")').count()) throw new Error('the hint is on the page');
    if (!(await page.textContent('#diskSpace .disk.bad .dhead')).includes('988 GB of 994 GB used · 6.0 GB free')) throw new Error('it says ' + await page.textContent('#diskSpace .disk.bad .dhead'));
    if ((await page.getAttribute('#diskSpace .disk.bad .storagebar', 'aria-valuenow')) !== '99') throw new Error('not drawn as full');
    if (await page.locator('#thisMacCard #diskSpace').count()) throw new Error('the disks are still on This Mac');
    await page.waitForSelector('#diskSpace .disk:has(strong:text-is("Hobbies")) .storagebar');
  } },
  // Start at login is a switch in General (the Settings handoff), not a sentence and a button on This Mac.
  { name: 'Start at login, a switch in General', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'General');
    await page.waitForSelector('#genBasics .boxrow:has-text("Start at login") #trayAtLogin:not(:checked)', { timeout: 5000 });
    await page.click('#trayAtLogin');
    await page.waitForSelector('#trayAtLogin:checked', { timeout: 5000 });
    await thisMachinePage(page);
    await page.waitForSelector('#hostInfo:has-text("Homelab folder")', { timeout: 5000 });
    if (await page.locator('#hostInfo #trayAtLogin, #hostInfo :text("only while the app is open")').count()) throw new Error('This Mac still has the menu bar item');
  } },
  { name: 'Start at sign-in, in Windows\' word', screen: 'settings', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11' } }, run: async (page) => {
    await settingsPage(page, 'General');
    await page.waitForSelector('#genBasics .boxrow:has-text("Start at sign-in") #trayAtLogin', { timeout: 5000 });
  } },
  // All well says nothing (the owner, Dec 5): no count, and no "All well" anywhere; a problem's count goes when it's fixed.
  { name: "Home's count: nothing when all is well, red with each unwell app named, and gone once they are well", screen: 'settings', mock: { status: { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) } }, run: async (page) => {
    await page.waitForSelector('#settings.active .setgroup:visible', { timeout: 5000 });
    await page.waitForTimeout(300);
    let c = await homeCount(page);
    if (c.shown || c.text || c.title || c.label) throw new Error('Home counts with every app well: ' + JSON.stringify(c));
    if (await page.locator('text=/All well/i').count()) throw new Error('"All well" is on the page');
    await page.evaluate(() => window.__emit('status:changed', { status: { ...window.__MOCK.status, apps: window.__MOCK.status.apps.map((a, i) => (i < 4 ? { ...a, health: 'unhealthy' } : a)) } }));
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '4', null, { timeout: 5000 });
    c = await homeCount(page);
    if (!c.shown || c.tone !== 'bad' || c.title.split('\n').length !== 4 || !/: Unhealthy$/m.test(c.title) || !/^4 need a look: .+ and 2 more$/.test(c.label)) throw new Error(JSON.stringify(c));
    if (c.line) throw new Error('the line across the top came back');
    await page.evaluate(() => window.__emit('status:changed', { status: window.__MOCK.status }));
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '', null, { timeout: 5000 });
    c = await homeCount(page);
    if (c.shown || c.title || c.label) throw new Error('the count stayed once all was well: ' + JSON.stringify(c));
    if (await page.locator('text=/All well/i').count()) throw new Error('"All well" took the problem\'s place');
  } },
  { name: "Home's count: a failing check that is no app's counts, red, and is named", screen: 'settings', mock: { status: { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) }, watchdog: { ...watchdog, failing: [{ name: 'crowdsec bouncer', problem: 'no pull for 9 minutes', since: hoursAgo(0.3) }] } }, run: async (page) => {
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '1', null, { timeout: 5000 });
    const c = await homeCount(page);
    if (!c.shown || c.tone !== 'bad' || c.title !== 'CrowdSec: Not blocking' || c.label !== '1 needs a look: CrowdSec') throw new Error(JSON.stringify(c));
  } },
  { name: 'What runs in the background', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    // A status in a few words, the list a click away.
    await page.waitForSelector('#hostInfo dt:text-is("Background jobs")', { timeout: 5000 });
    if (!/^Running · \d+ jobs?$/.test(await page.textContent('#bgState'))) throw new Error('the jobs: ' + await page.textContent('#bgState'));
    if (await page.locator('#hostInfo :text("What are these?"), #hostInfo :text("the scheduled jobs")').count()) throw new Error('the old words');
    await page.click('#bgToggle:text-is("Show")', { timeout: 5000 });
    await page.waitForSelector('#bgList li:has-text("Nightly backup"):has-text("daily at 03:30")');
    await page.waitForSelector('#bgList li:has-text("Menu bar icon"):has-text("not installed")');
    await page.click('#bgOff');
    await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:has-text("Turn off the scheduled jobs")');
    await page.waitForSelector('#cliActions button:has-text("Turn them off")');
  } },
  { name: 'Roll back, from Settings › This Mac', screen: 'settings', mock: { upgrade: { ...upgrade, previous: { commit: 'abc1234', version: '0.13.0', when: new Date(Date.now() - 864e5).toISOString() } } }, run: async (page) => {
    await thisMachinePage(page);
    // A real button, in the Updates card; the first click asks, the second goes.
    await page.click('#versionRows #upgradeBack:text-is("Roll back…")', { timeout: 5000 });
    await page.waitForSelector('#upgradeBack.danger:text-is("Roll back to 0.13.0")');
    const [backInk, redInk] = await page.evaluate(() => { const probe = document.createElement('span'); probe.style.color = 'var(--bad)'; document.body.append(probe); const bad = getComputedStyle(probe).color; probe.remove(); return [getComputedStyle(document.getElementById('upgradeBack')).color, bad]; });
    if (backInk !== redInk) throw new Error(`Roll back to 0.13.0 is not in red: ${backInk}, red is ${redInk}`);
    await page.click('#upgradeBack');
    await page.waitForSelector('#setupProgress:not([hidden])', { state: 'attached' });
  } },
  ...[[undefined, { update: { last: lastUpdate } }], [['companion'], { wizard: { ready: false, last: lastUpdate } }]].map(([phone, mock]) => (
    { name: `What’s new of the last update, from Settings › This Mac${phone ? ', on the web page' : ''}`, screen: 'settings', ...(phone ? { phone } : {}), mock, run: async (page) => {
      await (phone ? webSettingsPage(page, 'This Mac') : thisMachinePage(page));
      await page.click('#versionRows #showWhatsNew', { timeout: 5000 });
      await page.waitForSelector('#whatsNewSheet .newshead p:has-text("Version 0.14.0")');
      if (await page.locator('#whatsNewUpdate').count()) throw new Error('an update that is in is offered');
    } })),
  { name: 'No What’s new in Settings before the first update', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#versionRows #versionNumber', { timeout: 5000 });
    if (await page.locator('#showWhatsNew').count()) throw new Error('What’s new with nothing to show');
  } },
  // The web page (the owner, Dec 24: "full feature parity across every platform"): Homelab Wizard's own update, put in
  // place by the app on the computer; this page says so until it's in.
  { name: 'The web page: Homelab Wizard is updated from Settings › This Mac', screen: 'settings', served: true, phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.72.0', drive: 'Hobbies' } }, run: async (page) => {
    await webSettingsPage(page, 'This Mac');
    await page.waitForSelector('#versionRows #upgradeState:has-text("0.72.0 is ready")', { timeout: 5000 });
    await page.waitForSelector('#versionRows :text("Then click Allow on your Mac, for the Hobbies drive")', { timeout: 2000 });
    await assertCleanLayout(page);
    await page.click('#updateWizard:text-is("Update")');
    await page.waitForSelector('#updateWizard[disabled]', { timeout: 2000 });
    await page.waitForSelector('#versionRows #upgradeState:has-text("Updating…")', { timeout: 2000 });
    await page.waitForSelector('#updateLine:has-text("Updated to 0.72.0")', { timeout: 12000 });
    if (await page.evaluate(() => document.documentElement.dataset.screen || document.querySelector('.screen:not([hidden])')?.id) !== 'settings') await page.click('nav button[data-screen="settings"]').then(() => webSettingsPage(page, 'This Mac'));
    await page.waitForSelector('#versionRows #versionNumber:text-is("0.72.0")', { timeout: 9000 });
    if (await page.locator('#versionRows :text("click Allow")').count()) throw new Error('the drive is still spoken of once it is in');
    if (await page.locator('#updateWizard, #upgradeState').count()) throw new Error('an update still offered: ' + await page.textContent('#versionRows'));
  } },
  { name: 'The web page: with the app closed on the computer, Update says so and stays', screen: 'settings', phone: ['companion', 'can-change'], mock: { wizard: { ready: true, version: '0.72.0' }, wizardError: "Homelab Wizard isn't open on the computer: open it there, then try again" }, run: async (page) => {
    await webSettingsPage(page, 'This Mac');
    await page.click('#updateWizard', { timeout: 5000 });
    await page.waitForSelector(':text("isn\'t open on the computer")', { timeout: 5000 });
    await page.waitForSelector('#updateWizard:not([disabled])', { timeout: 3000 });
  } },
  ...[[['companion'], { ready: true, version: '0.72.0' }, 'a device that only looks'], [['companion', 'can-change'], { ready: true, version: '0.72.0', asks: true }, 'an update that asks for a password on the computer']].map(([phone, wizard, what]) => (
    { name: `The web page: ${what} sees the update, with no button`, screen: 'settings', phone, mock: { wizard }, run: async (page) => {
      await webSettingsPage(page, 'This Mac');
      await page.waitForSelector('#versionRows #upgradeState:has-text("0.72.0 is ready")', { timeout: 5000 });
      if (await page.locator('#updateWizard').count()) throw new Error('Update is offered');
    } })),
];
