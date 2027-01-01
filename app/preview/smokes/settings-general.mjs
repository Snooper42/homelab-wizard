// Settings' smokes: its pages, the settings themselves, search, Appearance and how it looks.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { hoursAgo } from '../fixtures/base.mjs';
import { alertLog, alertLogRich, domainEnds, host, status, watchdog } from '../fixtures/home.mjs';
import { homeCount, phoneSettings, pickScreen, settingsPage, thisMachinePage, webSettingsPage } from '../fixtures/steps.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

export const settingsGeneralSmokes = [
  // Each protection has its own switch, on by default, on Settings › Storage, in words, not keys.
  // Settings says little, as System Settings does (the owner, Dec 2): on every page, the sentences that sat under a
  // row or a heading are gone from what shows, and those a person may need are behind the ⓘ beside it.
  { name: 'Settings › General, Devices and This Mac: a switch ends where the pop-up or button by it does', screen: 'settings', run: async (page) => {
    for (const [name, sel] of [['General', '#genTimeZone, #trayAtLogin'], ['Devices', '#phoneCanChange, #phoneFinances'], ['This Mac', '#installOnQuit, #lookNow']]) {
      await settingsPage(page, name);
      await page.waitForSelector(sel.split(',')[0], { timeout: 5000 });
      const ends = await page.$$eval(sel, (els) => els.filter((e) => e.checkVisibility()).map((e) => Math.round(e.getBoundingClientRect().right)));
      if (ends.length !== 2 || ends[0] !== ends[1]) throw new Error(`${name} ends at ${ends.join(' and ')}`);
    }
  } },
  { name: 'Settings says little: every page without its old sentences, the ones kept behind ⓘ', screen: 'settings', mock: { alertLog: [] }, run: async (page) => {
    const pages = {
      // General is the basics only (the owner, Dec 19): the other pages' ⓘ went with their rows.
      General: { gone: ['Nobody added yet', 'At 4:00 AM, each app backed up first', 'Checked every 15 minutes', 'Puts the version before back by itself', 'A notification in the corner', 'Alerts arrive without a sound', 'reach the apps through Tailscale', 'Addresses like photos', 'Its disks and drives', 'Keep awake, battery saver', 'Light, dark, or as', 'keys and tokens', 'The apps\' clocks', 'Opens the menu bar item'],
        kept: ["The apps' clocks, the nightly jobs and the quiet hours", 'Opens the menu bar item at login'] },
      'This Mac': { gone: ['Leaves out every password and token', 'Every 15 minutes, and when you bring the window forward', 'A downloaded update goes in place', 'Stops and removes every app', 'Their volumes and data folders', 'With .env: every app', 'A backup folder in a cloud drive always stays', 'Its settings and downloads too', 'Every other container, image, and volume', 'Keep this machine from sleeping'],
        kept: ['Every 15 minutes, and when you bring the window forward', 'Stops and removes every app', 'Keep this machine from sleeping'] },
      Storage: { gone: ['The media drive. Apps that use it wait', 'Backups leave this machine', 'Once a week the homelab clears'], kept: ['Once a week the homelab clears', 'Backups leave this machine'] },
      Alerts: { gone: ['When one is sent, it', 'no sound at night', 'without a sound between these hours'], kept: ['Alerts come without a sound between these hours, but for serious ones.'] },
      Access: { gone: ['empty: addresses on your tailnet', 'Home mode, every app'], kept: ['Home mode, every app'] },
      'Automatic care': { gone: ['Which homelab updates homelab upgrade gets'], kept: [] },
      Devices: { gone: ['Never on the internet. A device can only look', 'Lost or sold one'], kept: ['Never on the internet. A device can only look unless you allow changes.'] },
      People: { gone: ['Adding people needs', '(the Pocket ID app)', 'Its own password', 'Use passkeys'], kept: [] },
      'Other apps': { gone: ['save-space, hd or 4k', 'SSL; empty: 563', 'empty: 8', '(minutes)', '(hours)'], kept: [] },
    };
    for (const [name, { gone, kept }] of Object.entries(pages)) {
      await settingsPage(page, name === 'This Mac' ? (await page.locator('#settingsNav .pagebtn[data-page^="This "]').first().getAttribute('data-page')) : name);
      await page.waitForTimeout(250);
      const shown = await page.evaluate(() => document.querySelector('#settings').innerText);
      for (const w of gone) if (shown.includes(w)) throw new Error(`${name} still says "${w}"`);
      // Behind ⓘ (or a Setup step's To do): in a card that shows on hover or a tap, hidden until then.
      const tips = (await page.$$eval('#settings :is(.helptip, .rowword) .hovercard', (c) => c.filter((x) => x.closest('.offpage, [hidden]:not(.hovercard)') === null).map((x) => x.textContent))).join('\n');
      for (const w of kept) if (!tips.includes(w)) throw new Error(`${name}: "${w}" is not behind its ⓘ`);
      // No row says how it works under it, nor a Setup step's sentence, nor a name in brackets.
      if (await page.locator('#settingsForm .setting .help, #settingsForm .setting .check').count()) throw new Error(`${name}: a sentence under a row`);
      const labels = await page.$$eval('#settingsForm .setting:not([hidden]) .label', (l) => l.map((x) => x.textContent).filter((t) => /[()]/.test(t)));
      if (labels.length) throw new Error(`${name}: names in brackets: ${labels.join(', ')}`);
    }
    // The ⓘ opens on hover (and a tap), with how it works.
    await settingsPage(page, 'Storage');
    await page.click('#setting-DISK_CLEANUP .helptip');
    await page.waitForSelector('#setting-DISK_CLEANUP .helptip .hovercard:not([hidden]):has-text("Once a week")', { timeout: 3000 });
    // A Setup step still to do is a word on its row, its why on hover.
    const todo = page.locator('#setting-BACKUP_DESTINATION .rowword');
    if ((await todo.innerText()) !== 'To do') throw new Error(`Backups go to's Setup step: ${await todo.innerText()}`);
    await todo.click();
    await page.waitForSelector('#setting-BACKUP_DESTINATION .rowword .hovercard:not([hidden]):has-text("Backups leave this machine")', { timeout: 3000 });
    // A setting with a few known values is a pop-up of them, named.
    await settingsPage(page, 'Other apps');
    // Grouped by what each is for, as every other page is; its mark an icon, not letters.
    const heads = await page.$$eval('#settingsForm .group:not([hidden]) .setgroup:not([hidden]) .boxhead', (h) => h.map((x) => x.textContent));
    for (const h of ['Finances', 'Downloads', 'Usenet']) if (!heads.includes(h)) throw new Error(`Other apps has no ${h}: ${heads.join(', ')}`);
    if (!(await page.locator('.appspagehead .othersq').count()) || await page.locator('.appspagehead .brandicon').count()) throw new Error('Other apps is marked by letters');
    // Named for people, never by their code.
    const names = await page.textContent('#settingsForm');
    for (const code of ['Arr user', 'Arr password', 'Logo dev token', 'Simplefin']) if (names.includes(code)) throw new Error(`a setting is called ${code}`);
    // Each row straight after the one before in its box: a rarely changed one (.more) once had a 16px gap above it.
    // (Boxes stand apart from each other on purpose, as System Settings' do: the owner's pick, Dec 3.)
    const gaps = await page.$$eval('#settingsForm .group:not([hidden]) .setbox', (boxes) => boxes.flatMap((box) => {
      const rows = [...box.querySelectorAll('.setting:not([hidden])')];
      return rows.slice(1).map((r, i) => [r.id, Math.round(r.getBoundingClientRect().top - rows[i].getBoundingClientRect().bottom)]).filter(([, g]) => Math.abs(g) > 1);
    }));
    if (gaps.length) throw new Error(`rows apart: ${gaps.map(([id, g]) => `${id} ${g}px`).join(', ')}`);
    const quality = await page.$$eval('#setting-MEDIA_QUALITY select option', (o) => o.map((x) => x.textContent));
    if (quality.join('|') !== 'Save space|HD|4K') throw new Error(`Film quality offers ${quality.join('|')}`);
    await page.selectOption('#setting-MEDIA_QUALITY select', '4k');
    await page.click('#saveSettings');
    await page.waitForFunction(() => window.__MOCK.saved?.MEDIA_QUALITY === '4k', null, { timeout: 5000 });
  } },
  { name: 'Settings › Storage has a switch for each storage protection', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 });
    for (const key of ['DISK_CLEANUP', 'DIGEST_GROWTH']) {
      await page.waitForSelector(`#setting-${key} input.switch:checked`, { state: 'visible', timeout: 5000 });
    }
    for (const [key, value] of [['DISK_WARN_PERCENT', '15'], ['IMPORT_MIN_FREE_GB', '50']]) {
      const v = await page.inputValue(`#setting-${key} input`, { timeout: 5000 });
      if (v !== value) throw new Error(`${key}: ${v}, want ${value}`);
    }
    const text = await page.textContent('#settingsForm');
    for (const w of ['Low space warning', 'Weekly cleanup', 'Keep free for downloads', 'Growth in the weekly summary']) {
      if (!text.includes(w)) throw new Error('missing: ' + w);
    }
    // The unit after its field, not in the name (the owner, Dec 2: a few words).
    for (const [key, unit] of [['DISK_WARN_PERCENT', '% free'], ['IMPORT_MIN_FREE_GB', 'GB']]) {
      if ((await page.textContent(`#setting-${key} .unit`)) !== unit) throw new Error(`${key}: no ${unit} after its field`);
      if (/\(/.test(await page.textContent(`#setting-${key} .label`))) throw new Error(`${key}: brackets in its name`);
    }
    await page.uncheck('#setting-DISK_CLEANUP input.switch');
    await page.click('#saveSettings');
    await page.waitForFunction(() => window.__MOCK.saved?.DISK_CLEANUP === 'false', null, { timeout: 5000 });
  } },

  // Parity, part 3 (the owner, Nov 26: the same powers, as the web page answers only at home): on a device that may
  // change things, Settings has People and Phones, and a phone can be paired there; nothing is refused as the
  // computer's own. A device that only looks has neither.
  // Settings › Alerts keeps every alert sent: each saying when it cleared or who snoozed it, until when; Snooze… on one
  // whose watchdog check still fails, none on one that cleared, one about no check, or one whose check passes now; none on
  // a phone that only looks. Off the other pages.
  ...[[], ['companion', 'can-change'], ['companion']].map((phone) => ({ name: `Settings › Alerts lists the alerts sent, with Snooze on one still failing${phone.length ? (phone.includes('can-change') ? ', on a phone that may change things' : ', none on a phone that only looks') : ''}`, screen: 'settings', phone: phone.length ? phone : undefined,
    mock: { watchdog: { ...watchdog, failing: [{ name: 'immich', problem: 'not answering', since: hoursAgo(0.3) }] }, alertLog: [{ id: 5, at: hoursAgo(0.3), topic: 'tunnel-watchdog', title: 'Homelab: something is down', body: 'immich: not answering', priority: 4, checks: ['immich'] }, ...alertLog] }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    if (await page.isVisible('#alertHistoryCard')) throw new Error('Alerts sent shows off the Alerts page');
    await page.click('#settingsNav .pagebtn[data-page="Alerts"]', { timeout: 5000 });
    const card = page.locator('#alertHistoryCard');
    await card.locator('h2:text-is("Alerts sent")').waitFor({ timeout: 5000 });
    await card.locator('li').nth(4).waitFor({ timeout: 5000 });
    const texts = await card.locator('li').allTextContents();
    if (texts.length !== 5) throw new Error(`five kept: ${JSON.stringify(texts)}`);
    if (!/Snoozed by Sam’s iPhone until/.test(texts[1].replace("'", '’'))) throw new Error(`who snoozed it: ${texts[1]}`);
    if (!/Cleared at /.test(texts[3])) throw new Error(`when it cleared: ${texts[3]}`);
    if (!texts[4].includes('rolled back')) throw new Error(`two days ago: ${texts[4]}`);
    const picks = card.locator('select.snoozepick');
    if (phone.length && !phone.includes('can-change')) {
      if (await picks.first().isVisible().catch(() => false)) throw new Error('Snooze on a phone that only looks');
      return;
    }
    // Only the open one: crowdsec bouncer passes now, vikunja cleared, the reminder is about no check.
    const pick = card.locator('li').first().locator('select[aria-label="Snooze the alerts about immich"]');
    await pick.waitFor({ state: 'visible', timeout: 3000 });
    if ((await picks.count()) !== 1) throw new Error(`one Snooze: ${await picks.count()}`);
    await pick.selectOption('1');
    await card.locator('li').first().locator('select.snoozepick option:first-child:has-text("Snoozed until")').waitFor({ state: 'attached', timeout: 5000 });
    if (!(await page.evaluate(() => window.__MOCK.calls.SnoozeCheck))) throw new Error('not snoozed');
    if (phone.length) {
      const refused = await page.evaluate(() => window.__MOCK.refused);
      if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
    }
  } })),
  { name: 'Settings › Alerts with no alert kept says so', screen: 'settings', mock: { alertLog: [] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Alerts"]', { timeout: 5000 });
    await page.locator('#alertHistoryCard').getByText('No alerts yet', { exact: true }).waitFor({ timeout: 5000 });
  } },
  { name: 'Appearance: purple first, then the system’s accent, each kept as picked', screen: 'settings', mock: { host: { ...host, accent: { light: '#ff2d55', dark: '#ff375f' } } }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Appearance"]', { timeout: 5000 });
    await page.waitForSelector('#lookBox .swatch.on[title="Purple"]', { timeout: 5000 });
    await page.click('#lookBox .swatch[title="The system’s accent"]');
    await page.waitForSelector('html.sys-accent #lookBox .swatch.on[title="The system’s accent"]', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.look.accent) !== 'system') throw new Error('not kept');
    await page.click('#lookBox .swatch[title="Purple"]');
    await page.waitForSelector('html:not(.sys-accent, .user-accent) #lookBox .swatch.on[title="Purple"]', { timeout: 5000 });
  } },
  { name: 'Appearance on Linux with no system accent says why', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 22.04', machine: 'this machine', desktop: 'gnome', accent: undefined } }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Appearance"]', { timeout: 5000 });
    // Why, in Accent's ⓘ rather than a line under it.
    await page.waitForSelector('#lookBox .boxrow:has-text("Accent") .helptip .hovercard:has-text("GNOME from version 47")', { state: 'attached', timeout: 5000 });
  } },
  // Settings opens on General, the app-wide basics only (the owner, Dec 19): Time zone, Start at login and Appearance,
  // and none of People, Devices, Automatic care, Alerts or Access, which keep their own pages.
  { name: 'Settings opens on General: Time zone, Start at login and Appearance, and nothing another page has', screen: 'settings', run: async (page) => {
    await page.waitForSelector('#generalCard #genBasics', { timeout: 5000 });
    if (await page.isVisible('#thisMacCard')) throw new Error('This Mac shows under General');
    await page.waitForSelector('#settingsNav .pagebtn[data-page="General"][aria-current="page"], #settingsNav .pagebtn[data-page="General"].on, #settingsNav .pagebtn[data-page="General"].active', { timeout: 5000 });
    const rows = await page.$$eval('#genBasics .boxrow .boxname', (r) => r.map((x) => x.firstChild.textContent.trim()));
    if (rows.join('|') !== 'Time zone|Start at login|Appearance') throw new Error(`General's rows: ${rows.join('|')}`);
    if (await page.locator('#loginItemOn').count()) throw new Error('Login Items on a Mac with nothing wrong there');
    if (await page.locator('#genPeople, #genPhones, #genCare, #genAlerts, #genReach, #genMac').count()) throw new Error('General still repeats another page');
    if (await page.locator('#generalCard :text-is("Add a person"), #generalCard :text-is("Pair a phone")').count()) throw new Error('General still has Add a person or Pair a phone');
    // The time zone saves at once, and is not a second row in the form under it.
    await page.selectOption('#genTimeZone', 'Europe/Madrid');
    await page.waitForFunction(() => window.__MOCK.saved?.TZ === 'Europe/Madrid', null, { timeout: 5000 });
    if (await page.locator('#settingsForm #setting-TZ:visible').count()) throw new Error('the time zone twice on General');
    // Search still finds it, as a pop-up of zones.
    await page.fill('#settingsSearch', 'time zone');
    await page.waitForSelector('#settingsForm #setting-TZ:visible select', { timeout: 5000 });
    await page.fill('#settingsSearch', '');
    await page.click('#genBasics button.boxrow:has-text("Appearance")');
    await page.waitForSelector('#appearanceCard:not(.offpage) #lookBox', { timeout: 5000 });
    if (await page.isVisible('#generalCard #genBasics')) throw new Error('General stayed beside Appearance');
  } },
  // The owner, Dec 26, on Login Items' black "homelab": "shouldn't the extra ones have dropped off?" Homelab Wizard was off there.
  { name: 'Settings, General: Homelab Wizard off in Login Items is one row, tried again as the window comes back, and gone once on', screen: 'settings', mock: { loginItemOff: true }, run: async (page) => {
    const row = '#genBasics .boxrow:has(#loginItemOn)';
    await page.waitForSelector(`${row}:has-text("Homelab Wizard is off") button:text-is("Turn on…")`, { timeout: 5000 });
    for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    const tries = () => page.evaluate(() => JSON.stringify(window.__MOCK.loginItemTries || []));
    const back = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await back();
    if (await tries() !== '[]') throw new Error('tried before it was asked');
    await page.click(`${row} button`);
    await page.waitForFunction(() => window.__MOCK.loginItemTries?.length === 1, null, { timeout: 5000 });
    await page.waitForTimeout(200);
    await back();
    await page.waitForFunction(() => window.__MOCK.loginItemTries.length === 2, null, { timeout: 5000 });
    if (!(await page.isVisible(row))) throw new Error('gone while still off');
    await back();
    await page.waitForTimeout(200);
    if (await tries() !== '[true,false]') throw new Error(`tried again unasked: ${await tries()}`);
    await page.evaluate(() => { window.__MOCK.loginItemAllowed = true; });
    await page.click(`${row} button`);
    await page.waitForSelector(row, { state: 'detached', timeout: 5000 });
  } },
  { name: 'Settings, General: macOS refusing Homelab Wizard as a login item says why, and it can be tried again', screen: 'settings', mock: { loginItemOff: true, loginItemWhy: 'macOS didn’t add Homelab Wizard to Login Items: Invalid signature' }, run: async (page) => {
    await page.click('#loginItemOn', { timeout: 5000 });
    await page.waitForSelector(':text("Invalid signature")', { timeout: 5000 });
    if (!(await page.isEnabled('#loginItemOn'))) throw new Error('it can’t be tried again');
    await page.evaluate(() => { delete window.__MOCK.loginItemWhy; window.__MOCK.loginItemAllowed = true; });
    if (await page.isVisible('dialog[open] button')) await page.locator('dialog[open] button').last().click();
    await page.click('#loginItemOn');
    await page.waitForSelector('#loginItemOn', { state: 'detached', timeout: 5000 });
  } },
  // Settings looks like a Mac's System Settings (the owner's pick, Dec 3, direction A): squares in the list with the
  // search at its top, the page's name in the bar beside ‹ › and no Settings title over the page, every row in a
  // rounded box (a small heading over most), and Take the homelab off's ticks in a sheet that Close puts away.
  { name: 'Settings looks like System Settings: squares, the page named in the bar, rows in boxes', screen: 'settings', run: async (page) => {
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Storage"] .sq.grey svg', { timeout: 5000 });
    for (const [name, tint] of [['General', 'grey'], ['Alerts', 'red'], ['Appearance', 'indigo']]) {
      if (!(await page.locator(`#settingsNav .pagebtn[data-page="${name}"] .sq.${tint}`).count())) throw new Error(`${name} has no ${tint} square`);
    }
    // The search at the top of the list, gone from over the page; no title over the page.
    // Pinned in a row of its own over the list (the Settings handoff, PR 1): the list scrolls under it, not it with the list.
    if (!(await page.locator('#sideSearch > #settingsSearch:visible').count())) throw new Error('the search is not at the top of the list');
    if (await page.locator('#settingsSide #settingsSearch').count()) throw new Error('the search scrolls with the list');
    const pinned = async () => page.evaluate(() => Math.round(document.getElementById('settingsSearch').getBoundingClientRect().top));
    const before = await pinned();
    await page.evaluate(() => { const b = document.querySelector('nav .navbody'); b.scrollTop = b.scrollHeight; });
    if ((await pinned()) !== before) throw new Error(`the search moved with the list: ${before} → ${await pinned()}`);
    await page.evaluate(() => { document.querySelector('nav .navbody').scrollTop = 0; });
    if (await page.locator('#settings .savebar #settingsSearch').count()) throw new Error('the search is still over the page');
    if (await page.locator('#settings .savebar:visible').count()) throw new Error('an empty bar over the page');
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#settingsNav .pagebtn.active[data-page="Storage"]', { timeout: 5000 });
    // A page of the sidebar: no bar over it (the owner, Dec 18).
    if (await page.$eval('#shellNav', (b) => b.childElementCount)) throw new Error('a bar over Settings: ' + (await page.textContent('#shellNav')));
    // Every row in a box; Storage's under Folders and Space, its fields short and at the right.
    const loose = await page.$$eval('#settingsForm .setting:not([hidden])', (r) => r.filter((x) => !x.closest('.setbox')).map((x) => x.id));
    if (loose.length) throw new Error(`rows outside a box: ${loose}`);
    const heads = await page.$$eval('#settingsForm .group:not([hidden]) .setgroup:not([hidden]) .boxhead', (h) => h.map((x) => x.textContent));
    if (heads.join('|') !== 'Folders|Space') throw new Error(`Storage's boxes: ${heads.join('|')}`);
    const [field, row] = await page.$$eval('#setting-MEDIA_ROOT', ([r]) => [r.querySelector('input').getBoundingClientRect(), r.getBoundingClientRect()].map((b) => ({ left: b.left, right: b.right, width: b.width })));
    if (field.width > 280 || row.right - field.right > 200) throw new Error(`Media drive's field: ${JSON.stringify(field)} in ${JSON.stringify(row)}`);
    const sw = await page.$eval('#setting-DISK_CLEANUP', (r) => r.getBoundingClientRect().right - r.querySelector('input.switch').getBoundingClientRect().right);
    if (sw > 24) throw new Error(`Weekly cleanup's switch is ${sw}px from the right`);
    // Searching: the bar says Settings, the matches still in boxes.
    await page.fill('#settingsSearch', 'backup');
    await page.waitForSelector('#settingsForm.searching', { timeout: 5000 });
    await page.fill('#settingsSearch', '');
    // General: boxes of rows, no cards of tiles.
    await settingsPage(page, 'General');
    if (await page.locator('#generalCard .gentile, #generalCard .card').count()) throw new Error('General still has its cards');
    if (await page.locator('#generalCard .boxhead').count()) throw new Error(`General's boxes have heads: ${await page.textContent('#generalCard')}`);
    // This Mac: Remove… opens the sheet, Close puts it away again.
    await thisMachinePage(page);
    await page.waitForSelector('#settingsNav .pagebtn.active[data-page="This Mac"]', { timeout: 5000 });
    if (await page.isVisible('#uninstallReview')) throw new Error('Review what goes… shows on the page');
    await page.click('#uninstallOpen');
    await page.waitForSelector('#uninstallSheet:not([hidden]) #uninstallTitle:has-text("Remove homelab from this Mac")', { timeout: 5000 });
    await page.click('#uninstallClose');
    await page.waitForSelector('#uninstallSheet', { state: 'hidden', timeout: 5000 });
    // The quirks the owner asked fixed (Dec 3): People's, Phones' and
    // Alerts sent's titles sit over their box, not in it; Advanced settings at the boxes' right; a fold's name on one
    // line and Other apps lined up with the folds' names; a phone's pop-ups all alike.
    await settingsPage(page, 'Storage');
    const edges = (sel) => page.$eval(sel, (x) => { const b = x.getBoundingClientRect(); return { left: Math.round(b.left), right: Math.round(b.right) }; });
    const [all, box] = [await edges('#settingsAll'), await edges('#settingsForm .group:not([hidden]) .setbox')];
    if (Math.abs(all.right - (box.right - 12)) > 2) throw new Error(`Advanced settings ends at ${all.right}, the box at ${box.right}`);
    for (const [name, card] of [['Devices', '#phonesCard'], ['Alerts', '#alertHistoryCard']]) {
      await settingsPage(page, name);
      const [head, body] = await page.$$eval(`${card} > :is(h2, .row:first-child), ${card} > .cardbody`, (e) => e.map((x) => x.getBoundingClientRect()).map((b) => ({ top: b.top, bottom: b.bottom })));
      if (!body || head.bottom > body.top) throw new Error(`${name}'s title is not over its box`);
    }
    // People's boxes each have their own, over them.
    await settingsPage(page, 'People');
    const boxes = await page.$$eval('#peopleCard .setgroup', (e) => e.map((g) => { const h = g.querySelector(':scope > .boxhead'), b = g.querySelector(':scope > .setbox'); return { head: h?.textContent, over: !!h && !!b && h.getBoundingClientRect().bottom <= b.getBoundingClientRect().top }; }));
    if (!boxes.length || boxes.some((b) => !b.over)) throw new Error(`People's titles are not over their boxes: ${JSON.stringify(boxes)}`);
    await settingsPage(page, 'Devices');
    for (const g of await page.locator('#phonesCard .devicegear').all()) await g.click();
    await page.waitForSelector('#phonesCard .deviceset select', { timeout: 3000 });
    const radii = await page.$$eval('#phonesCard .alertlist li:first-child select', (e) => [...new Set(e.map((x) => getComputedStyle(x).borderRadius + ' ' + getComputedStyle(x).paddingLeft))]);
    if (radii.length !== 1) throw new Error(`a phone's pop-ups differ: ${radii.join(' | ')}`);
    // Every page's name on one line in the list (Apps among them), and the names in one column.
    const nav = await page.$$eval('#settingsNav .pagebtn', (bs) => bs.map((b) => ({ h: Math.round(b.getBoundingClientRect().height), left: Math.round(b.querySelector('.pagename > span:last-child').getBoundingClientRect().left) })));
    if (new Set(nav.map((x) => x.h)).size !== 1) throw new Error(`a page's name wraps: heights ${[...new Set(nav.map((x) => x.h))]}`);
    if (new Set(nav.map((x) => x.left)).size !== 1) throw new Error(`the names start at ${[...new Set(nav.map((x) => x.left))]}`);
    // A narrow window folds the list away: the search comes back over the page.
    await page.setViewportSize({ width: 640, height: 720 });
    await page.waitForSelector('#settings .savebar #settingsSearch:visible', { timeout: 5000 });
  } },
  // Usability task 7, item 15, since the line atop every screen went (the owner, Dec 10): with an app stopped, Home's
  // count shows whole and uncovered in the sidebar, and a click on it starts the app and takes the count away (the owner,
  // Dec 23), at full width and at 320px with big text.
  ...[[1280, 800, '1'], [320, 640, '1.25']].map(([w, h, zoom]) => ({ name: `Settings with an app stopped: Home's count shows whole, ${w}px`, screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '1', null, { timeout: 5000 });
    await page.waitForTimeout(200);
    const c = await homeCount(page);
    if (c.line || c.openHome) throw new Error('the line across the top is back');
    const covered = await page.evaluate(() => {
      const el = document.getElementById('statusCount'), r = el.getBoundingClientRect(), btn = el.closest('button').getBoundingClientRect();
      const out = [];
      if (r.width < 8 || r.height < 8) out.push(`the count is ${Math.round(r.width)}×${Math.round(r.height)}`);
      const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
      if (at !== el) out.push('the count is covered');
      if (r.left < btn.left - 1 || r.right > btn.right + 1 || r.top < btn.top - 1 || r.bottom > btn.bottom + 1) out.push('the count runs past Home');
      return out;
    });
    if (!c.shown || covered.length) throw new Error(covered.join('; ') || 'the count is hidden');
    await page.click('#statusCount');
    await page.waitForFunction(() => document.getElementById('statusCount').textContent.trim() === '', null, { timeout: 8000 });
    if (!(await page.isVisible('#settings.screen.active'))) throw new Error('the count left Settings');
    if (await page.isVisible('#numbersSheet')) throw new Error('a list with nothing left on it');
  } })),
  // The owner, Dec 23 (an iPad): Search settings' blue ring was cut off at the top and both sides. It's drawn inside the field.
  ...[[1280, 800, []], [1210, 834, ['companion', 'can-change']]].map(([width, height, phone]) => ({ name: `Settings: Search settings' ring shows whole, ${width}px`, screen: 'settings', phone, run: async (page) => {
    await page.setViewportSize({ width, height });
    await page.focus('#settingsSearch');
    const cut = await page.$eval('#settingsSearch', (el) => {
      const s = getComputedStyle(el), out = s.outlineStyle === 'none' ? 0 : parseFloat(s.outlineOffset) + parseFloat(s.outlineWidth), r = el.getBoundingClientRect(), box = { l: r.left - out, r: r.right + out, t: r.top - out, b: r.bottom + out };
      if (s.outlineStyle === 'none' || parseFloat(s.outlineWidth) < 2) return ['no ring'];
      const by = [];
      for (let p = el.parentElement; p; p = p.parentElement) {
        const o = getComputedStyle(p), q = p.getBoundingClientRect();
        if (o.overflowX !== 'visible' && (box.l < q.left - 0.5 || box.r > q.right + 0.5)) by.push(`${p.id || p.className || p.tagName}'s sides`);
        if (o.overflowY !== 'visible' && (box.t < q.top - 0.5 || box.b > q.bottom + 0.5)) by.push(`${p.id || p.className || p.tagName}'s top or bottom`);
      }
      return by;
    });
    if (cut.length) throw new Error('the ring is cut off by ' + cut.join(', '));
  } })),
  // The bar that said which page this is went on Dec 18: each page says its own name again, once; an app's page has its
  // logo and name instead, and the drop-down of a narrow window says it there.
  { name: 'Settings: each page says its name, once', screen: 'settings', run: async (page) => {
    for (const name of ['General', 'People', 'Devices', 'Automatic care', 'Alerts', 'Access', 'This Mac', 'Storage', 'Appearance', 'Library', 'Apps']) {
      await settingsPage(page, name);
      await page.waitForSelector(`#settingsTitle:visible:text-is("${name}")`, { timeout: 5000 });
      const again = await page.$$eval('.settingsmain :is(h2, h3)', (hs, n) => hs.filter((h) => h.checkVisibility() && h.textContent.trim() === n).length, name);
      if (again) throw new Error(`${name} is said again over its box`);
    }
    await settingsPage(page, 'AdGuard Home');
    if (await page.isVisible('#settingsTitle')) throw new Error('an app’s page has two titles');
    await page.fill('#settingsSearch', 'port');
    await page.waitForSelector('#settingsTitle:visible:text-is("Search results")', { timeout: 5000 });
    await page.fill('#settingsSearch', '');
    await page.setViewportSize({ width: 600, height: 800 });
    await page.waitForSelector('#settingsPick select', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#settingsTitle')) throw new Error('the title over its own drop-down');
  } },
  // How long the domain is the household's (Lead, Dec 31): one line under it, red in its last 30 days; none for a domain being typed, nor before its registry has said.
  ...[[400, /^Yours until \w+ \d+, \d{4}$|^Yours until \d+ \w+ \d{4}$/, 'muted'], [12, /^Runs out /, 'bad'], [-2, /^Ran out /, 'bad']].map(([days, words, tone]) => ({
    name: `Settings: the domain says when it runs out, ${days} days off`, screen: 'settings', mock: { settings: domainEnds(days) }, run: async (page) => {
      await settingsPage(page, 'Access');
      const line = page.locator('#setting-HOMELAB_DOMAIN .test');
      if (!words.test(await line.innerText()) || !(await line.getAttribute('class')).includes(tone)) throw new Error(`${await line.getAttribute('class')}: ${await line.innerText()}`);
      if ((await page.locator('.setting .test:visible').count()) !== 1) throw new Error('another setting says a date');
      await page.fill('#setting-HOMELAB_DOMAIN input', 'example.org');
      if (await line.isVisible()) throw new Error("the saved domain's date under another one");
    } })),
  { name: 'Settings: a domain whose registry has said nothing has no line', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Access');
    if (await page.locator('#setting-HOMELAB_DOMAIN .test').isVisible()) throw new Error(await page.innerText('#setting-HOMELAB_DOMAIN .test'));
  } },
  // A saved password is dots, not a sentence in the field ("set · leave empty to keep"); one not there says so.
  { name: 'Settings: a saved password is dots, one not saved says Not set, and saving leaves it alone', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Access');
    const [saved, none] = await page.$$eval('#setting-CLOUDFLARE_API_TOKEN input, #setting-TUNNEL_TOKEN input', (i) => i.map((x) => [x.placeholder, x.value, x.type]));
    if (!/^•+$/.test(saved[0]) || saved[1] || saved[2] !== 'password') throw new Error('the saved token: ' + saved);
    if (none[0] !== 'Not set' || none[1]) throw new Error('the missing token: ' + none);
    await page.fill('#setting-HOMELAB_DOMAIN input', 'home.example.org');
    await page.click('#saveSettings');
    await page.waitForFunction(() => window.__MOCK.saved, null, { timeout: 5000 });
    if (Object.keys(await page.evaluate(() => window.__MOCK.saved)).join() !== 'HOMELAB_DOMAIN') throw new Error('it saved more than the domain');
  } },
  { name: 'Settings: the everyday ones first, Test saves what was typed', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 }); 
    await page.waitForSelector('#setting-MEDIA_ROOT', { state: 'visible', timeout: 5000 });
    await page.click('#settingsNav .pagebtn[data-page="This Mac"]', { timeout: 5000 }); 
    await page.waitForSelector('#setting-KEEP_AWAKE', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#setting-PUID')) throw new Error('PUID shows among the everyday settings');
    // The time zone is General's now (the owner, Dec 19), not This Mac's.
    if (await page.isVisible('#setting-TZ')) throw new Error('the time zone is still on This Mac');
    await page.click('#settingsAll');
    await page.waitForSelector('#setting-PUID', { state: 'visible' });
    await page.click('#settingsAll');
    // An app's page, from Apps.
    await settingsPage(page, 'AdGuard Home');
    if (await page.isVisible('#setting-KEEP_AWAKE')) throw new Error('another page still shows');
    await page.fill('#setting-ADGUARD_PASSWORD input', 'typed-not-saved');
    await page.click('#setting-ADGUARD_PASSWORD button:has-text("Test")');
    await page.waitForSelector('#setting-ADGUARD_PASSWORD .test.ok', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.saved?.ADGUARD_PASSWORD) !== 'typed-not-saved') throw new Error('Test did not save the typed value first');
  } },
  // The owner, Jan 1: "as deep as the native notifications settings for macOS". Each kind its own choices, each kept as it
  // is changed, with no Save; what the homelab is sent, and only that.
  { name: 'Settings › Alerts: each kind has its own choices, kept as they are changed', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Alerts');
    const sent = (want) => page.waitForFunction((w) => JSON.stringify((window.__MOCK.alertSets || []).at(-1)) === w, want, { timeout: 5000 }).catch(async () => { throw new Error(`sent ${await page.evaluate(() => JSON.stringify(window.__MOCK.alertSets))}, not ${want}`); });
    const row = (id) => page.locator(`#row-alerts-${id}`);
    const end = (id) => row(id).locator('> .boxrow .boxend').innerText();
    await row('updates').waitFor({ timeout: 5000 });
    if ((await page.$$eval('#alertKinds > .setbox > .alertmore', (l) => l.length)) !== 9) throw new Error('not nine kinds');
    await row('updates').locator('> .boxrow').click();
    const updates = page.locator('#alerts-updates');
    if (await updates.locator('[aria-label^="Serious"]').count()) throw new Error('Updates has serious ones');
    await updates.locator('select[aria-label="When: Updates"]').selectOption('summary');
    await sent('{"kind":"updates","choice":{"summary":true}}');
    if (await end('updates') !== 'Daily summary') throw new Error('the row says ' + await end('updates'));
    if (await updates.locator('[aria-label="Sound: Updates"]').count()) throw new Error('a sound for what comes in the summary');
    // Its hour shows once something comes in it.
    await page.selectOption('select[aria-label="Daily summary"]', '20');
    await sent('{"summaryHour":20}');
    await updates.locator('[aria-label="Allow: Updates"]').uncheck();
    if (await end('updates') !== 'Off' || (await updates.locator('.boxrow').count()) !== 1) throw new Error('off, its choices stay');
    await row('updates').locator('> .boxrow').click();
    await row('down').locator('> .boxrow').click();
    const down = page.locator('#alerts-down');
    if (await down.locator('select').count()) throw new Error('what stops can wait for a summary');
    await down.locator('[aria-label="Serious ones at any hour: Something stops"]').uncheck();
    await sent('{"kind":"down","choice":{"waitsOff":true}}');
    await down.locator('#row-alerts-apps > .boxrow').click();
    await page.click('#alerts-apps [aria-label="Tell me if Immich stops"]');
    await page.waitForFunction(() => (window.__MOCK.settingsSet || []).some(([id, s, on]) => id.startsWith('immich') && s === 'alerts' && on === false), null, { timeout: 5000 }).catch(async () => { throw new Error('Immich: ' + await page.evaluate(() => JSON.stringify([window.__MOCK.settingsSet, window.__MOCK.calls, document.getElementById('errorText').textContent]))); });
    await down.locator('.alerttest button').click();
    await down.locator('.alerttest [role=status]:text-is("Sent")').waitFor({ timeout: 3000 });
    if ((await page.evaluate(() => window.__MOCK.alertTests)).join() !== 'down') throw new Error('the test was of another kind');
    // Duplicati's own alerts go past these choices: said where they are made, and only there.
    if (await down.locator('.helptip:has-text("Duplicati")').count()) throw new Error("Duplicati's own alerts are on another kind");
    await row('backups').locator('> .boxrow').click();
    if ((await page.locator('#alerts-backups .helptip:has-text("Duplicati also sends")').count()) !== 1) throw new Error("Backups doesn't say Duplicati sends its own");
    if (await page.isVisible('#saveSettings')) throw new Error('a Save for what is kept already');
    if (await page.evaluate(() => window.__MOCK.saved)) throw new Error('written as a setting too');
  } },
  // Every choice open at once, on the phones the owner uses: each row whole, nothing past its box.
  ...[[390, 844], [669, 867]].map(([width, height]) => ({ name: `The web page: Settings › Alerts, its choices open at ${width}`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height });
    await webSettingsPage(page, 'Alerts');
    for (const k of ['down', 'updates', 'backups']) await page.click(`#row-alerts-${k} > .boxrow`);
    await page.click('#row-alerts-apps > .boxrow');
    await page.selectOption('select[aria-label="When: Updates"]', 'summary');
    await page.selectOption('select[aria-label="Pause alerts"]', '-1');
    await page.click('#alertDevices .alertgear');
    await page.click('#row-alerts-heard-ipad > .boxrow');
    await page.waitForSelector('#alertPause .boxsub', { timeout: 5000 });
    await assertCleanLayout(page, {});
    if (process.env.SMOKE_SHOTS) await page.screenshot({ fullPage: true, path: `${process.env.SMOKE_SHOTS}/alerts-open-${width}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
    await page.evaluate(() => { const m = document.querySelector('main'); document.querySelector('#alertDevices').scrollIntoView({ block: 'end' }); return m.scrollTop; });
    if (process.env.SMOKE_SHOTS) await page.screenshot({ path: `${process.env.SMOKE_SHOTS}/alerts-end-${width}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png` });
  } })),
  { name: 'Settings › Alerts: paused and resumed, quiet hours, this computer’s screen, and a refusal put back', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Alerts');
    // The changes go one after another: the newest is waited for.
    const sent = (want) => page.waitForFunction((w) => JSON.stringify((window.__MOCK.alertSets || []).at(-1)) === w, want, { timeout: 5000 }).catch(async () => { throw new Error(`sent ${await page.evaluate(() => JSON.stringify(window.__MOCK.alertSets))}, not ${want}`); });
    await page.selectOption('select[aria-label="Pause alerts"]', '1');
    await page.waitForSelector('#alertPause .boxsub:has-text("Serious ones still come")', { timeout: 5000 });
    await page.click('#alertPause button:text-is("Resume")');
    await page.waitForSelector('select[aria-label="Pause alerts"]', { timeout: 5000 });
    await sent('{"pause":0}');
    await page.selectOption('select[aria-label="Quiet from"]', '23');
    await sent('{"quiet":"23-7"}');
    if (await page.locator('select[aria-label="Quiet until"] option[value="23"]').count()) throw new Error('until the same hour it starts');
    await page.click('[aria-label="Quiet hours"]');
    await sent('{"quiet":"off"}');
    if (await page.locator('select[aria-label="Quiet from"]').count()) throw new Error('off, its choices stay');
    await page.click('[aria-label^="Notifications on this"]');
    await sent('{"screen":false}');
    if (await page.locator('[aria-label^="Sound on this"]').count()) throw new Error('the screen off, its choices stay');
    // A device's own, from here.
    await page.click('#alertDevices .alertgear');
    await page.click('[aria-label="Show details on Kitchen iPad"]');
    await sent('{"device":"ipad","alerts":{"private":true}}');
    await page.evaluate(() => { window.__MOCK.alertFails = 'the record could not be kept'; });
    await page.click('[aria-label="Quiet hours"]');
    await page.waitForSelector('#error:not([hidden])', { timeout: 5000 });
    await page.waitForFunction(() => !document.querySelector('[aria-label="Quiet hours"]').checked, null, { timeout: 5000 });
  } },
  // Alerts sent, as the handoff asks: no "Homelab:", a dot as bad as the alert (red for down, even once it cleared), the app a
  // link to its page in place of a homelab logs line, a crash's lines left out, many updated apps folded, filters, and more by the page.
  { name: 'Settings › Alerts sent: plain titles, honest dots, apps as links, no output, long lists folded, filters', screen: 'settings', mock: { alertLog: alertLogRich }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#settingsNav .pagebtn[data-page="Alerts"]', { timeout: 5000 });
    const card = page.locator('#alertHistoryCard');
    await card.locator('li').nth(7).waitFor({ timeout: 5000 });
    const text = await card.innerText();
    if (/Homelab:/.test(text)) throw new Error('a title still says Homelab:');
    if (/homelab (logs|rollback|update)/.test(text)) throw new Error('a command to type in an alert');
    const vikunja = card.locator('li', { hasText: 'Vikunja' });
    if ((await vikunja.locator('.dot').getAttribute('class')) !== 'dot bad') throw new Error(`a down alert, cleared, marked ${await vikunja.locator('.dot').getAttribute('class')}`);
    if ((await card.locator('li', { hasText: 'answering again' }).locator('.dot').getAttribute('class')) !== 'dot ok') throw new Error('a recovery not marked green');
    if (await card.locator('pre').count() || /panic: runtime error|goroutine/.test(await card.textContent())) throw new Error('a crash\'s own lines are in the list');
    const fold = card.locator('details.alertfold');
    if ((await fold.locator('summary').innerText()).trim() !== 'Updated 5 apps') throw new Error(`the update fold: ${await fold.locator('summary').innerText()}`);
    if (await fold.locator('summary + *').isVisible()) throw new Error('every updated app listed before the fold opens');
    await card.locator('li .badge').first().waitFor({ timeout: 5000 }); // the kinds are read on their own, and can come after the alerts
    const chips = await card.locator('select[aria-label="Show"] option').allInnerTexts();
    if (chips.join('|') !== 'All alerts|Problems (3)|Something stops (3)|Updates (2)|Backups (6)') throw new Error(`filters: ${chips.join('|')}`);
    // One from before kinds were kept isn't called what it may not be.
    if (await card.locator('li', { hasText: 'A Finances reminder' }).locator('.badge').count()) throw new Error('an old reminder is given a kind');
    if (await card.locator('select[aria-label="Show"]').evaluate((e) => getComputedStyle(e).borderRadius) === '0px') throw new Error('the browser’s own list');
    await card.locator('select[aria-label="Show"]').selectOption('updates');
    const tags = await card.locator('li .badge').allInnerTexts();
    if (!tags.length || tags.some((t) => t.trim() !== 'Updates')) throw new Error(`Updates shows others: ${tags.join(',')}`);
    if (await card.locator('button.more').count()) throw new Error('Show more with every update shown');
    await card.locator('select[aria-label="Show"]').selectOption('');
    const before = await card.locator('li').count();
    await card.locator('button.more').click();
    if ((await card.locator('li').count()) <= before) throw new Error('Show more shows no more');
    await card.locator('li .applink:text-is("Vikunja")').first().click();
    await page.waitForSelector('#app.active h1:text-is("Vikunja")', { timeout: 5000 });
  } },
  // The owner, Jan 1: "The nightly update did not finish", 6 apps folded, and no word of why. Each reason is a line, with its apps and what to press.
  { name: 'Settings › Alerts sent: which apps weren’t updated, why, and what to press, whole on a phone', screen: 'settings', phone: ['companion', 'can-change'], mock: { alertLog: [{ id: 1, at: new Date(Date.now() - 36e5).toISOString(), topic: 'watchtower', priority: 4, title: "Homelab: 3 apps weren't updated",
    body: "Updated: ntfy. Each one's data was copied first; homelab rollback <app> goes back for a week.\nProwlarr, qBittorrent: the VPN isn't connected, so fix Gluetun first.\nMealie: its new version didn't start, so the old one is back. Nightly updates are off for it: turn them on from its page.\nTo try again: Home › More… › Update apps." }] }, run: async (page) => {
    await page.evaluate(() => document.querySelector('#settingsNav .pagebtn[data-page="Alerts"]').click());
    const row = page.locator('#alertHistoryCard li').first();
    await row.waitFor({ timeout: 5000 });
    for (const width of [320, 390, 1280]) {
      await page.setViewportSize({ width, height: 844 });
      await page.waitForTimeout(60);
      const text = await row.innerText();
      for (const want of ["3 apps weren't updated", "Prowlarr, qBittorrent: the VPN isn't connected, so fix Gluetun first.", 'Nightly updates are off for it: turn them on from its page.', 'To try again: Home › More… › Update apps.'])
        if (!text.includes(want)) throw new Error(`${width}px: not said: ${want}\n${text}`);
      if (/homelab (rollback|update)|did not finish/.test(text)) throw new Error(`a command's words: ${text}`);
      if (!(await row.locator('.applink:text-is("Mealie")').count())) throw new Error('Mealie is no link to its page');
      const over = await row.evaluate((r) => r.scrollWidth - r.clientWidth);
      if (over > 1) throw new Error(`${width}px: ${over}px too wide`);
    }
    await page.setViewportSize({ width: 390, height: 844 });
    await row.scrollIntoViewIfNeeded();
  } },
  // The Settings handoff, PR 3: Library showed one row and hid 23 behind Show all. Its everyday settings now sit in boxes,
  // named for people, their values as .env has them; where it watches, where beets runs, Plex and the keys stay under Show all.
  { name: 'Settings › Library shows filing, video, downloads and music up front, the rest under Show all, and changes nothing by itself', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Library"]', { timeout: 5000 });
    await page.waitForSelector('#setting-TIDY_UP', { state: 'visible', timeout: 5000 });
    const heads = await page.$$eval('#settingsForm .group:not([hidden]) .setgroup:not([hidden]) .boxhead', (h) => h.filter((x) => x.offsetParent).map((x) => x.textContent));
    if (heads.join('|') !== 'Filing|Video|Downloads|Music|Send to Kindle') throw new Error(`boxes: ${heads.join('|')}`);
    const rows = await page.$$eval('#settingsForm .setting:not([hidden])', (r) => r.filter((x) => x.offsetParent).map((x) => x.querySelector('.label').textContent));
    if (rows.length !== 18 || !rows.some((t) => t.includes('Most albums from Lidarr')) || !rows.some((t) => t.includes('Whole files when there’s no link'))) throw new Error(`rows up front: ${rows.join(', ')}`);
    if (rows.some((t) => /[A-Z]{2,}_/.test(t))) throw new Error(`a .env name as a label: ${rows.join(', ')}`);
    for (const key of ['PLEX_URL', 'PLEX_TOKEN', 'TIDY_MUSIC_ENGINE', 'TIDY_INBOX_FOLDERS', 'TDARR_API_KEY', 'COMICVINE_API_KEY']) {
      if (await page.isVisible(`#setting-${key}`)) throw new Error(`${key} up front`);
    }
    if ((await page.locator('#settingsAll').innerText()).trim() !== 'Advanced settings') throw new Error(`the fold: ${await page.locator('#settingsAll').innerText()}`);
    // The values .env has: Trash for leftovers on, lyrics in the file, HEVC, filing as things arrive. Nothing saved by opening.
    if (!(await page.locator('#setting-TIDY_SCRUB input').isChecked())) throw new Error('Clear leftovers off');
    for (const [key, want] of [['TIDY_INBOX_WHEN', 'arrive'], ['TIDY_LYRICS', 'embed'], ['TIDY_VIDEO_CODEC', 'hevc'], ['TIDY_TDARR_PACE', 'fast']]) {
      const v = await page.locator(`#setting-${key} select`).inputValue();
      if (v !== want) throw new Error(`${key} reads ${v}`);
    }
    if (!(await page.locator('#setting-WHOLE_FILES input').isChecked())) throw new Error('Whole files off');
    if (await page.evaluate(() => window.__MOCK.saved)) throw new Error('something saved by opening Library');
    await page.locator('#setting-TIDY_INBOX_WHEN select').selectOption('daily');
    await page.click('#saveSettings:text-is("Save 1 change")', { timeout: 3000 });
    await page.waitForFunction(() => window.__MOCK.saved?.TIDY_INBOX_WHEN === 'daily', null, { timeout: 5000 });
    if (Object.keys(await page.evaluate(() => window.__MOCK.saved)).join(',') !== 'TIDY_INBOX_WHEN') throw new Error('more saved than When to file');
    await page.click('#settingsAll');
    await page.waitForSelector('#setting-PLEX_URL', { state: 'visible', timeout: 3000 });
    if ((await page.locator('#setting-TIDY_MUSIC_ENGINE select').inputValue()) !== '') throw new Error('Where beets runs not left automatic');
    if (!(await page.locator('#setting-PLEX_URL').evaluate((r) => r.closest('.setgroup')?.querySelector('.boxhead')?.textContent === 'Connected apps'))) throw new Error('Plex not under Connected apps');
  } },
  { name: 'Testing the Cloudflare token saves the Domain typed above it', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Access"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'example.org');
    await page.click('#setting-CLOUDFLARE_API_TOKEN button:has-text("Test")');
    await page.waitForSelector('#setting-CLOUDFLARE_API_TOKEN .test.ok', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.saved?.HOMELAB_DOMAIN) !== 'example.org') throw new Error('Test did not save the typed Domain first');
  } },
  { name: 'Save typed settings, a switch too; a search keeps what was typed', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 });
    await page.fill('#setting-SYNC_ROOT input', '/Volumes/Media/sync');
    await page.waitForSelector('#saveSettings:text-is("Save 1 change")');
    // Searching and coming back keeps the typed value.
    await page.fill('#settingsSearch', 'zzzz-nothing');
    await page.waitForSelector('#settingsNone:not([hidden])');
    await page.fill('#settingsSearch', '');
    if (await page.inputValue('#setting-SYNC_ROOT input') !== '/Volumes/Media/sync') throw new Error('the typed value was lost');
    // The first switch on the page shown (a page's switches are in the form while it's hidden too).
    const sw = await page.$('#settingsForm input.switch >> visible=true');
    if (sw) {
      await sw.click();
      await page.waitForSelector('#saveSettings:text-is("Save 2 changes")');
    }
    await page.click('#saveSettings');
    await page.waitForSelector('#saveSettings', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.saved || {});
    if (saved.SYNC_ROOT !== '/Volumes/Media/sync') throw new Error('not saved: ' + JSON.stringify(saved));
  } },
  { name: 'Search settings', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 }); 
    await page.fill('#settingsSearch', 'cloudflare token');
    await page.waitForSelector('#setting-CLOUDFLARE_API_TOKEN:not([hidden])');
    if (await page.isVisible('#setting-BACKUP_DESTINATION')) throw new Error('BACKUP_DESTINATION should be hidden');
    await page.fill('#settingsSearch', 'nothing like this');
    await page.waitForSelector('#settingsNone:not([hidden])');
    await page.press('#settingsSearch', 'Escape');
    await page.waitForSelector('#setting-BACKUP_DESTINATION:not([hidden])');
  } },
  { name: 'Settings name each app as the app spells it', screen: 'settings', run: async (page) => {
    await page.fill('#settingsSearch', 'webui port');
    await page.waitForSelector('#setting-OPEN_WEBUI_PORT:not([hidden])', { timeout: 5000 });
    // The full name, for a screen reader (the row shows it without the app's name, which its page heads: the
    // Settings handoff, PR 3).
    const labels = await page.evaluate(() => ['OPEN_WEBUI_PORT', 'QBITTORRENT_PORT', 'ADGUARD_PORT', 'IMMICH_DB_PASSWORD'].map((k) => document.querySelector(`#setting-${k} input`)?.getAttribute('aria-label')));
    if (labels.join('|') !== 'Open WebUI port|qBittorrent port|AdGuard Home port|Immich database password') throw new Error(labels.join('|'));
    const rows = await page.evaluate(() => ['OPEN_WEBUI_PORT', 'IMMICH_DB_PASSWORD'].map((k) => document.querySelector(`#setting-${k} .label`)?.textContent));
    if (rows.join('|') !== 'Port|Database password') throw new Error('on the row: ' + rows.join('|'));
  } },
  // In a contrast theme the current screen's mark and the keyboard's focus must not look alike.
  ...[['Windows', 'Win32'], ['Mac', 'MacIntel']].map(([os, platform]) => ({ name: `${os} high contrast: the current screen and the focus look different in the sidebar`, screen: 'settings', mock: { platform }, run: async (page) => {
    await page.emulateMedia({ forcedColors: 'active' });
    const tabTo = async (sel) => { for (let i = 0; i < 40 && !(await page.evaluate((s) => document.activeElement.matches(s), sel)); i++) await page.keyboard.press('Tab'); await page.waitForTimeout(250); };
    // The screen's own button (a direct child of the sidebar): Settings' pages, in the sidebar too, have their own .active.
    // In view first: with every account listed under its group, the sidebar can run past the window, and scrolls.
    const shot = async () => { const r = await page.$eval('nav > button.active', (e) => { e.scrollIntoView({ block: 'nearest' }); const b = e.getBoundingClientRect(); return { x: b.left - 4, y: b.top - 4, width: b.width + 8, height: b.height + 8 }; }); return page.screenshot({ clip: r }); };
    // The same to the eye: each pixel within a few levels. A rounded border's anti-aliased corners shade a level apart
    // as the sidebar scrolls (13 pixels by one level on CI's dark Mac run, Nov 24); the focus's outline is far more.
    const same = (x, y) => page.evaluate(async ([a, b]) => {
      const load = (s) => new Promise((ok, no) => { const i = new Image(); i.onload = () => ok(i); i.onerror = no; i.src = 'data:image/png;base64,' + s; });
      const [i, j] = await Promise.all([load(a), load(b)]);
      if (i.width !== j.width || i.height !== j.height) return false;
      const px = (img) => { const c = document.createElement('canvas'); c.width = img.width; c.height = img.height; const g = c.getContext('2d'); g.drawImage(img, 0, 0); return g.getImageData(0, 0, c.width, c.height).data; };
      const p = px(i), q = px(j);
      for (let k = 0; k < p.length; k++) if (Math.abs(p[k] - q[k]) > 4) return false;
      return true;
    }, [x.toString('base64'), y.toString('base64')]);
    // Settings drawn first: its page list moves into the sidebar once Settings is read, and the sidebar grows with it.
    await page.waitForSelector('nav #settingsNav .pagebtn', { timeout: 5000 });
    await page.waitForTimeout(300);
    const plain = await shot();
    await tabTo('nav button[data-screen="finances"]');
    const elsewhere = await shot();
    await tabTo('nav > button.active');
    const focused = await shot();
    if (await same(focused, elsewhere)) throw new Error('Settings looks the same with the focus on it and on Finances');
    if (!(await same(plain, elsewhere))) throw new Error('Settings changes when the focus is on Finances');
    const mark = await page.$eval('nav > button.active', (e) => { const a = getComputedStyle(e, '::before'); return a.display !== 'none' && parseFloat(a.width) >= 3 && a.forcedColorAdjust === 'none'; });
    if (!mark) throw new Error('the current screen has no bar of its own');
  } })),
  // Kept as on and off in .env, it is a switch like every other, not a list of two.
  { name: 'Settings: Search through the VPN is a switch', screen: 'settings', run: async (page) => {
    await page.fill('#settingsSearch', 'through the VPN', { timeout: 5000 });
    const row = page.locator('#setting-SEARCH_THROUGH_VPN');
    const sw = row.locator('input[role=switch]');
    await sw.waitFor({ timeout: 5000 });
    if (!(await sw.isChecked()) || await row.locator('select').count()) throw new Error('not a switch that is on');
    await sw.click();
    await page.click('#saveSettings');
    await page.waitForFunction(() => window.__MOCK.saved?.SEARCH_THROUGH_VPN === 'off', null, { timeout: 3000 });
  } },
  // The .env name never on hover (the Settings handoff, PR 1: WebKit left it stuck over the bar); under the row only when
  // the search names it.
  { name: "Settings: plain names, the .env name only when searched by it, no true/false in a switch's help", screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#setting-KEEP_AWAKE .label:text-is("Keep this Mac awake")', { timeout: 5000 });
    if (await page.isVisible('#setting-KEEP_AWAKE .key code')) throw new Error('the .env name shows beside every setting');
    const titled = await page.$$eval('#settingsForm .setting [title]', (es) => es.map((e) => e.getAttribute('title')).filter((t) => /^[A-Z][A-Z0-9_]{1,}$/.test(t)));
    if (titled.length) throw new Error('an .env name on hover: ' + titled.slice(0, 3).join(', '));
    // Its help behind ⓘ (the owner, Dec 2), not under the row.
    if (await page.locator('#setting-KEEP_AWAKE .help').count()) throw new Error('the help still under the row');
    const help = await page.textContent('#setting-KEEP_AWAKE .helptip .hovercard');
    if (/\b(true|false)\b/.test(help)) throw new Error(`a switch's help spells out a value: ${help}`);
    await page.fill('#settingsSearch', 'time zone');
    await page.waitForSelector('#setting-TZ', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#setting-TZ .key code')) throw new Error('the .env name shows for a search in words');
    await page.fill('#settingsSearch', 'TZ');
    await page.waitForSelector('#setting-TZ .key code', { state: 'visible', timeout: 5000 });
  } },
  // The redesign's list (redesign-loop R8): the everyday pages first, then this machine's, then each app's under
  // Advanced; Automatic care has the updates' and self-repair's settings, Alerts what Notifications had.
  { name: 'Settings: the list as the redesign, with Automatic care and Alerts as pages', screen: 'settings', run: async (page) => {
    await page.waitForSelector('#settingsNav .pagebtn[data-page="General"]', { timeout: 5000 });
    // Setup first, a page of Settings (the owner, Nov 28).
    const order = await page.$$eval('#settingsNav > .pagebtn', (b) => b.map((x) => x.dataset.page).slice(0, 8));
    if (order.join() !== 'Setup,General,People,Devices,Connections,Automatic care,Alerts,Access') throw new Error(`the list: ${order}`);
    await page.click('#settingsNav .pagebtn[data-page="Automatic care"]');
    await page.waitForSelector('#setting-AUTO_HEAL', { timeout: 5000 });
    await page.waitForSelector('#setting-AUTO_ROLLBACK');
    await page.click('#settingsNav .pagebtn[data-page="Alerts"]');
    await page.waitForSelector('#alertWhen', { timeout: 5000 });
    if (await page.isVisible('#setting-AUTO_HEAL')) throw new Error('Automatic care shows on Alerts');
  } },
  // When the updates run is a time to pick, not a line of cron; versions kept back are with the updates, not the alerts,
  // and no two rows of a page have one name.
  { name: 'Settings: the time updates run is picked as a time, versions kept back are with them, no name twice', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Automatic care"]', { timeout: 5000 });
    await page.click('#settingsAll');
    const at = '#setting-WATCHTOWER_SCHEDULE select';
    await page.waitForSelector(at, { timeout: 5000 });
    if (await page.locator('#setting-WATCHTOWER_SCHEDULE input').count()) throw new Error('the time is still typed');
    if ((await page.$eval(at, (s) => s.selectedOptions[0].textContent)) !== '4:00 AM') throw new Error('it says ' + await page.$eval(at, (s) => s.selectedOptions[0].textContent));
    await page.selectOption(at, { label: '2:30 AM' });
    if ((await page.$eval(at, (s) => s.value)) !== '2:30') throw new Error('2:30 was not kept');
    await page.waitForSelector('[data-box="Kept at a version"] #setting-SOCKET_PROXY_VERSION', { timeout: 5000 });
    await assertCleanLayout(page);
    for (const name of ['Alerts', 'This Mac', 'Storage']) {
      await page.click(`#settingsNav .pagebtn[data-page="${name}"]`);
      if (await page.locator('#settingsAll[aria-expanded="false"], #settingsAll:text("Show")').count()) await page.click('#settingsAll');
      const rows = await page.$$eval('.setting .key .label', (l) => l.filter((e) => e.checkVisibility()).map((e) => e.textContent));
      const twice = rows.filter((r, i) => rows.indexOf(r) !== i);
      if (twice.length) throw new Error(`${name} has two rows named ${twice.join(', ')}`);
      if (await page.isVisible('#setting-SOCKET_PROXY_VERSION')) throw new Error(`a version kept back is on ${name}`);
      if ((await page.isVisible('#setting-HOMELAB_BASELINE')) !== (name === 'This Mac')) throw new Error(`which apps start with the homelab: ${name}`);
    }
  } },
  { name: 'Settings on an iPad upright: a device has its gear beside its name and no list with nothing to end', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 834, height: 1194 });
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    for (const g of await page.locator('#phonesCard .devicegear').all()) await g.click();
    await page.waitForSelector('#phonesCard .deviceset', { timeout: 3000 });
    const bad = await page.$$eval('#phonesCard .alertlist > li', (l) => l.flatMap((li) => {
      const at = (e) => e.getBoundingClientRect(), name = at(li.querySelector('.grow')), gear = at(li.querySelector('.devicegear')), remove = at(li.querySelector('.deviceset > button')), until = li.querySelector('.untilpick');
      return [gear.top >= name.bottom && 'the gear is under the name', remove.width > 120 && 'Remove is as wide as a list', until?.disabled && until.checkVisibility() && 'an until with nothing to end'].filter(Boolean);
    }));
    if (bad.length) throw new Error(bad.join('; '));
    await assertCleanLayout(page);
  } },
  // Every app's own settings from one Apps row (the Settings handoff, PR 1): no categories or apps not installed in the
  // list; its page a filter over the installed apps, the rest a click away; Search settings still finds an app's.
  { name: 'Settings: Apps, one row for every app, a filter, and All, Installed or Not installed', screen: 'settings', run: async (page) => {
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Apps"]', { timeout: 5000 });
    for (const gone of ['.navfold', '.navhead:text-is("Advanced")', '.pagebtn[data-page="Immich"]', '.pagebtn[data-page="Other apps"]']) {
      if (await page.locator(`#settingsNav ${gone}`).count()) throw new Error(`the list still has ${gone}`);
    }
    if (await page.locator('#settingsNav .navhead:text-is("This Mac")').count()) throw new Error('This Mac heads its own page');
    await page.waitForSelector('#settingsNav .navhead:text-is("Machine")');
    await page.click('#settingsNav .pagebtn[data-page="Apps"]');
    await page.waitForSelector('#appsListCard:not(.offpage) .boxrow.open', { timeout: 5000 });
    const names = async () => page.$$eval('#appsListCard .boxrow .boxname', (n) => n.map((x) => x.textContent));
    const installed = await names();
    if (!installed.includes('Immich')) throw new Error('Apps lists ' + installed.join(', '));
    if (await page.locator('#appsListCard .boxend:has-text("Not installed")').count()) throw new Error('an app not installed shows while only the installed are asked for');
    if (installed.at(-1) !== 'Other apps') throw new Error('Other apps is not last: ' + installed.join(', '));
    await page.fill('#appsListCard input[type=search]', 'imm');
    if ((await names()).join() !== 'Immich') throw new Error('the filter shows ' + (await names()).join(', '));
    await page.fill('#appsListCard input[type=search]', '');
    // The same choice as All apps has; the switch that was here is gone.
    if (await page.locator('#appsListCard input[type=checkbox], #appsListCard :text-is("Show uninstalled")').count()) throw new Error('the Show uninstalled switch is still there');
    const show = (w) => page.click(`#appsListCard .seg button:text-is("${w}")`);
    await show('Not installed');
    await page.waitForSelector('#appsListCard .boxrow:has-text("Immich")', { state: 'detached' });
    const absent = await names();
    if (await page.locator('#appsListCard .boxend:has-text("Not installed")').count()) throw new Error('each row says again what was asked for');
    if (!absent.length || absent.some((n) => installed.includes(n))) throw new Error('Not installed shows an installed app: ' + absent.join(', '));
    // A name that isn't there offers the rest, not a dead end.
    await page.fill('#appsListCard input[type=search]', 'imm');
    await page.click('#appsListCard .boxrow button:text-is("Look in all")');
    if (!(await names()).includes('Immich')) throw new Error('Look in all does not find Immich');
    await page.fill('#appsListCard input[type=search]', '');
    if ((await names()).length !== installed.length + absent.length) throw new Error('All shows ' + (await names()).length + ' apps');
    if ((await page.locator('#appsListCard .boxend:has-text("Not installed")').count()) !== absent.length) throw new Error('All does not say which are not installed');
    await show('Installed');
    await page.click('#appsListCard .boxrow:has(.boxname:text-is("Immich"))');
    await page.waitForSelector('#setting-IMMICH_PORT', { state: 'visible' });
    // The app's page: its name over its settings, the list gone.
    await page.waitForSelector('#appsListCard .appspagehead > span:last-child:text-is("Immich")');
    // The bar goes back to Apps.
    await page.click('#shellNav .back:has-text("Apps")', { timeout: 5000 });
    await page.waitForSelector('#appsListCard .boxrow.open', { timeout: 5000 });
    await page.click('#appsListCard .boxrow:has(.boxname:text-is("Immich"))');
    await page.waitForSelector('#setting-IMMICH_PORT', { state: 'visible' });
    if (await page.locator('#appsListCard .boxrow, #appsListCard input[type=search]').count()) throw new Error('the Apps list stays over an app’s page');
    await page.waitForSelector('#settingsNav .pagebtn.active[data-page="Apps"]');
    await page.fill('#settingsSearch', 'immich');
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Apps"] .n:not(:empty)');
    if (await page.isVisible('#appsListCard')) throw new Error('the Apps list shows while searching');
  } },
  // The owner, Dec 23 (an iPad): "Only two apps show up". The page left out every app whose settings are all the computer's.
  ...[[1210, 834], [390, 844]].map(([width, height]) => ({ name: `Settings › Apps on the web page lists every installed app, the computer's settings only shown, ${width} wide`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height });
    if (width > 700) await page.click('#settingsNav .pagebtn[data-page="Apps"]');
    else await phoneSettings(page, 'Apps');
    await page.waitForSelector('#appsListCard:not(.offpage) .boxrow.open', { timeout: 5000 });
    const names = await page.$$eval('#appsListCard .boxrow .boxname', (n) => n.map((x) => x.textContent));
    for (const app of ['Immich', 'Jellyfin', 'Paperless-ngx', 'Vaultwarden']) if (!names.includes(app)) throw new Error(`Apps leaves out ${app}: ${names.join(', ')}`);
    // What this device may change keeps its field.
    await page.click('#appsListCard .boxrow:has(.boxname:text-is("Paperless-ngx"))');
    await page.waitForSelector('#setting-PAPERLESS_OCR_LANGUAGE select', { state: 'visible' });
    await page.waitForSelector('#setting-PAPERLESS_PORT .fixedvalue', { state: 'visible' });
    await page.click(width > 700 ? '#shellNav .back:has-text("Apps")' : '#shellNav .back:has-text("Apps"), .appspagehead button:has-text("Apps")');
    await page.click('#appsListCard .boxrow:has(.boxname:text-is("Immich"))');
    const port = page.locator('#setting-IMMICH_PORT');
    await port.waitFor({ state: 'visible' });
    if (await port.locator('input, select, button:not(.helptip)').count()) throw new Error('the port can be typed over from the web page');
    if (!/^\d+$/.test((await port.locator('.fixedvalue').textContent()) || '')) throw new Error('the port shows no number');
    if (!/^Set on the /.test((await page.locator('.setgroup:visible .boxhead').first().textContent()) || '')) throw new Error('nothing says where it is set');
    if (await page.locator('#setting-IMMICH_DB_PASSWORD').count()) throw new Error('a password is listed on the web page');
  } })),
  // Appearance (the Settings handoff): every control at its row's end as on every other page, System for following the
  // system, US spelling and Monochrome / Accent / Color for the tray icon, no "on this computer", and the chosen choice
  // in the accent, plain to see in light and dark.
  { name: 'Settings › Appearance: controls at the end, System, Color, and the chosen choice plain to see', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Appearance');
    await page.waitForSelector('#appearanceCard #lookBox .boxrow', { timeout: 5000 });
    const text = await page.textContent('#appearanceCard');
    for (const old of ['Like the system', 'colour', 'Usual', 'on this computer']) if (text.includes(old)) throw new Error(`Appearance still says ${old}`);
    const tray = await page.$$eval('#trayLookBox .seg button', (b) => b.map((x) => x.textContent));
    if (tray.join('|') !== 'Monochrome|Accent|Color') throw new Error('the tray icon choices: ' + tray.join('|'));
    if (!(await page.locator('#lookBox .seg button.on:text-is("System")').count())) throw new Error('Theme does not say System');
    // Each control ends at its row's end, as the other pages' do.
    const gaps = await page.$$eval('#lookBox .boxrow', (rows) => rows.map((r) => Math.round(r.getBoundingClientRect().right - r.querySelector(':is(.seg, .swatches)').getBoundingClientRect().right)));
    if (Math.max(...gaps) - Math.min(...gaps) > 2) throw new Error('the controls do not line up at the right: ' + gaps.join(', '));
    const on = await page.$eval('#lookBox .seg button.on', (b) => getComputedStyle(b).backgroundColor);
    const accent = await page.evaluate(() => { const t = document.createElement('span'); t.style.color = 'var(--accent)'; document.body.appendChild(t); const c = getComputedStyle(t).color; t.remove(); return c; });
    if (on !== accent) throw new Error(`the chosen choice is ${on}, not the accent ${accent}`);
    await page.click('#trayLookBox .seg button:text-is("Color")');
    await page.waitForSelector('#trayLookBox .boxrow:has-text("Icon color") .swatches', { timeout: 5000 });
  } },
  // Devices (the Settings handoff): each device's kind as its own icon, not one letter for all.
  { name: 'Settings › Devices: an icon for each kind of device', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Devices');
    await page.waitForSelector('#phonesCard .alertlist li .deviceicon', { timeout: 5000 });
    const kinds = await page.$$eval('#phonesCard .alertlist li', (l) => l.map((x) => `${x.querySelector('strong')?.textContent}:${[...(x.querySelector('.deviceicon')?.classList || [])].find((c) => c.startsWith('kind-'))}`));
    if (kinds.join('|') !== 'Anna’s iPhone:kind-phone|Kitchen iPad:kind-tablet') throw new Error('the icons: ' + kinds.join('|'));
    if (await page.locator('#phonesCard .genletter, #phonesCard .alertlist li > .dot').count()) throw new Error('a letter or a dot in place of the icon');
  } },
  // The disks are Storage's (the Settings handoff), over its settings, and no longer on This Mac.
  { name: 'Settings › Storage shows the disks; This Mac no longer does', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#storageDisks:not(.offpage) #diskSpace .disk', { timeout: 5000 });
    const [disks, form] = await page.$$eval('#storageDisks, #settingsForm .group:not([hidden])', (els) => els.map((e) => e.getBoundingClientRect().top));
    if (!(disks < form)) throw new Error('the disks are not over the settings');
    await settingsPage(page, 'This Mac');
    await page.waitForSelector('#thisMacCard:not(.offpage) #hostInfo', { timeout: 5000 });
    if (await page.locator('#diskSpace').filter({ visible: true }).count()) throw new Error('the disks still show on This Mac');
  } },
  { name: 'Copy a secret', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Access"]', { timeout: 5000 }); 
    await page.click('#setting-CLOUDFLARE_API_TOKEN button:has-text("Copy")');
    await page.waitForSelector('#setting-CLOUDFLARE_API_TOKEN .test:text-is("Copied")', { timeout: 5000 });
    // For 2 seconds (DEV-07), not a sentence that stays.
    await page.waitForSelector('#setting-CLOUDFLARE_API_TOKEN .test:has-text("Copied")', { state: 'detached', timeout: 2600 });
  } },
  // "This Mac" in a sentence keeps its capital: "Remove homelab from this Mac", not "this mac"; "this PC" on Windows.
  ...[['MacIntel', 'this Mac'], ['Win32', 'this PC']].map(([platform, words]) => ({ name: `Settings says ${words} in a sentence`, screen: 'settings', mock: { platform }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#uninstallCard .boxname:text-is("Remove homelab")', { timeout: 5000 });
    await page.click('#uninstallOpen');
    await page.waitForSelector(`#uninstallTitle:text-is("Remove homelab from ${words}")`, { timeout: 5000 });
    await page.waitForSelector(`label:has-text("Delete the backups on ${words}")`);
  } })),
  { name: 'Settings kept: what was typed stays after another screen', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Access"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'home.example.org');
    await page.waitForSelector('#saveSettings:not([hidden])', { timeout: 2000 });
    await page.click('nav button[data-screen="status"]');
    await page.click('nav button[data-screen="settings"]');
    await page.waitForTimeout(300);
    if (await page.inputValue('#setting-HOMELAB_DOMAIN input') !== 'home.example.org') throw new Error('what was typed is gone');
    if (await page.isHidden('#saveSettings')) throw new Error('Save went away');
  } },
  // The Settings handoff, PR 3: one column for every field, a slot after it for its buttons, on every page with a form.
  ...['Storage', 'Access', 'Alerts', 'Duplicati'].map((name) => ({ name: `Settings › ${name}: every field starts and ends in one column, its buttons after it`, screen: 'settings', run: async (page) => {
    await settingsPage(page, name);
    await page.waitForSelector('#settingsForm .setting:not([hidden]) .rowbtns', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const rows = [...document.querySelectorAll('#settingsForm .setting:not([hidden])')].filter((r) => r.checkVisibility());
      if (document.querySelector('#settingsForm .inputrow')) return 'a field and its buttons still share one box (.inputrow)';
      const fields = rows.map((r) => [r.querySelector('.label').textContent, r.querySelector(':scope > input:not(.switch), :scope > select, :scope > .unitfield')]).filter(([, f]) => f);
      const lefts = new Set(fields.map(([, f]) => Math.round(f.getBoundingClientRect().left)));
      if (lefts.size !== 1) return 'fields start at ' + fields.map(([l, f]) => `${l} ${Math.round(f.getBoundingClientRect().left)}`).join(', ');
      const wide = fields.filter(([, f]) => !f.matches('.unitfield'));
      const rights = new Set(wide.map(([, f]) => Math.round(f.getBoundingClientRect().right)));
      if (rights.size !== 1) return 'fields end at ' + wide.map(([l, f]) => `${l} ${Math.round(f.getBoundingClientRect().right)}`).join(', ');
      const right = [...rights][0];
      const early = rows.flatMap((r) => [...r.querySelectorAll('.rowbtns > button')]).find((b) => b.getBoundingClientRect().left < right);
      if (early) return `${early.textContent} overlaps its field`;
      const out = rows.find((r) => [...r.querySelectorAll('input, select, button')].some((e) => e.getBoundingClientRect().right > r.getBoundingClientRect().right - 8));
      return out ? out.querySelector('.label').textContent + ' sticks out of its row' : '';
    });
    if (bad) throw new Error(bad);
  } })),
  // An iPad's picture, Dec 23: Quiet hours' times ended past their box.
  ...[[390, 844], [768, 1024], [1180, 820]].map(([width, height]) => ({ name: `The web page: Settings › Alerts, Quiet hours inside its box at ${width}`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width, height });
    await webSettingsPage(page, 'Alerts');
    await page.waitForSelector('#alertWhen select', { timeout: 5000 });
    const past = await page.$eval('#alertWhen .setbox', (r) => { const b = r.getBoundingClientRect(); return [...r.querySelectorAll('select, input')].filter((e) => { const x = e.getBoundingClientRect(); return x.right > b.right - 8 || x.left < b.left + 8; }).length; });
    if (past) throw new Error(`${past} of its controls end past the box`);
  } })),
  { name: "An app's own settings page names its settings without the app's name; the search still finds them by it", screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Duplicati');
    await page.waitForSelector('#setting-DUPLICATI_PORT .label', { timeout: 5000 });
    const labels = await page.$$eval('#settingsForm .group[data-page="Duplicati"] .setting:not([hidden]) .label', (ls) => ls.map((l) => l.textContent));
    if (labels.some((l) => /^Duplicati\b/.test(l))) throw new Error('still named with the app: ' + labels.join(', '));
    for (const want of ['Port', 'Secrets backup passphrase', 'App data backup passphrase']) if (!labels.includes(want)) throw new Error(`no ${want}: ${labels.join(', ')}`);
    if ((await page.getAttribute('#setting-DUPLICATI_PORT input', 'aria-label')) !== 'Duplicati port') throw new Error('a screen reader lost whose port it is');
    await page.fill('#settingsSearch', 'duplicati port');
    await page.waitForSelector('#setting-DUPLICATI_PORT:not([hidden])', { timeout: 3000 });
    // A secret is never shown back, a placeholder in .env.example included (the handoff: never pre-filled as plain text).
    await page.fill('#settingsSearch', 'passphrase');
    await page.waitForSelector('#setting-DUPLICATI_SECRETS_PASSPHRASE:not([hidden])', { timeout: 3000 });
    const shown = await page.$$eval('#settingsForm .setting:not([hidden]) input', (is) => is.filter((i) => i.value && /PASSPHRASE|PASSWORD|TOKEN/.test(i.closest('.setting').id)).map((i) => i.closest('.setting').id));
    if (shown.length) throw new Error('a secret shown in its field: ' + shown.join(', '));
    if (await page.locator('#settingsForm input[type="text"]:visible').evaluateAll((is) => is.some((i) => i.value === '__REPLACE_ME__'))) throw new Error('a placeholder secret shown as text');
  } },
  { name: 'Saving one setting sends it alone, says Saved, and offers to restart the app running with the old one', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Duplicati');
    await page.fill('#setting-DUPLICATI_PORT input', '8201');
    if (await page.isVisible('#settingsSaved')) throw new Error('Saved shows before anything was saved');
    await page.click('#saveSettings');
    await page.waitForSelector('#settingsSaved:not([hidden])', { state: 'attached', timeout: 3000 });
    const saved = await page.evaluate(() => window.__MOCK.saved);
    if (JSON.stringify(saved) !== '{"DUPLICATI_PORT":"8201"}') throw new Error('saved more than the one change, untouched secrets included: ' + JSON.stringify(saved));
    if (await page.isVisible('#saveSettings')) throw new Error('Save still shows after saving');
    if ((await page.textContent('#settingsRestart')) !== 'Restart Duplicati') throw new Error('no Restart Duplicati: ' + await page.textContent('#settingsRestart'));
    // Saved and Restart end where the page's column ends.
    const [bar, col] = await page.evaluate(() => [document.getElementById('settingsRestart').getBoundingClientRect().right, [...document.querySelectorAll('#settingsForm .setbox')].find((b) => b.offsetParent).getBoundingClientRect().right]);
    if (Math.abs(bar - col) > 2) throw new Error(`Restart ends at ${bar}, the page at ${col}`);
    await page.click('#settingsRestart');
    await page.waitForFunction(() => (window.__MOCK.acted || []).some(([id, a]) => id === 'duplicati' && a === 'restart'), null, { timeout: 5000 });
    if (await page.isVisible('#settingsSaved') || await page.isVisible('#settingsRestart')) throw new Error('Saved and Restart stayed after restarting');
    // A change somewhere else says nothing of a restart.
    await settingsPage(page, 'Storage');
    await page.fill('#setting-SYNC_ROOT input', '/Volumes/Media/sync');
    await page.click('#saveSettings');
    await page.waitForSelector('#settingsSaved:not([hidden])', { state: 'attached', timeout: 3000 });
    if (await page.isVisible('#settingsRestart')) throw new Error('Restart offered for a folder no one app owns');
    await page.fill('#setting-SYNC_ROOT input', '/Volumes/Media/sync2');
    if (await page.isVisible('#settingsSaved')) throw new Error('Saved stayed once something else changed');
  } },
  // The Settings handoff, PR 3: Access heads its domain box Addresses, not Domain over a row named Domain; and an
  // optional step's setting (the tunnel's token, the heartbeat) is no warning, so it says no To do.
  // Backups are optional (DEV-12) but keep the household's data: their setting still says To do, until marked Not needed.
  { name: 'Settings › Storage: Backups go to says To do though optional, none once marked Not needed', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Storage');
    const word = page.locator('#setting-BACKUP_DESTINATION .rowword');
    await word.waitFor({ timeout: 5000 });
    if ((await word.innerText()) !== 'To do') throw new Error(`Backups go to: ${await word.innerText()}`);
    await page.click('#settingsNav .pagebtn[data-page="Setup"]', { timeout: 5000 });
    await page.click('#toggleLater', { timeout: 5000 });
    await page.locator('#checklist li.todo', { has: page.locator('.title:text-is("Backups leave this machine")') }).locator('a.notneeded').click({ timeout: 3000 });
    await page.waitForFunction(() => window.__MOCK.skippedSteps?.backups === true, null, { timeout: 3000 });
    await settingsPage(page, 'Storage');
    await page.waitForFunction(() => !document.querySelector('#setting-BACKUP_DESTINATION .rowword'), null, { timeout: 5000 });
  } },
  { name: 'Settings › Access: no Domain over Domain, Add subdomain automatically, no To do for the optional tunnel', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Access');
    await page.waitForSelector('#setting-HOMELAB_DOMAIN:not([hidden])', { timeout: 5000 });
    const heads = await page.$$eval('#settingsForm .setgroup:not([hidden]) .boxhead', (hs) => hs.map((h) => h.textContent));
    if (heads.includes('Domain')) throw new Error('a box headed Domain over a row named Domain: ' + heads.join(', '));
    if (!heads.includes('Addresses')) throw new Error('no Addresses box: ' + heads.join(', '));
    if ((await page.textContent('#setting-AUTO_DOMAIN .label')) !== 'Add subdomain automatically') throw new Error('the switch says ' + await page.textContent('#setting-AUTO_DOMAIN .label'));
    if (await page.locator('#setting-TUNNEL_TOKEN .rowword').count()) throw new Error('the optional tunnel token says To do');
    await settingsPage(page, 'Alerts');
    await page.waitForSelector('#setting-HEARTBEAT_URL:not([hidden])', { timeout: 5000 });
    if (await page.locator('#setting-HEARTBEAT_URL .rowword').count()) throw new Error('the optional heartbeat says To do');
  } },
  { name: "Settings: a setting a needed Setup step waits on still says To do", screen: 'settings', mock: { setup: [{ id: 'backupdest', title: 'Where backups go', why: 'x', state: 'todo', stage: 1, settings: ['BACKUP_DESTINATION'] }] }, run: async (page) => {
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#setting-BACKUP_DESTINATION .rowword:text-is("To do")', { timeout: 5000 });
  } },
  { name: 'Settings: a field keeps its room at big text in a big window', screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 });
    await page.waitForSelector('#settingsForm .setting .rowbtns', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const m = document.querySelector('main');
      if (m.scrollWidth > m.clientWidth + 1) return `the screen scrolls sideways (${m.scrollWidth}px in ${m.clientWidth}px)`;
      const row = [...document.querySelectorAll('#settingsForm .setting')].find((s) => [...s.querySelectorAll('input, .rowbtns > *')].some((e) => e.getBoundingClientRect().right > s.getBoundingClientRect().right + 1));
      const narrow = [...document.querySelectorAll('#settingsForm .setting:has(.rowbtns) input')].find((i) => i.checkVisibility() && i.getBoundingClientRect().width < 120);
      return row ? `${row.querySelector('.key')?.textContent.trim()} sticks out of its card` : narrow ? 'a field is too narrow to read' : '';
    });
    if (bad) throw new Error(bad);
  } },
  { name: 'Settings: one Page drop-down in place of the list when the screen is narrow', screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    // On the computer the list is Settings' menu in the sidebar; the drop-down is over the page, for a small window's rail.
    await page.waitForSelector('nav #settingsNav .pagebtn', { timeout: 5000 });
    if (await page.isVisible('#settingsPick select')) throw new Error('the drop-down shows in a window with room for the list');
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '2'));
    await page.waitForSelector('#settingsPick select', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#settingsNav .pagebtn')) throw new Error('the list still shows beside the drop-down');
    await page.selectOption('#settingsPick select', 'Appearance');
    await page.waitForSelector('#settingsNav .pagebtn.active[data-page="Appearance"]', { state: 'attached', timeout: 5000 });
    if (await page.$eval('#settingsPick select', (e) => e.value) !== 'Appearance') throw new Error('the drop-down does not say the page shown');
  } },
  { name: 'Picking Motion None in Settings › Appearance stops everything at once and keeps it', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Appearance"]', { timeout: 5000 });
    await page.click('[role=radiogroup][aria-label="Motion"] button:has-text("None")');
    await page.waitForFunction(() => document.documentElement.classList.contains('motion-none'), null, { timeout: 2000 });
    await page.waitForFunction(() => window.__MOCK.look?.motion === 'none', null, { timeout: 2000 });
    await page.click('[role=radiogroup][aria-label="Transparency"] button:has-text("Off")');
    await page.waitForFunction(() => document.documentElement.classList.contains('no-blur') && window.__MOCK.look?.transparency === 'off', null, { timeout: 2000 });
  } },
  { name: 'Transparency Off: no blur on any screen, the save bar, the phone bar, and the error included', screen: 'settings', mock: { look: { transparency: 'off' } }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Access"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'home.example.org');
    await page.waitForSelector('#saveSettings:not([hidden])', { timeout: 2000 });
    await page.evaluate(() => { const e = document.getElementById('error'); e.textContent = 'Something went wrong'; e.hidden = false; });
    for (const phone of [false, true]) {
      if (phone) await page.evaluate(() => document.documentElement.classList.add('companion'));
      for (const screen of ['settings', 'status', 'backups']) {
        if (screen !== 'settings') await pickScreen(page, screen);
        const blurred = await page.evaluate(() => [...document.querySelectorAll('*')].filter((e) => {
          const cs = getComputedStyle(e);
          return (cs.backdropFilter && cs.backdropFilter !== 'none') || (cs.webkitBackdropFilter && cs.webkitBackdropFilter !== 'none');
        }).map((e) => e.id || e.className || e.tagName));
        if (blurred.length) throw new Error(`${phone ? 'phone, ' : ''}${screen}: blur behind ${blurred.join(', ')}`);
      }
    }
  } },
  { name: 'Transparency System keeps the save bar\'s blur, where there is a bar', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Access"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'home.example.org');
    await page.waitForSelector('#saveSettings:not([hidden])', { timeout: 2000 });
    // Beside the title Save floats on its own, with no bar to blur; a narrow window has the bar, for the search over the page.
    const bar = () => page.evaluate(() => { const b = document.querySelector('.savebar'); return { high: b.offsetHeight, blur: getComputedStyle(b).backdropFilter }; });
    const wide = await bar();
    if (wide.high) throw new Error(`a bar ${wide.high}px high beside the title`);
    await page.setViewportSize({ width: 700, height: 800 });
    await page.waitForSelector('.savebar #settingsSearch', { timeout: 2000 });
    const { high, blur } = await bar();
    if (!high || !blur || blur === 'none') throw new Error(`no blur with Transparency System: ${blur}, ${high}px high`);
  } },
  // The owner (Dec 20: "a legend and stacked chart with the different media types"): each disk's used part split by
  // what takes it, its legend under it; the folders line only for a disk not measured yet.
  { name: 'Settings › Storage splits each disk by what takes it, with a legend', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Storage');
    const hobbies = page.locator('#storageDisks .disk', { hasText: 'Hobbies' });
    await hobbies.locator('.storagebar.parts').waitFor({ timeout: 5000 });
    const legend = await hobbies.locator('.dlegend li .dname').allTextContents();
    if (legend.join('|') !== 'Movies|TV|Music|Books|Photos|Downloads|Trash|Other') throw new Error('Hobbies legend: ' + legend.join('|'));
    // Tight, as the iPad's Storage (the owner, Dec 20): what's used of what, what's free in its part, names only in the
    // legend, each size on hover.
    if ((await hobbies.locator('.dhead span').textContent()) !== '2.0 TB of 3.6 TB used') throw new Error('Hobbies says ' + (await hobbies.locator('.dhead span').textContent()));
    if ((await hobbies.locator('.storagebar .free').textContent()) !== '1.6 TB') throw new Error("what's free, in the bar: " + (await hobbies.locator('.storagebar .free').textContent()));
    if ((await hobbies.locator('.dlegend li').first().getAttribute('title')) !== '820 GB') throw new Error("Movies' size isn't on hover");
    if (await hobbies.locator('.dlegend .muted').count()) throw new Error('sizes still written in the legend');
    const [bar, segs] = await hobbies.evaluate((d) => [d.querySelector('.storagebar').getBoundingClientRect().width, [...d.querySelectorAll('.storagebar > span:not(.free)')].map((s) => s.getBoundingClientRect().width)]);
    if (segs.length !== legend.length) throw new Error(`${segs.length} pieces of bar for ${legend.length} in the legend`);
    if (Math.abs(segs[0] / bar - 820 / 3600) > 0.01) throw new Error(`Movies takes ${Math.round((segs[0] / bar) * 100)}% of the bar, not 23%`);
    const internal = page.locator('#storageDisks .disk', { hasText: 'Internal disk' });
    const inner = await internal.locator('.dlegend li .dname').allTextContents();
    if (inner.join('|') !== 'Backups|Apps|macOS and other') throw new Error('Internal disk legend: ' + inner.join('|'));
    // The folders line made way for the legend (on hover now).
    if (await page.locator('#storageDisks .disk > .small').count()) throw new Error('the folders line still under a measured disk');
  } },
  { name: 'Settings › Storage, a disk not measured yet keeps one fill and its folders', screen: 'settings', mock: { host: { ...host, disks: host.disks.map(({ parts, ...d }) => d) } }, run: async (page) => {
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#storageDisks .disk .small', { timeout: 5000 });
    if (await page.locator('#storageDisks .dlegend, #storageDisks .storagebar.parts').count()) throw new Error('a legend for a disk not measured');
    if ((await page.locator('#storageDisks .storagebar > span').count()) !== 2) throw new Error('not one fill per disk');
  } },
  { name: 'Settings › Storage, a disk getting full is drawn as the others, its yellow in its words', screen: 'settings', mock: { host: { ...host, disks: host.disks.map((d) => (d.name ? { ...d, filling: true, free: 0.3e12, space: '300 GB free of 3.6 TB (8%)' } : d)) } }, run: async (page) => {
    await settingsPage(page, 'Storage');
    const hobbies = page.locator('#storageDisks .disk.warn', { hasText: 'Hobbies' });
    await hobbies.locator('.dlegend li:has-text("Movies")').waitFor({ timeout: 5000 });
    // The owner (Dec 22: "why is the UI not uniform for the storage bar?"): one thin yellow bar under a tall one in colours.
    if ((await hobbies.locator('.dhead > span').textContent()) !== 'Getting full · 3.3 TB of 3.6 TB used · 300 GB free') throw new Error('Hobbies says ' + (await hobbies.locator('.dhead > span').textContent()));
    if ((await hobbies.locator('.dhead .warn').allTextContents()).join() !== 'Getting full') throw new Error('more than the word in yellow');
    const looks = await page.$$eval('#storageDisks .disk', (ds) => ds.map((d) => ({ tall: d.querySelector('.storagebar').getBoundingClientRect().height, hues: new Set([...d.querySelectorAll('.storagebar > span:not(.free)')].map((s) => getComputedStyle(s).backgroundColor)).size, kinds: d.querySelectorAll('.dlegend li').length })));
    if (looks.length !== 2 || looks[0].tall !== looks[1].tall || looks[0].tall < 18) throw new Error('bars of two heights: ' + JSON.stringify(looks));
    const near = await hobbies.locator('.dlegend li').first().evaluate((li) => li.querySelector('.dname').getBoundingClientRect().left - li.querySelector('.dot').getBoundingClientRect().right);
    if (near > 8) throw new Error(`a colour ${near}px from its name, as far as from the one before`);
    if (looks.some((l) => l.hues !== l.kinds)) throw new Error('a bar in fewer colours than its legend: ' + JSON.stringify(looks));
  } },
  // Measure now (the owner, Dec 20): the bar redrawn from a measure made now; on the web page too (the owner, Dec 24:
  // "full feature parity"), from a device that may make changes.
  ...[[], ['companion', 'can-change']].map((phone) => ({ name: `Settings › Storage${phone.length ? ' on the web page' : ''}, Measure now redraws the bar`, screen: 'settings', ...(phone.length ? { phone } : {}), run: async (page) => {
    await (phone.length ? webSettingsPage : settingsPage)(page, 'Storage');
    await page.evaluate(() => { const M = window.__MOCK; M.measured = M.host.disks.map((d) => (d.name ? { ...d, parts: [...d.parts, { kind: 'backups', name: 'Backups', bytes: 60e9 }] } : d)); });
    await page.click('#measureNow', { timeout: 5000 });
    await page.waitForSelector('#storageDisks .disk:has-text("Hobbies") .dlegend li:has-text("Backups")', { timeout: 5000 });
    await page.waitForSelector('#measureNow:not([disabled]):text-is("Measure now")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.measuredCount)) !== 1) throw new Error('not measured once');
  } })),
  // The owner's drive held 79 GB, then 32 GB, of trash nothing on the page said could go.
  { name: 'Settings › Storage empties Library’s trash on a drive, after asking', screen: 'settings', run: async (page) => {
    await settingsPage(page, 'Storage');
    const disk = page.locator('#storageDisks .disk', { hasText: 'Hobbies' }), row = disk.locator('.heldlist li:has-text("Library’s trash")');
    await row.waitFor({ timeout: 5000 });
    if (!(await row.textContent()).includes('32 GB · empties itself within a week')) throw new Error(await row.textContent());
    const own = disk.locator('.heldlist li', { hasText: '52 GB' });
    if (!/empty it in /.test(await own.textContent()) || await own.locator('button').count()) throw new Error('the drive’s own Trash: ' + (await own.textContent()));
    const gone = () => page.evaluate(() => window.__MOCK.trashEmptied || []);
    await row.locator('button').click();
    await page.locator('#trashSheet h2:text-is("Empty Library’s trash on Hobbies?")').waitFor({ timeout: 3000 });
    if (!(await page.textContent('#trashSheet')).includes('Undo can’t bring it back')) throw new Error(await page.textContent('#trashSheet'));
    if (await page.evaluate(() => document.activeElement?.id === 'trashGo')) throw new Error('Return alone would empty it');
    await assertCleanLayout(page);
    await page.click('#trashSheet button:text-is("Cancel")');
    await page.locator('#trashSheet').waitFor({ state: 'hidden', timeout: 3000 });
    if ((await gone()).length) throw new Error('Cancel emptied it');
    await page.evaluate(() => { window.__MOCK.trashFails = 'Library is working on its files: try again when it’s done'; });
    await row.locator('button').click();
    await page.click('#trashGo');
    await page.locator('#trashSheet [role=alert]:has-text("try again when it’s done")').waitFor({ timeout: 3000 });
    await page.evaluate(() => { window.__MOCK.trashFails = ''; });
    await page.click('#trashGo');
    await page.locator('#trashSheet').waitFor({ state: 'hidden', timeout: 5000 });
    await row.waitFor({ state: 'detached', timeout: 5000 });
    if ((await gone()).join() !== 'Hobbies') throw new Error(`emptied ${await gone()}`);
  } },
  { name: 'Settings › Storage on the web page: what the trash holds, emptied only at the computer', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await webSettingsPage(page, 'Storage');
    const row = page.locator('#storageDisks .heldlist li:has-text("Library’s trash")');
    await row.waitFor({ timeout: 5000 });
    if (await row.locator('button').count() || !/Only on the /.test(await row.textContent())) throw new Error(await row.textContent());
    await assertCleanLayout(page);
  } },
  { name: 'Settings › Storage on a phone that only looks: the bar, no Measure now', screen: 'settings', phone: ['companion'], run: async (page) => {
    await page.click('nav button[data-screen="settings"]', { timeout: 5000 });
    await phoneSettings(page, 'Storage');
    await page.waitForSelector('#storageDisks .dlegend', { timeout: 5000 });
    if (await page.locator('#measureNow').count()) throw new Error('Measure now on a device that only looks');
  } },
  // The owner (Dec 20, a narrow window): fields with Choose… and Test ended short of those with Choose… alone.
  { name: 'Settings › Storage in a narrow window: every field ends at the same place', screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: 760, height: 900 });
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#setting-MEDIA_ROOT .rowbtns button:text-is("Test")', { timeout: 5000 });
    const rights = await page.$$eval('#settingsForm .group:not([hidden]) .setbox > .setting:not([hidden]):not(.toggle) > input', (xs) => xs.filter((x) => x.checkVisibility()).map((x) => [x.closest('.setting').id, Math.round(x.getBoundingClientRect().right)]));
    const narrow = await page.$eval('#setting-MEDIA_ROOT', (r) => getComputedStyle(r).gridTemplateColumns.split(' ').length === 2);
    if (!narrow) throw new Error('not the narrow layout at 760px');
    const ends = new Set(rights.map(([, r]) => r));
    if (ends.size !== 1) throw new Error('fields end at ' + rights.map(([id, r]) => `${id.replace('setting-', '')} ${r}`).join(', '));
  } },
  // Pocket ID's sign-in for the apps, in Settings and no longer a terminal's (homelab sso setup): the ones not on it yet
  // connected with one button, each then said so; no box without Pocket ID, a domain, or an app that can.
  ...[[], ['companion', 'can-change']].map((phone) => ({ name: `Settings › People${phone.length ? ' on the web page' : ''}: apps sign in with one passkey, from a button`, screen: 'settings', mock: { status: { ...status, apps: [...status.apps.map((a) => (a.id === 'vikunja' ? { ...a, oneSignIn: 'off' } : a.id === 'paperless' ? { ...a, oneSignIn: 'on' } : a)), { id: 'pocket-id', name: 'Pocket ID', state: 'running' }] } }, ...(phone.length ? { phone } : {}), run: async (page) => {
    await (phone.length ? webSettingsPage : settingsPage)(page, 'People');
    const row = (name) => page.locator('#oneSignIn .boxrow', { hasText: name }).locator('.boxend');
    await page.waitForSelector('#oneSignIn', { timeout: 5000 });
    if ((await page.locator('#oneSignIn .boxrow').count()) !== 2) throw new Error('not only the apps that can');
    if ((await row('Paperless').textContent()) !== 'Passkey' || (await row('Vikunja').textContent()) !== 'Its own password') throw new Error('which are on it is wrong');
    await page.click('#oneSignInConnect:text-is("Use passkeys")', { timeout: 5000 });
    await page.waitForFunction(() => [...document.querySelectorAll('#oneSignIn .boxend')].every((x) => x.textContent === 'Passkey'), null, { timeout: 5000 });
    if (await page.locator('#oneSignInConnect').count()) throw new Error('Connect stays with nothing left');
    const ran = await page.evaluate(() => window.__MOCK.homelabFor);
    if (JSON.stringify(ran) !== '[["sso","vikunja"]]') throw new Error('ran ' + JSON.stringify(ran));
  } })),
  // Read before the page listened, the choices never showed, now and then (Jan 1): an effect runs only after the next frame.
  { name: 'Settings › Alerts: choices that arrive before the page listens show all the same', screen: 'settings', phone: ['companion', 'can-change'], mock: { alertsJustAfter: true }, run: async (page) => {
    await webSettingsPage(page, 'Alerts');
    await page.waitForSelector('#alertKinds', { timeout: 5000 });
    await page.waitForSelector('#alertHistoryCard .alertlist li .badge', { timeout: 5000 });
  } },
  // A folding phone turned (594 px) or open (669 px): Quiet hours on one line, each hour whole (the first was an arrow alone).
  { name: 'Settings › Alerts on a phone turned on its side: quiet hours on one line, each whole', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 594, height: 368 });
    await webSettingsPage(page, 'Alerts');
    await page.waitForSelector('#alertWhen select', { timeout: 5000 }); // the choices are read on their own, and can come after
    for (const [width, height] of [[594, 368], [669, 867]]) {
      await page.setViewportSize({ width, height });
      const at = await page.$$eval('#alertWhen select', (es) => es.map((e) => { const r = e.getBoundingClientRect(); return { mid: Math.round((r.top + r.bottom) / 2), w: Math.round(r.width) }; }));
      if (at.length !== 2 || at.some((r) => Math.abs(r.mid - at[0].mid) > 3) || at.some((r) => r.w < 75)) throw new Error(`${width}: ${JSON.stringify(at)}`);
      await assertCleanLayout(page, {});
    }
  } },
];
