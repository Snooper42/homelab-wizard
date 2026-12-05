// Settings' smokes: every page of Settings.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { join } from 'node:path';
import { alertLog, apps, backups, finances, health, help, host, hoursAgo, mock, people, phones, pick, pickScreen, settingsPage, since, status, thisMachinePage, update, upgrade, version, watchdog } from '../fixtures.mjs';

export const settingsSmokes = [
  // The owner, Dec 3: Settings › Phones lists a MacBook, an iPhone, a PC and a wall screen: it is Devices. Its words
  // with it; Pair a phone and Pair a wall screen stay. No Phones page is left.
  ...[undefined, ['companion', 'can-change']].map((phone) => ({ name: `Settings › Devices, not Phones${phone ? ', on the web page' : ''}`, screen: 'settings', phone, run: async (page) => {
    await page.waitForSelector('#settings.active', { timeout: 8000 });
    if (await page.isVisible('#settingsPick select')) await page.selectOption('#settingsPick select', 'Devices');
    else await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.locator('#phonesCard h2:has-text("Devices")').first().waitFor({ timeout: 5000 });
    for (const b of ['#pairPhone:text-is("Pair a phone")', '#pairWall:text-is("Pair a wall screen")']) if (!(await page.locator(b).count())) throw new Error('missing ' + b);
    if (await page.locator('#settingsNav .pagebtn[data-page="Phones"], #settingsPick option[value="Phones"]').count()) throw new Error('a Phones page is still listed');
    if (/\bPhones\b/.test(await page.textContent('#settingsNav').catch(() => '') || '')) throw new Error('the list still says Phones');
    if (/\bPhones\b/.test(await page.textContent('#phonesCard'))) throw new Error('the card still says Phones: ' + await page.textContent('#phonesCard'));
    await page.click('nav button[data-screen="status"]');
    await page.click('nav button[data-screen="settings"]');
    if (await page.isVisible('#settingsPick select')) await page.selectOption('#settingsPick select', 'General');
    else await page.click('#settingsNav .pagebtn[data-page="General"]', { timeout: 5000 });
    await page.locator('#genPhones .boxhead:text-is("Devices")').waitFor({ timeout: 5000 });
  } })),
  // Under 5%: the red as before, and no yellow banner beside it.
  // The owner, Dec 4: Settings said 53 GB free of 460 GB where macOS said 99.22 GB of 494.38 GB. Disks are counted as the
  // Finder counts them (1000 to a KB), and what macOS could purge besides is said on hover, not on the page.
  { name: 'Settings and Home count a disk as macOS does, with what macOS can purge on hover', screen: 'settings', mock: {
    host: { ...host, disks: [{ ...host.disks[0], space: '53 GB free of 494 GB (10%)', free: 53e9, total: 494.38e9, purgeable: 46e9 }, host.disks[1]] } }, run: async (page) => {
    await settingsPage(page, 'This Mac');
    const row = page.locator('#diskSpace .disk').first();
    await row.waitFor({ timeout: 5000 });
    if ((await row.getAttribute('title')) !== 'About 46 GB more macOS can free') throw new Error('the hover: ' + await row.getAttribute('title'));
    if (!(await row.textContent()).includes('53 GB free of 494 GB')) throw new Error('the row: ' + await row.textContent());
    if ((await page.locator('#diskSpace .disk').nth(1).getAttribute('title')) !== '') throw new Error('a disk macOS purges nothing on has a hover');
    if (await page.locator('#settings :text("purge"), #settings :text("more macOS can free")').count()) throw new Error('the purgeable space is said on the page, not on hover');
    await page.evaluate(() => window.__emit('navigate', 'status'));
    const fig = page.locator('#statusMac .antfig');
    await fig.waitFor({ timeout: 5000 });
    if ((await fig.getAttribute('title')) !== 'About 46 GB more macOS can free') throw new Error("Home's hover: " + await fig.getAttribute('title'));
    const used = await page.textContent('#statusMac .diskline');
    if (!used.includes('of 494 GB used')) throw new Error('This Mac counts 1024 to a KB: ' + used);
  } },
  // Each protection has its own switch, on by default, on Settings › Storage, in words, not keys.
  // Settings says little, as System Settings does (the owner, Dec 2): on every page, the sentences that sat under a
  // row or a heading are gone from what shows, and those a person may need are behind the ⓘ beside it.
  { name: 'Settings says little: every page without its old sentences, the ones kept behind ⓘ', screen: 'settings', mock: { alertLog: [] }, run: async (page) => {
    const pages = {
      General: { gone: ['Nobody added yet', 'At 4:00 AM, each app backed up first', 'Checked every 15 minutes', 'Puts the version before back by itself', 'A notification in the corner', 'Alerts arrive without a sound', 'reach the apps through Tailscale', 'Addresses like photos', 'Its disks and drives', 'Keep awake, battery saver', 'Light, dark, or as', 'keys and tokens'],
        kept: ['At 4:00 AM, each app backed up first', 'Checked every 15 minutes', 'Puts the version before back by itself', 'A notification in the corner, as well as on your phones', 'reach the apps through Tailscale', 'Addresses like photos.yourname.com'] },
      'This Mac': { gone: ['Leaves out every password and token', 'Every 15 minutes, and when you bring the window forward', 'A downloaded update goes in place', 'Stops and removes every app', 'Their volumes and data folders', 'With .env: every app', 'A backup folder in a cloud drive always stays', 'Its settings and downloads too', 'Every other container, image, and volume', 'Keep this machine from sleeping'],
        kept: ['Every 15 minutes, and when you bring the window forward', 'Stops and removes every app', 'Keep this machine from sleeping'] },
      Storage: { gone: ['The media drive. Apps that use it wait', 'Backups leave this machine', 'Once a week the homelab clears'], kept: ['Once a week the homelab clears', 'Backups leave this machine'] },
      Alerts: { gone: ['When one is sent, it', 'no sound at night', 'The night: alerts between these hours'], kept: ['The night: alerts between these hours'] },
      'Reaching the apps': { gone: ['empty: addresses on your tailnet', 'Home mode, every app'], kept: ['Home mode, every app'] },
      'Automatic care': { gone: ['Which homelab updates homelab upgrade gets'], kept: [] },
      Devices: { gone: ['Never on the internet. A device can only look', 'Lost or sold one'], kept: ['Never on the internet. A device can only look unless you allow changes.'] },
      People: { gone: ['Adding people needs', '(the Pocket ID app)'], kept: [] },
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
    await page.hover('#setting-DISK_CLEANUP .helptip');
    await page.waitForSelector('#setting-DISK_CLEANUP .helptip .hovercard:not([hidden]):has-text("Once a week")', { timeout: 3000 });
    // A Setup step still to do is a word on its row, its why on hover.
    const todo = page.locator('#setting-BACKUP_DESTINATION .rowword');
    if ((await todo.innerText()) !== 'To do') throw new Error(`Backups go to's Setup step: ${await todo.innerText()}`);
    await todo.hover();
    await page.waitForSelector('#setting-BACKUP_DESTINATION .rowword .hovercard:not([hidden]):has-text("Backups leave this machine")', { timeout: 3000 });
    // A setting with a few known values is a pop-up of them, named.
    await settingsPage(page, 'Other apps');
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
  { name: 'The web page has Settings › People and Phones, and pairs a phone', screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.waitForSelector('#peopleCard:not([hidden])', { timeout: 5000 });
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.click('#pairPhone', { timeout: 5000 });
    await page.waitForSelector('#pairing img', { timeout: 5000 });
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } },
  // The web page's Settings as the app's (the owner, Dec 3: "it's all pretty rough all around", on an iPad, an iPhone
  // and a browser): on an iPad or a browser, the list in the sidebar with its coloured squares and the search at its
  // top, the page's name in the bar, General first; on an iPhone, the pop-up of pages over General. Not on any: the
  // app's own Updates (the Mac app updates itself), Change… the homelab folder, or the jobs the Mac runs.
  ...[[820, 1180], [1180, 820], [1280, 800], [390, 844]].map(([w, h]) => ({ name: `The web page's Settings is the app's, at ${w}×${h}`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.waitForTimeout(400);
    const wide = w > 700;
    const seen = await page.evaluate(() => ({
      inSide: !!document.querySelector('#settingsSide #settingsNav') && document.querySelector('#settingsSide').checkVisibility(),
      squares: [...document.querySelectorAll('#settingsNav .sq')].filter((e) => e.checkVisibility()).length,
      searchInSide: !!document.querySelector('#settingsSide > #settingsSearch'),
      picker: !!document.querySelector('#settingsPick select')?.checkVisibility(),
      bar: [...document.querySelectorAll('.shellcrumbs .crumb.here')].find((e) => e.checkVisibility())?.textContent.trim() || '',
      picked: document.querySelector('#settingsPick select')?.value || '',
      general: !!document.querySelector('#generalCard .genboard')?.checkVisibility(),
    }));
    const want = wide ? { inSide: true, searchInSide: true, picker: false } : { inSide: false, searchInSide: false, picker: true };
    for (const [k, v] of Object.entries(want)) if (seen[k] !== v) throw new Error(`${k} is ${seen[k]}, not ${v}: ${JSON.stringify(seen)}`);
    if (wide && seen.squares < 5) throw new Error(`the list's coloured squares: ${seen.squares} shown`);
    if (!seen.general) throw new Error('Settings does not open on General: ' + JSON.stringify(seen));
    // The page's name: in the bar on an iPad or a browser, in the pop-up of pages on an iPhone (whose bar is iOS's ‹ Back).
    if (wide ? seen.bar !== 'General' : seen.picked !== 'General') throw new Error(`the page's name is not General: ${JSON.stringify(seen)}`);
    if (await page.locator('#genPeople, #genPhones, #genCare').count() !== 3) throw new Error('General lacks People, Phones or Automatic care');
    if (await page.locator('#generalCard :text-is("Appearance")').count()) throw new Error('General lists Appearance, which is the computer window’s own');
    // This Mac's page: what the Mac alone does is not on it.
    if (wide) await settingsPage(page, 'This Mac'); else await page.selectOption('#settingsPick select', 'This Mac');
    await page.waitForSelector('#thisMacCard:not(.offpage) #hostInfo', { timeout: 5000 });
    for (const sel of ['#updatesSettings', '#bgToggle', '#hostInfo :text-is("Change…")']) {
      if (await page.locator(sel).filter({ visible: true }).count()) throw new Error(`${sel} shows on the web page's This Mac`);
    }
    if (await page.locator('#thisMacCard .boxhead:text-is("Updates")').filter({ visible: true }).count()) throw new Error('an empty Updates box on the web page');
    const refused = await page.evaluate(() => window.__MOCK.refused);
    if (refused.length) throw new Error('refused as the computer\'s own: ' + [...new Set(refused)].join(', '));
  } })),
  // Taps on an iPad: its sidebar's rows, the bar's ‹ › and a page's buttons sized for a finger (pointer: coarse), as
  // the phone's already were; a browser with a mouse at the same width keeps the computer's.
  ...[[true, 'an iPad'], [false, 'a browser with a mouse']].map(([touch, who]) => ({ name: `The web page's taps on ${who}`, screen: 'settings', phone: ['companion', 'can-change'], run: async (page) => {
    if (touch) {
      const cdp = await page.context().newCDPSession(page);
      await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
      await cdp.send('Emulation.setEmitTouchEventsForMouse', { enabled: true, configuration: 'mobile' });
      await page.reload();
      await page.evaluate(() => document.documentElement.classList.add('preview', 'companion', 'can-change'));
      await page.waitForTimeout(600);
    }
    await page.setViewportSize({ width: 820, height: 1180 });
    if ((await page.evaluate(() => matchMedia('(pointer: coarse)').matches)) !== touch) throw new Error('pointer: coarse is not ' + touch);
    await page.waitForSelector('#settingsSide #settingsNav .pagebtn', { timeout: 8000 });
    const h = await page.evaluate(() => ({
      row: document.querySelector('#settingsNav .pagebtn').getBoundingClientRect().height,
      back: document.querySelector('.shellcrumbs .back').getBoundingClientRect().height,
      button: Math.min(...[...document.querySelectorAll('#generalCard button.small')].filter((b) => b.checkVisibility()).map((b) => b.getBoundingClientRect().height)),
    }));
    const big = h.row >= 40 && h.back >= 40 && h.button >= 36;
    if (touch !== big) throw new Error(`${who}: ${JSON.stringify(h)}`);
  } })),
  { name: 'The web page on a device that only looks: no People or Phones in Settings', screen: 'settings', phone: ['companion'], run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.waitForSelector('#settings.active', { timeout: 5000 });
    await page.waitForTimeout(500);
    if (await page.isVisible('#peopleCard') || await page.isVisible('#phonesCard')) throw new Error('People or Phones on a device that only looks');
  } },
  { name: 'Setup on Windows: the tray icon\'s dot', screen: 'settings', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11 24H2', machine: 'this PC' } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#trayNote:has-text("orange dot on the tray icon")', { timeout: 5000 });
  } },
  { name: 'Setup on GNOME: the tray icon needs AppIndicator', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine', desktop: 'gnome' } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#trayNote:has-text("AppIndicator extension")', { timeout: 5000 });
  } },
  { name: 'Setup on KDE: no tray note', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde' } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#trayAtLogin', { timeout: 5000 });
    if (await page.locator('#trayNote').count()) throw new Error('a tray note on KDE, where the tray works as on the others');
  } },
  { name: 'Appearance on Linux with no system accent says why', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 22.04', machine: 'this machine', desktop: 'gnome', accent: undefined } }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Appearance"]', { timeout: 5000 });
    await page.waitForSelector('#noAccent:has-text("GNOME from version 47")', { timeout: 5000 });
  } },
  // Settings opens on General (redesign-loop R8): a card for each part. Automatic care's switches save at once, Update
  // apps every night pausing through the same call as Status' Pause; a card's › opens its page.
  { name: 'Settings opens on General: its switches save at once, and a card opens its page', screen: 'settings', run: async (page) => {
    await page.waitForSelector('#generalCard #genCare', { timeout: 5000 });
    if (await page.isVisible('#thisMacCard')) throw new Error('This Mac shows under General');
    await page.waitForSelector('#settingsNav .pagebtn[data-page="General"][aria-current="page"], #settingsNav .pagebtn[data-page="General"].on, #settingsNav .pagebtn[data-page="General"].active', { timeout: 5000 });
    await page.click('#genCare input[aria-label="Restart an app that stops answering"]');
    await page.waitForFunction(() => window.__MOCK.saved?.AUTO_HEAL === 'false', null, { timeout: 5000 });
    await page.click('#genCare input[aria-label="Update apps every night"]');
    await page.waitForFunction(() => window.__MOCK.calls.SetUpdatesPaused >= 1, null, { timeout: 5000 });
    await page.click('#genPhones button:text-is("Pair a phone")');
    await page.waitForSelector('#phonesCard:not(.offpage)', { timeout: 5000 });
    if (await page.isVisible('#generalCard #genCare')) throw new Error('General stayed beside Phones');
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
    if (!(await page.locator('#settingsSide > #settingsSearch:visible').count())) throw new Error('the search is not at the top of the list');
    if (await page.locator('#settings .savebar #settingsSearch').count()) throw new Error('the search is still over the page');
    if (await page.locator('#settings h1:visible').count()) throw new Error('a title over the page');
    if (await page.locator('#settings .savebar:visible').count()) throw new Error('an empty bar over the page');
    await settingsPage(page, 'Storage');
    await page.waitForSelector('#shellNav .shellcrumbs:has-text("Storage")', { timeout: 5000 });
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
    await page.waitForSelector('#shellNav .shellcrumbs:has-text("Settings")', { timeout: 5000 });
    await page.fill('#settingsSearch', '');
    // General: boxes of rows, no cards of tiles.
    await settingsPage(page, 'General');
    if (await page.locator('#generalCard .gentile, #generalCard .card').count()) throw new Error('General still has its cards');
    const genHeads = await page.$$eval('#generalCard .boxhead', (h) => h.map((x) => x.textContent));
    if (genHeads.join('|') !== 'People|Devices|Automatic care|Alerts|Reaching the apps|This Mac') throw new Error(`General's boxes: ${genHeads.join('|')}`);
    // This Mac: Take off… opens the sheet, Close puts it away again.
    await thisMachinePage(page);
    await page.waitForSelector('#shellNav .shellcrumbs:has-text("This Mac")', { timeout: 5000 });
    if (await page.isVisible('#uninstallReview')) throw new Error('Review what goes… shows on the page');
    await page.click('#uninstallOpen');
    await page.waitForSelector('#uninstallSheet:not([hidden]) #uninstallTitle:has-text("Take the homelab off this Mac")', { timeout: 5000 });
    await page.click('#uninstallClose');
    await page.waitForSelector('#uninstallSheet', { state: 'hidden', timeout: 5000 });
    // The quirks the owner asked fixed (Dec 3): the stopped app's line lines up with the boxes; People's, Phones' and
    // Alerts sent's titles sit over their box, not in it; Show all settings at the boxes' right; a fold's name on one
    // line and Other apps lined up with the folds' names; a phone's pop-ups all alike.
    await settingsPage(page, 'Storage');
    const edges = (sel) => page.$eval(sel, (x) => { const b = x.getBoundingClientRect(); return { left: Math.round(b.left), right: Math.round(b.right) }; });
    const [line, col, all, box] = [await edges('#oneLine'), await edges('#settings .settingsmain'), await edges('#settingsAll'), await edges('#settingsForm .group:not([hidden]) .setbox')];
    if (Math.abs(line.left - col.left) > 1 || Math.abs(line.right - col.right) > 1) throw new Error(`the line ${JSON.stringify(line)}, the boxes ${JSON.stringify(col)}`);
    if (Math.abs(all.right - (box.right - 12)) > 2) throw new Error(`Show all settings ends at ${all.right}, the box at ${box.right}`);
    for (const [name, card] of [['Devices', '#phonesCard'], ['Alerts', '#alertHistoryCard'], ['People', '#peopleCard']]) {
      await settingsPage(page, name);
      const [head, body] = await page.$$eval(`${card} > :is(h2, .row:first-child), ${card} > .cardbody`, (e) => e.map((x) => x.getBoundingClientRect()).map((b) => ({ top: b.top, bottom: b.bottom })));
      if (!body || head.bottom > body.top) throw new Error(`${name}'s title is not over its box`);
    }
    await settingsPage(page, 'Devices');
    const radii = await page.$$eval('#phonesCard .alertlist li:first-child select', (e) => [...new Set(e.map((x) => getComputedStyle(x).borderRadius + ' ' + getComputedStyle(x).paddingLeft))]);
    if (radii.length !== 1) throw new Error(`a phone's pop-ups differ: ${radii.join(' | ')}`);
    const nav = await page.evaluate(() => {
      const textLeft = (el) => { const t = [...el.querySelectorAll('*'), el].flatMap((n) => [...n.childNodes]).find((n) => n.nodeType === 3 && n.textContent.trim()); const r = document.createRange(); r.selectNodeContents(t); return Math.round(r.getBoundingClientRect().left); };
      const folds = [...document.querySelectorAll('#settingsNav .navfold')];
      const other = document.querySelector('#settingsNav .pagebtn[data-page="Other apps"]');
      return { heights: [...new Set(folds.map((f) => Math.round(f.getBoundingClientRect().height)))], fold: textLeft(folds[0].firstElementChild), other: other && textLeft(other) };
    });
    if (nav.heights.length !== 1) throw new Error(`a fold's name wraps: heights ${nav.heights}`);
    if (nav.other !== null && Math.abs(nav.other - nav.fold) > 1) throw new Error(`Other apps starts at ${nav.other}, the folds' names at ${nav.fold}`);
    // A narrow window folds the list away: the search comes back over the page.
    await page.setViewportSize({ width: 640, height: 720 });
    await page.waitForSelector('#settings .savebar #settingsSearch:visible', { timeout: 5000 });
  } },
  { name: 'The diagnostics report, from Settings › This Mac', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#thisMacCard #hostInfo:has-text("Homelab folder")', { timeout: 5000 });
    await page.click('#report');
    await page.waitForSelector('#reportLog:not([hidden])', { timeout: 5000 });
  } },
  { name: 'Take the homelab off this machine: the plan, typed out, then the run', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    // One row on the page; its ticks in a sheet behind Take off… (the owner's pick, Dec 3), not on the page.
    await page.waitForSelector('#thisMacCard #uninstallOpen', { timeout: 5000 });
    if (await page.isVisible('#uninstall-data')) throw new Error('the ticks show on the page before Take off…');
    await page.click('#uninstallOpen');
    await page.waitForSelector('#uninstallSheet:not([hidden]) #uninstall', { timeout: 5000 });
    await page.check('#uninstall-folder');
    if (!(await page.isChecked('#uninstall-data')) || !(await page.isDisabled('#uninstall-data'))) throw new Error('the folder does not take the data with it');
    await page.check('#uninstall-backups');
    await page.click('#uninstallReview');
    await page.waitForSelector('#uninstallPlan:has-text("it is in Proton Drive")', { timeout: 5000 });
    if (!(await page.isDisabled('#uninstallGo'))) throw new Error('Uninstall goes ahead before the word is typed');
    await page.fill('#uninstallTyped', 'uninstall');
    await page.click('#uninstallGo');
    await page.waitForSelector('#uninstallDone', { timeout: 5000 });
    const o = await page.evaluate(() => window.__MOCK.uninstalled);
    if (!o?.folder || !o.data || !o.backups || o.app || o.everythingElse) throw new Error(`ran with ${JSON.stringify(o)}`);
    if (!(await page.textContent('#uninstallLog')).includes('removed the scheduled jobs')) throw new Error('no log');
  } },
  { name: 'Everything else in the runtime asks for delete everything', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.click('#thisMacCard #uninstallOpen', { timeout: 5000 });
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
  } },
  { name: 'A finished Go back stays on Setup until Clear', screen: 'settings', mock: { upgrade: { ...upgrade, previous: { commit: 'abc1234', version: '0.13.0', when: new Date(Date.now() - 864e5).toISOString() } }, jobApps: { 'upgrade-back': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    await thisMachinePage(page);
    await page.click('#upgradeBack', { timeout: 5000 });
    await page.click('#upgradeBack');
    // The rows fold Show details away: the log is there, not shown.
    await page.waitForSelector('#setupLog:has-text("Going back")', { state: 'attached', timeout: 8000 });
    // The owner's report (28 Oct): after a job the apps' rows stayed on
    // Setup with nothing to take them off.
    await page.waitForSelector('#setupApps li:has-text("Vikunja")', { timeout: 5000 });
    await page.click('#setupClear', { timeout: 8000 });
    const left = await page.evaluate(() => ({
      rows: document.querySelectorAll('#setupApps li').length,
      bar: !document.querySelector('#setupProgress').hidden,
      log: !document.querySelector('#setupLog').hidden || document.querySelector('#setupLog').textContent !== '',
      clear: !document.querySelector('#setupClear').hidden,
    }));
    if (left.rows || left.bar || left.log || left.clear) throw new Error(`Clear left ${JSON.stringify(left)}`);
  } },
  { name: 'Add a person needs Pocket ID', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 }); 
    await page.waitForSelector('#peopleCard button:has-text("Set up the household’s sign-in")', { timeout: 5000 });
  } },
  { name: 'Add a person', screen: 'settings', mock: { status: { ...status, apps: [...status.apps, { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] } }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 }); 
    await page.fill('#personName', 'Anna Smith', { timeout: 5000 });
    await page.fill('#personEmail', 'anna@example.com');
    await page.click('#peopleCard label.check:has-text("Vikunja") input');
    await page.click('#addPerson');
    await page.waitForSelector('#peopleCard li:has-text("Anna Smith")', { timeout: 5000 });
    const [act] = await page.evaluate(() => window.__MOCK.personActions);
    if (act.join('|') !== 'add|Anna Smith|anna@example.com|vikunja') throw new Error(`asked ${act}`);
    // Usability task 7, item 13: said on the screen, with ways to hand over the welcome page, not opened by itself.
    const note = page.locator('#personAdded');
    await note.waitFor({ timeout: 5000 });
    if (!/Anna Smith is added/.test(await note.textContent())) throw new Error(`the note: ${await note.textContent()}`);
    if (await page.evaluate(() => window.__MOCK.opened)) throw new Error('the welcome page opened by itself');
    if (!/don't email it.*fridge sheet/s.test(await note.textContent())) throw new Error('the note does not say the welcome page is theirs alone, and what to send instead');
    await note.locator('button:text-is("Show their sign-in to scan")').click();
    await page.waitForFunction(() => window.__MOCK.opened === 'anna', null, { timeout: 3000 });
    await note.locator('button:text-is("Open the fridge sheet")').click();
    await page.waitForFunction(() => window.__MOCK.openedSheet === 'anna', null, { timeout: 3000 });
    await note.locator('button:text-is("Done")').click();
    await page.waitForSelector('#personAdded', { state: 'detached', timeout: 3000 });
  } },
  // Usability task 7, item 14: at 320px with big text (1.25×, as the tester's picture), a person's row keeps their
  // name in words and its buttons wrap under it, none past the card's right edge.
  { name: 'Settings › People at 320px with big text: names in words, buttons inside the card', screen: 'settings', mock: { status: { ...status, apps: [...status.apps, { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] }, people: [{ username: 'anna', name: 'Anna Smith', email: 'anna.smith@example.com' }] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.waitForSelector('#peopleCard li:has-text("Anna Smith")', { timeout: 5000 });
    await page.setViewportSize({ width: 320, height: 640 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.25'));
    await page.waitForTimeout(200);
    const bad = await page.$eval('#peopleCard', (card) => {
      const edge = card.getBoundingClientRect().right + 1, out = [];
      for (const el of card.querySelectorAll('li strong, li button')) {
        const r = el.getBoundingClientRect();
        if (r.right > edge) out.push(`${el.textContent} past the edge`);
      }
      const name = card.querySelector('li strong');
      const line = parseFloat(getComputedStyle(name).lineHeight) || parseFloat(getComputedStyle(name).fontSize) * 1.3;
      if (name.getBoundingClientRect().height > line * 2.2) out.push(`the name on ${Math.round(name.getBoundingClientRect().height / line)} lines`);
      return out;
    });
    if (bad.length) throw new Error(bad.join('; '));
    // This machine's facts (Settings › This Mac): each value wraps between its words, never a letter a line.
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('#settingsNav .pagebtn[data-page="This Mac"]', { timeout: 5000 });
    await page.waitForSelector('.hostcard dd', { timeout: 5000 });
    await page.setViewportSize({ width: 320, height: 640 });
    await page.waitForTimeout(200);
    const thin = await page.$$eval('.hostcard dd', (dds) => dds.filter((d) => d.textContent.trim() && d.getBoundingClientRect().width < 64).map((d) => `${d.previousElementSibling?.textContent}: ${Math.round(d.getBoundingClientRect().width)}px`));
    if (thin.length) throw new Error(`values a few letters wide: ${thin.join(', ')}`);
  } },
  // Usability task 7, item 15: with an app stopped, the line atop Settings shows whole, above the heading, and its
  // Open Home is uncovered and clicks through, at full width and at 320px with big text.
  ...[[1280, 800, '1'], [320, 640, '1.25']].map(([w, h, zoom]) => ({ name: `Settings with an app stopped: the line on top shows whole, ${w}px`, screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
    await page.waitForSelector('#oneLine:not([hidden]) #oneOpen:not([hidden])', { timeout: 5000 });
    await page.waitForTimeout(200);
    const covered = await page.evaluate(() => {
      const line = document.getElementById('oneLine'), r = line.getBoundingClientRect(), btn = document.getElementById('oneOpen').getBoundingClientRect();
      const at = (x, y) => { const e = document.elementFromPoint(x, y); return e && line.contains(e); };
      const out = [];
      if (!at(btn.left + btn.width / 2, btn.top + btn.height / 2)) out.push('Open Home is covered');
      if (!at(r.left + r.width / 2, r.bottom - 3)) out.push('the line’s lower edge is covered');
      // The page under the line (its title is in the bar now: the owner's pick, Dec 3).
      const head = document.querySelector('#settings .settingscols').getBoundingClientRect();
      if (head.top < r.bottom - 1) out.push('the page sits over the line');
      return out;
    });
    if (covered.length) throw new Error(covered.join('; '));
    await page.click('#oneOpen');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
  } })),
  // Usability task 7, item 16: People in plain words: no "passkey", no bare "Pocket ID", the films and music
  // password named on its button, and All the apps a choice of its own beside Only these.
  { name: 'Settings › People in plain words, All the apps a choice of its own', screen: 'settings', mock: { status: { ...status, apps: [...status.apps, { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] }, people: [{ username: 'anna', name: 'Anna Smith' }] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    await page.waitForSelector('#peopleCard li:has-text("Anna Smith")', { timeout: 5000 });
    const text = await page.$eval('#peopleCard', (c) => c.innerText);
    if (/passkey|Infuse|Reset password|none ticked/i.test(text)) throw new Error(`words: ${text.match(/passkey|Infuse|Reset password|none ticked/i)[0]}`);
    if (/Pocket ID/.test(text.replace(/the Pocket ID app|\(Pocket ID\)/g, ''))) throw new Error('Pocket ID named without saying what it is');
    if (!(await page.locator('#peopleCard li button:text-is("New music and films password")').count())) throw new Error('the password is not named on its button');
    await page.click('#peopleCard details.addperson > summary');
    if (!(await page.isChecked('#personAllApps'))) throw new Error('All the apps is not the first choice');
    await page.click('#peopleCard label.check:has-text("Vikunja") input');
    if (!(await page.isChecked('#personOnlyApps'))) throw new Error('ticking an app did not pick Only these');
    await page.check('#personAllApps');
    if (await page.isChecked('#peopleCard label.check:has-text("Vikunja") input')) throw new Error('All the apps left an app ticked');
  } },
  // A member who keeps her Finances private (private-finances.md 3.3): her row says so and when she last saved,
  // and nothing more; Remove's title says the owner can delete them but never open them.
  { name: 'Settings › People: a member’s private Finances, the fact only', screen: 'settings', mock: { status: { ...status, apps: [...status.apps, { id: 'pocket-id', name: 'Pocket ID', state: 'running', health: 'healthy', url: 'http://localhost:1411' }] }, people: [{ username: 'anna', name: 'Anna Smith' }, { username: 'sam', name: 'Sam Smith' }], privateFinances: { anna: '2026-11-13T15:04:00-05:00' } }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="People"]', { timeout: 5000 });
    const anna = page.locator('#peopleCard li:has-text("Anna Smith")');
    await anna.locator(':text("Keeps their Finances private (last saved Nov 13)")').waitFor({ timeout: 5000 });
    if (await page.locator('#peopleCard li:has-text("Sam Smith"):has-text("private")').count()) throw new Error('Sam’s row says private');
    if (!/delete .*never open/.test(await anna.locator('button:has-text("Remove")').getAttribute('title'))) throw new Error('Remove doesn’t say their Finances can be deleted but never opened');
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
    await page.waitForSelector('#updatesSettings:has-text("Last looked 3 minutes ago")');
    await page.click('#lookNow');
    await page.waitForFunction(() => window.__MOCK.looksNow === 1);
  } },
  { name: 'No install on quit where installing asks for a password', screen: 'settings', mock: { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine' }, update: { ...update, canInstallOnQuit: false } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#updatesSettings:has-text("Look for updates")', { timeout: 5000 });
    if (await page.$('#installOnQuit')) throw new Error('install on quit offered where installing asks for a password');
  } },
  { name: 'Version says up to date once', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#versionInfo:has-text("up to date")', { timeout: 5000 });
    // Check again (on Setup) reads the machine and the update again.
    await page.evaluate(() => document.getElementById('recheck').click());
    await page.waitForTimeout(800);
    const text = await page.textContent('#versionInfo');
    if (text.split('up to date').length !== 2) throw new Error(`version line: ${text}`);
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
  { name: 'A low disk in Settings › This machine', screen: 'settings', mock: { host: { ...host, disks: [{ ...host.disks[0], space: '6.0 GB free of 994 GB (0%)', free: 6e9, low: true, hint: 'Under 49 GB: unused images (docker image prune -a), finished downloads, and Immich\'s trash are the usual places to free some' }, host.disks[1]] } }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#diskSpace .bad:has-text("6.0 GB free")', { timeout: 5000 });
    await page.waitForSelector('#diskSpace:has-text("docker image prune")', { timeout: 5000 });
    await page.waitForSelector('#diskSpace .disk.low .storagebar span[style*="99%"]');
    await page.waitForSelector('#diskSpace .disk:has(strong:text-is("Hobbies")) .storagebar');
  } },
  { name: 'Tray at login', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#hostInfo:has-text("only while the app is open")', { timeout: 5000 });
    await page.click('#trayAtLogin');
    await page.waitForSelector('#hostInfo:has-text("starts at login")', { timeout: 5000 });
  } },
  { name: 'Tray at sign-in, in Windows\' word', screen: 'settings', mock: { platform: 'Win32', host: { ...host, os: 'Windows 11' } }, run: async (page) => {
    await thisMachinePage(page);
    await page.click('#trayAtLogin:has-text("Start at sign-in")', { timeout: 5000 });
    await page.waitForSelector('#hostInfo:has-text("starts at sign-in")', { timeout: 5000 });
  } },
  { name: 'Settings: the everyday ones first, Test saves what was typed', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 }); 
    await page.waitForSelector('#setting-MEDIA_ROOT', { state: 'visible', timeout: 5000 });
    await page.click('#settingsNav .pagebtn[data-page="This Mac"]', { timeout: 5000 }); 
    await page.waitForSelector('#setting-TZ', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#setting-PUID')) throw new Error('PUID shows among the everyday settings');
    await page.click('#settingsAll');
    await page.waitForSelector('#setting-PUID', { state: 'visible' });
    await page.click('#settingsAll');
    // An app's page is in its category's fold.
    await page.click('#settingsNav .navfold:has-text("Network")', { timeout: 5000 });
    await page.click('#settingsNav .pagebtn[data-page="AdGuard Home"]', { timeout: 5000 }); 
    if (await page.isVisible('#setting-TZ')) throw new Error('another page still shows');
    await page.fill('#setting-ADGUARD_PASSWORD input', 'typed-not-saved');
    await page.click('#setting-ADGUARD_PASSWORD button:has-text("Test")');
    await page.waitForSelector('#setting-ADGUARD_PASSWORD .test.ok', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.saved?.ADGUARD_PASSWORD) !== 'typed-not-saved') throw new Error('Test did not save the typed value first');
  } },
  // Quiet hours: an everyday setting on the Alerts page (Notifications before R8), named for people, the night it ships with.
  { name: 'Settings: quiet hours among the everyday ones', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Alerts"]', { timeout: 5000 });
    const row = page.locator('#setting-QUIET_HOURS');
    await row.waitFor({ state: 'visible', timeout: 5000 });
    if ((await row.locator('.label').textContent()) !== 'Quiet hours') throw new Error(`its name: ${await row.locator('.label').textContent()}`);
    if ((await row.locator('input').inputValue()) !== '22-7') throw new Error(`its value: ${await row.locator('input').inputValue()}`);
  } },
  { name: 'Testing the Cloudflare token saves the Domain typed above it', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Reaching the apps"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'example.org');
    await page.click('#setting-CLOUDFLARE_API_TOKEN button:has-text("Test")');
    await page.waitForSelector('#setting-CLOUDFLARE_API_TOKEN .test.ok', { timeout: 5000 });
    if (await page.evaluate(() => window.__MOCK.saved?.HOMELAB_DOMAIN) !== 'example.org') throw new Error('Test did not save the typed Domain first');
  } },
  { name: 'Save typed settings, a switch too; a search keeps what was typed', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="This Mac"]', { timeout: 5000 });
    await page.fill('#setting-TZ input', 'Europe/Berlin');
    await page.waitForSelector('#saveSettings:text-is("Save 1 change")');
    // Searching and coming back keeps the typed value.
    await page.fill('#settingsSearch', 'zzzz-nothing');
    await page.waitForSelector('#settingsNone:not([hidden])');
    await page.fill('#settingsSearch', '');
    if (await page.inputValue('#setting-TZ input') !== 'Europe/Berlin') throw new Error('the typed value was lost');
    // The first switch on the page shown (a page's switches are in the form while it's hidden too).
    const sw = await page.$('#settingsForm input.switch >> visible=true');
    if (sw) {
      await sw.click();
      await page.waitForSelector('#saveSettings:text-is("Save 2 changes")');
    }
    await page.click('#saveSettings');
    await page.waitForSelector('#saveSettings', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.saved || {});
    if (saved.TZ !== 'Europe/Berlin') throw new Error('not saved: ' + JSON.stringify(saved));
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
    const labels = await page.evaluate(() => ['OPEN_WEBUI_PORT', 'QBITTORRENT_PORT', 'ADGUARD_PORT', 'IMMICH_DB_PASSWORD'].map((k) => document.querySelector(`#setting-${k} .label`)?.textContent));
    if (labels.join('|') !== 'Open WebUI port|qBittorrent port|AdGuard Home port|Immich database password') throw new Error(labels.join('|'));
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
  { name: "Settings: plain names, the .env name on hover and while searching, no true/false in a switch's help", screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector('#setting-TZ .label:text-is("Time zone")', { timeout: 5000 });
    if (await page.isVisible('#setting-TZ .key code')) throw new Error('the .env name shows beside every setting');
    if ((await page.getAttribute('#setting-TZ .key', 'title')) !== 'TZ') throw new Error('no .env name on hover');
    // Its help behind ⓘ (the owner, Dec 2), not under the row.
    if (await page.locator('#setting-KEEP_AWAKE .help').count()) throw new Error('the help still under the row');
    const help = await page.textContent('#setting-KEEP_AWAKE .helptip .hovercard');
    if (/\b(true|false)\b/.test(help)) throw new Error(`a switch's help spells out a value: ${help}`);
    await page.fill('#settingsSearch', 'TZ');
    await page.waitForSelector('#setting-TZ .key code', { state: 'visible', timeout: 5000 });
  } },
  // The redesign's list (redesign-loop R8): the everyday pages first, then this machine's, then each app's under
  // Advanced; Automatic care has the updates' and self-repair's settings, Alerts what Notifications had.
  { name: 'Settings: the list as the redesign, with Automatic care and Alerts as pages', screen: 'settings', run: async (page) => {
    await page.waitForSelector('#settingsNav .pagebtn[data-page="General"]', { timeout: 5000 });
    // Setup first, a page of Settings (the owner, Nov 28).
    const order = await page.$$eval('#settingsNav > .pagebtn', (b) => b.map((x) => x.dataset.page).slice(0, 7));
    if (order.join() !== 'Setup,General,People,Devices,Automatic care,Alerts,Reaching the apps') throw new Error(`the list: ${order}`);
    await page.click('#settingsNav .pagebtn[data-page="Automatic care"]');
    await page.waitForSelector('#setting-AUTO_HEAL', { timeout: 5000 });
    await page.waitForSelector('#setting-AUTO_ROLLBACK');
    await page.click('#settingsNav .pagebtn[data-page="Alerts"]');
    await page.waitForSelector('#setting-QUIET_HOURS', { timeout: 5000 });
    if (await page.isVisible('#setting-AUTO_HEAL')) throw new Error('Automatic care shows on Alerts');
  } },
  { name: 'Settings: a page per app, with its port', screen: 'settings', run: async (page) => {
    // Each app's own settings under Advanced (redesign-loop R8).
    await page.waitForSelector('#settingsNav .navhead:text-is("Advanced")', { timeout: 5000 });
    // Folded by category, as on Status; a search opens the folds with matches.
    if (await page.isVisible('#settingsNav .pagebtn[data-page="Immich"]')) throw new Error('the apps are not folded');
    await page.click('#settingsNav .navfold:has-text("Cloud & Files")');
    await page.click('#settingsNav .pagebtn[data-page="Immich"]');
    await page.waitForSelector('#setting-IMMICH_PORT', { state: 'visible' });
    await page.click('#settingsNav .navfold:has-text("Cloud & Files")');
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Immich"]', { state: 'detached' });
    await page.fill('#settingsSearch', 'immich');
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Immich"] .n:not(:empty)');
  } },
  { name: 'Copy a secret', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Reaching the apps"]', { timeout: 5000 }); 
    await page.click('#setting-CLOUDFLARE_API_TOKEN button:has-text("Copy")');
    await page.waitForSelector('#setting-CLOUDFLARE_API_TOKEN .test:has-text("Copied")', { timeout: 5000 });
  } },
  // All well says nothing (the owner, Dec 5): no line, and no "All well" anywhere; a problem's line goes when it's fixed.
  { name: 'Health in one line: nothing when all is well, several apps in one line, and gone once they are well', screen: 'settings', mock: { status: { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) } }, run: async (page) => {
    await page.waitForSelector('#settings.active .setgroup:visible', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.isVisible('#oneLine')) throw new Error('the line shows with every app well: ' + await page.textContent('#oneLine'));
    if (await page.locator('text=/All well/i').count()) throw new Error('"All well" is on the page');
    await page.evaluate(() => window.__emit('status:changed', { status: { ...window.__MOCK.status, apps: window.__MOCK.status.apps.map((a, i) => (i < 4 ? { ...a, health: 'unhealthy' } : a)) } }));
    await page.waitForSelector('#oneLine.trouble:has-text("4 apps need a look:"):has-text("and 2 more")', { timeout: 5000 });
    await page.evaluate(() => window.__emit('status:changed', { status: window.__MOCK.status }));
    await page.waitForSelector('#oneLine', { state: 'hidden', timeout: 5000 });
    if (await page.locator('text=/All well/i').count()) throw new Error('"All well" took the problem\'s place');
  } },
  { name: 'Health in one line: a failing check that is no app’s', screen: 'settings', mock: { status: { ...status, apps: status.apps.filter((a) => a.state === 'running' && !['unhealthy', 'restarting'].includes(a.health) && !a.notAnswering) }, watchdog: { ...watchdog, failing: [{ name: 'crowdsec bouncer', problem: 'no pull for 9 minutes', since: hoursAgo(0.3) }] } }, run: async (page) => {
    await page.waitForSelector('#oneLine.trouble:has-text("The watchdog’s check of crowdsec bouncer is failing"), #oneLine.trouble:has-text("check of crowdsec bouncer is failing")', { timeout: 5000 });
  } },
  { name: 'What runs in the background', screen: 'settings', run: async (page) => {
    await thisMachinePage(page);
    await page.click('#bgToggle', { timeout: 5000 });
    await page.waitForSelector('#bgList li:has-text("Nightly backup"):has-text("daily at 03:30")');
    await page.waitForSelector('#bgList li:has-text("Menu bar icon"):has-text("not installed")');
    await page.click('#bgOff');
    await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:has-text("Turn off the scheduled jobs")');
    await page.waitForSelector('#cliActions button:has-text("Turn them off")');
  } },
  // "This Mac" in a sentence keeps its capital: "Take the homelab off this Mac", not "this mac"; "this PC" on Windows.
  ...[['MacIntel', 'this Mac'], ['Win32', 'this PC']].map(([platform, words]) => ({ name: `Settings says ${words} in a sentence`, screen: 'settings', mock: { platform }, run: async (page) => {
    await thisMachinePage(page);
    await page.waitForSelector(`#uninstallCard .boxname:text-is("Take the homelab off ${words}")`, { timeout: 5000 });
    await page.click('#uninstallOpen');
    await page.waitForSelector(`#uninstallTitle:text-is("Take the homelab off ${words}")`, { timeout: 5000 });
    await page.waitForSelector(`label:has-text("Delete the backups on ${words}")`);
  } })),
  { name: 'Settings kept: what was typed stays after another screen', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Reaching the apps"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'home.example.org');
    await page.waitForSelector('#saveSettings:not([hidden])', { timeout: 2000 });
    await page.click('nav button[data-screen="status"]');
    await page.click('nav button[data-screen="settings"]');
    await page.waitForTimeout(300);
    if (await page.inputValue('#setting-HOMELAB_DOMAIN input') !== 'home.example.org') throw new Error('what was typed is gone');
    if (await page.isHidden('#saveSettings')) throw new Error('Save went away');
  } },
  { name: 'Settings: a field keeps its room at big text in a big window', screen: 'settings', run: async (page) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.evaluate(() => document.documentElement.style.setProperty('--zoom', '1.5'));
    await page.click('#settingsNav .pagebtn[data-page="Storage"]', { timeout: 5000 });
    await page.waitForSelector('#settingsForm .setting .inputrow', { timeout: 5000 });
    const bad = await page.evaluate(() => {
      const m = document.querySelector('main');
      if (m.scrollWidth > m.clientWidth + 1) return `the screen scrolls sideways (${m.scrollWidth}px in ${m.clientWidth}px)`;
      const row = [...document.querySelectorAll('#settingsForm .setting')].find((s) => [...s.querySelectorAll('.inputrow > *')].some((e) => e.getBoundingClientRect().right > s.getBoundingClientRect().right + 1));
      const narrow = [...document.querySelectorAll('#settingsForm .setting .inputrow input')].find((i) => i.checkVisibility() && i.getBoundingClientRect().width < 120);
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
  // With no https link yet (no domain, no Tailscale), a phone pairs over the
  // home Wi-Fi and can only look, without Finances, whatever was picked:
  // the pairing says so for this phone, where what was picked would not hold.
  ...[[['http://192.168.1.10:8099/#pair=K7QX4MRA'], true, true], [['http://192.168.1.10:8099/#pair=K7QX4MRA'], false, false], [undefined, true, false]].map(([links, pick, warns]) => ({ name: `Pairing says when a phone will only look: ${links ? 'http only' : 'with https'}, ${pick ? 'changes and Finances picked' : 'nothing picked'}`, screen: 'settings', mock: links ? { pairLinks: links } : {}, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    if (pick) {
      await page.check('#phoneCanChange');
      await page.selectOption('#phoneFinances', 'edit');
    }
    await page.click('#pairPhone');
    await page.waitForSelector('#pairing img', { timeout: 5000 });
    const shown = await page.isVisible('#pairOnlyLooks');
    if (shown !== warns) throw new Error(warns ? 'nothing says this phone will only look' : 'says it will only look when it will not');
    if (warns && !/only look/.test(await page.textContent('#pairOnlyLooks'))) throw new Error('the note does not say it will only look');
  } })),
  // Once paired, a screen can be allowed only the money card; a new phone's pick does not offer it (a screen pairs without Finances).
  { name: 'Settings › Devices: a paired screen may show the money card only', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    const pick = page.locator('#phonesCard li:has-text("Kitchen iPad") select.finpick');
    await pick.waitFor({ timeout: 5000 });
    await pick.selectOption('card');
    await page.waitForSelector('#phonesCard li:has-text("Kitchen iPad"):has-text("shows the money card")', { timeout: 3000 });
    if (await page.locator('#phoneFinances option[value="card"]').count()) throw new Error('a new phone is offered the money card');
  } },
  { name: 'Pair a phone, then let it make changes and remove it', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 }); 
    await page.waitForSelector('#phonesCard li:has-text("Kitchen iPad"):has-text("Looks only")', { timeout: 5000 });
    await page.click('#pairPhone');
    await page.waitForSelector('#pairing img[src^="data:image/svg"]');
    await page.waitForSelector('#pairing code:has-text("K7QX4MRA")');
    await page.selectOption('#phonesCard select[aria-label="What Kitchen iPad may do"]', 'change');
    await page.waitForSelector('#phonesCard li:has-text("Kitchen iPad"):has-text("Can make changes")');
    await page.click('#phonesCard li:has-text("Kitchen iPad") button:has-text("Remove")');
    await page.waitForSelector('#phonesCard .row:has-text("1 paired")');
    if (await page.isVisible('#phonesCard li:has-text("Kitchen iPad")')) throw new Error('the removed phone is still listed');
  } },
  // Usability task 6 (items 6 to 10): a phone and a wall screen pair as two choices, each with its own QR code
  // (the wall screen's with kiosk in it, nothing to edit), the link the QR code holds named as the one to use, the
  // home Wi-Fi link behind "If the phone can't open it" saying it only looks; every phone's row has the same
  // controls, and no warning mark nothing explains.
  { name: 'Settings › Devices: Pair a phone or a wall screen, each with its own QR code and the link to use', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.click('#pairPhone', { timeout: 5000 });
    await page.waitForSelector('#pairing[data-kind="phone"] img', { timeout: 5000 });
    const use = await page.textContent('#pairing .pairuse');
    if (!/QR code holds it/.test(use) || !use.includes('https://homelab.example.com/#pair=K7QX4MRA') || use.includes('kiosk')) throw new Error(`the phone's link to use: ${use}`);
    const wifi = page.locator('#pairing details.pairwifi');
    if (!/can’t open it/.test(await wifi.locator('summary').textContent())) throw new Error('the home Wi-Fi link is not behind "If the phone can’t open it"');
    await wifi.locator('summary').click();
    if (!/192\.168\.1\.10:8099.*can only look/s.test(await wifi.textContent())) throw new Error(`the home Wi-Fi link: ${await wifi.textContent()}`);
    const text = await page.textContent('#phonesCard');
    for (const word of ['tailnet', 'kiosk', 'https:', 'http:', ' key']) {
      if (text.replace(/(https?:\/\/\S+)/g, '').includes(word)) throw new Error(`"${word}" on the Phones card, outside a link`);
    }
    await page.click('#pairing button:text-is("Done")');
    await page.click('#pairWall');
    await page.waitForSelector('#pairing[data-kind="wall"] img[alt*="wall screen"]', { timeout: 5000 });
    const wall = await page.textContent('#pairing .pairuse');
    if (!wall.includes('#pair=K7QX4MRA&kiosk')) throw new Error(`the wall screen's link holds no kiosk: ${wall}`);
    const paired = await page.evaluate(() => window.__MOCK.paired);
    if (paired?.canChange || paired?.finances) throw new Error(`a wall screen paired to do more than look: ${JSON.stringify(paired)}`);
    if (await page.locator('#phonesCard .dot.warn, #phonesCard .dot.bad').count()) throw new Error('a phone carries a warning mark nothing explains');
    const controls = await page.$$eval('#phonesCard li', (rows) => rows.map((r) => [...r.querySelectorAll('select, button')].map((c) => c.className.split(' ')[0] + (c.tagName === 'BUTTON' ? ':' + c.textContent : '')).join(',')));
    if (new Set(controls).size !== 1) throw new Error(`the phones' controls differ: ${controls.join(' | ')}`);
  } },
  { name: 'Settings › Devices: Finances phone by phone, and for a phone being paired', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#phonesCard li:has-text("Anna’s iPhone"):has-text("changes Finances")', { timeout: 5000 });
    await page.selectOption('#phonesCard select[aria-label="Finances on Kitchen iPad"]', 'view');
    await page.waitForSelector('#phonesCard li:has-text("Kitchen iPad"):has-text("sees Finances")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.phones.find((p) => p.name === 'Kitchen iPad').finances)) !== 'view') throw new Error('the pick was not kept');
    await page.selectOption('#phoneFinances', 'edit');
    await page.click('#pairPhone');
    await page.waitForSelector('#pairing code:has-text("K7QX4MRA")');
    const paired = await page.evaluate(() => window.__MOCK.paired);
    if (paired?.finances !== 'edit' || paired.canChange) throw new Error(`paired with ${JSON.stringify(paired)}`);
  } },
  // Phones that expire: a guest's phone keeps changes and Finances for a week, the row says until when, and a phone
  // that only looks (the kitchen screen) has nothing to end.
  // Devices on your tailnet (Settings › Devices): Tailscale's own list, this machine first; one not seen for a month
  // is marked; Remove opens it in Tailscale's admin console. Hidden while Tailscale is not running.
  { name: 'Settings › Devices: the devices on the tailnet, a lost one marked, Remove in the admin console', screen: 'settings', mock: { tailnetDevices: [
    { name: 'homelab', os: 'linux', ip: '100.64.0.1', online: true, self: true, admin: 'https://login.tailscale.com/admin/machines/100.64.0.1' },
    { name: 'bens-macbook-air', os: 'macOS', ip: '100.64.0.3', online: true, admin: 'https://login.tailscale.com/admin/machines/100.64.0.3' },
    { name: 'old-pixel', os: 'android', ip: '100.64.0.4', online: false, lastSeen: hoursAgo(5 * 24), admin: 'https://login.tailscale.com/admin/machines/100.64.0.4' },
    { name: 'annas-iphone', os: 'iOS', ip: '100.64.0.2', online: false, lastSeen: hoursAgo(97 * 24), admin: 'https://login.tailscale.com/admin/machines/100.64.0.2' },
  ] }, run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#tailnetCard:has-text("4 devices, 2 online")', { timeout: 5000 });
    const rows = (await page.locator('#tailnetCard li').allInnerTexts()).map((r) => r.replace(/\s+/g, ' '));
    if (!/homelab.*Linux · this machine/.test(rows[0]) || /Remove/.test(rows[0])) throw new Error(`this machine: ${rows[0]}`);
    if (!/old-pixel.*Android · last seen 5 days ago/.test(rows[2]) || /Not seen for a month/.test(rows[2])) throw new Error(`old-pixel: ${rows[2]}`);
    if (!/annas-iphone.*iPhone or iPad · last seen .*Not seen for a month: if it is lost, remove it/.test(rows[3])) throw new Error(`annas-iphone: ${rows[3]}`);
    await page.click('#tailnetCard button[aria-label="Remove annas-iphone"]');
    await page.waitForFunction(() => window.__MOCK.opened === 'https://login.tailscale.com/admin/machines/100.64.0.2', null, { timeout: 3000 });
  } },
  { name: 'Settings › Devices without Tailscale: no tailnet card', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    await page.waitForSelector('#phonesCard li', { timeout: 5000 });
    if (await page.isVisible('#tailnetCard')) throw new Error('the tailnet card shows without Tailscale');
  } },
  { name: 'Settings › Devices: access for a week, then it only looks', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Devices"]', { timeout: 5000 });
    const anna = '#phonesCard li:has-text("Anna’s iPhone")';
    await page.waitForSelector(`${anna} select[aria-label="How long Anna’s iPhone keeps it"]`, { timeout: 5000 });
    // Every phone has the same controls in the same places (usability task 6): one that only looks has the end greyed.
    if (!(await page.locator('#phonesCard select[aria-label="How long Kitchen iPad keeps it"]').isDisabled())) throw new Error('a phone that only looks offers an end');
    await page.selectOption(`${anna} select[aria-label="How long Anna’s iPhone keeps it"]`, String(24 * 7));
    await page.waitForSelector(`${anna} .phoneuntil:has-text("then it only looks")`, { timeout: 5000 });
    const until = await page.evaluate(() => window.__MOCK.phones.find((p) => p.name === 'Anna’s iPhone').until);
    const days = (new Date(until).getTime() - Date.now()) / 864e5;
    if (!(days > 6.9 && days < 7.1)) throw new Error(`kept until ${until}`);
    const want = new Date(until).toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' });
    if (!(await page.textContent(`${anna} .phoneuntil`)).includes(want)) throw new Error(`the row does not say ${want}: ${await page.textContent(`${anna} .phoneuntil`)}`);
    // Until you change it: the end goes.
    await page.selectOption(`${anna} select[aria-label="How long Anna’s iPhone keeps it"]`, '0');
    await page.waitForSelector(`${anna} .phoneuntil`, { state: 'detached', timeout: 5000 });
  } },
  { name: 'Going back, from Settings › This Mac', screen: 'settings', mock: { upgrade: { ...upgrade, previous: { commit: 'abc1234', version: '0.13.0', when: new Date(Date.now() - 864e5).toISOString() } } }, run: async (page) => {
    await thisMachinePage(page);
    await page.click('#upgradeBack', { timeout: 5000 });
    await page.waitForSelector('#upgradeBack:has-text("click again")');
    await page.click('#upgradeBack');
    await page.waitForSelector('#setupLog:not([hidden])');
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
    await page.click('#settingsNav .pagebtn[data-page="Reaching the apps"]', { timeout: 5000 });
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
  { name: 'Transparency Like the system keeps the save bar\'s blur', screen: 'settings', run: async (page) => {
    await page.click('#settingsNav .pagebtn[data-page="Reaching the apps"]', { timeout: 5000 });
    await page.fill('#setting-HOMELAB_DOMAIN input', 'home.example.org');
    await page.waitForSelector('#saveSettings:not([hidden])', { timeout: 2000 });
    const blur = await page.evaluate(() => getComputedStyle(document.querySelector('.savebar')).backdropFilter);
    if (!blur || blur === 'none') throw new Error('no blur with Transparency Like the system: ' + blur);
  } },
];
