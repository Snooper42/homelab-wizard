// The shell's smokes: first run and setup, the mirror on another computer, and checks that cross the app's parts.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { byHand, firstSteps, noEngineSteps, host, longWeek, pageMock, setup, status } from '../fixtures/home.mjs';
import { demo, finances, ledger } from '../fixtures/finances.mjs';
import { tidy, tidyAt, tidyRun, tidyYesterday } from '../fixtures/library.mjs';
import { acctForm, finAdd, finPart, finTab, keptInPage, makePrivate } from '../fixtures/steps-finances.mjs';
import { tidyHistory, tidyTab } from '../fixtures/steps-library.mjs';
import { assertCleanLayout, popupsWhole } from '../fixtures/layout.mjs';
import { cardSays, phoneSettings } from '../fixtures/steps.mjs';
import { mirrorSmokes } from '../fixtures/mirror.mjs';

/** Pictures of a smoke's states, when they're asked for (SMOKE_SHOTS). */
const shooter = (page) => async (name) => {
  if (!process.env.SMOKE_SHOTS) return;
  mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
  await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `${name}-${await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'))}.png`) });
};

/** What a phone's picker gives: a photo of 6 MB, a paper, and a film. */
const picked = () => [
  { name: 'IMG_1.jpg', mimeType: 'image/jpeg', buffer: Buffer.alloc(6_000_000, 7) },
  { name: 'Lease 2027.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7 a lease') },
  { name: 'Heat (1995).mkv', mimeType: 'video/x-matroska', buffer: Buffer.from('a film') },
];
const addPlaces = { 'IMG_1.jpg': { to: ['immich-server', 'paperless'], wants: '' }, 'Lease 2027.pdf': { to: ['paperless'], wants: '' }, 'Heat (1995).mkv': { to: [], wants: 'Library' } };

export const shellSmokes = [
  // The owner (Dec 23, an iPad): the browser's own list of names opened over a form. No text field asks for one unless it says
  // which it wants (a sign-in, a code), and none has a list of its own of the browser's drawing.
  { name: 'No text field opens the browser’s own suggestions over the page', screen: 'finances', run: async (page) => {
    const bare = (where) => page.evaluate((w) => {
      const typed = [...document.querySelectorAll('input, textarea')].filter((f) => f.localName === 'textarea' || ['text', 'search', 'number', 'email', 'tel', 'url', 'date', 'month'].includes(f.type));
      const bad = typed.filter((f) => f.hasAttribute('list') || !f.getAttribute('autocomplete'));
      if (!typed.length || bad.length || document.querySelector('datalist')) throw new Error(`${w}: ${typed.length} fields, ${bad.map((f) => f.id || f.outerHTML.slice(0, 90)).join('; ')}`);
    }, where);
    await bare('the page');
    for (const what of ['Add a transaction', 'Add an account', 'Add a goal']) {
      if (what === 'Add an account') await acctForm(page, '#finNav button:has-text("BofA Savings")'); else await finAdd(page, what);
      await page.locator('#finSheet input').filter({ visible: true }).first().waitFor({ timeout: 5000 });
      await bare(what);
      await page.keyboard.press('Escape');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 3000 });
    }
    if (await page.evaluate(() => [...document.querySelectorAll('#finSheet input')].some((x) => x.checkVisibility()))) throw new Error('a form stayed open');
  } },
  // Its button sits in the middle of Settings' row, clear of its edge, however tall the row is (28px on a Mac, 40 on an iPad).
  ...[['', undefined], ['The web page: ', ['companion', 'finances', 'can-change']]].map(([where, phone]) => ({ name: `${where}the calculator’s button is in the middle of Settings’ row`, screen: 'finances', phone, run: async (page) => {
    await page.setViewportSize({ width: 1024, height: 720 });
    for (const tall of ['', '28px', '40px']) {
      await page.addStyleTag({ content: `html nav > button[data-screen="settings"] { ${tall && `height:${tall} !important; min-height:0 !important; padding-block:0 !important;`} }` });
      await page.waitForTimeout(150);
      const { row, calc } = await page.evaluate(() => { const r = (s) => { const b = document.querySelector(s).getBoundingClientRect(); return { mid: b.top + b.height / 2, top: b.top, bottom: b.bottom, right: b.right }; }; return { row: r('nav > button[data-screen="settings"]'), calc: r('nav .calcopen') }; });
      if (Math.abs(row.mid - calc.mid) > 1 || calc.top < row.top || calc.bottom > row.bottom || row.right - calc.right < 3) throw new Error(`${tall || 'as it is'}: the row ${JSON.stringify(row)}, the button ${JSON.stringify(calc)}`);
    }
    // In the sidebar already: not a second time in Finances' heading.
    if (await page.locator('main .calcopen').filter({ visible: true }).count()) throw new Error('a second calculator button');
  } })),
  // The owner (Dec 22): a small calculator, out of the way until asked for, on any page.
  { name: 'The calculator opens from the sidebar and with =, adds up by key and by mouse, keeps its sum, and closes', screen: 'status', run: async (page) => {
    if (await page.locator('.calc').count()) throw new Error('open before it was asked for');
    // Its button is at the end of Settings' row, clear of its icon and name.
    const [button, words] = await page.evaluate(() => { const r = document.createRange(); r.selectNodeContents(document.querySelector('nav button[data-screen="settings"] > span')); return [document.querySelector('nav .calcopen').getBoundingClientRect(), r.getBoundingClientRect()].map((b) => ({ x: b.x, r: b.right, mid: b.y + b.height / 2 })); });
    if (button.x < words.r + 8 || Math.abs(button.mid - words.mid) > 3) throw new Error(`its button ${JSON.stringify(button)}, Settings ${JSON.stringify(words)}`);
    await page.click('nav .calcopen', { timeout: 5000 });
    await page.waitForSelector('.calc', { timeout: 5000 });
    const answer = async () => (await page.textContent('.calc .calcanswer')).trim();
    await page.keyboard.type('12.50+30*2');
    if ((await answer()) !== '72.5') throw new Error('typed: ' + await answer());
    await page.keyboard.press('Enter');
    for (const k of ['Divide', '2', 'Equals']) await page.click(`.calckeys button[aria-label="${k}"]`);
    if ((await answer()) !== '36.25') throw new Error('pressed: ' + await answer());
    await page.click('.calc .calcanswer');
    await page.waitForSelector('.calccopied:text-is("Copied")', { timeout: 5000 });
    // Not over the page's own typing: the apps' search doesn't take its keys.
    if (await page.evaluate(() => document.querySelector('#statusFind')?.value)) throw new Error('its keys went to the apps’ search');
    const box = await page.locator('.calc').boundingBox(), view = page.viewportSize();
    if (box.width > 240 || box.x + box.width > view.width || box.y + box.height > view.height) throw new Error('not small, or not whole: ' + JSON.stringify(box));
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `calc-${await page.evaluate(() => document.documentElement.dataset.theme || 'light')}.png`) }); }
    // Moved by its top edge, and never off the window.
    await page.mouse.move(box.x + 40, box.y + 10); await page.mouse.down(); await page.mouse.move(-300, 200, { steps: 4 }); await page.mouse.up();
    const at = await page.locator('.calc').boundingBox();
    if (Math.round(at.x) !== 0) throw new Error('moved to ' + JSON.stringify(at));
    await page.click('nav button[data-screen="finances"]');
    if (!(await page.locator('.calc').count())) throw new Error('another page closed it');
    await page.locator('.calc').press('Escape');
    if (await page.locator('.calc').count()) throw new Error('Escape left it open');
    // = opens it again, its sum kept; not while something is typed.
    await page.keyboard.press('=');
    await page.waitForSelector('.calc', { timeout: 5000 });
    if ((await answer()) !== '36.25') throw new Error('not kept: ' + await answer());
    await page.click('.calcclose');
    await page.click('nav button[data-screen="status"]');
    await page.focus('#statusFind'); await page.keyboard.press('=');
    if (await page.locator('.calc').count()) throw new Error('= in a field opened it');
  } },
  { name: 'The phone: the calculator opens from Finances, above the tabs, with room for a thumb', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.click('#finances .calcopen', { timeout: 5000 });
    const box = await page.locator('.calc').boundingBox(), tabs = await page.locator('nav[aria-label="Screens"]').boundingBox(), key = await page.locator('.calckeys button').first().boundingBox();
    if (box.x < 0 || box.x + box.width > page.viewportSize().width || box.y + box.height > tabs.y) throw new Error(`the calculator ${JSON.stringify(box)}, the tabs ${JSON.stringify(tabs)}`);
    if (key.height < 44) throw new Error('a key ' + key.height + ' high');
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `calc-phone-${await page.evaluate(() => document.documentElement.dataset.theme || 'light')}.png`) }); }
  } },
  // The owner (Dec 23): drop anything, "drag a file onto the shelf and it goes to the right app".
  { name: 'Drop anything: a file dropped shows the app it goes to, one press adds it, and Library’s go to Library', screen: 'status',
    mock: { drop: { files: [], needsKey: true, immichUrl: 'http://localhost:8013' }, dropSays: { 'Lease 2027.pdf': { added: 0, had: 1 }, 'Broken.pdf': 'paperless-ngx has no folder to take files from: start it once' } }, run: async (page) => {
      const shot = shooter(page);
      const drop = (files, more = {}) => page.evaluate(([f, m]) => { const M = window.__MOCK; M.drop = { ...M.drop, ...m, files: [...M.drop.files, ...f] }; window.__emit('drop:files', M.drop); }, [files, more]);
      const file = (id, name, to, more = {}) => ({ id, name, size: 2_400_000, files: 0, to, wants: '', ...more });
      if (await page.locator('.dropbox').count()) throw new Error('open before anything was dropped');
      const [d, a] = await page.evaluate(() => ['.dropopen', '.askopen'].map((s) => document.querySelector('nav ' + s).getBoundingClientRect().toJSON()));
      const words = await page.evaluate(() => { const r = document.createRange(); r.selectNodeContents(document.querySelector('nav button[data-screen="settings"] > span')); return r.getBoundingClientRect().right; });
      if (d.right > a.left || Math.abs(a.y - d.y) > 1 || d.left < words + 4) throw new Error(`its button ${JSON.stringify([d, a, words])}`);
      // The narrowest sidebar: it leaves room for Settings' name.
      const clear = () => page.evaluate(() => { const r = document.createRange(); r.selectNodeContents(document.querySelector('nav button[data-screen="settings"] > span')); return [...document.querySelectorAll('nav #calcOpen button')].filter((b) => b.offsetWidth).map((b) => Math.round(b.getBoundingClientRect().left - r.getBoundingClientRect().right)); });
      await page.evaluate(() => { document.documentElement.style.setProperty('--side-w', '180px'); document.documentElement.classList.add('side-sized'); });
      const narrow = await clear();
      if (narrow.length !== 2 || narrow[0] < 4) throw new Error('in a narrow sidebar: ' + narrow);
      await page.evaluate(() => { document.documentElement.style.removeProperty('--side-w'); document.documentElement.classList.remove('side-sized'); });
      if ((await clear()).length !== 3) throw new Error('not back in the usual one');
      await page.click('nav .dropopen');
      await page.waitForSelector('.dropbox button:text-is("Choose files…")', { timeout: 5000 });
      await page.mouse.move(600, 200);
      await shot('drop-empty');
      const at = await page.locator('.dropbox').boundingBox(), view = page.viewportSize();
      if (Math.abs(view.width - at.x - at.width - 18) > 1 || Math.abs(view.height - at.y - at.height - 18) > 1) throw new Error('not in the corner: ' + JSON.stringify(at));
      await page.locator('.dropbox').press('Escape');
      if (await page.locator('.dropbox').count()) throw new Error('Escape left it open');
      // Dropped: the box comes by itself, each file with the app it goes to.
      await drop([file('d1', 'Lease 2027.pdf', ['paperless', 'library']), file('d2', 'Lake trip with a long name that goes on and on', ['immich-server', 'paperless'], { files: 214, size: 1_900_000_000 }),
        file('d3', 'Dune.epub', ['library']), file('d4', 'setup.exe', []), file('d5', 'Podcast.opml', [], { wants: 'Immich' }), file('d6', 'Broken.pdf', ['paperless', 'library'])]);
      await page.waitForSelector('.droplist li:nth-child(6)', { timeout: 5000 });
      const says = () => page.locator('.droplist li').evaluateAll((l) => l.map((x) => { const at = x.querySelector('.dropto'); return at.selectedOptions ? at.selectedOptions[0].textContent : at.textContent; }));
      if ((await says()).join() !== 'Paperless-ngx,Immich,Library,No app for it,Needs Immich,Paperless-ngx') throw new Error('where they go: ' + await says());
      if (await page.evaluate(() => window.dropSent)) throw new Error('sent before Add');
      // Immich's key first, once; one it doesn't know is said, and nothing goes.
      if (await page.locator('.dropbox button:has-text("Add ")').count()) throw new Error('Add with no key');
      await page.mouse.move(600, 200);
      await shot('drop-key');
      await page.evaluate(() => { window.__MOCK.clipboard = 'bad'; });
      await page.click('.dropbox button:text-is("Paste key")');
      await page.waitForSelector('.dropbox .askstart .bad:has-text("Immich doesn’t know that key")', { timeout: 5000 });
      if (await page.evaluate(() => window.dropSent)) throw new Error('sent with no key');
      // Another place for one, and one taken off.
      const where = page.locator('.droplist li:nth-child(6) select');
      if ((await where.locator('option').allInnerTexts()).join() !== 'Paperless-ngx,Library') throw new Error('where the last one can go');
      await where.selectOption('library');
      if ((await says()).at(-1) !== 'Library') throw new Error('it wasn’t moved');
      await where.selectOption('paperless');
      await shot('drop-badkey');
      await page.click('.droplist button[aria-label="Take setup.exe off"]');
      await page.waitForFunction(() => document.querySelectorAll('.droplist li').length === 5, null, { timeout: 5000 });
      await page.evaluate(() => { window.__MOCK.clipboard = ' the-key-from-immich '; window.__MOCK.dropWait = 400; });
      await page.click('.dropbox button:text-is("Paste key")');
      await page.waitForSelector('.droplist li:nth-child(2) .dropto:text-is("71 of 214")', { timeout: 5000 });
      await shot('drop-going');
      await page.waitForSelector('.dropbox button:has-text("Add 1 file")', { timeout: 8000 });
      if ((await says()).join() !== 'Already there,214 added,Waiting in Library,Needs Immich,Paperless-ngx') throw new Error('what became of them: ' + await says());
      if (!(await page.locator('.droplist li:nth-child(5) .bad:has-text("Paperless-ngx has no folder")').count())) throw new Error('not why the last one failed');
      if ((await page.locator('.dropbox').innerHTML()).includes('the-key-from')) throw new Error('the key is on the page');
      if (JSON.stringify(await page.evaluate(() => window.dropSent)) !== JSON.stringify([['Lease 2027.pdf', 'paperless'], ['Lake trip with a long name that goes on and on', 'immich-server'], ['Dune.epub', 'library'], ['Broken.pdf', 'paperless']])) throw new Error('sent ' + JSON.stringify(await page.evaluate(() => window.dropSent)));
      await page.mouse.move(600, 200);
      await shot('drop-done');
      await page.click('.droplist button[aria-label="Take Broken.pdf off"]');
      await page.click('.dropbox button:text-is("Open Library")', { timeout: 5000 });
      await page.waitForSelector('#tidy.active', { timeout: 5000 });
      if (await page.locator('.dropbox').count()) throw new Error('Open Library left the box open');
      // On Library's own page: straight to its list, with no box; a photo still asks.
      await drop([file('d7', 'Heat (1995).mkv', ['library'])]);
      await page.waitForFunction(() => window.dropSent.at(-1).join() === 'Heat (1995).mkv,library', null, { timeout: 5000 });
      await page.waitForTimeout(150);
      if (await page.locator('.dropbox').count()) throw new Error('the box opened over Library’s own list');
      await drop([file('d8', 'IMG_2.jpg', ['immich-server', 'paperless'])]);
      await page.waitForSelector('.dropbox .dropname:text-is("IMG_2.jpg")', { timeout: 5000 });
      if (await page.locator('.droplist li').count() !== 1) throw new Error('what was closed came back');
      await page.locator('.dropbox').press('Escape');
      if (await page.evaluate(() => window.__MOCK.drop.files.length)) throw new Error('closed, and it still waits');
      await page.keyboard.press('Meta+k'); await page.keyboard.type('add files');
      await page.waitForSelector('#palette [role=option]:has-text("Add files"), .palette [role=option]:has-text("Add files")', { timeout: 5000 });
    } },
  // The web page on an iPhone (the owner, Dec 24: "full feature parity across every platform"): the same box, from Home's menu.
  { name: 'On a phone, Add files: a photo and a paper picked there go to their apps, in parts; a film stays the Mac’s', screen: 'status', phone: ['companion', 'can-change'],
    mock: { addPlaces, addNeedsKey: true, addSays: { 'Lease 2027.pdf': { added: 0, had: 1 } } }, run: async (page) => {
      const shot = shooter(page);
      if (await page.locator('nav .dropopen').isVisible()) throw new Error('it’s in the bar at the bottom');
      await page.click('#statusMore');
      await page.click('#addFiles');
      await page.waitForSelector('.dropbox button:text-is("Choose files…")', { timeout: 5000 });
      if (await page.locator('.dropbox:has-text("this window")').count()) throw new Error('it speaks of the Mac’s window');
      const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.click('.dropbox button:text-is("Choose files…")')]);
      if (!chooser.isMultiple()) throw new Error('one file at a time');
      await chooser.setFiles(picked());
      await page.waitForSelector('.droplist li:nth-child(3)', { timeout: 5000 });
      await page.waitForSelector('.droplist li:has-text("Heat (1995).mkv") .dropto:text-is("Only on the Mac")', { timeout: 3000 });
      await shot('phone-add');
      // Immich's key, pasted once; then the photo in parts of the whole, in order, and nothing of the film.
      const paste = (text) => page.evaluate((t) => { const d = new DataTransfer(); d.setData('text/plain', t); document.querySelector('.dropbox .askstart').dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: d })); }, text);
      await paste('badbadbad');
      await page.waitForSelector('.dropbox .askline.bad:has-text("doesn’t know that key")', { timeout: 5000 });
      await paste('GOODgoodGOODgoodGOODgoodGOODgood1234');
      await page.waitForSelector('.droplist li:has-text("IMG_1.jpg") .dropto.ok:text-is("Added")', { timeout: 15000 });
      await page.waitForSelector('.droplist li:has-text("Lease 2027.pdf") .dropto.ok:text-is("Already there")', { timeout: 8000 });
      await shot('phone-added');
      const [parts, sent, dropped] = await page.evaluate(() => [window.addParts, window.addSent, window.dropSent]);
      const photo = parts.filter((p) => p.name === 'IMG_1.jpg');
      if (photo.length !== 3 || photo.reduce((at, p) => (p.at === at ? at + p.bytes : NaN), 0) !== 6_000_000) throw new Error('its parts: ' + JSON.stringify(photo));
      if (photo[0].id || photo[1].id !== 'up-IMG_1.jpg' || photo.some((p) => p.size !== 6_000_000)) throw new Error('not one file: ' + JSON.stringify(photo));
      if (JSON.stringify(sent) !== '[["up-IMG_1.jpg","immich-server"],["up-Lease 2027.pdf","paperless"]]') throw new Error('sent: ' + JSON.stringify(sent));
      if (dropped || parts.some((p) => p.name.includes('Heat'))) throw new Error('the film left the phone, or the Mac’s own box was asked');
    } },
  { name: 'On a phone, Add files: the link lost half-way goes on from there with the next press', screen: 'status', phone: ['companion', 'can-change'],
    mock: { addPlaces, addLost: 1 }, run: async (page) => {
      await page.click('#statusMore');
      await page.click('#addFiles');
      await page.setInputFiles('.dropbox input[type=file]', picked().slice(0, 1));
      await page.click('.dropbox button:text-is("Add 1 file")', { timeout: 5000 });
      await page.waitForSelector('.dropbad:has-text("can\'t be reached")', { timeout: 8000 });
      await page.click('.dropbox button:text-is("Add 1 file")');
      await page.waitForSelector('.droplist .dropto.ok:text-is("Added")', { timeout: 8000 });
      const parts = await page.evaluate(() => window.addParts);
      if (parts.length !== 3 || parts[1].at !== parts[0].bytes) throw new Error('it began again: ' + JSON.stringify(parts));
    } },
  { name: 'On an iPad, Add files: beside the calculator, and a file dropped on the page opens it', screen: 'status', phone: ['companion', 'can-change'],
    mock: { addPlaces }, run: async (page) => {
      await page.setViewportSize({ width: 820, height: 1180 });
      await page.waitForSelector('nav .dropopen', { state: 'visible', timeout: 5000 });
      const drop = () => page.evaluate(() => {
        const dt = new DataTransfer();
        dt.items.add(new File(['%PDF'], 'Lease 2027.pdf', { type: 'application/pdf' }));
        const over = new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt });
        document.querySelector('#tiles').dispatchEvent(over);
        document.querySelector('#tiles').dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt }));
        return over.defaultPrevented;
      });
      if (!(await drop())) throw new Error('the page doesn’t take a file');
      await page.waitForSelector('.dropbox .droplist li:has-text("Lease 2027.pdf")', { timeout: 5000 });
      // Taken off, the homelab is told nothing: none of it was sent.
      await page.click('.dropbox .dropoff');
      await page.waitForSelector('.droplist li', { state: 'detached', timeout: 3000 });
      if (await page.evaluate(() => window.addParts || window.addOff)) throw new Error('something was sent');
      await page.locator('.dropbox').press('Escape');
      // A device that only looks: no button, and a file dropped is left to the browser.
      await page.evaluate(() => document.documentElement.classList.remove('can-change'));
      if (await page.locator('nav .dropopen').isVisible()) throw new Error('a device that only looks has the button');
      if (await drop()) throw new Error('a device that only looks takes a file');
    } },
  { name: 'The phone: no Add files in Finances’ heading, which has room for one icon', screen: 'finances', phone: ['companion', 'finances', 'can-change'], run: async (page) => {
    await page.waitForSelector('#finances .calcopen', { timeout: 5000 });
    if (await page.locator('#finances .dropopen').count() || await page.locator('nav .dropopen').isVisible()) throw new Error('its button is on the phone');
  } },
  // The owner (Dec 23): a small AI helper beside the calculator, its key added "with no friction": one paste.
  { name: 'Ask: one paste adds a key, a question comes back added up here, and only its words are sent', screen: 'status',
    mock: { finances, ledger, askSays: { what: 'spent', from: '2000-01-01', to: '2099-12-31' } }, run: async (page) => {
      const shot = shooter(page);
      if (await page.locator('.askbox').count()) throw new Error('open before it was asked for');
      const [a, c] = await page.evaluate(() => ['.askopen', '.calcopen'].map((s) => document.querySelector('nav ' + s).getBoundingClientRect().toJSON()));
      if (a.right > c.left || Math.abs(a.y - c.y) > 1) throw new Error(`its button isn't beside the calculator's: ${JSON.stringify([a, c])}`);
      await page.click('nav .askopen');
      await page.waitForSelector('.askbox button:text-is("Paste key")', { timeout: 5000 });
      const at = await page.locator('.askbox').boundingBox(), view = page.viewportSize();
      if (Math.abs(view.width - at.x - at.width - 18) > 1 || Math.abs(view.height - at.y - at.height - 18) > 1) throw new Error('not in the corner: ' + JSON.stringify(at));
      // No Ollama here: it isn't offered.
      if (await page.locator('.askbox:has-text("Ollama")').count()) throw new Error('offers an Ollama that isn’t there');
      await shot('ask-start');
      await page.click('.askbox button:has-text("Get a key")');
      if ((await page.locator('.askbox [role=menuitem]').allInnerTexts()).join() !== 'Claude,OpenAI,Google') throw new Error('where to get a key');
      const menu = await page.locator('.askbox [role=menu]').boundingBox();
      if (menu.x < at.x - 1 || menu.x + menu.width > at.x + at.width + 1) throw new Error('the menu leaves the box: ' + JSON.stringify(menu));
      await shot('ask-get');
      await page.keyboard.press('Escape');
      if (!(await page.locator('.askbox').count())) throw new Error('Escape on the menu closed the box');
      // A key that doesn't work is said, and nothing else changes.
      await page.evaluate(() => { window.__MOCK.clipboard = 'sk-ant-bad'; });
      await page.click('.askbox button:text-is("Paste key")');
      await page.waitForSelector('.askbox .bad:text-is("That key doesn’t work")', { timeout: 5000 });
      await shot('ask-bad');
      await page.evaluate(() => { window.__MOCK.clipboard = ' sk-ant-example '; });
      await page.click('.askbox button:text-is("Paste key")');
      await page.waitForSelector('.askbox input[aria-label="Ask about your money"]', { timeout: 5000 });
      await page.waitForSelector('.askbox .askwho:has-text("Claude")', { timeout: 5000 });
      if (await page.locator('.askbox button:text-is("Paste key")').count()) throw new Error('still asks for a key');
      if ((await page.locator('.askbox').innerHTML()).includes('sk-ant')) throw new Error('the key is on the page');
      await page.waitForSelector('.askbox .asktries button', { timeout: 5000 });
      await page.waitForFunction(() => document.activeElement?.matches('.askbox .askfield'), null, { timeout: 5000 });
      await page.mouse.move(600, 200);
      await shot('ask-empty');
      await page.fill('.askbox .askfield', 'How much have I spent?');
      await page.keyboard.press('Enter');
      await page.waitForSelector('.askbox .askfig', { timeout: 5000 });
      if (!/^\$[\d,]+\.\d\d$/.test(await page.innerText('.askbox .askfig'))) throw new Error('the figure: ' + await page.innerText('.askbox .askfig'));
      await shot('ask-answer');
      const sent = await page.evaluate(() => window.asked);
      if (sent.length !== 1 || sent[0].length !== 2 || sent[0][0] !== 'How much have I spent?' || !sent[0][1].length || sent[0][1].some((x) => typeof x !== 'string' || /\d{2}/.test(x))) throw new Error('sent ' + JSON.stringify(sent));
      // A list, then one it can't answer.
      await page.evaluate(() => { window.__MOCK.askSays = { what: 'largest', from: '2000-01-01', to: '2099-12-31' }; });
      await page.fill('.askbox .askfield', 'Biggest?'); await page.keyboard.press('Enter');
      await page.waitForSelector('.askbox .asklist li', { timeout: 5000 });
      if (await page.locator('.askbox .askfig').count()) throw new Error('the last figure stays over a list');
      await shot('ask-list');
      // Against the time before it: this month, with last month's same days.
      const month = await page.evaluate(() => { const d = new Date(), iso = (x) => `${x.getFullYear()}-${String(x.getMonth() + 1).padStart(2, '0')}-${String(x.getDate()).padStart(2, '0')}`; return { from: iso(new Date(d.getFullYear(), d.getMonth(), 1)), to: iso(d) }; });
      await page.evaluate((m) => { window.__MOCK.askSays = { what: 'spent', categories: ['Eating out'], compare: true, ...m }; }, month);
      await page.fill('.askbox .askfield', 'More on eating out than last month?'); await page.keyboard.press('Enter');
      await page.waitForSelector('.askbox:has-text("Eating out · ")', { timeout: 5000 });
      await shot('ask-compare');
      await page.evaluate(() => { window.__MOCK.askSays = { what: 'other' }; });
      await page.fill('.askbox .askfield', 'Should I buy a boat?'); await page.keyboard.press('Enter');
      await page.waitForSelector('.askbox:has-text("Only what you spent or earned")', { timeout: 5000 });
      if (await page.locator('.askbox .asklist').count()) throw new Error('the last list stays');
      await page.evaluate(() => { window.__MOCK.askFails = 'this month’s limit is reached'; });
      await page.fill('.askbox .askfield', 'And now?'); await page.keyboard.press('Enter');
      await page.waitForSelector('.askbox .bad:text-is("This month’s limit is reached")', { timeout: 5000 });
      // Who answers: the month, its limit, and the key's way out.
      await page.click('.askbox .askwho');
      await page.waitForSelector('.askbox .menufoot:has-text("asked this month, about $0.01")', { timeout: 5000 });
      await shot('ask-who');
      await page.click('.askbox [role=menuitem]:has-text("Stop at $1 a month")');
      await page.click('.askbox .askwho');
      await page.click('.askbox [role=menuitem]:has-text("✓ Stop at $1 a month")', { timeout: 5000 });
      await page.click('.askbox .askwho');
      await page.click('.askbox [role=menuitem]:text-is("Remove the key")');
      await page.waitForSelector('.askbox button:text-is("Paste key")', { timeout: 5000 });
      await page.locator('.askbox').press('Escape');
      if (await page.locator('.askbox').count()) throw new Error('Escape left it open');
      await page.keyboard.press('Meta+k'); await page.keyboard.type('ask about');
      await page.locator('[role=option]:has-text("Ask about your money")').first().click({ timeout: 5000 });
      await page.waitForSelector('.askbox', { timeout: 5000 });
    } },
  { name: 'Ask: this machine’s Ollama needs no key and shows no cost, and a clipboard that can’t be read gets a field', screen: 'status',
    mock: { finances, ledger, ask: { ollama: true } }, run: async (page) => {
      const shot = shooter(page);
      await page.click('nav .askopen');
      await page.click('.askbox button:text-is("Paste key")', { timeout: 5000 });
      await page.waitForSelector('.askbox input[type=password]', { timeout: 5000 });
      await shot('ask-field');
      await page.click('.askbox button:has-text("Or use Ollama here")');
      await page.click('.askbox .askwho:has-text("Ollama")', { timeout: 5000 });
      const menu = await page.innerText('.askbox [role=menu]');
      if (/\$/.test(menu) || !menu.includes('Use a key instead')) throw new Error('Ollama’s menu: ' + menu);
    } },
  { name: 'Ask about private Finances: locked with them, the answer gone too', screen: 'finances', phone: ['companion', 'finances'],
    mock: { finances, ledger, person: 'anna', passkey: true, ask: { with: 'claude', name: 'Claude' }, askSays: { what: 'spent', from: '2000-01-01', to: '2099-12-31' } }, run: async (page) => {
      const shot = shooter(page);
      await makePrivate(page);
      await page.click('#finances .calcopen', { timeout: 5000 });
      await page.click('.calc .calcask');
      await page.locator('.askbox .asktries button').first().click({ timeout: 5000 });
      await page.waitForSelector('.askbox .askfig', { timeout: 5000 });
      // Who answers, and nothing of what it costs: that's whoever pays for the key.
      if (await page.locator('.askbox button.askwho').count()) throw new Error('a member may change who answers');
      await page.click('nav button[data-screen="status"]');
      await page.waitForSelector('.askbox:has-text("Finances are locked") button:text-is("Unlock")', { timeout: 5000 });
      if (/\$\d/.test(await page.innerText('.askbox'))) throw new Error('the answer outlived the lock');
      await shot('ask-locked');
      await page.click('.askbox button:text-is("Unlock")');
      await page.waitForSelector('#finances.active', { timeout: 5000 });
    } },
  { name: 'Ask on the phone: opens from the calculator in Finances, above the tabs, with room for a thumb; not on a device without Finances', screen: 'finances', phone: ['companion', 'finances', 'can-change'],
    mock: { finances, ledger, ask: { with: 'claude', name: 'Claude' }, askSays: { what: 'categories', from: '2000-01-01', to: '2099-12-31' } }, run: async (page) => {
      const shot = shooter(page);
      if (await page.locator('nav :is(.askopen, .calcopen)').filter({ visible: true }).count()) throw new Error('the sidebar’s buttons are in the tab bar');
      await page.click('#finances .calcopen', { timeout: 5000 });
      await page.click('.calc .calcask');
      await page.waitForSelector('.askbox .asktries button', { timeout: 5000 });
      if (await page.locator('.calc, #finances .askopen').count()) throw new Error('the calculator stays open under it, or its icon is in the heading too');
      const box = await page.locator('.askbox').boundingBox(), tabs = await page.locator('nav[aria-label="Screens"]').boundingBox(), field = await page.locator('.askbox .askfield').boundingBox();
      if (box.x < 0 || box.x + box.width > page.viewportSize().width || box.y + box.height > tabs.y) throw new Error(`the box ${JSON.stringify(box)}, the tabs ${JSON.stringify(tabs)}`);
      if (field.height < 44) throw new Error('the field is ' + field.height + ' high');
      await page.locator('.askbox .asktries button').first().click();
      await page.waitForSelector('.askbox .asklist li', { timeout: 5000 });
      await shot('ask-phone');
      await page.keyboard.press('Escape');
      await page.click('#finances .calcopen');
      await page.waitForSelector('.calc .calcask');
      await shot('ask-phone-calc');
      await page.evaluate(() => document.documentElement.classList.remove('finances'));
      if (await page.locator('.askopen').filter({ visible: true }).count()) throw new Error('its button shows where Finances doesn’t');
    } },
  // The owner (Dec 19): the background job's card flipped between a big white card and a small grey one while Update all
  // ran, hidden. One look and size now, hovered or not, ticking or done; a hover only tints it; no "Show it" tooltip.
  { name: "The background job's card keeps one size and look while it runs, hovered or not, and once done", screen: 'status',
    mock: { homelabDelay: 6000, jobApps: { 'update-all': ['navidrome', 'vikunja'] } }, run: async (page) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.click('button:text-is("Update apps")');
    await page.click('#cliActions button:text-is("Update all")', { timeout: 8000 });
    await page.click('#cliActions button:text-is("Hide")', { timeout: 5000 });
    await page.waitForSelector('#bgJob .bgopen', { timeout: 5000 });
    const look = () => page.$eval('#bgJob .bgopen', (b) => { const r = b.getBoundingClientRect(), c = getComputedStyle(b), t = getComputedStyle(b.querySelector('.bgtitle'));
      return { box: `${Math.round(r.x)},${Math.round(r.y)},${Math.round(r.width)}x${Math.round(r.height)}`, style: `${c.padding} ${c.fontSize} ${t.fontSize}/${t.fontWeight} ${c.borderTopWidth} ${c.borderTopColor} ${c.borderRadius}`, bg: c.backgroundColor }; });
    if (await page.getAttribute('#bgJob .bgopen', 'title')) throw new Error('the card still has a tooltip');
    const first = await look();
    const seen = [first];
    for (let i = 0; i < 4; i++) {
      await page.hover('#bgJob .bgopen'); await page.waitForTimeout(250); seen.push(await look());
      await page.mouse.move(700, 400); await page.waitForTimeout(250); seen.push(await look());
    }
    await page.waitForSelector('#bgJob .bgjob.done', { timeout: 20000 });
    seen.push(await look());
    for (const s of seen) {
      if (s.box !== first.box) throw new Error(`the card moved or changed size: ${s.box}, was ${first.box}`);
      if (s.style !== first.style) throw new Error(`the card changed its look: ${s.style}, was ${first.style}`);
    }
    // A hover tints it, a little; it never turns another colour family (the sidebar's grey).
    const tints = new Set(seen.map((s) => s.bg));
    if (tints.size > 2) throw new Error('more than one hover tint: ' + [...tints].join(' | '));
  } },
  // The owner (Dec 19, 0.63.3): "jumpy kinda all over when navigating". On the Mac, Settings drew the sidebar's three and
  // the page about 35px higher than Home did: the window's frame itself had scrolled (WebKit gave the sidebar a little
  // more than the window, and a focus or scrollIntoView scrolled it). Only the page and the sidebar's list scroll now.
  { name: "The window's frame stays put from screen to screen, a Mac", screen: 'status', run: async (page) => {
    const frame = () => page.evaluate(() => {
      const r = (sel) => { const b = document.querySelector(sel).getBoundingClientRect(); return [b.left, b.top, b.width].map(Math.round).join(','); };
      const se = document.scrollingElement, nav = document.querySelector('nav[aria-label="Screens"]');
      return { three: r('nav > button[data-screen="status"]') + ' ' + r('nav > button[data-screen="finances"]'), main: r('main'), scrolled: [se.scrollTop, document.body.scrollTop, nav.scrollTop].join(',') };
    });
    if (!(await page.evaluate(() => document.documentElement.classList.contains('os-mac')))) throw new Error('not drawn as a Mac');
    const first = await frame();
    const visit = [['Library', 'nav > button[data-screen="tidy"]'], ['Finances', 'nav > button[data-screen="finances"]'], ['Settings', 'nav > button[data-screen="settings"]'],
      ['Settings › Storage', '#settingsNav .pagebtn[data-page="Storage"]'], ['Settings › Setup', '#settingsNav .pagebtn[data-page="Setup"]'], ['Home', 'nav > button[data-screen="status"]']];
    for (const [name, sel] of visit) {
      await page.click(sel, { timeout: 5000 });
      await page.waitForTimeout(400);
      const now = await frame();
      if (JSON.stringify(now) !== JSON.stringify(first)) throw new Error(`${name} moved the frame: ${JSON.stringify(now)}, Home ${JSON.stringify(first)}`);
    }
    // Whatever a browser engine makes of the sidebar's height, its frame can't be scrolled: grown taller than the window,
    // and asked to scroll by a focus and by script, the three stay where they were.
    await page.click('nav > button[data-screen="settings"]');
    await page.evaluate(() => {
      const tall = (into) => { const d = document.createElement('div'); d.className = 'zz-tall'; d.tabIndex = -1; d.style.cssText = 'height:2000px;flex:none'; into.append(d); return d; };
      const nav = document.querySelector('nav[aria-label="Screens"]');
      const a = tall(nav), b = tall(document.body);
      nav.scrollTop = 40; document.body.scrollTop = 40; document.scrollingElement.scrollTop = 40; window.scrollTo(0, 40);
      a.scrollIntoView(); b.focus();
    });
    const pushed = await page.evaluate(() => [document.scrollingElement.scrollTop, document.body.scrollTop, document.querySelector('nav[aria-label="Screens"]').scrollTop].join(','));
    if (pushed !== '0,0,0') throw new Error(`the frame scrolled (page, body, sidebar): ${pushed}`);
  } },
  ...mirrorSmokes,
  // A part that throws while drawing shows one line with Try again, never a blank page that stays so (the owner, Dec 19:
  // Library went black after a resize and wouldn't come back). Here Library's record has a broken entry; the rest of
  // the app still works, and once the record reads well again, picking a section draws Library whole.
  { name: 'A page that fails to draw says so, and comes back', screen: 'status', run: async (page) => {
    await page.evaluate(() => { window.__good = window.__MOCK.tidy; window.__MOCK.tidy = { ...window.__good, needs: [null] }; });
    await page.click('nav [data-screen="tidy"]', { timeout: 5000 });
    const note = page.locator('#tidy .guardnote[role="alert"]');
    await note.waitFor({ timeout: 5000 });
    if (!/Couldn’t show this/.test(await note.textContent())) throw new Error('no words on the note: ' + await note.textContent());
    if (!/TypeError/.test(await note.locator('.bad').getAttribute('title') || '')) throw new Error('the error not on hover');
    if (await page.locator('#tidy .tidybody').count()) throw new Error('a half-drawn Library left beside the note');
    await page.click('nav [data-screen="status"]');
    await page.waitForSelector('#status.active #statusFind', { timeout: 5000 });
    if (await page.locator('#status .guardnote').count()) throw new Error('Home caught Library\'s error');
    // Back on Library with the record still broken: the note again, not a loop and not a blank page.
    await page.click('nav [data-screen="tidy"]');
    await note.waitFor({ timeout: 5000 });
    // Check again (⌘R) once the record reads well: Library whole, no restart.
    await page.evaluate(() => { window.__MOCK.tidy = window.__good; window.runtime.EventsEmit('refresh'); });
    await page.waitForSelector('#tidy .tidybody', { timeout: 5000 });
    if (await note.count()) throw new Error('the note stayed once Library could be drawn');
  } },
  // On a device that only looks, and a wall screen, no Check now: it runs on the computer, as a change does.
  ...[['a device that only looks', ['companion']], ['a wall screen', ['companion', 'can-change', 'kiosk']]].map(([who, phone]) => ({ name: `Check now is not on ${who}`, screen: 'status', phone, run: async (page) => {
    await page.waitForSelector('#statusApps', { timeout: 8000 });
    if (await page.locator('#checkNow:visible').count()) throw new Error('Check now on ' + who);
  } })),

  // The owner, 0.49.2: Pause updates sat in This machine, stretched past the card's edge. On the computer it is in More…
  // beside Update apps, and never in the machine card, whichever card shows (This Mac, or This machine before Setup's
  // facts are read); the card holds the free space and its bars. The web page has More… too (home-phone.mjs).
  ...[['with Setup read', {}, '#statusMac'], ['before Setup is read', { healthFails: true, machine: { free: 52e9, total: 494e9, memory: 17179869184, power: 'plugged', keptAwake: true } }, '#statusMachine']].map(([when, mock, card]) => ({
    name: `Home: Pause updates is in More…, not in the machine card (${when})`, screen: 'status', mock: { statusOpen: '', ...mock }, run: async (page) => {
      await page.waitForSelector(card, { timeout: 5000 });
      const inCard = await page.locator('#statusMac button, #statusMachine button').filter({ hasText: /Pause updates|Resume updates/ }).count();
      if (inCard !== 0) throw new Error(`${inCard} Pause updates in the machine card`);
      if ((await page.textContent('#pauseUpdates')).trim() !== 'Pause updates') throw new Error('More… has no Pause updates');
      await assertCleanLayout(page);
    } })),
  ...[['the computer', undefined], ['a phone', ['companion', 'can-change']]].map(([on, phone]) => ({ name: `Status: no category's line is cut short, on ${on}`, screen: 'status', phone, mock: { statusOpen: '' }, run: async (page) => {
    await page.waitForSelector('#statusPanelCard .ovrow', { timeout: 5000 });
    const cut = await page.$$eval('#statusPanelCard .ovname .muted', (ls) => ls.filter((l) => l.scrollWidth > l.clientWidth + 1).map((l) => l.textContent));
    if (cut.length) throw new Error('cut short: ' + cut.join(' | '));
  } })),
  ...[['the computer', undefined], ['a phone', ['companion', 'can-change']]].map(([on, phone]) => ({ name: `All apps: what each app to add does is said whole or not at all, on ${on}`, screen: 'status', phone, run: async (page) => {
    await page.evaluate(() => window.__emit('navigate', 'choose'));
    await page.waitForSelector('#statusPart .cattile.toadd .catname', { timeout: 5000 });
    const cut = await page.$$eval('#statusPart .cattile.toadd .catline', (ls) => ls.filter((l) => l.scrollWidth > l.clientWidth + 1 || l.scrollHeight > l.clientHeight + 1).map((l) => l.textContent));
    if (cut.length) throw new Error(`${cut.length} cut short: ` + cut.slice(0, 3).join(' | '));
    // Every one says it: a tile on the computer, a row on a phone (whose narrow tiles once hid it).
    const hidden = await page.$$eval('#statusPart .cattile.toadd .catline', (ls) => ls.filter((l) => !l.checkVisibility()).length);
    if (hidden) throw new Error(`${hidden} descriptions hidden on ${on}`);
  } })),
  // Every pop-up whole, in sight and on top (the owner, Nov 25: "hunt for this across the application"): every menu behind
  // a button, every hover card and the right-click menus, on each screen, at 1280×800 and in a small window at text size
  // 1.5 (html's zoom once put every hover card 150px off), and on the phone: each item hit-tested where it shows.
  ...['status', 'app:vikunja', 'backups', 'settings', 'setup', 'finances', 'tidy'].flatMap((screen) => [[1280, 800, '1'], [860, 560, '1.5']].map(([w, h, z]) => ({ name: `Every pop-up on ${screen} opens whole, in sight and on top, ${w}×${h} at text size ${z}`, screen, run: async (page) => {
    await page.setViewportSize({ width: w, height: h });
    await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), z);
    await page.waitForTimeout(300);
    const out = await page.evaluate(popupsWhole);
    if (out.length) throw new Error([...new Set(out)].join(' | '));
  } }))),
  ...['status', 'finances', 'app:vikunja'].map((screen) => ({ name: `Every pop-up on ${screen} opens whole, in sight and on top, on the phone`, screen, phone: ['companion', 'finances'], run: async (page) => {
    const out = await page.evaluate(popupsWhole);
    if (out.length) throw new Error([...new Set(out)].join(' | '));
  } })),
  // Undo is found by what a line was (its action), not its words: a swap and a books apply
  // worded differently still offer theirs, and run the right Undo.
  ...[
    ['the swap', { kind: 'music', action: 'finalize', text: 'Your cleaned library is in' }, (t) => t, 'Put the old library back?', 'Put it back', ['music', 'undo', [], true]],
    ['a books apply', { kind: 'books', action: 'apply', text: 'Your books were tidied' },
      (t) => ({ ...t, libraries: t.libraries.map((l) => (l.kind === 'books' ? { ...l, last: { ...l.last, apply: tidyRun('apply', 0.5, { changed: 2, covers: 1 }) } } : l)) }),
      'Undo the last apply?', 'Undo', ['books', 'undo', [], true]],
  ].map(([what, line, lib, title, yes, runs]) => ({ name: `Tidy Up: Undo is offered on ${what} whose line is worded differently`, screen: 'tidy',
    mock: { tidy: lib({ ...tidy, activity: [{ at: tidyAt(0.5), sub: '', ...line }] }) }, run: async (page) => {
    await tidyHistory(page);
    await page.click(`#tidy .tidydone li:has-text("${line.text}") button:text-is("Undo")`, { timeout: 5000 });
    await page.waitForSelector(`#tidySheet:not([hidden]) h2:text-is("${title}")`, { timeout: 5000 });
    await page.click(`#tidySheet button:text-is("${yes}")`);
    await page.waitForFunction(() => (window.__MOCK.tidyRuns || []).length === 1, null, { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.tidyRuns[0]);
    if (JSON.stringify(ran) !== JSON.stringify(runs)) throw new Error(`ran: ${JSON.stringify(ran)}`);
  } })),
  // A job started yesterday says so: "Started yesterday at 3:04 AM", never a bare "Started
  // at 3:04 AM" that reads as this morning; and one that stopped part-way says when it started, which it never did.
  ...[
    ['a job started elsewhere yesterday says yesterday', { lock: { pid: 4242, kind: 'movies', action: 'collect', start: tidyYesterday(), flags: [] } }, '#tidyRunning', 'Movies'],
    ['a job that stopped part-way says when it started', { stale: { pid: 4242, kind: 'music', action: 'finalize', start: tidyYesterday() } }, '#tidyStale', ''],
  ].map(([what, extra, card, tab]) => ({ name: `Tidy Up: ${what}`, screen: 'tidy', mock: { tidy: { ...tidy, ...extra } }, run: async (page) => {
    if (tab) await tidyTab(page, tab);
    await page.waitForSelector(card, { timeout: 5000 });
    const text = await page.textContent(card);
    if (!/Started yesterday at 3:04(\s| )?AM/i.test(text) && !/Started yesterday at 03:04/.test(text)) throw new Error(`it says: ${text}`);
  } })),
  // Everything done but a step that can wait: the count says so, not just "18 of 18 done" under Finish setting up
  // (the owner's screenshot, Nov 12).
  // DEV-12: what can wait is the optional stage, said as such.
  { name: 'Setup: all done but one optional step says it is optional', screen: 'setup', mock: { setup: setup.map((s) => (s.id === 'backups' ? { ...s, state: 'todo', later: true } : { ...s, state: 'done' })) }, run: async (page) => {
    await page.waitForSelector('#checkCount:not(:empty)', { timeout: 5000 });
    const count = (await page.textContent('#checkCount')).trim();
    if (!/^\d+ of \d+ done · 1 optional$/.test(count)) throw new Error(`the count: ${count}`);
  } },
  { name: 'Backups: pick where they go', screen: 'setup', mock: { setup: setup.map((s) => (s.id === 'backups' ? { ...s, state: 'todo', run: undefined, choices: [{ label: 'Use Proton Drive', run: [['duplicati', 'destination', '/p', '--apply']] }, { label: 'Use the Backup drive', run: [['duplicati', 'destination', '/Volumes/Backup/Homelab Backups', '--apply']] }] } : s)) }, run: async (page) => {
    // Backups leave this machine can wait: its choices show under Can wait › Show.
    if (await page.isVisible('#toggleLater')) await page.click('#toggleLater');
    await page.waitForSelector('#checklist button.choice:has-text("Use the Backup drive")', { timeout: 5000 });
    await page.click('#checklist button.choice:has-text("Use the Backup drive")');
    await page.waitForFunction(() => !document.querySelector('#checklist button.choice'), null, { timeout: 5000 });
  } },
  { name: 'Install OrbStack, then open it', screen: 'setup', mock: { host: { ...host, runtimeOK: false, runtimeInstalled: false, runtimeDownload: 'https://orbstack.dev/download', runtimeHint: 'brew install --cask orbstack' } }, run: async (page) => {
    await page.waitForSelector('#runtimeCard:has-text("Install OrbStack")', { timeout: 5000 });
    await page.waitForSelector('#getRuntime');
  } },
  { name: 'Open OrbStack when it is installed', screen: 'setup', mock: { host: { ...host, runtimeOK: false, runtimeInstalled: true } }, run: async (page) => {
    await page.click('#startRuntime');
    await page.waitForSelector('#runtimeCard', { state: 'hidden', timeout: 9000 });
  } },
  // No container runtime yet, as each system has it: the card says how in
  // that system's own way. Dragging to Applications is the Mac's alone, and
  // SteamOS, whose system takes no install, is pointed to Set up Docker for
  // me (a step of the checklist, once the homelab is made).
  ...[['MacIntel', 'macOS', 'OrbStack', 'brew install --cask orbstack', 'https://orbstack.dev/download'], ['Win32', 'Windows', 'Docker Desktop', 'install Docker Desktop with the WSL 2 backend (winget install Docker.DockerDesktop)', 'https://www.docker.com/products/docker-desktop/'], ['Linux x86_64', 'Linux', 'Docker Engine', 'install Docker Engine and the compose plugin (https://docs.docker.com/engine/install/), then add yourself to the docker group', 'https://docs.docker.com/engine/install/'], ['Linux x86_64', 'SteamOS', 'Docker', 'Setup › Set up Docker for me (homelab runtime install --apply): Docker in your home folder, run as you, kept across SteamOS updates', '']].map(([platform, os, runtime, hint, download]) => ({ name: `First run on ${os} with no ${runtime}: the card says how there`, screen: 'setup', mock: { platform, host: { ...host, os, runtime, runtimeOK: false, runtimeInstalled: false, runtimeHint: hint, runtimeDownload: download, rootOK: false, root: '', disks: [], kit: true, newRoot: '/home/you/Homelab' } }, run: async (page) => {
    await page.waitForSelector('#runtimeCard:not([hidden])', { timeout: 5000 });
    const text = await page.textContent('#runtimeCard');
    if (/undefined/.test(text)) throw new Error('the card says "undefined": ' + text);
    if (os !== 'macOS' && /Applications/.test(text)) throw new Error(`${os} is told to drag it to Applications: ${text}`);
    if (os === 'SteamOS' && !/Set up Docker for me/.test(text)) throw new Error('SteamOS is not pointed to Set up Docker for me: ' + text);
  } })),
  // Before the homelab's folder exists nothing on the checklist can run
  // (its steps are read from a .env that is not there yet), so none of it
  // shows, nor a count in the sidebar: the first thing to do is the folder.
  // Once it is made, the checklist comes.
  { name: 'First run: no checklist before the homelab is made', screen: 'setup', mock: { host: { ...host, runtimeOK: false, runtimeInstalled: true, rootOK: false, root: '', disks: [], kit: true, newRoot: '/Users/you/Homelab' } }, run: async (page) => {
    await page.waitForSelector('#newHomelab:has-text("/Users/you/Homelab")', { timeout: 5000 });
    await page.waitForTimeout(500); // the steps are in by now
    const shown = await page.evaluate(() => ['checklist', 'checkTitle', 'runAll'].filter((id) => {
      const e = document.getElementById(id);
      return e && !e.closest('[hidden]') && e.getClientRects().length > 0;
    }));
    if (shown.length) throw new Error('shown before the homelab is made: ' + shown.join(', '));
    const count = (await page.textContent('#setupCount')).trim();
    if (count) throw new Error(`the sidebar counts ${count} steps before the homelab is made`);
    if (!(await page.isVisible('#checkWait'))) throw new Error('nothing says the steps come once the homelab is made');
    await page.click('#createHomelab');
    await page.waitForSelector('#checklist li', { state: 'visible', timeout: 5000 });
    if (await page.isVisible('#checkWait')) throw new Error('the wait note stays once the homelab is made');
  } },
  // DEV-07: an error stays while the pointer is on it, goes 3 seconds after it leaves, and its × closes it at once.
  { name: 'An error waits while it is pointed at, and its × closes it', screen: 'setup', mock: {
    setup: [{ id: 'backups', title: 'Back up to a drive', why: 'A copy of everything on a drive of its own.', state: 'todo', run: [['backup', 'setup', '--apply']], runLabel: 'Set up backups' }],
    runFails: { backups: 'the backup drive /Volumes/Backup is not plugged in' },
  }, run: async (page) => {
    await page.click('#checklist button:has-text("Set up backups")', { timeout: 5000 });
    await page.waitForSelector('#error:not([hidden])', { timeout: 5000 });
    if ((await page.textContent('#errorText')) !== 'the backup drive /Volumes/Backup is not plugged in') throw new Error(`its words: ${await page.textContent('#errorText')}`);
    // Its bar stops with it: "Working…" went on moving beside Done.
    await page.waitForSelector('#setupProgress.failed .step:text-is("Didn\'t finish")', { timeout: 3000 });
    if (await page.locator('#setupProgress.busy').count()) throw new Error('its bar still moves');
    await page.hover('#errorText');
    await page.waitForTimeout(7000); // past the 6 seconds it shows for
    if (await page.isHidden('#error')) throw new Error('it went while pointed at');
    await page.mouse.move(5, 5);
    await page.waitForSelector('#error', { state: 'hidden', timeout: 4000 });
    await page.click('#checklist button:has-text("Set up backups")');
    await page.waitForSelector('#error:not([hidden])', { timeout: 5000 });
    await page.click('#errorClose');
    await page.waitForSelector('#error', { state: 'hidden', timeout: 500 });
  } },
  // A step that fails: why it failed, and what to do now, stay on the
  // screen after the red bar has gone (it goes after 6 seconds), beside
  // the step, not only in a log folded under Show details.
  { name: 'First run: a failed step still says why, and what next', screen: 'setup', mock: {
    setup: [{ id: 'backups', title: 'Back up to a drive', why: 'A copy of everything on a drive of its own.', state: 'todo', run: [['backup', 'setup', '--apply']], runLabel: 'Set up backups' }],
    runFails: { backups: 'the backup drive /Volumes/Backup is not plugged in' },
  }, run: async (page) => {
    await page.click('#checklist button:has-text("Set up backups")', { timeout: 5000 });
    await page.waitForSelector('#error:not([hidden])', { timeout: 5000 });
    await page.waitForTimeout(6500); // the red bar has gone
    const row = (await page.textContent('#checklist li:has-text("Back up to a drive")')).replace(/\s+/g, ' ');
    if (!row.includes('the backup drive /Volumes/Backup is not plugged in')) throw new Error('once the red bar has gone, the step does not say why it failed: ' + row);
    if (!/Set up backups again/.test(row)) throw new Error('the step does not say what to do next: ' + row);
    await page.click('#checklist button:has-text("Set up backups")');
    await page.waitForSelector('#checklist li:has-text("Back up to a drive") .failed', { state: 'detached', timeout: 2000 });
  } },
  // The visual lift: a step is its name and its buttons; what it gives you is a click on its chevron away.
  { name: 'Setup: a step is one line, its why behind the chevron', screen: 'setup', run: async (page) => {
    await page.waitForSelector('#checklist li.todo .title', { timeout: 5000 });
    if (await page.locator('#checklist li .body > .sub').count()) throw new Error('a step still explains itself before it is asked');
    const step = page.locator('#checklist li.todo').first();
    await step.locator('.more').click();
    await step.locator('.sub').first().waitFor({ timeout: 2000 });
    await step.locator('.more').click();
    await step.locator('.sub').first().waitFor({ state: 'detached', timeout: 2000 });
  } },
  // What a step gives you, and why it failed and what next, are read in full: before, each was cut to one line with
  // "…" (in an 860px window, every step's), and what to press next after a failure went with it. In a normal window,
  // and in a narrow one with big text.
  { name: 'First run: a failed step says why in full, not cut off', screen: 'setup', mock: {
    setup: [{ id: 'backups', title: 'Back up to a drive', why: 'A copy of everything on a drive of its own, made every night while you sleep, and checked each week.', state: 'todo', run: [['backup', 'setup', '--apply']], runLabel: 'Set up backups' }],
    runFails: { backups: 'the backup drive /Volumes/Backup is not plugged in, or is formatted for Windows (NTFS) and this computer can only read it' },
  }, run: async (page) => {
    await page.click('#checklist button:has-text("Set up backups")', { timeout: 5000 });
    const line = page.locator('#checklist li:has-text("Back up to a drive") .failed');
    await line.waitFor({ timeout: 5000 });
    for (const [w, zoom] of [[1280, '1'], [860, '1.5']]) {
      await page.setViewportSize({ width: w, height: 800 });
      await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
      const cut = await page.$$eval('#checklist li .body > .sub', (es) => es.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent.trim()));
      if (cut.length) throw new Error(`at ${w}px, text ${zoom}×, cut off: ${cut.join(' | ')}`);
    }
  } },
  // Once the homelab is made with no apps yet, the Welcome's picks come next (DEV-10), not Setup's checklist.
  { name: 'First run: once the homelab is made, the Welcome', screen: 'setup', mock: { status: { ...status, apps: [] }, host: { ...host, rootOK: false, root: '', disks: [], kit: true, newRoot: '/Users/you/Homelab' } }, run: async (page) => {
    await page.waitForSelector('#newHomelab:has-text("/Users/you/Homelab")', { timeout: 5000 });
    await page.click('#createHomelab');
    await page.waitForSelector('#welcome.active #welcomeStarters .starter', { timeout: 5000 });
    if (await page.isVisible('#setup.active')) throw new Error('Setup stays on the screen once the homelab is made');
  } },
  { name: 'Setup says nothing of first apps once there are apps', screen: 'setup', run: async (page) => {
    await page.waitForSelector('#checklist li', { state: 'visible', timeout: 5000 });
    await page.waitForTimeout(500);
    if (await page.isVisible('#firstApps')) throw new Error('first apps offered with apps already running');
  } },
  // DEV-11: a Mac with Homebrew and no OrbStack installs it with one click; without Homebrew, the download walk-through.
  { name: 'Install OrbStack with Homebrew: one click', screen: 'setup', mock: { host: { ...host, runtimeOK: false, runtimeInstalled: false, brew: true, runtimeDownload: 'https://orbstack.dev/download' }, setup: noEngineSteps }, run: async (page) => {
    await page.waitForSelector('#runtimeCard #installRuntime:text-is("Install OrbStack")', { timeout: 5000 });
    if (await page.locator('#runtimeCard ol').count()) throw new Error('the download steps show beside the one-click install');
    // A step still to do is named for what to do, not for how things are once it's done.
    await page.waitForSelector('#checklist li:has(.title:text-is("Install OrbStack"))');
    await page.waitForSelector('#checklist li:has(.title:text-is("Start the homelab"))');
    if (await page.locator('#checklist .title:has-text("OrbStack is running")').count()) throw new Error('OrbStack is running, said while it is not');
    if (await page.locator('#checklist .title:has-text("homelab is started")').count()) throw new Error('The homelab is started, said while it is not');
    if (await page.locator('#checklist button:has-text("Install OrbStack")').count()) throw new Error("Install OrbStack shows twice: the card's and the step's");
    await page.click('#installRuntime');
    await page.waitForFunction(() => window.__MOCK.installedRuntime, null, { timeout: 5000 });
  } },
  { name: 'Setup: a step is what to do, then how things are', screen: 'setup', mock: { setup: [
    { id: 'runtime', title: 'OrbStack is running', do: 'Start OrbStack', why: 'x', state: 'done', stage: 1 },
    { id: 'started', title: 'The homelab is started', do: 'Start the homelab', why: 'x', state: 'todo', stage: 1, run: [['up', '--apply']], runLabel: 'Start the homelab' }] }, run: async (page) => {
    const row = page.locator('#checklist li.todo', { has: page.locator('.title:text-is("Start the homelab")') });
    await row.locator('button.small:text-is("Start")').waitFor({ timeout: 5000 });
    if (await row.locator('button:has-text("Start the homelab")').count()) throw new Error('the button says the name again');
    await page.click('#checklist li.fold.done button', { timeout: 3000 });
    await page.waitForSelector('#checklist li.done .title:text-is("OrbStack is running")', { timeout: 3000 });
    if (await page.locator('#checklist .title:text-is("Start OrbStack")').count()) throw new Error('a step done still says to do it');
    await page.click('button[aria-label="More about: Start the homelab"]', { timeout: 3000 });
  } },
  // The Welcome's engine card has the same one click (DEV-11 on DEV-10's first run).
  { name: 'The Welcome: Install OrbStack with Homebrew, one click', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, host: { ...host, runtimeOK: false, runtimeInstalled: false, brew: true, runtimeDownload: 'https://orbstack.dev/download' } }, run: async (page) => {
    await page.waitForSelector('#welcome.active #welcomeRuntime #installRuntime:text-is("Install OrbStack")', { timeout: 5000 });
    if (await page.locator('#welcomeRuntime ol').count()) throw new Error('the download steps show beside the one-click install');
    if (!(await page.isDisabled('#welcomeStart'))) throw new Error('Start is not held while OrbStack is not running');
    await page.click('#welcomeRuntime #installRuntime');
    await page.waitForFunction(() => window.__MOCK.installedRuntime, null, { timeout: 5000 });
  } },
  { name: 'No Homebrew: the OrbStack download, no Install button', screen: 'setup', mock: { host: { ...host, runtimeOK: false, runtimeInstalled: false, brew: false, runtimeDownload: 'https://orbstack.dev/download' } }, run: async (page) => {
    await page.waitForSelector('#runtimeCard #getRuntime:text-is("Download OrbStack")', { timeout: 5000 });
    if (await page.locator('#installRuntime').count()) throw new Error('Install OrbStack shows without Homebrew');
  } },
  { name: 'Set it up for me on a new machine', screen: 'setup', mock: { host: { ...host, rootOK: false, root: '', disks: [], kit: true, newRoot: '/Users/you/Homelab' } }, run: async (page) => {
    await page.waitForSelector('#newHomelab:has-text("/Users/you/Homelab")', { timeout: 5000 });
    await page.click('#createHomelab');
    await page.waitForSelector('#newHomelab', { state: 'hidden', timeout: 5000 });
    // DEV-10: the new folder has no app yet, so it goes on to the Welcome's picks.
    await page.waitForSelector('#welcome.active', { timeout: 5000 });
    await page.click('nav button[data-screen="settings"]');
    await page.click('#settingsNav .pagebtn[data-page="This Mac"]', { timeout: 5000 });
    await page.waitForSelector('#hostInfo:has-text("/Users/you/Homelab")', { timeout: 5000 });
  } },
  { name: 'Do the steps I can', screen: 'setup', mock: { runMarksDone: true, setup: [
    { id: 'a', title: 'Step A', why: 'x', state: 'todo', run: [['a']] },
    { id: 'b', title: 'Step B', why: 'x', state: 'todo', run: [['b']] },
    { id: 'c', title: 'Step C', why: 'x', state: 'waiting', run: [['c']] },
    { id: 'd', title: 'Step D', why: 'x', state: 'todo', settings: ['X'] }] }, run: async (page) => {
    await page.click('#runAll:has-text("Do the 2 I can do for you")', { timeout: 5000 });
    await page.waitForSelector('#setupLog:has-text("What is left needs you")', { state: 'attached', timeout: 8000 });
    const ran = await page.evaluate(() => window.__MOCK.ran);
    if (ran.join() !== 'a,b') throw new Error(`ran ${ran}`);
    // The owner, Nov 20: finished, its log folds away and Done takes the job off the screen.
    await page.waitForSelector('#setupClear:not([hidden]):text-is("Done")', { timeout: 5000 });
    if (await page.evaluate(() => document.querySelector('#setupDetails').open)) throw new Error('the log of steps that went fine stays open');
    if (await page.isVisible('#runAll')) throw new Error('nothing is left to run');
  } },
  { name: "Setup's tiles: a stopped agent says so, and Start it starts it", screen: 'setup', mock: { health: { agent: 'stopped', lastCheck: '0001-01-01T00:00:00Z', power: 'battery', keptAwake: true } }, run: async (page) => {
    await page.waitForSelector('#health-agent:has-text("Stopped")', { timeout: 5000 });
    await page.waitForSelector('#health-power:has-text("On battery")');
    await page.waitForSelector('#health-runtime:has-text("OrbStack")');
    await page.waitForSelector('#health-disk:has-text("free")');
    await page.click('#startAgent');
    await page.waitForSelector('#health-agent:has-text("Running")', { timeout: 5000 });
    if (!(await page.evaluate(() => window.__MOCK.agentStarted))) throw new Error('Start it did not start the agent');
  } },
  // Opening the app (the owner, Nov 26: after each update it "jumps around and then lands in the setup page"): Setup
  // only while the homelab has no app yet; once it has, Status, with Setup's steps left where they always are.
  { name: 'Opening the app with apps and a Setup step left: it stays on Status', screen: '', mock: { setup: [{ id: 'a', title: 'Step A', why: 'x', state: 'todo', run: [['a']] }] }, run: async (page) => {
    await page.waitForSelector('#status.active', { timeout: 5000 });
    await page.waitForTimeout(1500);
    if (await page.isVisible('#setup.active')) throw new Error('it opened Setup');
  } },
  // DEV-10: the first run opens on the Welcome, not on Setup (the old redirect, gone).
  { name: 'Opening the app with no app yet: the Welcome, not Setup', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps }, run: async (page) => {
    await page.waitForSelector('#welcome.active', { timeout: 5000 });
    await page.waitForTimeout(800);
    if (await page.isVisible('#setup.active')) throw new Error('the first run opened Setup');
    const cards = await page.locator('#welcomeStarters .starter strong').allTextContents();
    if (cards.join('|') !== 'Photos|Passwords|Movies and TV|Music|Files') throw new Error('the starter cards read ' + cards.join(', '));
    // In the middle of a big window, not in its corner; in the smallest one, whole, its icon at the top.
    for (const [w, h] of [[1920, 1080], [1280, 800]]) {
      await page.setViewportSize({ width: w, height: h });
      const off = await page.evaluate(() => {
        const m = document.querySelector('main').getBoundingClientRect(), a = document.querySelector('.welcomemark').getBoundingClientRect(), z = document.querySelector('#welcomeStart').getBoundingClientRect(), t = document.querySelector('#welcomeStarters').getBoundingClientRect();
        return [Math.round((t.left + t.right) / 2 - (m.left + m.right) / 2), Math.round((a.top + z.bottom) / 2 - (m.top + m.bottom) / 2)];
      });
      if (Math.abs(off[0]) > 8 || Math.abs(off[1]) > 40) throw new Error(`at ${w}×${h} the Welcome is ${off} from the middle`);
    }
    await page.setViewportSize({ width: 860, height: 560 });
    if ((await page.locator('.welcomemark').boundingBox()).y < 0) throw new Error('the icon is above the smallest window');
  } },
  { name: 'The Welcome with apps running here already: it opens, names them, and Move in opens their list', screen: '', mock: { status: { ...status, apps: status.apps.filter((a) => ['vaultwarden', 'komga'].includes(a.id)).map((a) => ({ ...a, state: 'elsewhere' })) }, setup: firstSteps,
    moveIn: { others: [], apps: [{ id: 'vaultwarden', name: 'Vaultwarden', from: ['vaultwarden'], ready: true }, { id: 'komga', name: 'Komga', from: ['comics'], ready: true }] }, moveInSays: ['  ✓ Vaultwarden moved in', '  ✓ Komga moved in'] }, run: async (page) => {
    await page.waitForSelector('#welcome.active #welcomeHere', { timeout: 5000 });
    if (!/2 apps are already here/.test(await page.innerText('#welcomeHere')) || !/Vaultwarden/.test(await page.innerText('#welcomeHere'))) throw new Error(await page.innerText('#welcomeHere'));
    await assertCleanLayout(page);
    await shooter(page)('welcome-here');
    const size = page.viewportSize();
    await page.setViewportSize({ width: 560, height: 800 });
    const cut = await page.$$eval('#welcomeSide .navhead, #welcomeSide li > .grow', (l) => l.filter((e) => e.offsetWidth > 1).map((e) => e.textContent));
    if (cut.length) throw new Error('words cut in the narrow sidebar: ' + cut.join());
    await shooter(page)('welcome-narrow');
    await page.setViewportSize(size);
    await page.click('#welcomeMoveIn');
    await page.click('#cliActions button:text-is("Move 2 in")', { timeout: 5000 });
    await page.waitForSelector('#cliTitle:text-is("Moved 2 apps in")', { timeout: 8000 });
    await page.click('#cliActions button:text-is("Done")');
    await page.waitForSelector('#welcomeHere', { state: 'detached', timeout: 3000 });
  } },
  { name: 'The Welcome: Restore from a backup, a wrong passphrase, a drive not plugged in, then all of it back', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, restorePick: null, restoredStatus: status, notBack: ['Photos', 'Books'],
    restoreStops: [[0, 'Homelab Secrets: the passphrase does not open it', { from: '/Volumes/Backup/Homelab', restored: false }], [3, "the media drive (/Volumes/Media) isn't on this machine. Plug in the drive, or put its folder here in .env, then try again: it carries on from here", { from: '/Volumes/Backup/Homelab', restored: true, missing: [{ key: 'MEDIA_ROOT', what: 'the media drive', path: '/Volumes/Media' }] }]] }, run: async (page) => {
    const shot = shooter(page), clean = async () => { const was = page.viewportSize(); for (const [width, height] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width, height }); await assertCleanLayout(page); } await page.setViewportSize(was); };
    await page.waitForSelector('#welcomeRestore', { timeout: 5000 });
    if (await page.locator('#welcomeLeft').count()) throw new Error('a restore to carry on with, before any was started');
    await clean();
    await shot('restore-link');
    await page.click('#welcomeRestore a');
    if (await page.locator('#welcomeStarters, #welcomeStart').count()) throw new Error('the picks stay behind the restore');
    if (!(await page.isDisabled('#restoreStart'))) throw new Error('Restore can be pressed with no folder');
    await page.click('#restoreChoose');
    await page.waitForSelector('#restoreReason:has-text("No homelab backup in that folder")', { timeout: 3000 });
    await clean();
    await page.evaluate(() => { window.__MOCK.restorePick = '/Volumes/Backup/Homelab'; });
    await page.click('#restoreChoose');
    await page.waitForSelector('#restoreFrom:has-text("/Volumes/Backup/Homelab")', { timeout: 3000 });
    if (await page.locator('#restoreReason').count()) throw new Error('the last folder is still said to be wrong');
    if (!(await page.isDisabled('#restoreStart'))) throw new Error('Restore can be pressed with no passphrase');
    await page.fill('#restorePass', 'not it');
    await page.click('#restoreStart');
    await page.waitForSelector('#restoreReason:has-text("That passphrase doesn\'t open this backup")', { timeout: 5000 });
    if ((await page.inputValue('#restorePass')) !== 'not it') throw new Error('what was typed is gone');
    await clean();
    await shot('restore-wrong');
    await page.fill('#restorePass', 'sesame');
    await page.press('#restorePass', 'Enter');
    await page.waitForSelector('#welcomeProgress:not([hidden]) .step:has-text("Bringing back")', { timeout: 5000 });
    await shot('restore-running');
    // Its files are back: no passphrase again, and the folder it lacks chosen right there.
    await page.waitForSelector('#missingFolders .boxrow:has-text("Media drive"):has-text("/Volumes/Media")', { timeout: 5000 });
    if (await page.locator('#restorePass').count() || (await page.innerText('#restoreStart')) !== 'Carry on') throw new Error('it asks for everything again');
    if (await page.locator('#restoreReason').count()) throw new Error('said twice');
    await clean();
    await shot('restore-drive');
    await page.click('#missingFolders button');
    await page.waitForSelector('#missingFolders', { state: 'detached', timeout: 5000 });
    await page.click('#restoreStart');
    await page.waitForSelector('#welcome h1:text-is("Your homelab is back")', { timeout: 8000 });
    if ((await page.locator('#welcomeNotBack strong').allTextContents()).join() !== 'Photos,Books') throw new Error(await page.innerText('#welcomeNotBack'));
    if (await page.isVisible('#welcomeProgress') || await page.isVisible('#welcomeDetails')) throw new Error('the bar stays after the end');
    await clean();
    await shot('restore-back');
    await page.click('#welcomeDone');
    await page.waitForSelector('#status.active', { timeout: 5000 });
    // The switches are the restored homelab's own, never the Welcome's.
    if (await page.evaluate(() => window.__MOCK.saved && 'SHOW_FINANCES' in window.__MOCK.saved)) throw new Error('the restored Library and Finances switches were replaced');
  } },
  { name: 'The Welcome after a restore that stopped halfway: Carry on, with no passphrase again', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, restoreLeft: { from: '/Volumes/Backup/Homelab', restored: true } }, run: async (page) => {
    await page.waitForSelector('#restoreForm', { timeout: 5000 });
    if (await page.isDisabled('#restoreStart') || (await page.innerText('#restoreStart')) !== 'Carry on') throw new Error('it does not open ready to carry on');
    await page.click('#restoreBack');
    await page.waitForSelector('#welcomeLeft', { timeout: 5000 });
    if (await page.locator('#welcomeRestore').count()) throw new Error('two ways to the same restore');
    await assertCleanLayout(page);
    await shooter(page)('restore-left');
    await page.click('#welcomeCarryOn');
    if (await page.locator('#restorePass').count()) throw new Error('it asks for the passphrase again');
    await page.click('#restoreStart');
    await page.waitForSelector('#welcome h1:text-is("Your homelab is back")', { timeout: 8000 });
  } },
  { name: 'The Welcome: Library and Finances start off, and a new homelab opens without them until one is picked', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, runSteps: { started: [{ n: 1, total: 1, text: 'Starting ntfy' }] } }, run: async (page) => {
    await page.waitForSelector('#welcomeSections .switch', { timeout: 5000 });
    if (await page.locator('#welcomeSections .switch:checked').count()) throw new Error('one is picked before anyone picked it');
    for (const s of ['tidy', 'finances']) if (await page.isVisible(`nav button[data-screen="${s}"]`)) throw new Error(`${s} shows before it is picked`);
    await assertCleanLayout(page);
    const side = () => page.$$eval('#welcomeSide li', (l) => l.map((e) => e.textContent + ':' + e.className));
    if ((await side()).join() !== 'Backups:pick,Updates:pick,Alerts:pick') throw new Error('the sidebar starts with ' + await side());
    await page.click('#welcomeStarters .starter:has(strong:text-is("Photos"))');
    if ((await side()).at(-1) !== 'Photos:pick') throw new Error('a pick is not in the sidebar: ' + await side());
    await page.click('#use-finances');
    if ((await side()).at(-1) !== 'Finances:pick') throw new Error('Finances is not in the sidebar: ' + await side());
    await page.waitForTimeout(250); // the switch, slid over
    await assertCleanLayout(page);
    await shooter(page)('welcome-sections');
    // Ticked off as it starts: the homelab's own first, while the pick waits.
    await page.evaluate(() => { window.__sides = []; new MutationObserver(() => window.__sides.push([...document.querySelectorAll('#welcomeSide li')].map((e) => e.className).join())).observe(document.getElementById('welcomeSide'), { subtree: true, childList: true, attributes: true }); });
    await page.click('#welcomeStart');
    await page.waitForSelector('#status.active', { timeout: 15000 });
    await page.waitForSelector('nav button[data-screen="tidy"]', { state: 'hidden', timeout: 3000 });
    if (!(await page.isVisible('nav button[data-screen="finances"]'))) throw new Error('Finances was picked, and is not there');
    if (await page.isVisible('#welcomeSide') || !(await page.isVisible('nav button[data-screen="status"]'))) throw new Error('the Welcome left its list on Home');
    const sides = await page.evaluate(() => window.__sides);
    for (const s of ['now,now,now,waiting,waiting', 'done,done,done,done,done']) if (!sides.includes(s)) throw new Error(`never ${s}: ${sides.join(' / ')}`);
    const saved = await page.evaluate(() => window.__MOCK.saved);
    if (saved.SHOW_LIBRARY !== 'false' || saved.SHOW_FINANCES !== 'true') throw new Error('kept ' + JSON.stringify(saved));
  } },
  // The owner, Dec 25: "where is the demo data".
  { name: 'Settings › General: the Finances demo opens from there, and says it is one', screen: 'settings', mock: { finances, ledger, tidy, demo }, run: async (page) => {
    await page.click('#tryDemo', { timeout: 5000 });
    await page.waitForSelector('#finances.active .fx-demo:has-text("Made-up numbers")', { timeout: 5000 });
  } },
  { name: 'Settings › General on a phone that was not given Finances: no demo of them', screen: 'settings', phone: ['companion', 'can-change'], mock: { finances, ledger, tidy, demo }, run: async (page) => {
    await phoneSettings(page, 'General');
    await page.waitForSelector('#genSections #show-finances', { timeout: 5000 });
    if (await page.locator('#tryDemo').count()) throw new Error('offers a demo it cannot open');
  } },
  { name: 'Settings › General on a phone with Finances: the demo opens', screen: 'settings', phone: ['companion', 'finances', 'can-change'], mock: { finances, ledger, tidy, demo }, run: async (page) => {
    await phoneSettings(page, 'General');
    await page.click('#tryDemo', { timeout: 5000 });
    await page.waitForSelector('#finances.active .fx-demo', { timeout: 5000 });
  } },
  { name: 'Settings › General: Library and Finances turned off go from the sidebar, the palette and the keys, and come back', screen: 'settings', mock: { finances, ledger, tidy }, run: async (page) => {
    const shot = shooter(page), there = (s) => page.isVisible(`nav button[data-screen="${s}"]`);
    await page.waitForSelector('#genSections #show-finances:checked', { timeout: 5000 });
    for (const [w, h] of [[1280, 800], [1024, 720]]) { await page.setViewportSize({ width: w, height: h }); await assertCleanLayout(page); }
    await page.click('#show-finances');
    await page.waitForSelector('nav button[data-screen="finances"]', { state: 'hidden', timeout: 3000 });
    if (!(await there('tidy'))) throw new Error('Library went with Finances');
    await page.waitForSelector('#tryDemo', { state: 'hidden', timeout: 3000 }); // no demo of a hidden Finances
    // The two left share the row: no empty place where Finances was.
    const row = await page.$$eval('nav button:is([data-screen="status"], [data-screen="tidy"])', (bs) => bs.map((b) => b.getBoundingClientRect().width));
    const nav = await page.$eval('nav', (n) => n.clientWidth);
    if (Math.abs(row[0] - row[1]) > 1 || row[0] + row[1] < nav * 0.8) throw new Error(`the sidebar keeps a hole: ${row} of ${nav}`);
    await shot('sections-one');
    await page.click('#show-library');
    await page.waitForSelector('nav button[data-screen="tidy"]', { state: 'hidden', timeout: 3000 });
    await assertCleanLayout(page);
    await shot('sections-none');
    if (await page.isVisible('.askopen')) throw new Error('Ask about your money shows with Finances off');
    // Their keys lead nowhere; their names, in the palette, to the switch.
    await page.evaluate(() => document.activeElement?.blur?.());
    await page.keyboard.press('Control+7');
    await page.keyboard.press('Meta+7');
    await page.waitForTimeout(200);
    if (await page.isVisible('#tidy.active')) throw new Error('its key still opens Library');
    await page.click('nav button[data-screen="status"]');
    await page.waitForSelector('#status.active');
    await page.keyboard.press('Meta+k');
    await page.waitForSelector('#palette .palfield', { timeout: 5000 });
    await page.keyboard.type('finances');
    await page.waitForSelector('#palette :text-is("Turn on Finances")', { timeout: 3000 });
    await page.keyboard.press('Enter');
    await page.waitForSelector('#settings.active #show-finances', { timeout: 3000 });
    await page.click('#show-finances');
    await page.click('#show-library');
    for (const s of ['tidy', 'finances']) await page.waitForSelector(`nav button[data-screen="${s}"]`, { state: 'visible', timeout: 3000 });
    await page.click('nav button[data-screen="finances"]');
    await page.waitForSelector('#finances.active', { timeout: 3000 });
  } },
  { name: 'The web page: Finances turned off is gone there too, and a device that only looks can’t turn it on', screen: 'finances', phone: ['companion', 'finances'], mock: { finances, ledger, sections: { SHOW_FINANCES: 'false' } }, run: async (page) => {
    await page.waitForSelector('#status.active', { timeout: 5000 });
    if (await page.isVisible('nav button[data-screen="finances"]')) throw new Error('the tab is still there');
    await assertCleanLayout(page);
    await page.click('nav button[data-screen="settings"]');
    await phoneSettings(page, 'General');
    await page.waitForSelector('#show-finances', { timeout: 5000 });
    if (!(await page.isDisabled('#show-finances'))) throw new Error('a device that only looks can turn it on');
    await shooter(page)('sections-phone');
  } },
  // The owner's iPad, Dec 24: a refresh put all 40 apps in one drawer, Your own apps, until the next one.
  { name: 'Home, the catalog lost on its way: no app is one of Your own meanwhile, and the categories come by themselves', screen: '', phone: ['companion', 'can-change'], mock: { catalogFails: 3 }, run: async (page) => {
    let wrong = false;
    for (let i = 0; i < 40 && !(await page.locator('#statusPanel button:has-text("Media")').count()); i++) {
      wrong ||= !!(await page.locator('#statusPanel:has-text("Your own apps")').count());
      await page.waitForTimeout(150);
    }
    if (wrong) throw new Error('every app was one of Your own while the catalog was missing');
    if (!(await page.locator('#statusPanel button:has-text("Media")').count())) throw new Error('the categories never came');
    if ((await page.evaluate(() => window.__MOCK.catalogFails)) !== 0) throw new Error('the catalog was not lost: nothing was tried');
  } },
  { name: 'The Welcome: picks start with the homelab under one bar, then Home', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, runSteps: { started: [{ n: 1, total: 2, text: 'Starting duplicati, ntfy, uptime-kuma' }] } }, run: async (page) => {
    await page.click('#welcomeStarters .starter:has(strong:text-is("Photos"))', { timeout: 5000 });
    await page.click('#welcomeStarters .starter:has(strong:text-is("Music"))');
    if ((await page.locator('#welcomeStarters .starter.on').count()) !== 2) throw new Error('two picks are not lit');
    // The pointer is still on the last pick: its outline holds (in dark the hover's shadow took it).
    const rings = await page.$$eval('#welcomeStarters .starter.on', (bs) => bs.map((b) => getComputedStyle(b).boxShadow));
    if (rings[0] !== rings[1]) throw new Error('the pick under the pointer has no outline: ' + rings.join(' / '));
    if (/like a private/.test(await page.textContent('#welcomeStarters'))) throw new Error('a card still says its whole description');
    if (!/private Spotify/.test(await page.getAttribute('#welcomeStarters .starter:has(strong:text-is("Music"))', 'title'))) throw new Error('the description is not on hover');
    await page.click('#welcomeStart');
    await page.waitForSelector('#welcome h1:text-is("Getting ready")', { timeout: 5000 });
    await page.waitForSelector('#welcomeProgress:not([hidden])', { timeout: 5000 });
    if (await page.isVisible('#welcomeStart')) throw new Error('Start shows while the homelab starts');
    await page.waitForSelector('#status.active', { timeout: 15000 });
    if (await page.isVisible('#welcome.active') || await page.isVisible('#setup.active')) throw new Error('it did not land on Home');
    const { ran, installed } = await page.evaluate(() => ({ ran: window.__MOCK.ran, installed: window.__MOCK.installed }));
    if ((ran || []).join() !== 'started') throw new Error(`ran ${ran}`);
    for (const id of ['immich-server', 'navidrome']) if (!(installed || []).includes(id)) throw new Error(`${id} was not installed: ${installed}`);
  } },
  // Movies and TV is Jellyfin, which runs on the Mac itself: with Homebrew it installs under the same bar.
  { name: 'The Welcome: Movies and TV installs Jellyfin with the rest, then Home', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps }, run: async (page) => {
    await page.click('#welcomeStarters .starter:has(strong:text-is("Movies and TV"))', { timeout: 5000 });
    await page.click('#welcomeStart');
    await page.waitForSelector('#status.active', { timeout: 15000 });
    if (await page.locator('#welcomeByHand').count()) throw new Error('a download shows for an app that was installed');
    if (!(await page.evaluate(() => window.__MOCK.installed || [])).includes('jellyfin')) throw new Error('Jellyfin was not installed');
  } },
  { name: 'The Welcome: no Homebrew, Jellyfin has its Download before Home', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, byHand }, run: async (page) => {
    await page.click('#welcomeStarters .starter:has(strong:text-is("Movies and TV"))', { timeout: 5000 });
    await page.click('#welcomeStart');
    await page.waitForSelector('#welcome h1:text-is("Almost done")', { timeout: 15000 });
    if (await page.isVisible('#welcomeProgress') || await page.isVisible('#welcomeStart')) throw new Error('the bar or Start shows beside the download');
    if (await page.locator('#welcomeApps > *').count() || await page.isVisible('#welcomeDetails')) throw new Error("the finished install's rows stay under the download");
    if (/brew|native|yourself/i.test(await page.textContent('#welcome'))) throw new Error('the page talks of how the app runs');
    await page.waitForSelector('#welcomeByHand li:has-text("Download it, then open it once")');
    await page.click('#welcomeByHand li:has-text("Jellyfin") button:text-is("Download")');
    const opened = await page.evaluate(() => window.__MOCK.opened);
    if (opened !== 'https://jellyfin.org/downloads/server') throw new Error(`opened ${opened}`);
    await page.click('#welcomeDone:text-is("Go to Home")');
    await page.waitForSelector('#status.active', { timeout: 5000 });
  } },
  { name: "The Welcome: no pick starts the homelab's own apps only", screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps }, run: async (page) => {
    await page.click('#welcomeStart', { timeout: 5000 });
    await page.waitForSelector('#status.active', { timeout: 10000 });
    const { ran, installed } = await page.evaluate(() => ({ ran: window.__MOCK.ran, installed: window.__MOCK.installed }));
    if ((ran || []).join() !== 'started' || installed) throw new Error(`ran ${ran}, installed ${installed}`);
  } },
  { name: 'The Welcome: a stop says so, with Try again and Setup', screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, runFails: { started: 'OrbStack stopped answering' } }, run: async (page) => {
    await page.click('#welcomeStart', { timeout: 5000 });
    await page.waitForSelector('#welcome h1:text-is("Something stopped")', { timeout: 8000 });
    await page.waitForSelector('#welcomeRetry');
    // Why, in the page where it stays; no toast that goes, and no second "Didn't finish".
    await page.waitForSelector('#welcomeReason p:text-is("OrbStack stopped answering")', { timeout: 3000 });
    if (await page.isVisible('#error')) throw new Error('the reason is a toast too');
    if (await page.isVisible('#welcomeProgress')) throw new Error("the stopped bar shows under the reason");
    await page.click('#welcomeSetup');
    await page.waitForSelector('#setup.active', { timeout: 5000 });
  } },
  { name: "The Welcome: OrbStack's card until it runs, Start held", screen: '', mock: { status: { ...status, apps: [] }, setup: firstSteps, host: { ...host, runtimeOK: false, runtimeInstalled: true } }, run: async (page) => {
    await page.waitForSelector('#welcome.active #welcomeRuntime', { timeout: 5000 });
    if (!(await page.isDisabled('#welcomeStart'))) throw new Error('Start is pressable before OrbStack runs');
  } },
  // The machine card's bar: the apps' memory of the machine's. No uptime, no schedule.
  ...[['computer', '#statusMac', undefined], ['phone', '#statusMachine', ['companion']]].map(([who, card, phone]) => ({
    name: `The ${who}'s machine card: what's used and its memory a press away, nothing more on it`, screen: 'status', phone,
    mock: { machine: { free: 412 * 2 ** 30, total: 994 * 2 ** 30, low: false, power: 'plugged', keptAwake: true, memory: 32 * 2 ** 30, booted: new Date(Date.now() - 23.5 * 86400000).toISOString() },
      usage: [{ name: 'immich-server', cpu: 3, mem: '9GiB' }, { name: 'jellyfin', cpu: 1, mem: '2GiB' }] },
    run: async (page) => {
      // What's used of the drive and the memory are in what its mark opens (the owner, Dec 26: no words beside the mark).
      await cardSays(page, card, true);
      await page.waitForSelector('.statepop :text("11 of 32 GB memory")', { timeout: 8000 }).catch(async () => { throw new Error('its mark opens: ' + await page.textContent('.statepop')); });
      if (!(await page.locator('.statepop :text("used")').count())) throw new Error("what's used of the drive is gone");
      if (await page.locator(`${card} .memline, ${card} .diskline, ${card} .antbar`).count()) throw new Error('a bar is still on the card');
      if (/Up 23 days|daily at|Updates /.test(await page.textContent(card))) throw new Error(`the card says more than its figure: ${await page.textContent(card)}`);
    } })),
  // DEV-12: Setup in three stages. The first with something left is open, the next folded to its name and count, the
  // optional ones folded after; Do the N runs only the first two stages' steps (the alerts are no longer in it).
  { name: 'Setup in three stages: one open at a time, the optional folded, Do the N for the first two only', screen: 'setup', mock: { setup: [
    { id: 'jobs', title: 'Scheduled jobs', why: 'x', state: 'todo', stage: 1, run: [['schedule', 'install', '--apply']], runLabel: 'Install the jobs' },
    { id: 'devices', title: 'Tailscale on phones and computers', why: 'x', state: 'todo', stage: 2, manual: true },
    { id: 'alerts', title: 'Alerts on the phone', why: 'x', state: 'todo', stage: 3, home: true, run: [['notify', 'setup', '--apply']], runLabel: 'Set up the alert token' },
    { id: 'kopia', title: 'A second copy with Kopia', why: 'x', state: 'todo', stage: 3, run: [['kopia', 'setup']] },
    { id: 'runtime', title: 'OrbStack is running', why: 'x', state: 'done', stage: 1 }] }, run: async (page) => {
    await page.waitForSelector('#checklist li.grouphead[data-stage="1"]:text-is("Ready this Mac · 1")', { timeout: 5000 });
    if (await page.isVisible('#checklist li.todo:has(.title:text-is("Tailscale on phones and computers"))')) throw new Error('the second stage shows before its turn');
    await page.waitForSelector('#checklist li.stagefold:has-text("Connect your phone · 1")');
    for (const t of ['Alerts on the phone', 'A second copy with Kopia']) if (await page.isVisible(`#checklist li.todo:has(.title:text-is("${t}"))`)) throw new Error(`${t} shows before Optional is opened`);
    await page.waitForSelector('#checklist li.fold.later:not(.stagefold):has-text("Optional · 2")');
    if ((await page.textContent('#checkCount')).trim() !== '1 of 3 done · 2 optional') throw new Error('the count: ' + await page.textContent('#checkCount'));
    // Do the N: none of the optional steps, so with one runnable step it is not offered (it shows from two).
    if (await page.isVisible('#runAll')) throw new Error('Do the N offered for the first stage’s one step: ' + await page.textContent('#runAll'));
    await page.click('#toggleNextStage');
    await page.waitForSelector('#checklist li.todo:has(.title:text-is("Tailscale on phones and computers"))');
    // Setup is in Settings' list while the first two stages have steps left.
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Setup"]', { state: 'attached', timeout: 5000 });
  } },
  // Open WebUI's AI: a button and a bar, not two commands to type in a terminal.
  { name: 'Setup: Ollama’s model is one button, with how far it is', screen: 'setup', mock: { runMarksDone: true, setup: [
    { id: 'runtime', title: 'OrbStack is running', why: 'x', state: 'done', stage: 1 },
    { id: 'devices', title: 'Tailscale on phones and computers', why: 'x', state: 'done', stage: 2, manual: true },
    { id: 'ollama', title: 'Ollama answers on this machine', do: 'Get a model for Ollama', why: 'Open WebUI uses the AI models it runs here, outside a container, where it can use the GPU.', detail: 'Llama 3.2, about 2 GB.', state: 'todo', stage: 3, run: [['ollama', 'model', '--apply']], runLabel: 'Get a model' }],
  runSteps: { ollama: [{ n: 1, total: 1, text: 'Downloading llama3.2', percent: 10 }, { n: 1, total: 1, text: 'Downloading llama3.2', percent: 60 }, { n: 1, total: 1, text: 'Downloading llama3.2', percent: 90 }] } }, run: async (page) => {
    if (await page.locator('#toggleLater').count()) await page.click('#toggleLater');
    const row = page.locator('#checklist li:has(.title:text-is("Get a model for Ollama"))');
    await row.waitFor({ timeout: 5000 });
    if (/ollama pull|brew/.test(await page.textContent('#checklist'))) throw new Error('a command to type: ' + await row.textContent());
    await assertCleanLayout(page);
    await shooter(page)('setup-ollama');
    await row.locator('button:text-is("Get a model")').click({ timeout: 3000 });
    await page.waitForSelector('#setupProgress:not([hidden]) .step:has-text("Downloading llama3.2 · 90%")', { timeout: 5000 });
    await shooter(page)('setup-ollama-bar');
    await page.waitForFunction(() => !document.querySelector('#checklist li.todo'), null, { timeout: 5000 });
  } },
  // A newcomer sees at most 3 steps: the stage at hand's first three, the rest folded under N more.
  { name: 'Setup shows at most three steps at once, the rest under N more', screen: 'setup', mock: { setup: [
    ...['jobs', 'started', 'tailnet', 'domain', 'adguard'].map((id, i) => ({ id, title: `Step ${i + 1}`, why: 'x', state: 'todo', stage: 1, manual: true })),
    { id: 'devices', title: 'Tailscale on phones and computers', why: 'x', state: 'todo', stage: 2, manual: true }] }, run: async (page) => {
    await page.waitForSelector('#checklist li.grouphead[data-stage="1"]:text-is("Ready this Mac · 5")', { timeout: 5000 });
    const shown = async () => page.$$eval('#checklist li.todo .title', (ts) => ts.filter((t) => t.offsetParent).map((t) => t.textContent).join());
    if ((await shown()) !== 'Step 1,Step 2,Step 3') throw new Error('shown at once: ' + await shown());
    for (const t of ['Step 4', 'Step 5']) if (await page.isVisible(`#checklist li.todo:has(.title:text-is("${t}"))`)) throw new Error(`${t} shows before N more is opened`);
    await page.waitForSelector('#checklist li.stagefold:has(#toggleStageRest):has-text("2 more")');
    await page.click('#toggleStageRest');
    await page.waitForSelector('#checklist li.todo:has(.title:text-is("Step 5"))');
    if (await page.isVisible('#checklist li.todo:has(.title:text-is("Tailscale on phones and computers"))')) throw new Error('the second stage opened with the first one’s rest');
  } },
  // Once the first two stages are done, Setup leaves Settings' list and Home's Worth doing has what is worth it: the
  // alerts and the password manager, each opening Setup with the optional steps shown; × hides the card.
  { name: 'Setup done: it leaves Settings’ list, and Home’s Worth doing opens it at the optional steps', screen: 'status', mock: { statusOpen: '', setup: [
    { id: 'runtime', title: 'OrbStack is running', why: 'x', state: 'done', stage: 1 },
    { id: 'devices', title: 'Tailscale on phones and computers', why: 'x', state: 'done', stage: 2, manual: true },
    { id: 'alerts', title: 'Alerts on the phone', why: 'x', state: 'todo', stage: 3, home: true },
    { id: 'password-manager', title: '3 passwords aren’t in your password manager yet', why: 'x', state: 'todo', stage: 3, home: true },
    { id: 'kopia', title: 'A second copy with Kopia', why: 'x', state: 'todo', stage: 3 }] }, run: async (page) => {
    await page.waitForSelector('#worthDoingCard', { timeout: 8000 });
    const rows = await page.$$eval('#worthDoingCard li', (ls) => ls.map((l) => l.dataset.step));
    if (rows.join() !== 'alerts,password-manager') throw new Error('Worth doing lists ' + rows.join(', '));
    // The rows are even: buttons one width, room between them, and the same over the title as under the last row.
    const even = () => page.$eval('#worthDoingCard', (card) => {
      const c = card.getBoundingClientRect(), b = [...card.querySelectorAll('.worthlist button')].map((x) => x.getBoundingClientRect()), h = card.querySelector('h2').getBoundingClientRect(), end = Math.max(...[...card.querySelectorAll('.worthlist li:last-child > *')].map((x) => x.getBoundingClientRect().bottom));
      return { widths: b.map((x) => Math.round(x.width)), gap: Math.round(b[1].top - b[0].bottom), over: Math.round(h.top - c.top), under: Math.round(c.bottom - end) };
    });
    for (const [width, height] of [[1280, 800], [1024, 720], [834, 1194], [390, 844]]) {
      await page.setViewportSize({ width, height });
      const e = await even();
      if (new Set(e.widths).size !== 1) throw new Error(`${width}: the buttons are ${e.widths} wide`);
      if (e.gap < 12) throw new Error(`${width}: only ${e.gap}px between the buttons`);
      if (Math.abs(e.over - e.under) > 6) throw new Error(`${width}: ${e.over}px over the title, ${e.under}px under the last button`);
      if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.locator('#worthDoingCard').screenshot({ path: join(process.env.SMOKE_SHOTS, `worth-${width}-${process.env.THEME || ''}.png`) }); }
    }
    await page.setViewportSize({ width: 1280, height: 800 });
    if (await page.locator('#setupOnStatusCard').count()) throw new Error('Finish setting up on Home with Setup done');
    await page.click('#statusSide button[data-key="overview"]').catch(() => {});
    await page.click('nav button[data-screen="settings"]');
    await page.waitForSelector('#settingsNav .pagebtn', { timeout: 5000 });
    if (await page.locator('#settingsNav .pagebtn[data-page="Setup"]').count()) throw new Error('Setup is still in Settings’ list with its first two stages done');
    await page.click('#statusSide button[data-key="overview"], nav button[data-screen="status"]').catch(() => {});
    await page.click('nav button[data-screen="status"]').catch(() => {});
    await page.click('#worthDoingCard li[data-step="alerts"] button:text-is("Set up")', { timeout: 5000 });
    await page.waitForSelector('#setup.active #checklist li:has(.title:text-is("Alerts on the phone"))', { timeout: 5000 });
    await page.waitForSelector('#setup.active #checklist li.alldone.setupready:has-text("Setup is done")');
    // While it shows, Setup is in Settings' list, lit.
    await page.waitForSelector('#settingsNav .pagebtn[data-page="Setup"]', { state: 'attached', timeout: 5000 });
    await page.click('nav button[data-screen="status"]');
    await page.click('#worthDoingCard button[aria-label="Hide"]', { timeout: 5000 });
    await page.waitForSelector('#worthDoingCard', { state: 'detached', timeout: 3000 });
    const kept = await page.evaluate(() => localStorage.getItem('homelab.worthDoingHidden'));
    if (kept !== 'alerts,password-manager') throw new Error('hidden as ' + kept);
  } },
  { name: 'Finish setting up: what is optional folds, and a step opens for the rest', screen: 'setup', mock: { setup: [
    { id: 'a', title: 'Step A', why: 'Why A matters, at some length so that it would not fit on one line beside its buttons at all.', detail: 'Right now: something to know about A.', state: 'todo', run: [['a']] },
    { id: 'b', title: 'Step B', why: 'x', state: 'todo', later: true },
    { id: 'c', title: 'Step C', why: 'x', state: 'done' }] }, run: async (page) => {
    // A step with no stage of its own counts as readying this machine (DEV-12).
    await page.waitForSelector('#checklist li.grouphead[data-stage="1"]:text-is("Ready this Mac · 1")', { timeout: 5000 });
    if (await page.isVisible('#checklist li:has-text("Right now: something to know about A")')) throw new Error("a step's detail shows before it is opened");
    await page.click('#checklist li.todo .more');
    await page.waitForSelector('#checklist li.open .detail:has-text("Right now: something to know about A")');
    if (await page.isVisible('#checklist li.todo:has(.title:text-is("Step B"))')) throw new Error('what can wait shows before Show');
    await page.click('#toggleLater');
    await page.waitForSelector('#checklist li:has(.title:text-is("Step B"))');
    await page.click('#toggleDone');
    await page.waitForSelector('#checklist li.done:has(.title:text-is("Step C"))');
  } },
  // The Settings handoff, PR 3: an optional step can be marked Not needed, kept outside .env, and Undo brings it back.
  { name: 'Setup: an optional step marked Not needed leaves the count, and Undo brings it back', screen: 'setup', run: async (page) => {
    await page.waitForSelector('#toggleLater', { timeout: 5000 });
    const count = async () => page.textContent('#checkCount');
    const before = await count();
    const optional = Number((before.match(/· (\d+) optional/) || [])[1]);
    if (!optional) throw new Error('no optional steps to mark: ' + before);
    // Only an optional step offers it.
    if (await page.locator('#checklist li.todo:not(.fold) a.notneeded').count()) throw new Error('Not needed before the optional steps show');
    await page.click('#toggleLater');
    const row = page.locator('#checklist li.todo', { has: page.locator('.title:text-is("Alerts when this machine is down")') });
    await row.locator('a.notneeded').click({ timeout: 3000 });
    await page.waitForFunction(() => window.__MOCK.skippedSteps?.heartbeat === true, null, { timeout: 3000 });
    await page.waitForFunction((n) => document.getElementById('checkCount').textContent.includes(`· ${n} optional`), optional - 1, { timeout: 3000 });
    if (await row.count()) throw new Error('the step stayed among the optional ones');
    await page.waitForSelector('#checklist li.fold:has(.title:text-is("Not needed · 1"))', { timeout: 3000 });
    await page.click('#toggleSkipped');
    const skipped = page.locator('#checklist li.skipped', { has: page.locator('.title:text-is("Alerts when this machine is down")') });
    await skipped.waitFor({ timeout: 3000 });
    if (await skipped.locator('button').count()) throw new Error('a step not needed still offers its buttons');
    await skipped.locator('a.notneeded:text-is("Undo")').click();
    await page.waitForFunction(() => window.__MOCK.skippedSteps?.heartbeat === false, null, { timeout: 3000 });
    await page.waitForFunction((t) => document.getElementById('checkCount').textContent === t, before, { timeout: 3000 });
    if (await page.isVisible('#toggleSkipped')) throw new Error('Not needed stayed with nothing in it');
    // Needed steps (the first two stages, above the Optional fold) never offer it.
    const early = await page.evaluate(() => {
      const rows = [...document.querySelectorAll('#checklist > li')];
      const fold = rows.findIndex((l) => l.querySelector('#toggleLater'));
      return rows.slice(0, fold).filter((l) => l.querySelector('a.notneeded')).map((l) => l.querySelector('.title')?.textContent);
    });
    if (early.length) throw new Error('a needed step offers Not needed: ' + early.join(', '));
  } },
  // Every step has something to press: a plain switch is turned on right there, on the Mac and from a phone.
  { name: 'Setup: keeping the Mac awake is turned on right there', screen: 'setup', mock: { setup: [{ id: 'kept-awake', title: 'This Mac stays awake', why: 'x', state: 'todo', stage: 1, settings: ['KEEP_AWAKE'] }] }, run: async (page) => {
    const row = page.locator('#checklist li.todo', { has: page.locator('.title:text-is("This Mac stays awake")') });
    await row.waitFor({ timeout: 5000 });
    const has = (await row.locator('.actions button').allTextContents()).join('|');
    if (has !== 'Turn on') throw new Error('the step has: ' + has);
    await row.locator('button:text-is("Turn on")').click();
    await page.waitForFunction(() => window.__MOCK.saved?.KEEP_AWAKE === 'true', null, { timeout: 3000 });
  } },
  { name: 'Setup: keeping the Mac awake is turned on right there, from a phone', screen: 'setup', phone: ['companion', 'can-change'], mock: { setup: [{ id: 'kept-awake', title: 'This Mac stays awake', why: 'x', state: 'todo', stage: 1, settings: ['KEEP_AWAKE'] }] }, run: async (page) => {
    const row = page.locator('#checklist li.todo', { has: page.locator('.title:text-is("This Mac stays awake")') });
    await row.waitFor({ timeout: 5000 });
    const has = (await row.locator('.actions button').allTextContents()).join('|');
    if (has !== 'Turn on') throw new Error('the step has: ' + has);
    await row.locator('button:text-is("Turn on")').click();
    await page.waitForFunction(() => window.__MOCK.saved?.KEEP_AWAKE === 'true', null, { timeout: 3000 });
  } },
  { name: "Setup: a step that can run has one button, its settings a link beside it; one that can't yet, Fill in settings", screen: 'setup', mock: { setup: [
    { id: 'tunnel', title: 'Access away from home (Cloudflare Tunnel)', why: 'x', state: 'todo', stage: 3, settings: ['TUNNEL_TOKEN'], run: [['up', '--apply']], runLabel: 'Start the tunnel' },
    { id: 'heartbeat', title: 'Alerts when this machine is down', why: 'x', state: 'todo', stage: 3, settings: ['HEARTBEAT_URL'], open: 'https://healthchecks.io/' },
    { id: 'a', title: 'Step A', why: 'x', state: 'todo', stage: 1 }] }, run: async (page) => {
    await page.click('#toggleLater', { timeout: 5000 });
    const tunnel = page.locator('#checklist li.todo', { has: page.locator('.title:text-is("Access away from home (Cloudflare Tunnel)")') });
    await tunnel.waitFor({ timeout: 3000 });
    const buttons = await tunnel.locator('.actions button').allTextContents();
    if (buttons.join('|') !== 'Start the tunnel') throw new Error('the tunnel row has buttons: ' + buttons.join(', '));
    if (await tunnel.locator('.actions a:text-is("Settings")').count() !== 1) throw new Error('no Settings link beside Start the tunnel');
    const heartbeat = page.locator('#checklist li.todo', { has: page.locator('.title:text-is("Alerts when this machine is down")') });
    if ((await heartbeat.locator('.actions button').allTextContents()).join('|') !== 'Fill in settings') throw new Error('a step with nothing to run lost Fill in settings');
  } },
  { name: "Setup's tiles say a few words, the rest on hover, the time as the app writes one", screen: 'setup', run: async (page) => {
    await page.waitForSelector('#health-agent', { timeout: 5000 });
    const sub = await page.textContent('#health-agent .sub');
    if (!/^Checked |^No check yet/.test(sub.trim())) throw new Error('the agent says: ' + sub);
    if (/every night|15 minutes|03:30/.test(sub)) throw new Error('what it does is still under it: ' + sub);
    const hover = await page.getAttribute('#health-agent', 'title');
    if (!/every night at 3:30\s?AM and checks every app every 15 minutes/.test(hover || '')) throw new Error('on hover: ' + hover);
    const power = await page.textContent('#health-power .sub');
    if (power.includes('the screen still sleeps')) throw new Error('Power still explains: ' + power);
  } },
  { name: 'SteamOS: Set up Docker for me moves its bar through the download', screen: 'setup', mock: {
    host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde', runtimeOK: false },
    setup: [{ id: 'runtime', title: 'Docker', why: 'The apps run in Docker.', state: 'todo', run: [['runtime', 'install', '--apply']], runLabel: 'Set up Docker for me' }],
    runSteps: { runtime: [{ n: 1, total: 3, text: 'Downloading Docker', percent: 40 }, { n: 1, total: 3, text: 'Downloading Docker', percent: 90 }] },
  }, run: async (page) => {
    await page.click('button:has-text("Set up Docker for me")', { timeout: 5000 });
    await page.waitForSelector('#setupProgress:not([hidden]) .step:has-text("Downloading Docker · 90% · 1 of 3")', { timeout: 5000 });
    const width = await page.evaluate(() => document.querySelector('#setupProgress .fill').style.width);
    if (width !== '30%') throw new Error(`the bar is at ${width}, not 30% (90% of the first of three steps)`);
  } },
  // The foot says the machine's free space and power; the system and version are its tooltip, whole.
  { name: 'The footer keeps the version whole on Windows', screen: 'setup', mock: { host: { ...host, os: 'Windows 11 Pro 24H2' } }, run: async (page) => {
    await page.waitForSelector('#foot .machine[title*="Windows 11 Pro 24H2 · "]', { timeout: 5000 });
    const lines = await page.evaluate(() => [...document.querySelectorAll('#foot .part')].map((e) => e.getClientRects().length));
    if (lines.some((n) => n !== 1)) throw new Error(`a footer part wraps: ${lines}`);
  } },
  { name: 'Keyboard: Ctrl+2 opens Status on Windows', screen: 'setup', mock: { platform: 'Win32' }, run: async (page) => {
    await page.keyboard.press('Control+2');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
    if (!(await page.$('html.os-windows'))) throw new Error('no os-windows class');
  } },
  { name: 'Keyboard: ⌘2 opens Status on a Mac', screen: 'setup', run: async (page) => {
    await page.keyboard.press('Meta+2');
    await page.waitForSelector('#status.screen.active', { timeout: 5000 });
  } },
  // A household member's private Finances on her phone's page (private-finances.md, step 3; mock.js's M.person):
  // turned on with Face ID's passkey, her recovery code shown once and two of its words typed back; then the
  // computer keeps only what it can't open, her Finances drawn from the phone's own projection, Lock drops them,
  // and Face ID or the recovery code opens them again. Nothing plain is left in the page's storage.
  ...[['with Face ID', { passkey: true }], ['with a passphrase, where the passkey can’t lock them', { passkey: 'noprf' }]].map(([how, extra]) => ({ name: `Private Finances on a member’s phone: made private ${how}, locked, opened again`, screen: 'finances', phone: ['companion', 'finances'], mock: { person: 'anna', ...extra }, run: async (page) => {
    const words = await makePrivate(page, extra.passkey === 'noprf' ? 'correct horse battery' : '');
    const m = await page.evaluate(() => ({ sealed: JSON.stringify(window.__MOCK.sealed || null), removed: window.__MOCK.plainRemoved, made: window.__MOCK.passkeyMade }));
    if (!m.removed || m.sealed === 'null' || /Chase|Checking|cushion/.test(m.sealed)) throw new Error('the computer was given her plain Finances, or kept them: ' + m.sealed.slice(0, 200));
    if (extra.passkey === true && m.made !== 1) throw new Error('no passkey was made for Face ID');
    // Her Finances, from the phone's projection, while the plain calls are refused.
    await page.waitForSelector('#finances.active #finRoot:not([hidden]) .fx-board .fx-widget', { timeout: 5000 });
    if (await page.locator('#finRoot :text("are private: they open")').count()) throw new Error('the plain refusal is shown');
    await page.click('#finPrivateOpen button:text-is("Lock")');
    await page.waitForSelector('#finPrivateLocked', { timeout: 3000 });
    if (await page.locator('#finRoot').isVisible()) throw new Error('locked, but Finances still show');
    const kept = await keptInPage(page);
    if (/Chase|cushion|anna|"plan"/.test(kept.all) || kept.dbs.some((d) => d !== 'homelab-private') || /Chase|cushion|"plan"|Made-up/.test(kept.sealed)) throw new Error('something plain is kept in the page: ' + JSON.stringify(kept).slice(0, 300));
    if (!/"envelope"/.test(kept.sealed) || JSON.parse(kept.sealed).key) throw new Error('the sealed copy for offline is not kept, or a key is kept with it: ' + kept.sealed.slice(0, 200));
    if (extra.passkey === true) {
      await page.click('#finPrivateLocked button:text-is("Unlock with Face ID")');
    } else {
      await page.fill('#finPrivateLocked input[type=password]', 'correct horse batter');
      await page.click('#finPrivateLocked button:text-is("Unlock")');
      await page.waitForSelector('#finPrivateLocked [role=alert]:has-text("That passphrase doesn’t open")', { timeout: 8000 });
      await page.fill('#finPrivateLocked input[type=password]', 'correct horse battery');
      await page.click('#finPrivateLocked button:text-is("Unlock")');
    }
    await page.waitForSelector('#finPrivateOpen', { timeout: 8000 });
    await page.waitForSelector('#finRoot:not([hidden]) .fx-board .fx-widget', { timeout: 5000 });
    // Another screen picked locks them; the recovery code opens them too, and a wrong one is refused in plain words.
    await page.click('nav button[data-screen="status"]');
    await page.click('nav button[data-screen="finances"]');
    await page.waitForSelector('#finPrivateLocked', { timeout: 3000 });
    await page.click('#finPrivateLocked button:text-is("Use your recovery code")');
    await page.fill('#finPrivateWords', [...words.slice(1), words[0]].join(' '));
    await page.click('#finPrivateLocked button:text-is("Unlock")');
    await page.waitForSelector('#finPrivateLocked [role=alert]:has-text("That recovery code doesn’t open these Finances")', { timeout: 8000 });
    await page.fill('#finPrivateWords', words.join(' ').toUpperCase());
    await page.click('#finPrivateLocked button:text-is("Unlock")');
    await page.waitForSelector('#finPrivateOpen', { timeout: 8000 });
  } })),
  // Her own phone that may only look gets no offer to make them private; the owner's phone neither.
  ...[['a member’s phone that only looks', { person: 'anna', phoneFinances: 'view' }], ['the owner’s phone', {}]].map(([who, m]) => ({ name: `Private Finances: no offer on ${who}`, screen: 'finances', phone: ['companion', 'finances'], mock: m, run: async (page) => {
    await page.waitForSelector('#finances.active .fx-board .fx-widget', { timeout: 5000 });
    if (await page.locator('#finPrivate .fx-private').count()) throw new Error('offered to make them private');
  } })),
  // Account 3's tester, task 2: a stopped app's page says what to do, whatever stopped it, under its name.
  ...[
    ['stopped by you', { stopped: { mealie: { since: new Date().toISOString() } } }, {}, 'You stopped it, so nothing starts it by itself. Start starts it again.'],
    ['kept restarting', { stopped: { mealie: { since: new Date().toISOString(), why: 'restarting', restarts: 5 } } }, {}, 'The watchdog stopped it after Docker restarted it again and again; its log below says why. Once that is put right, Start tries again.'],
    ['out of memory', {}, { stoppedWhy: 'it ran out of memory' }, "If it runs out again, stop an app you aren't using, or give Docker more memory. Start tries again."],
    ['its port taken', {}, { stoppedWhy: 'another program is using its port 9925' }, 'Another program has port 9925. Quit it, then Start.'],
    ['stopped outside the homelab', {}, {}, 'It was stopped outside the homelab (by Docker, or a shutdown). Start starts it again.'],
  ].map(([what, extra, app, words]) => ({ name: `A stopped app's page says what to do: ${what}`, screen: 'app:mealie',
    mock: { ...pageMock, status: { ...status, ...extra, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, ...app } : a)) } }, run: async (page) => {
    await page.waitForSelector(`.pagehead .stopnext:has-text("${words.replace(/"/g, '\\"')}")`, { timeout: 5000 });
    if (await page.isVisible('.pagehead .stopnext .lookonly')) throw new Error('the computer says a phone can only look');
  } })),
  // A stale copy says why in a word when its app isn't running, and nothing more when it runs.
  ...[['its app is stopped', status, 'Stopped'],
    ['its app runs', { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'running', health: 'healthy' } : a)) }, ''],
  ].map(([what, st, words]) => ({ name: `A stale copy says why: ${what}`, screen: 'backups', mock: { status: st }, run: async (page) => {
    await page.waitForSelector('tr.copy.stale:has-text("Mealie")', { timeout: 5000 });
    const note = await page.locator('tr.copy.stale:has-text("Mealie") .note').allTextContents();
    if (note.join('') !== words) throw new Error(`its note: ${note.join(' | ')}`);
  } })),
  // A right-click on a screen in the sidebar opens its own menu at the pointer, without picking the screen: each item opens
  // its screen and does what its button there does (Update all shows its list first). From the keyboard too; Escape closes
  // it back on the sidebar, and a press elsewhere (as WebKit's) closes it.
  { name: 'Right-click the sidebar: each screen’s own menu', screen: 'setup', mock: { jobApps: { 'update-all': ['navidrome', 'vikunja', 'mealie'] } }, run: async (page) => {
    const menu = page.locator('#contextMenu .rowmenu');
    const items = async () => (await menu.locator('[role=menuitem]').allTextContents()).map((t) => t.trim());
    const rightClick = async (screen) => {
      const b = await page.locator(`nav button[data-screen=${screen}]`).boundingBox();
      await page.mouse.click(b.x + 30, b.y + b.height / 2, { button: 'right' });
      await menu.waitFor({ timeout: 2000 });
      return b;
    };
    const b = await rightClick('status');
    if ((await items()).join('|') !== 'Check again|Update all apps…|Back up now|Customize sidebar') throw new Error('Status: ' + (await items()).join(', '));
    if ((await menu.getAttribute('aria-label')) !== 'Home') throw new Error('the menu is named ' + await menu.getAttribute('aria-label'));
    const m = await menu.boundingBox();
    if (Math.abs(m.x - (b.x + 30)) > 2 || Math.abs(m.y - (b.y + b.height / 2)) > 2) throw new Error(`the menu opened at ${m.x},${m.y}, not at the pointer`);
    const missed = await page.$$eval('#contextMenu [role=menuitem]', (bs) => bs.filter((x) => { const r = x.getBoundingClientRect(); const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !at || !x.contains(at); }).map((x) => x.textContent.trim()));
    if (missed.length) throw new Error(`cut off: ${missed.join(', ')}`);
    if (!(await page.isVisible('#setup.active'))) throw new Error('the right-click picked the screen');
    await page.keyboard.press('Escape');
    await menu.waitFor({ state: 'detached', timeout: 1000 });
    // Backups: Back up now and Test a restore.
    await page.locator('#tiles').dispatchEvent('mousedown', { detail: 1 });
    await menu.waitFor({ state: 'detached', timeout: 1000 });
    // Finances, from the keyboard: Shift+F10 on its button, the first item focused, the arrows, Return.
    await page.focus('nav button[data-screen=finances]');
    await page.keyboard.press('Shift+F10');
    await menu.waitFor({ timeout: 2000 });
    if ((await items()).join('|') !== 'Check again|Add a transaction|Update balances|Hide amounts|Customize sidebar') throw new Error('Finances: ' + (await items()).join(', '));
    if ((await page.evaluate(() => document.activeElement.textContent.trim())) !== 'Check again') throw new Error('the first item is not focused');
    await page.keyboard.press('Escape');
    await menu.waitFor({ state: 'detached', timeout: 1000 });
    if ((await page.evaluate(() => document.activeElement.dataset.screen)) !== 'finances') throw new Error('Escape did not go back to the sidebar');
    await page.keyboard.press('Shift+F10');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#finances.active', { timeout: 3000 });
    await page.waitForSelector('#finSheet:not([hidden])', { timeout: 3000 });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 3000 });
    // Update all opens Status and its list, as its button does (a sheet that owns the window): nothing is updated yet.
    await rightClick('status');
    await menu.locator('[role=menuitem]:text-is("Update all apps…")').click();
    await page.waitForSelector('#status.active', { timeout: 3000 });
    await page.waitForSelector('#cliPanel:not([hidden]) #cliTitle:text-is("2 updates ready")', { timeout: 5000 });
    await page.waitForSelector('#cliActions button:text-is("Update all")', { timeout: 5000 });
    const ran = await page.evaluate(() => window.__MOCK.homelabRan || []);
    if (ran.length || (await page.evaluate(() => window.__MOCK.calls.UpdatePlan)) !== 1) throw new Error('ran: ' + ran.join());
  } },
  ...[['Mac', { platform: 'MacIntel' }], ['Windows', { platform: 'Win32' }], ['GNOME', { platform: 'Linux x86_64', host: { ...host, os: 'Ubuntu 24.04', machine: 'this machine', desktop: 'gnome' } }], ['KDE', { platform: 'Linux x86_64', host: { ...host, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', desktop: 'kde' } }]]
    .flatMap(([sys, m]) => ['status', 'backups', 'setup', 'settings', 'finances', 'tidy', 'app:vikunja'].map((screen) => ({ name: `Nothing scrolls sideways in the smallest window, ${screen.replace('app:vikunja', 'an app’s page')}, ${sys}`, screen, mock: { ...m, weekly: longWeek,
      status: { ...status, apps: status.apps.map((a, i) => ({ ...a, address: a.address && a.address.replace('example.com', 'our-family-homelab.com'), ...(i % 5 === 2 ? { state: 'stopped', waitingFor: '/Volumes/Hobbies' } : {}), ...(i % 7 === 1 ? { restarts: 3, held: true, settingsChanged: true } : {}) })) } }, run: async (page) => {
      await page.setViewportSize({ width: 860, height: 560 });
      await page.waitForTimeout(300);
      for (const zoom of ['1', '1.2', '1.5', '2']) {
        await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
        await page.waitForTimeout(100);
        const wide = await page.evaluate(() => {
          const m = document.querySelector('main'), screen = document.querySelector('.screen.active').getBoundingClientRect();
          if (m.scrollWidth > m.clientWidth + 1) return `${m.scrollWidth}px of content in ${m.clientWidth}px`;
          // Nor does anything stick out of the screen, or get cut off by its card.
          const out = [...document.querySelectorAll('.screen.active .header .toolbar, .screen.active .tile .sub > *, #copiesCard table')].filter((e) => e.checkVisibility())
            .find((e) => e.getBoundingClientRect().right > Math.min(screen.right, e.parentElement.getBoundingClientRect().right) + 1);
          if (out) return `${out.id || out.className || out.tagName} sticks out: "${out.textContent.trim().slice(0, 40)}"`;
          const cut = [...document.querySelectorAll('.screen.active .tile .sub .trend')].find((e) => e.checkVisibility() && e.scrollWidth > e.clientWidth + 1);
          return cut ? `"${cut.textContent.trim()}" is cut off` : '';
        });
        if (wide) throw new Error(`at text size ${zoom}, the screen scrolls sideways: ${wide}`);
      }
    } }))),
  ...[['an app’s page', 'app:vikunja', '#app .pagecols']].map(([label, screen, sel]) => ({ name: `${label}: two columns only when there is room for both at the text size`, screen, mock: pageMock, run: async (page) => {
    for (const [w, h, zoom, want] of [[1280, 800, '1', 2], [1440, 900, '2', 1], [1280, 800, '1.5', 1]]) {
      await page.setViewportSize({ width: w, height: h });
      await page.evaluate((z) => document.documentElement.style.setProperty('--zoom', z), zoom);
      await page.waitForSelector(sel, { state: 'attached', timeout: 5000 });
      await page.waitForTimeout(100);
      const n = await page.$eval(sel, (e) => getComputedStyle(e).gridTemplateColumns.split(' ').length);
      if (n !== want) throw new Error(`in a ${w}×${h} window at text size ${zoom}: ${n} columns, not ${want}`);
    }
  } })),
  // A big monitor: every screen sits in the middle of the space beside the sidebar, not against it.
  ...['status', 'backups', 'settings', 'setup', 'finances', 'app:vikunja'].map((screen) => ({ name: `A big monitor centers ${screen === 'app:vikunja' ? 'an app\'s page' : 'the ' + screen[0].toUpperCase() + screen.slice(1) + ' screen'}`, screen, mock: screen === 'app:vikunja' ? pageMock : undefined, run: async (page) => {
    await page.setViewportSize({ width: 2560, height: 1440 });
    await page.waitForTimeout(300);
    const gaps = await page.evaluate(() => {
      const m = document.querySelector('main'), s = document.querySelector('main > .screen.active');
      const mr = m.getBoundingClientRect(), sr = s.getBoundingClientRect(), cs = getComputedStyle(m);
      return { left: sr.left - mr.left - parseFloat(cs.paddingLeft), right: mr.right - parseFloat(cs.paddingRight) - (mr.width - m.clientWidth) - sr.right };
    });
    if (gaps.left < 100 || Math.abs(gaps.left - gaps.right) > 2) throw new Error(`${Math.round(gaps.left)}px on the left and ${Math.round(gaps.right)}px on the right`);
  } })),
  { name: 'A Setup step’s buttons go under its words in a narrow window', screen: 'setup', run: async (page) => {
    await page.setViewportSize({ width: 860, height: 560 });
    await page.waitForSelector('.checklist > li > .actions button', { timeout: 5000 });
    const bad = await page.$$eval('.checklist > li:not(.fold, .alldone):has(> .actions button)', (li) => li.map((l) => {
      const t = l.querySelector('.title').getBoundingClientRect(), a = l.querySelector(':scope > .actions').getBoundingClientRect();
      return a.top < t.bottom ? l.querySelector('.title').textContent : '';
    }).filter(Boolean));
    if (bad.length) throw new Error(`buttons beside the words of: ${bad.join(', ')}`);
  } },
  // The phone zoomed in by its browser: 390 px at 150% is a 260 px page, at 175% about 213 px.
  ...[['status', 260], ['backups', 260], ['app:vikunja', 213], ['status', 213], ['backups', 213]].map(([screen, w]) => ({ name: `The phone zoomed in, ${w}px: ${screen === 'app:vikunja' ? 'an app’s page' : screen[0].toUpperCase() + screen.slice(1)} cuts nothing off and does not slide sideways`, screen, phone: ['companion', 'can-change'], mock: screen === 'app:vikunja' ? pageMock : undefined, run: async (page) => {
    await page.setViewportSize({ width: w, height: 600 });
    await page.waitForTimeout(400);
    const out = await page.evaluate(() => {
      const m = document.querySelector('main'), edge = m.getBoundingClientRect().right - parseFloat(getComputedStyle(m).paddingRight) + 1, found = [];
      if (m.scrollWidth > m.clientWidth + 1) found.push(`the page slides sideways (${m.scrollWidth} px in ${m.clientWidth})`);
      for (const e of m.querySelectorAll('.screen.active *')) {
        if (!e.checkVisibility() || !e.getBoundingClientRect().width) continue;
        const cs = getComputedStyle(e), text = e.textContent.trim().slice(0, 30);
        if (e.children.length < 3 && cs.textOverflow === 'ellipsis' && e.scrollWidth > e.clientWidth + 2) found.push(`"${text}" is cut off`);
        else if (!e.children.length && e.getBoundingClientRect().right > edge && !e.closest('table')) found.push(`"${text}" sticks out`);
        else if (e.matches('table.grouped th') && e.getBoundingClientRect().right > edge) found.push(`the heading "${text}" sticks out`);
      }
      return [...new Set(found)];
    });
    if (out.length) throw new Error(out.slice(0, 6).join('; '));
  } })),
  // Each Dashboard card that sums something up opens what is behind it from its title (a click or a tap; the keyboard
  // has the ↗ or See all beside it): Spent this month its month's transactions, Cash flow and Where it goes Recurring,
  // Renewing soon the subscriptions, Budgets to watch and Latest transactions Transactions, Checking ahead the calendar,
  // This paycheck Paychecks, Net worth its tab. On the phone's page too, a phone allowed only to look included.
  ...[['the computer', undefined, {}], ['a phone allowed only to look', ['companion', 'finances'], { finances: { ...finances, readOnly: true } }]].map(([where, phone, mock]) => ({ name: `Finances: a Dashboard card's title opens what it sums up, ${where}`, screen: 'finances', phone, mock, run: async (page) => {
    // Bills & paychecks' own pages are picked in the page's header on the computer.
    const bills = { Recurring: 'List', Paychecks: 'Paychecks' };
    const page2 = (name) => `${bills[name] ? `#finRoot .fx-topbar .fx-billview [aria-checked="true"]:text-is("${bills[name]}")` : `#finMenu [aria-current="page"]:has-text("${name}")`}, #finRoot .fintabs .sidedropbtn:has-text("${name}")`;
    // The computer's Dashboard has the picture's cards (redesign-loop R3); the phone's keeps the rest until R10.
    const cards = phone ? [
      ['.fx-spentmonth', page2('Transactions'), async () => { if ((await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-10') throw new Error('Spent this month: not October'); }],
      ['.fx-flow', page2('Recurring')],
      ['.fx-spend', page2('Recurring')],
      ['.fx-budgets', page2('Transactions')],
      ['.fx-latest', page2('Transactions')],
      ['.fx-checking', '#finRoot .fx-billview [aria-checked="true"]:text-is("Calendar")'],
      ['.fx-paycheck', page2('Paychecks')],
      ['.fx-worthmini', page2('Net worth')],
      ['.fx-trend', '#finRoot .fx-account'],
    ] : [
      ['.fx-lead', page2('Paychecks')],
      ['.fx-latest', page2('Transactions')],
      ['.fx-worthmini', page2('Net worth')],
      ['.fx-flow', page2('Recurring')],
      ['.fx-spentmonth', page2('Transactions'), async () => { if ((await page.inputValue('.fx-txfilters select[aria-label="Month"]')) !== '2026-10') throw new Error('Where the money went: not October'); }],
      ['.fx-budgets', page2('Budgets')],
    ];
    for (const [card, there, more] of cards) {
      await finTab(page, 'Dashboard', { timeout: 5000 });
      // A phone's Dashboard is in parts: the one the card is in.
      if (phone) for (const part of ['Today', 'Paycheck', 'Spending', 'Worth']) { await finPart(page, part); if (await page.locator(`#finRoot ${card}`).count()) break; }
      const title = page.locator(`#finRoot ${card} button.fx-titleopen`);
      if (!(await title.count())) { if (phone && (card === '.fx-latest')) continue; throw new Error(`${card}: its title opens nothing`); }
      await title.scrollIntoViewIfNeeded();
      await title.click({ timeout: 5000 });
      await page.waitForSelector(there, { timeout: 5000 }).catch(() => { throw new Error(`${card}: did not open ${there}`); });
      if (more) await more();
    }
  } })),
  // Budgets with long names, at half width on the Dashboard and on a phone: a line under a name breaks only between its
  // parts (the period, what is spent of what it may take, what came from last time), never inside an amount or "of";
  // what is left and its day's allowance keep one line each; and every bar is as wide as the others, so they line up.
  ...[['the Dashboard at 1100px', undefined], ['a phone', ['companion', 'finances']]].map(([where, phone]) => ({ name: `Finances: budgets with long names keep their figures whole and their bars in line, ${where}`, screen: 'finances', phone, mock: { finances: { ...finances, budgets: [
    { category: 'Restaurants and takeout', per: 'month', start: '2026-10-01', last: '2026-10-31', amount: 600, spent: 570, left: 30, pace: 580.65 },
    { category: 'Streaming and subscriptions', per: 'month', start: '2026-10-01', last: '2026-10-31', amount: 150, spent: 200, left: -50, pace: 145.16 },
    { category: 'Groceries', per: 'month', start: '2026-10-01', last: '2026-10-31', amount: 1200, spent: 1150.5, left: 49.5, pace: 1100, rolled: 125.4 },
    { category: "Kids' activities and school", per: 'paycheck', start: '2026-10-23', last: '2026-11-05', amount: 250, spent: 240, left: 10, pace: 200 },
  ] } }, run: async (page) => {
    if (!phone) await page.setViewportSize({ width: 1100, height: 900 });
    await page.waitForSelector('.fx-budgets .fx-budgetbar', { timeout: 5000 });
    const bad = await page.$$eval('.fx-budgets li', (rows) => {
      const lines = (range) => new Set([...range.getClientRects()].filter((r) => r.width > 0).map((r) => Math.round(r.top))).size;
      const out = [];
      for (const li of rows) {
        const name = li.querySelector('.grow > strong')?.textContent;
        const sub = li.querySelector('.grow > .muted');
        // Each amount with the words that join it to the next ("$200.00 of $150.00", "with $125.40 from last time").
        const text = [];
        const walk = document.createTreeWalker(sub, NodeFilter.SHOW_TEXT);
        for (let n = walk.nextNode(); n; n = walk.nextNode()) text.push(n);
        const all = text.map((n) => n.data).join('');
        for (const m of all.matchAll(/\$[\d,.]+ of \$[\d,.]+|\(with \$[\d,.]+ from last time\)|This (month|pay period), to \w+ \d+/g)) {
          const r = document.createRange();
          let at = 0;
          for (const n of text) {
            const end = at + n.data.length;
            if (m.index >= at && m.index < end) r.setStart(n, m.index - at);
            if (m.index + m[0].length > at && m.index + m[0].length <= end) r.setEnd(n, m.index + m[0].length - at);
            at = end;
          }
          if (lines(r) > 1) out.push(`${name}: "${m[0]}" breaks`);
        }
        for (const part of li.querySelectorAll('.fx-budgetday')) {
          const r = document.createRange();
          r.selectNodeContents(part);
          if (lines(r) > 1) out.push(`${name}: "${part.textContent}" breaks`);
        }
      }
      const bars = [...document.querySelectorAll('.fx-budgets .fx-budgetbar')].map((b) => Math.round(b.getBoundingClientRect().width));
      if (Math.max(...bars) - Math.min(...bars) > 1) out.push(`bars ${bars}`);
      return out;
    });
    if (bad.length) throw new Error(bad.join('; '));
  } })),
  // The logo service (the owner, Dec 3: rich logos, each name looked up once and kept). On (the household's key on the
  // computer): every payee and bill drawn as a glyph or its name is asked by its website, a payee with no brand by
  // its name, and each is drawn with what came back; nothing is asked twice, nor what the household has had asked before,
  // a person's name, or a kind of bill.
  ...[['off', false], ['on', true]].map(([state, on]) => ({ name: `Finances: the logo service ${state}`, screen: 'finances', mock: { logoService: on, noLogo: ['Blue Bottle Coffee'],
    finances: { ...finances, plan: { ...finances.plan, logosAsked: ['name:joes pizza'], logosTried: ['name:joes pizza'] } },
    ledger: { rev: 'r1', transactions: [...ledger.transactions,
      { id: 'u1', date: '2026-10-29', account: 'chk', amount: -42.18, payee: 'Publix', category: 'Groceries' },
      { id: 'u2', date: '2026-10-29', account: 'visa', amount: -6.5, payee: 'Blue Bottle Coffee' },
      { id: 'u3', date: '2026-10-25', account: 'visa', amount: -31, payee: "Joe's Pizza", category: 'Dining' },
      { id: 'u6', date: '2026-10-26', account: 'visa', amount: -18.4, payee: 'Sunset Diner' },
      { id: 'u4', date: '2026-10-25', account: 'chk', amount: -50, payee: "Jordan's lunch money" },
      { id: 'u5', date: '2026-10-24', account: 'chk', amount: -60, payee: 'Water bill' },
      { id: 'u7', date: '2026-10-24', account: 'chk', amount: -88, payee: 'Farmers Insurance' },
    ] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const row = (payee) => page.locator(`.fx-txday li:has(:text-is("${payee}"))`).first();
    if (!on) {
      await page.waitForTimeout(500);
      if (!(await row('Blue Bottle Coffee').locator('.fx-txlead .fmark.auto').count()) || await page.locator('.fx-txday .fx-txlead .fmark.own').count()) throw new Error('with the service off a payee\'s mark changed');
      await finTab(page, 'Dashboard');
      await finTab(page, 'Transactions');
      const rounds = await page.evaluate(() => window.__MOCK.logoRounds || []);
      if (rounds.length > 1) throw new Error(`asked ${rounds.length} times with the service off`);
      return;
    }
    await page.waitForSelector('.fx-txday li:has(:text-is("Sunset Diner")) .fx-txlead .fmark.own img', { timeout: 5000 });
    if (!(await row('Farmers Insurance').locator('.fx-txlead .fmark.own img').count())) throw new Error('the logo found for Farmers is not shown');
    // A shop with its own logo in the app shows that one, never a fetched one.
    for (const payee of ['Costco', 'Shell', 'Publix']) if (!(await row(payee).locator('.fx-txlead .fmark.logo.art:not(.own) img').count())) throw new Error(`${payee}'s own logo was not drawn`);
    for (const payee of ['Blue Bottle Coffee', "Joe's Pizza", "Jordan's lunch money"]) if (!(await row(payee).locator('.fx-txlead .fmark.auto').count())) throw new Error(`${payee} lost its own mark`);
    if (await row('Water bill').locator('.fx-txlead .fmark.own').count()) throw new Error('a kind of bill was asked by name');
    await finTab(page, 'Dashboard');
    await finTab(page, 'Transactions');
    await page.waitForTimeout(400);
    const asks = (await page.evaluate(() => window.__MOCK.logoRounds)).flat();
    const keys = asks.map((a) => a.key);
    for (const k of ['name:sunset diner', 'farmers', 'name:blue bottle coffee']) if (!keys.includes(k)) throw new Error(`${k} not asked: ${keys}`);
    // A bank, a card, a broker, a shop or a subscription is drawn in the app: nothing is asked for it.
    for (const k of ['chase', 'fidelity', 'bankofamerica', 'robinhood', 'costco', 'shell', 'publix', 'netflix']) if (keys.includes(k)) throw new Error(`${k} asked, though the app draws it`);
    for (const k of ['name:joes pizza', 'name:jordans lunch money', 'name:water bill']) if (keys.includes(k)) throw new Error(`${k} asked`);
    if (new Set(keys).size !== keys.length) throw new Error(`asked twice: ${keys}`);
    if (asks.find((a) => a.key === 'farmers')?.site !== 'farmers.com' || asks.find((a) => a.key === 'name:sunset diner')?.site) throw new Error(`asked ${JSON.stringify(asks.slice(0, 5))}`);
    if (asks.some((a) => /\d/.test(a.name) && /\./.test(a.name))) throw new Error('an amount went with a name');
    if (process.env.SMOKE_SHOTS) { mkdirSync(process.env.SMOKE_SHOTS, { recursive: true }); await page.locator('.fx-transactions').screenshot({ path: join(process.env.SMOKE_SHOTS, `logo-service-${await page.evaluate(() => document.documentElement.dataset.theme || 'light')}.png`) }); }
  } })),
];
