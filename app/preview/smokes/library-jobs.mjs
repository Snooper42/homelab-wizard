// Library's smokes for the jobs: the job card while running, paused, done or failed, the sheets that ask first, Stop,
// jobs started elsewhere or stopped part-way, Recently done and Undo.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { tidy, tidyAt, tidyRun } from '../fixtures/library.mjs';
import { tidyItem, tidyTab } from '../fixtures/steps-library.mjs';
import { assertCleanLayout } from '../fixtures/layout.mjs';

export const libraryJobsSmokes = [
  // Arr item 2c: stall rescue's line in Recently done, in words, with the inbox's mark (not the computer's).
  { name: 'Tidy Up: Recently done says when a stuck download was swapped for another', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity,
    { at: tidyAt(0.2), kind: 'downloads', text: 'Nobody was sharing “A Film (2024)” for 6 hours, so Radarr is looking for another.' }] } }, run: async (page) => {
    const row = page.locator('#tidy .tidydone .fx-rows li:has-text("Nobody was sharing")');
    await row.waitFor({ timeout: 5000 });
    if (!(await row.textContent()).includes('Radarr is looking for another')) throw new Error('the words');
  } },
  // Rows as Finances lists them (L5): what a job freed is on the right of its line in Recently done, where Finances puts an
  // amount, and its words no longer repeat it; a line from before, its size in its words, reads as it did.
  { name: 'Tidy Up: Recently done puts what a job freed on the right, as Finances does an amount', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity,
    { at: tidyAt(0.5), kind: 'tv', text: 'Extra copies in the Trash', sub: '3 copies · 13 GB freed' }] } }, run: async (page) => {
    const row = page.locator('#tidy .tidydone .fx-rows li:has-text("Movies shrunk")');
    await row.waitFor({ timeout: 5000 });
    const got = await row.evaluate((li) => {
      const fig = li.querySelector('.tidygain'), sub = li.querySelector('.grow > .muted, .grow > .line'), when = li.querySelector('.tidywhen');
      if (!fig) return { none: true, text: li.textContent };
      const f = fig.getBoundingClientRect(), w = when.getBoundingClientRect(), r = li.getBoundingClientRect();
      return { fig: fig.textContent, also: fig.nextElementSibling?.textContent, sub: sub?.textContent, cls: fig.className, weight: getComputedStyle(fig).fontWeight, right: f.right <= w.left + 1 && f.left > r.left + r.width / 2 };
    });
    if (got.none) throw new Error(`no figure on the right: ${got.text}`);
    if (got.fig !== '412 GB' || got.also !== ' freed' || got.sub !== '12 files replaced') throw new Error(JSON.stringify(got));
    if (!got.cls.includes('fx-amount') || Number(got.weight) < 600 || !got.right) throw new Error(`not as Finances' amounts: ${JSON.stringify(got)}`);
    const old = page.locator('#tidy .tidydone .fx-rows li:has-text("Extra copies in the Trash")');
    if (await old.locator('.tidygain').count() || !(await old.textContent()).includes('3 copies · 13 GB freed')) throw new Error(`a line from before: ${await old.textContent()}`);
  } },
  // Whatever a run put in the Trash, its line can put back: it asks, then runs the restore with that run.
  { name: 'Tidy Up: Undo on a sweep puts it back, after asking', screen: 'tidy', mock: { tidy: { ...tidy, activity: [...tidy.activity, { at: tidyAt(0.5), kind: 'scrubber', text: 'Leftovers swept', sub: '14 leftovers and 3 empty folders in the Trash', undo: 'scrubber-scan-1793' }] } }, run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidydone li:has-text("Leftovers swept") button:text-is("Undo")', { timeout: 3000 });
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put it all back?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Put it back")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['trash', 'restore', ['scrubber-scan-1793'], true])) throw new Error(JSON.stringify(runs));
  } },
  // Undo on the swap asks first, then puts the old library back.
  { name: 'Tidy Up: Undo on the swap asks first, then puts the old library back', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Inbox');
    await page.click('#tidy .tidydone li:has-text("Cleaned library swapped in") button:text-is("Undo")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Put the old library back?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    if ((await page.$$('#tidy .tidydone button:text-is("Undo")')).length !== 1) throw new Error('more than one thing offers Undo');
    await page.click('#tidySheet button:text-is("Put it back")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs[0]) !== JSON.stringify(['music', 'undo', [], true])) throw new Error(JSON.stringify(runs));
  } },
  { name: 'Tidy Up: Swap in asks first, then runs with its yes, and the job shows its step and bar', screen: 'tidy', mock: { tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'built' } : l)) },
    tidyEvents: { 'music finalize': [{ type: 'step', n: 1, total: 2, text: 'Swapping the folders' }, { type: 'progress', label: 'Folders', done: 3, total: 4, note: 'Navidrome' }, { type: 'ok', text: 'Swapped' }, { type: 'result', action: 'finalize', ok: true }] } }, run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidy button:text-is("Swap in…")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Swap in your tidy library?")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('it ran before the yes');
    await page.click('#tidySheet button:text-is("Swap in")');
    await page.waitForSelector('#tidyJob .jobicon.ok', { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (JSON.stringify(runs) !== JSON.stringify([['music', 'finalize', [], true]])) throw new Error('runs: ' + JSON.stringify(runs));
    // Its lines are in the technical log (the card says what changed).
    await page.click('#tidyJob .joblog summary');
    await page.waitForSelector('#tidyJob li:has-text("Swapped")', { timeout: 5000 });
    if (!(await page.isHidden('#tidySheet'))) throw new Error('the sheet stayed open');
  } },
  { name: 'Tidy Up: Free the space takes a second click, and Escape asks nothing', screen: 'tidy', run: async (page) => {
    await tidyTab(page, 'Music');
    await page.click('#tidy button:text-is("Free it…")');
    await page.waitForSelector('#tidySheet:not([hidden]) li:has-text("The Navidrome backup from the swap")', { timeout: 5000 });
    await page.click('#tidySheet button:text-is("Free the space")');
    await page.waitForSelector('#tidySheet button:text-is("Click again: free the space")', { timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.tidyRuns || [])).length) throw new Error('one click freed the space');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#tidySheet[hidden]', { state: 'attached', timeout: 5000 });
    await page.click('#tidy button:text-is("Free it…")');
    await page.click('#tidySheet button:text-is("Free the space")');
    await page.click('#tidySheet button:text-is("Click again: free the space")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const runs = await page.evaluate(() => window.__MOCK.tidyRuns);
    if (runs[0][0] !== 'music' || runs[0][1] !== 'free-space') throw new Error(JSON.stringify(runs));
  } },
  { name: 'Tidy Up: a running job shows its step, bar, and what it is on; Stop asks the engine to stop, and every button waits meanwhile', screen: 'tidy', mock: { tidyHold: true, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'audiobooks' ? { ...l, found: true } : l)) }, tidyEvents: { 'audiobooks scan': [{ type: 'step', n: 1, total: 2, text: 'Reading' }, { type: 'progress', label: 'Books', done: 5, total: 20, note: 'Dune' }] } }, run: async (page) => {
    await tidyTab(page, 'Audiobooks');
    await page.click('#tidy .tidyneeds button:text-is("Scan")');
    await page.waitForSelector('#tidyJob .jobnow:has-text("Step 1 of 2 · Reading")', { timeout: 5000 });
    await page.waitForSelector('#tidyJob [role=progressbar][aria-valuenow="25"]', { timeout: 5000 });
    await page.waitForSelector('#tidyJob .jobnow:has-text("Now: Dune")', { timeout: 5000 });
    if (!(await page.isDisabled('#tidy .tidyneeds button:text-is("Scan")'))) throw new Error('a second job could start');
    await tidyTab(page, 'Inbox');
    // Every button that does something waits; a switch's choices (Genres' library) only pick what a card shows.
    if (await page.$('#tidy .fx-board button:enabled:not([role="radio"])')) throw new Error('a button on Overview could start a second job');
    await page.click('#tidyJob button:text-is("Stop")');
    await page.waitForFunction(() => window.__MOCK.tidyStopped === true, null, { timeout: 5000 });
    await page.waitForSelector('#tidyJob .jobclose', { timeout: 5000 });
  } },
  { name: 'Tidy Up: a job that fails says why', screen: 'tidy', mock: { tidyFails: { 'movies run': 'Tdarr isn\'t answering at http://localhost:8265.' }, tidyEvents: { 'movies run': [{ type: 'step', n: 1, total: 2, text: 'Handing 42 videos to Tdarr' }] } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidy .tidyneeds button:text-is("Shrink")');
    await page.waitForSelector('#tidyJob .jobcause:has-text("Tdarr isn\'t answering")', { timeout: 5000 });
    await page.click('#tidyJob .jobclose');
    if (await page.locator('#tidyJob').count()) throw new Error('the panel stayed');
  } },
  // A job that ends on its own without finishing isn't "stopped" (that's what Stop does): it says so and why, with Try again;
  // the keyboard's place stays in the panel the whole time, and its log isn't called Docker's.
  { name: 'Tidy Up: a job that didn’t finish says so, with Try again, and the keyboard stays with it', screen: 'tidy', mock: { tidyFails: { 'movies collect': 'Tdarr isn\'t answering at http://localhost:8265.' }, tidyEvents: { 'movies collect': [{ type: 'step', n: 1, total: 2, text: 'Asking Tdarr what it finished' }] } }, run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.focus('#tidy .tidyshrink button:text-is("Apply smaller files")');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#tidyJob h2:text-is("Collecting Tdarr\'s work: didn\'t finish")', { timeout: 5000 });
    await page.waitForSelector('#tidyJob .jobcause:has-text("Tdarr isn\'t answering")', { timeout: 5000 });
    const where = await page.evaluate(() => document.activeElement?.closest('#tidyJob') ? document.activeElement.textContent : document.activeElement?.tagName);
    if (where !== 'Try again') throw new Error(`the keyboard went to ${where}`);
    const after = await page.evaluate(() => getComputedStyle(document.querySelector('#tidyJob .jobdetails > summary'), '::after').content);
    if (/Docker/.test(after)) throw new Error(`its details say ${after}`);
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 2, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[1]);
    if (JSON.stringify(ran) !== JSON.stringify(['movies', 'collect', [], false])) throw new Error(`Try again ran ${JSON.stringify(ran)}`);
    await page.waitForSelector('#tidyJob .jobclose', { timeout: 5000 });
    await page.click('#tidyJob .jobclose');
    if (await page.evaluate(() => document.activeElement === document.body)) throw new Error('Close left the keyboard at the top of the window');
  } },
  // A check that found songs missing isn't asked for again as if it never ran: it says how many and whose, and offers
  // putting the old library back (asked first) or checking again; Free it… isn't offered.
  // Running, Paused, Done, and a step it needs first. Each case keeps
  // a picture of its card in light and dark (SMOKE_SHOTS).
  ...(() => {
    const lyricsTidy = { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, last: { ...l.last, lyrics: tidyRun('lyrics', 5, { synced: 9120, none: 40, not_found: 2362 }) } } : l)) };
    const running = [{ type: 'progress', label: 'Lyrics', done: 334, total: 13933, note: '02 Divine (Meditation).m4a' }];
    const start = async (page, wait = true) => {
      await tidyTab(page, 'Inbox');
      await page.click('#tidy .tidyneeds li:has-text("could get lyrics") button:text-is("Add lyrics")', { timeout: 5000 });
      if (wait) await page.waitForSelector('#tidyJob .jobfar', { timeout: 5000 });
    };
    // A picture of the card in each state, light and dark, for the pull request (SMOKE_SHOTS=folder).
    const cardShot = async (page, state, sel = '#tidyJob') => {
      if (!process.env.SMOKE_SHOTS) return;
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      const theme = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
      await page.locator(sel).screenshot({ path: join(process.env.SMOKE_SHOTS, `job-card-${state}-${theme}.png`) });
    };
    // What the card shows, without its line for screen readers (said once, as the heading).
    const shown = (page) => page.evaluate(() => { const c = document.getElementById('tidyJob')?.cloneNode(true); if (!c) return ''; c.querySelectorAll('.sr').forEach((e) => e.remove()); document.body.append(c); const t = c.innerText; c.remove(); return t; });
    return [
      { name: 'Library job card: running is one compact card, with Pause, Stop, the file in hand and the log closed', screen: 'tidy', mock: { tidy: lyricsTidy, tidyHold: true, tidyEvents: { 'music lyrics': running } }, run: async (page) => {
        await start(page);
        if ((await page.textContent('#tidyJob .jobfar')).trim() !== '334 of 13,933 · 2%') throw new Error('how far: ' + (await page.textContent('#tidyJob .jobfar')));
        if (!(await page.textContent('#tidyJob .jobnow')).startsWith('Now: 02 Divine (Meditation).m4a')) throw new Error('the file in hand: ' + (await page.textContent('#tidyJob .jobnow')));
        for (const b of ['Pause', 'Stop']) if (!(await page.locator(`#tidyJob .jobacts button:text-is("${b}")`).count())) throw new Error('no ' + b);
        const box = await page.locator('#tidyJob').boundingBox();
        if (box.height > 150) throw new Error(`the running card is ${Math.round(box.height)}px tall`);
        if (await page.$eval('#tidyJob details.joblog', (d) => d.open)) throw new Error('the technical log starts open');
        if ((await shown(page)).includes('$ homelab')) throw new Error('the command shows with the log closed');
        if ((await page.textContent('#tidyJob .joblog summary')).trim() !== 'Show technical log') throw new Error('its label: ' + (await page.textContent('#tidyJob .joblog summary')));
        await page.click('#tidyJob .joblog summary');
        await page.waitForSelector('#tidyJob .joblog summary:text-is("Hide technical log")', { timeout: 3000 });
        await page.click('#tidyJob .joblog summary');
        await assertCleanLayout(page); await cardShot(page, 'running');
        // Another library's tab: no card, one slim bar with Pause, Stop and the way back.
        await tidyTab(page, 'TV');
        if (await page.locator('#tidyJob').count()) throw new Error('Adding lyrics shows on TV');
        await page.waitForSelector('#tidy .jobbar:has-text("Adding lyrics")', { timeout: 3000 });
        await assertCleanLayout(page); await cardShot(page, 'bar-on-another-tab', '#tidy .jobbar');
        if ((await page.locator('#tidy .jobbar').count()) !== 1) throw new Error('more than one bar');
        await page.click('#tidy .jobbar .linkbtn:text-is("Open Music →")');
        await page.waitForSelector('#tidyJob .jobfar', { timeout: 3000 });
        await page.evaluate(() => { window.__MOCK.tidyStopped = true; });
      } },
      { name: 'Library job card: Pause is a calm pause with Resume, and Stop puts the card away', screen: 'tidy', mock: { tidy: lyricsTidy, tidyHold: true, tidyStopThrows: true, tidyEvents: { 'music lyrics': running } }, run: async (page) => {
        await start(page);
        await page.click('#tidyJob .jobacts button:text-is("Pause")');
        await page.waitForSelector('#tidyJob .jobicon.pause', { timeout: 5000 });
        const head = (await page.textContent('#tidyJob .jobhead')).trim();
        if (head !== 'Paused adding lyrics · 334 of 13,933 checked — ready to pick up where you left off') throw new Error('it says: ' + head);
        const text = await shown(page);
        if (/again|error|didn’t finish|didn't finish/i.test(text)) throw new Error('the pause says: ' + text);
        if (await page.locator('#tidyJob .bad, #tidyJob .jobproblems, #tidyJob .jobicon.bad').count()) throw new Error('a paused job in red or amber');
        if (!(await page.locator('#tidyJob .jobacts button:text-is("Resume")').count()) || !(await page.locator('#tidyJob .jobclose').count())) throw new Error('no Resume or ×');
        await assertCleanLayout(page); await cardShot(page, 'paused');
        // Resume runs it again; Stop on that run stops it and puts its card away.
        await page.evaluate(() => { window.__MOCK.tidyStopped = false; });
        await page.click('#tidyJob .jobacts button:text-is("Resume")');
        await page.waitForSelector('#tidyJob .jobacts button:text-is("Stop")', { timeout: 5000 });
        await page.click('#tidyJob .jobacts button:text-is("Stop")');
        await page.waitForSelector('#tidyJob', { state: 'detached', timeout: 5000 });
      } },
      { name: 'Library job card: done is one line of what changed, its figures, and only real problems with their buttons', screen: 'tidy', mock: { tidy: lyricsTidy, tidyEvents: { 'music lyrics': [
        { type: 'ok', text: 'Lyrics added to 0 songs; 2 plain ones replaced by time-synced' },
        { type: 'note', text: '1,826 aren’t on LRCLIB yet: asked again in a month' },
        { type: 'warn', text: "LRCLIB didn't answer for 33 songs: run it again later" },
        { type: 'warn', text: "Couldn't tell Navidrome about the new lyrics: no admin login: put a Navidrome administrator's user name and password in Settings › Navidrome" },
        { type: 'result', action: 'lyrics', ok: true, songs: 13933, added: 0, upgraded: 2, synced: 10963, plain: 440, instrumental: 673, not_found: 1826, untagged: 0, failed: 33 }] } }, run: async (page) => {
        await start(page, false);
        await page.waitForSelector('#tidyJob .jobicon.ok', { timeout: 5000 });
        if ((await page.textContent('#tidyJob .jobhead')).trim() !== 'Lyrics updated — 2 songs upgraded to synced lyrics') throw new Error('the headline: ' + (await page.textContent('#tidyJob .jobhead')));
        const chips = await page.$$eval('#tidyJob .jobchips li', (ls) => ls.map((l) => [l.textContent.trim(), getComputedStyle(l).fontVariantNumeric]));
        if (chips.map(([t]) => t).join(' · ') !== '13,933 checked · 10,963 synced · 440 plain · 673 instrumental · 1,826 no online match') throw new Error('the chips: ' + JSON.stringify(chips));
        if (chips.some(([, f]) => !f.includes('tabular-nums'))) throw new Error('a chip without tabular-nums');
        const tops = await page.$$eval('#tidyJob .jobchips li', (ls) => new Set(ls.map((l) => Math.round(l.getBoundingClientRect().top))).size);
        if (tops !== 1) throw new Error('the chips take more than one row');
        if ((await shown(page)).includes('LRCLIB')) throw new Error('LRCLIB on the card');
        if ((await page.locator('#tidyJob .jobproblems p').count()) !== 2) throw new Error('problems: ' + (await page.textContent('#tidyJob .jobproblems')));
        if (!(await page.locator('#tidyJob .jobproblems button:text-is("Retry 33")').count())) throw new Error('no Retry 33');
        if (/: [^:]+: /.test(await page.textContent('#tidyJob .jobproblems'))) throw new Error('a chain of colons');
        if (await page.locator('#tidyJob button', { hasText: /^Close$/ }).count()) throw new Error('the boxy Close is back');
        await assertCleanLayout(page); await cardShot(page, 'done');
        await page.click('#tidyJob .jobproblems button:text-is("Open Navidrome settings →")');
        await page.waitForSelector('#settings.active', { timeout: 5000 });
      } },
      { name: 'Library job card: a check with no backup to compare with says so once, calmly, with nothing to try again', screen: 'tidy', mock: {
        tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'swapped' } : l)) },
        tidyEvents: { 'music verify': [{ type: 'step', n: 1, total: 1, text: 'Checking nothing went missing' }, { type: 'fail', text: "There's no backup of your originals to compare with." }] },
        tidyFails: { 'music verify': 'music verify stopped with an error: the log says why' } }, run: async (page) => {
        await tidyTab(page, 'Inbox');
        await page.click('#tidy .tidyneeds li:has-text("Check nothing went missing") button:text-is("Check")', { timeout: 5000 });
        await page.waitForSelector('#tidyJob.calm', { timeout: 5000 });
        const text = await shown(page);
        if (text.split("There's no backup of your originals to compare with.").length !== 2) throw new Error('the cause, not once: ' + text);
        if (/stopped with an error|the log says why|step 1 of 1/i.test(text)) throw new Error('a wrapper or a one-step header: ' + text);
        if (await page.locator('#tidyJob button:text-is("Try again"), #tidyJob .jobicon.bad').count()) throw new Error('a Try again bound to fail, or red');
        await assertCleanLayout(page); await cardShot(page, 'needs-a-step-first');
      } },
    ];
  })(),
  // Stop on a job started elsewhere: it asks the computer to stop that job (the one shown:
  // its process and start), says Stopping… until it has, and can't be asked twice; then the card goes.
  { name: 'Tidy Up: a job started elsewhere can be stopped, and says Stopping…', screen: 'tidy', mock: (() => {
    const lock = { pid: 4242, kind: 'movies', action: 'collect', start: tidyAt(0.1), flags: [] };
    return { tidy: { ...tidy, lock }, tidyStopSlow: 4000 };
  })(), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.click('#tidyRunning button:text-is("Stop")', { timeout: 5000 });
    await page.waitForSelector('#tidyRunning button:text-is("Stopping…"):disabled', { timeout: 2000 });
    const asked = await page.evaluate(() => window.__MOCK.tidyStoppedElsewhere);
    const start = await page.evaluate(() => window.__MOCK.tidy.lock?.start);
    if (!asked || asked[0] !== 4242 || asked[1] !== start) throw new Error(`asked to stop ${JSON.stringify(asked)}`);
    await page.waitForSelector('#tidyRunning', { state: 'detached', timeout: 12000 });
  } },
  // Following a job started elsewhere carries on after a read that fails once: the next
  // ask finds it done, and the card goes, with no click.
  { name: 'Tidy Up: following a job started elsewhere tries again after a read fails', screen: 'tidy', mock: (() => {
    const lock = { pid: 4242, kind: 'movies', action: 'collect', start: tidyAt(0.1), flags: [] };
    return { tidy: { ...tidy, lock }, tidyLockFails: 1, tidyLocks: [{ now: {} }] };
  })(), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyRunning', { timeout: 5000 });
    // The first ask (3 s in) fails; the next (3 s later) finds it done.
    await page.waitForSelector('#tidyRunning', { state: 'detached', timeout: 12000 });
  } },
  // A job this window didn't start (the agent's Collect every few minutes) holds the lock: followed, and every button waits.
  { name: 'Tidy Up: a job started elsewhere shows its step and bar, every button waits, and the screen reads again once it is done', screen: 'tidy', mock: (() => {
    const lock = { pid: 4242, kind: 'movies', action: 'collect', start: tidyAt(0.1) };
    return { tidy: { ...tidy, lock }, tidyLocks: [
      { lock, now: { step: { type: 'step', n: 2, total: 2, text: 'Swapping in the smaller copies' }, progress: { type: 'progress', label: 'Films', done: 1, total: 4, note: 'Heat (1995)' } } },
      { now: {} },
    ] };
  })(), run: async (page) => {
    await tidyTab(page, 'Movies');
    await page.waitForSelector('#tidyRunning h2:text-is("Collecting Tdarr\'s work")', { timeout: 5000 });
    const shrink = '#tidy .tidyneeds button:text-is("Shrink")';
    if (!(await page.isDisabled(shrink))) throw new Error('Shrink could start while another job holds the lock');
    const why = await page.getAttribute(shrink, 'title');
    if (why !== "Waits for collecting Tdarr's work to finish") throw new Error(`Shrink's hover: ${why}`);
    // The first ask, a few seconds in: where the job has got to.
    await page.waitForSelector('#tidyRunning .tidystep:text-is("Step 2 of 2 · Swapping in the smaller copies")', { timeout: 8000 });
    await page.waitForSelector('#tidyRunning [role=progressbar][aria-valuenow="25"]', { timeout: 5000 });
    await page.waitForSelector('#tidyRunning .tidynow:text-is("Now: Heat (1995)")', { timeout: 5000 });
    // The next: it's done, the card goes, and the buttons are back, with no click.
    await page.waitForSelector('#tidyRunning', { state: 'detached', timeout: 8000 });
    await page.waitForSelector(`${shrink}:enabled`, { timeout: 5000 });
  } },
  // A swap that stopped part-way asked for an OK when it started: Carry on asks again, then runs with it (never without, which fails).
  { name: 'Tidy Up: a swap that stopped part-way asks again, then carries on with its OK', screen: 'tidy', mock: { tidy: { ...tidy, stale: { pid: 4242, kind: 'music', action: 'finalize', start: tidyAt(3) } } }, run: async (page) => {
    await page.waitForSelector('#tidyStale strong:text-is("Swapping in your cleaned library: stopped part-way")', { timeout: 5000 });
    await page.click('#tidyStale button:text-is("Carry on…")');
    await page.waitForSelector('#tidySheet:not([hidden]) h2:text-is("Carry on: swapping in your cleaned library?")', { timeout: 5000 });
    if (await page.evaluate(() => (window.__MOCK.tidyRuns || []).length)) throw new Error('it ran before the OK');
    await page.click('#tidySheet button:text-is("Carry on")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[0]);
    if (JSON.stringify(ran) !== JSON.stringify(['music', 'finalize', [], true])) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } },
  // A job that stopped part-way carries on as itself, with the flags its lock kept: Tidy
  // lyrics as Tidy lyrics (never Add lyrics, which asks LRCLIB about every song), Set up Tdarr and Check Downloads with
  // --apply (without it, a preview that takes no lock, and the card stays). A lock from before flags were kept: Tdarr
  // and Downloads lock only with --apply, so that is what they had; lyrics can't tell, so it says to start it again.
  ...[
    ['Tidy lyrics carries on as Tidy lyrics', { kind: 'music', action: 'lyrics', flags: ['--tidy'] }, 'Tidying lyrics', ['music', 'lyrics', ['--tidy']]],
    ['Set up Tdarr carries on with --apply', { kind: 'tdarr', action: 'setup', flags: ['--apply'] }, 'Setting up Tdarr', ['tdarr', 'setup', ['--apply']]],
    ['Check Downloads from an old lock carries on with --apply', { kind: 'inbox', action: 'scan' }, 'Checking Downloads', ['inbox', 'scan', ['--apply']]],
    ['lyrics from an old lock says to start it again, and runs nothing', { kind: 'music', action: 'lyrics' }, 'Adding lyrics', null],
  ].map(([what, lock, title, runs]) => ({ name: `Tidy Up: a job that stopped part-way, ${what}`, screen: 'tidy', mock: { tidy: { ...tidy, stale: { pid: 4242, start: tidyAt(3), ...lock } } }, run: async (page) => {
    await page.waitForSelector(`#tidyStale strong:text-is("${title}: stopped part-way")`, { timeout: 5000 });
    if (!runs) {
      if (await page.isVisible('#tidyStale button')) throw new Error('a lock that cannot say offers Carry on');
      await page.waitForSelector('#tidyStale:has-text("Music")', { timeout: 2000 });
      return;
    }
    await page.click('#tidyStale button:text-is("Carry on")');
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[0].slice(0, 3));
    if (JSON.stringify(ran) !== JSON.stringify(runs)) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } })),
  // Which books were left alone isn't kept with the job, so a books apply never carries on by itself: the review opens.
  { name: 'Tidy Up: a books apply that stopped part-way opens the review, and applies nothing by itself', screen: 'tidy', mock: { tidy: { ...tidy, stale: { pid: 4242, kind: 'books', action: 'apply', start: tidyAt(3) } } }, run: async (page) => {
    await page.waitForSelector('#tidyStale strong:text-is("Tidying your books: stopped part-way")', { timeout: 5000 });
    await page.click('#tidyStale button:text-is("Open the review")');
    await page.waitForSelector(tidyItem('Books') + '.on', { timeout: 5000 });
    await page.waitForSelector('#tidyReview', { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns || []);
    if (ran.length) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } },
  // Stop waits for a safe point, which can take minutes: until then, the panel says it's stopping and Stop can't be pressed again.
  { name: 'Tidy Up: Stop says it is stopping until the job reaches a safe point', screen: 'tidy', mock: { tidyHold: true, tidyStopSlow: 1500, tidyEvents: { 'tv scan': [{ type: 'step', n: 1, total: 2, text: 'Reading' }, { type: 'progress', label: 'Episodes', done: 5, total: 800, note: 'Frieren S01E05' }] } }, run: async (page) => {
    await tidyTab(page, 'TV');
    await page.click('#tidy .tidyneeds button:text-is("Scan")');
    await page.waitForSelector('#tidyJob .jobnow:has-text("Now: Frieren S01E05")', { timeout: 5000 });
    await page.click('#tidyJob button:text-is("Stop")');
    await page.waitForSelector('#tidyJob h2:text-is("Scanning your TV: stopping")', { timeout: 2000 });
    if (!(await page.isDisabled('#tidyJob button:text-is("Stopping…")'))) throw new Error('Stop could be pressed again');
    await page.waitForSelector('#tidyJob .jobnow:has-text("Stopping at the next safe point")', { timeout: 2000 });
    await page.waitForSelector('#tidyJob .jobclose', { timeout: 5000 });
  } },
];
