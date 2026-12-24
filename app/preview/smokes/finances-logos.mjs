// Finances' smokes: logos and marks for accounts, payments and payees.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { finances, ledger, LOGO_FX, logoSheet } from '../fixtures/finances.mjs';
import { acctForm, finAdd, finCardPage, finTab } from '../fixtures/steps-finances.mjs';

export const financesLogosSmokes = [
  // A form opens with the logo picked in view, however far down the list it is.
  // A bank, broker or lender no logo is drawn for: a coloured mark of its own, never a grey icon; a listed one keeps its logo.
  { name: 'Finances: every financial institution has a logo, one not listed a coloured mark', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts,
    { id: 'u1', name: 'Pinewood Teachers Union', kind: 'savings', balance: 100 }, { id: 'u2', name: 'Harbor Street Lending', kind: 'loan', balance: 100 },
    { id: 'u3', name: 'Fidelity Rollover', kind: 'retirement', balance: 100 }, { id: 'u4', name: 'Amex Blue', kind: 'card', balance: 100 }, { id: 'u5', name: 'Platinum Card', kind: 'card', balance: 100 }, { id: 'u6', name: 'Blue Cash Preferred', kind: 'card', balance: 100 }] } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const mark = (name) => page.locator(`#finRoot li:has-text("${name}") .fmark`).first();
    for (const name of ['Pinewood Teachers Union', 'Harbor Street Lending']) {
      await mark(name).waitFor({ timeout: 5000 });
      const cls = await mark(name).getAttribute('class');
      if (!/\bstock\b/.test(cls) || /\bicon\b/.test(cls)) throw new Error(`${name} is drawn as ${cls}`);
    }
    for (const name of ['Fidelity Rollover', 'Amex Blue', 'Platinum Card', 'Blue Cash Preferred']) if (!/\bart\b/.test(await mark(name).getAttribute('class'))) throw new Error(name + ' has no logo');
  } },
  { name: 'Finances: a form opens with its logo picked in view', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '#finRoot .fx-acctgroup .rowopen:has(strong:text-is("Mortgage"))');
    await page.waitForTimeout(300);
    const seen = await page.$eval('#finSheet .brandgrid', (g) => { const on = g.querySelector('.on').getBoundingClientRect(), r = g.getBoundingClientRect(); return on.top >= r.top - 1 && on.bottom <= r.bottom + 1; });
    if (!seen) throw new Error('Wells Fargo, picked, is scrolled out of sight');
    // With none picked, the grid starts at its top, not at "None" at its end.
    await page.keyboard.press('Escape');
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.waitForTimeout(300);
    if (await page.$eval('#finSheet .brandgrid', (g) => g.scrollTop) > 0) throw new Error('a new account opens its banks scrolled down');
  } },
  // Fidelity (no simple-icons mark) stands as its initial on its green, as a bank in no library does.
  { name: 'Finances: Fidelity and Ally show their own logos, not an initial', screen: 'finances', run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const fid = await page.$eval('.fx-acctgroup li:has-text("Fidelity 401(k)") .fmark.logo.whole img', (e) => [decodeURIComponent(e.src).includes('#368727'), e.complete && e.naturalWidth > 0, e.getBoundingClientRect().width === e.parentElement.getBoundingClientRect().width]);
    if (fid.includes(false)) throw new Error(`Fidelity's green pyramid: in its green, drawn, filling its circle: ${fid}`);
    if (await page.locator('.fx-acctgroup .fmark.mono:not(.auto)').count()) throw new Error('an account still shows letters');
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.fill('#finSheet .brandsearch', 'ally');
    await page.waitForSelector('#finSheet .brandgrid button:has-text("Ally") .fmark.whole img', { timeout: 5000 });
  } },
  { name: 'Finances: a payment with no logo picked shows the brand in its name, and a yearly one its next day', screen: 'finances', run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has-text("AMC A-List") .fmark.logo', { timeout: 5000 });
    // A made-up name holds no brand: Lumora Pro shows no logo, as HOA doesn't.
    if (await page.$('.fx-payments li:has-text("Lumora Pro") .fmark.logo')) throw new Error('Lumora Pro has a logo: no brand is in its name');
    await page.waitForSelector('.fx-payments li:has-text("Lumora Pro") .fx-next:has-text("Oct 23, 2027"):has-text("in 12 months")', { timeout: 5000 });
    if (await page.$('.fx-payments li:has-text("HOA") .fmark.logo')) throw new Error('HOA has a logo: no brand is in its name');
  } },
  // A bill with no brand shows what it is for, read from its name; the checking line's day card shows each mark.
  { name: 'Finances: a payment with no brand shows what it is for, and the day card its marks', screen: 'finances', run: async (page) => {
    await finCardPage(page, '.fx-checking');
    await page.locator('.fx-checking .fx-plot').scrollIntoViewIfNeeded({ timeout: 5000 });
    const box = await page.locator('.fx-checking .fx-plot').boundingBox({ timeout: 5000 });
    let found = false;
    for (let x = 2; x < box.width && !found; x += box.width / 62) {
      await page.mouse.move(box.x + x, box.y + box.height / 2);
      found = !!(await page.$('.fx-checking .fx-tip .fx-tiprow:has-text("Mortgage") .fmark.logo'));
    }
    if (!found) throw new Error('no day card shows the mortgage with its logo');
    await page.mouse.move(0, 0);
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const [name, icon] of [['Internet', 'internet'], ['Water and sewer', 'water'], ['Car insurance', 'insurance'], ['Groceries and gas', 'spending'], ['Electric', 'utilities'], ['HOA', 'home']]) {
      const got = await page.getAttribute(`.fx-payments li:has(.grow > strong:text-is("${name}")) .fmark.icon`, 'data-icon', { timeout: 5000 });
      if (got !== icon) throw new Error(`${name} shows ${got}, not ${icon}`);
    }
  } },
  // The homelab's own bills show their logos from their names, as typed.
  { name: 'Finances: the homelab\'s bills show their logos', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, ...['Plex Pass', 'Tailscale', 'Cloudflare', 'Hetzner', 'DigitalOcean', 'AWS', 'Namecheap', 'Porkbun', 'Bitwarden', 'Mullvad', 'GitHub Copilot', 'Docker Hub', 'Synology C2', 'Twitch Turbo', 'Discord Nitro'].map((name, i) => ({ id: 'hl' + i, name, amount: 5, kind: 'subscriptions', schedule: { every: 'month', start: '2026-01-02' } }))] } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    for (const name of ['Plex Pass', 'Tailscale', 'Cloudflare', 'Hetzner', 'DigitalOcean', 'AWS', 'Namecheap', 'Porkbun', 'Bitwarden', 'Mullvad', 'GitHub Copilot', 'Docker Hub', 'Synology C2', 'Twitch Turbo', 'Discord Nitro']) {
      if (!(await page.$(`.fx-payments li:has(.grow > strong:text-is("${name}")) .fmark.logo`))) throw new Error(`${name} has no logo`);
    }
  } },
  // An account's logo comes from its name as it is typed, a car's from its model, until one is picked; None picked by hand stays.
  { name: 'Finances: an account picks its logo from its name, a car from its model', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, accounts: [...finances.plan.accounts, { id: 'cx5', name: '2021 CX-5', kind: 'car', balance: 21000 }, { id: 'fund', name: 'Model 3 fund', kind: 'savings', balance: 900 }] } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    await page.waitForSelector('.fx-acctgroup li:has-text("2021 CX-5") .fmark.logo', { timeout: 5000 });
    if (await page.$('.fx-acctgroup li:has-text("Model 3 fund") .fmark.logo:not(.stock)')) throw new Error('a savings account took a car make from a model name');
    const picked = () => page.textContent('#finSheet .brandgrid button[aria-checked=true] > span:not(.fmark)');
    for (const [kind, name, want] of [['Checking', 'Chase Checking', 'Chase'], ['Credit card', 'Amex Platinum', 'American Express'], ['Retirement', 'Fidelity 401(k)', 'Fidelity'], ['Savings', 'BofA Savings', 'Bank of America'], ['Car', 'Ford F-150', 'Ford'], ['Car', 'My CX-5', 'Mazda']]) {
      await finAdd(page, 'Add an account');
      await page.click(`#finSheet button.kindrow:has(strong:text-is("${kind}"))`);
      await page.fill('#finSheet label:has-text("Name") input', name);
      if ((await picked()).trim() !== want) throw new Error(`${name} picked ${await picked()}, not ${want}`);
      await page.click('#finSheet button:text-is("Cancel")');
      if (await page.isVisible('#finSheet')) await page.click('#finSheet button:text-is("Cancel")');
      await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    }
    // None by hand stays None while the name goes on being typed, and is kept.
    await finAdd(page, 'Add an account');
    await page.click('#finSheet button.kindrow:has(strong:text-is("Checking"))');
    await page.fill('#finSheet label:has-text("Name") input', 'Chase');
    await page.click('#finSheet .brandgrid button:has-text("Another bank")');
    await page.fill('#finSheet label:has-text("Name") input', 'Chase joint checking');
    if ((await picked()).trim() !== 'Another bank') throw new Error(`None picked by hand became ${await picked()}`);
    await page.fill('#finSheet label:has-text("Balance") input', '10');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.accounts.at(-1));
    if (saved?.institution !== 'none') throw new Error(`saved ${JSON.stringify(saved)}`);
  } },
  // More institutions: a mark from simple-icons, or initials on the brand's colour where it has none (Fidelity, GEICO);
  // a brand that is an everyday word is read only from a name that is the brand ("Delta Dental" is no airline).
  { name: 'Finances: more institutions by their own marks, and no airline in Delta Dental', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, payments: [...finances.plan.payments, ...['GEICO', 'State Farm', 'Steam', 'Delta Dental', 'Delta Air Lines', 'Delta Plumbing', 'Farmers market', 'Rocket Mortgage', 'Spectrum internet', 'Box plan'].map((name, i) => ({ id: 'more' + i, name, amount: 5, kind: 'other', schedule: { every: 'month', start: '2026-01-02' } }))] } } }, run: async (page) => {
    await finTab(page, 'Recurring', { timeout: 5000 });
    const mark = (name) => `.fx-payments li:has(.grow > strong:text-is("${name}")) .fmark`;
    for (const [name, sel] of [['GEICO', '.logo.whole'], ['State Farm', '.logo.whole'], ['Steam', '.logo:not(.mono)'], ['Rocket Mortgage', '.logo.whole'], ['Spectrum internet', '.logo:not(.mono)'], ['Box plan', '.logo']]) {
      if (!(await page.$(mark(name) + sel))) throw new Error(`${name} has no ${sel}`);
    }
    for (const name of ['Delta Plumbing', 'Farmers market']) if (await page.$(mark(name) + '.logo')) throw new Error(`${name} took a brand's logo`);
    // Delta Dental has a logo of its own, and it isn't the airline's.
    const drawn = (name) => page.$eval(mark(name), (m) => m.innerHTML);
    if (!(await page.$(mark('Delta Dental') + '.logo')) || await drawn('Delta Dental') === await drawn('Delta Air Lines')) throw new Error("Delta Dental shows the airline's logo, or none");
    // Letters are only for a payee no brand knows.
    if (await page.locator('.fx-payments .fmark.mono:not(.auto)').count()) throw new Error('a brand still shows letters');
  } },
  // Your own image for a brand: picked from a file, made small on this device, kept in the plan, and drawn
  // everywhere the brand is; one for a payment with no brand goes by its name; Remove takes it out.
  { name: 'Finances: your own image for a logo, kept and shown wherever the brand is', screen: 'finances', run: async (page) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAEklEQVR4nGM4IafxHx9mGBkKAJwVg0EdiZhbAAAAAElFTkSuQmCC', 'base64');
    await finTab(page, 'Accounts', { timeout: 5000 });
    await acctForm(page, '.fx-acctgroup li:has-text("Chase Checking") button');
    await page.click('#finSheet .ownlogo button:text-is("Use your own image for Chase")');
    await page.setInputFiles('#finSheet .ownlogo input[type=file]', { name: 'chase.png', mimeType: 'image/png', buffer: png });
    await page.waitForSelector('#finSheet .formhead .fmark.own img', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]?.logos);
    if (!/^data:image\/png;base64,/.test(saved?.chase || '')) throw new Error(`saved ${JSON.stringify(saved)?.slice(0, 80)}`);
    if (!(await page.evaluate(() => window.__MOCK.financesSaved[0].logosPicked || [])).includes('chase')) throw new Error('not kept as picked by hand, so the drawn Chase takes its place');
    // A payment with no brand keeps one by its name.
    await finTab(page, 'Recurring');
    await page.click('.fx-payments li:has(.grow > strong:text-is("HOA")) button');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.click('#finSheet .ownlogo button:text-is("Use your own image for HOA")');
    await page.setInputFiles('#finSheet .ownlogo input[type=file]', { name: 'hoa.png', mimeType: 'image/png', buffer: png });
    await page.waitForSelector('#finSheet .formhead .fmark.own img', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const hoa = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.logos);
    if (!hoa?.['name:hoa'] || !hoa.chase) throw new Error(`saved ${Object.keys(hoa || {})}`);
  } },
  { name: 'Finances: a brand\'s own image shows on every row of it, and Remove takes it out', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, logos: { chase: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAEklEQVR4nGM4IafxHx9mGBkKAJwVg0EdiZhbAAAAAElFTkSuQmCC' }, logosPicked: ['chase'] } } }, run: async (page) => {
    await finCardPage(page, '.fx-paycheck');
    await page.waitForSelector('.fx-acctrow li:has(.fx-acctname:has-text("Chase Checking")) .fmark.own img', { timeout: 5000 });
    if (await page.$('.fx-acctrow li:has(.fx-acctname:has-text("BofA Savings")) .fmark.own')) throw new Error('another brand took the image');
    // The Chase Freedom card's payment is Chase's too.
    await finTab(page, 'Recurring');
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Chase Freedom")) .fmark.own img', { timeout: 5000 });
    await finTab(page, 'Accounts');
    await acctForm(page, '.fx-acctgroup li:has-text("Chase Freedom") button');
    await page.click('#finSheet .ownlogo button:text-is("Remove your image")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const saved = await page.evaluate(() => window.__MOCK.financesSaved?.[0]);
    if (saved?.logos?.chase || saved?.logosPicked?.includes('chase')) throw new Error('the image is still kept');
  } },
  // The logo test sheet: a row for every logo, and rows with none. Each mark is the same size and its drawing
  // centred in it, initials fit their tile, and every row's title starts at the same place.
  ...[[1280, 'desktop'], [390, 'phone']].map(([w, label]) => ({ name: `Finances: every logo on one sheet, the same size, centred, and lined up (${label})`, screen: 'finances', phone: w < 500 ? ['companion', 'finances'] : undefined, mock: { finances: logoSheet }, run: async (page) => {
    await page.setViewportSize({ width: w, height: 900 });
    // One page drawing all 640 logos at once, as no household's does, takes a while: how soon a form opens is its own check.
    await finTab(page, 'Recurring', { timeout: 30000 });
    await page.waitForSelector('.fx-payments li:has(.grow > strong:text-is("Questlog"))', { timeout: 30000 });
    const bad = await page.evaluate(() => {
      const out = [];
      const rows = [...document.querySelectorAll('.fx-payments .fx-rows > li')];
      const lefts = new Set();
      for (const li of rows) {
        const name = li.querySelector('.grow > strong')?.textContent;
        const m = li.querySelector('.fmark');
        if (!m) { out.push(`${name}: no mark`); continue; }
        const r = m.getBoundingClientRect();
        if (Math.round(r.width) !== 32 || Math.round(r.height) !== 32) out.push(`${name}: ${r.width}×${r.height}`);
        const inner = m.querySelector('svg, img') || m;
        const ir = inner === m ? (() => { const g = document.createRange(); g.selectNodeContents(m); return g.getBoundingClientRect(); })() : inner.getBoundingClientRect();
        const dx = Math.abs(ir.left + ir.width / 2 - (r.left + r.width / 2)), dy = Math.abs(ir.top + ir.height / 2 - (r.top + r.height / 2));
        if (dx > 1.5 || dy > 2) out.push(`${name}: off centre by ${dx.toFixed(1)}, ${dy.toFixed(1)}`);
        if (m.classList.contains('mono') && (m.scrollWidth > m.clientWidth || ir.width > r.width - 4)) out.push(`${name}: its initials do not fit (${ir.width.toFixed(1)}px)`);
        if (m.classList.contains('mono') && parseFloat(getComputedStyle(m).fontSize) < 10) out.push(`${name}: initials at ${getComputedStyle(m).fontSize}`);
        lefts.add(Math.round(li.querySelector('.grow').getBoundingClientRect().left));
      }
      if (lefts.size > 1) out.push(`titles start at ${[...lefts].join(', ')}`);
      return [rows.length, out];
    });
    if (bad[0] < 290) throw new Error(`the sheet has ${bad[0]} rows`);
    if (bad[1].length) throw new Error(bad[1].slice(0, 6).join('; ') + (bad[1].length > 6 ? `; and ${bad[1].length - 6} more` : ''));
    if (process.env.SMOKE_SHOTS) {
      mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
      const scheme = await page.evaluate(() => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
      await page.locator('.fx-payments').screenshot({ path: join(process.env.SMOKE_SHOTS, `logo-sheet-${label}-${scheme}.png`) });
    }
  } })),
  // Logos: each payee and account showing initials, its website guessed from its brand; Get them all asks each website (the
  // computer's FinancesFetchLogo), one with none says so, and Save keeps the ones got in the plan under their brand.
  { name: 'Finances: Logos gets the real logos from each company\'s website, and keeps them', screen: 'finances', mock: { noLogo: ['centurylink.com'], ledger: { ...ledger, transactions: [{ id: 'g1', date: '2026-10-21', account: 'chk', amount: -14.99, payee: 'Farmers Insurance' }, { id: 'g2', date: '2026-10-21', account: 'chk', amount: -28, payee: 'CenturyLink' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Logos")');
    await page.waitForSelector('#finSheet h2:text-is("Logos")', { timeout: 5000 });
    const farmers = page.locator('#finSheet .logolist li:has-text("Farmers")');
    if (await farmers.locator('input').inputValue() !== 'farmers.com') throw new Error('Farmers\' website was not guessed');
    // A shop drawn here needs no other logo: it isn't listed, and nothing is asked for it.
    if (await page.locator('#finSheet .logolist li:has-text("Costco")').count()) throw new Error('Costco, drawn here, is still asked for');
    await page.click('#finSheet button:has-text("Get them all")');
    await page.waitForSelector('#finSheet .logolist li:has-text("Farmers") :text("From farmers.com")', { timeout: 5000 });
    await page.waitForSelector('#finSheet .logolist li:has-text("CenturyLink") .bad:has-text("no logo")', { timeout: 5000 });
    if (!(await farmers.locator('.fmark.own img').count())) throw new Error('the logo got is not shown');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const logos = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.logos || {});
    if (!/^data:image\/(png|webp);base64,/.test(logos.farmers || '') || logos.centurylink) throw new Error(`kept ${Object.keys(logos)}`);
    const asked = await page.evaluate(() => window.__MOCK.logosFetched);
    if (!asked.includes('farmers.com') || asked.some((s) => /local|192\.168|127\./.test(s))) throw new Error(`asked ${asked}`);
  } },
  // Some logos showed as a small, blurry square. A logo that is a solid square tile (as
  // Logo.dev's and a site's phone icon are) or a disc fills its circle, without the empty margin around it; a mark on clear or
  // white keeps its inset on white; a site's tiny
  // icon is refused rather than blown up.
  { name: 'Finances: a tile or a disc fills its circle, a mark on clear or white stays inset', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, logosPicked: ['costco', 'shell', 'traderjoes', 'verizon'], logos: { costco: LOGO_FX.tile, shell: LOGO_FX.white, traderjoes: LOGO_FX.clear, verizon: LOGO_FX.mark } } } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const fill = (name) => page.evaluate((n) => {
      const row = [...document.querySelectorAll('.fx-txday li')].find((l) => l.textContent.includes(n));
      const m = row?.querySelector('.fmark.own'), img = m?.querySelector('img');
      if (!m || !img?.complete) return null;
      const a = m.getBoundingClientRect(), b = img.getBoundingClientRect();
      return Math.round((b.width / a.width) * 100);
    }, name);
    await page.waitForFunction(() => [...document.querySelectorAll('.fx-txday .fmark.own img')].every((i) => i.complete), null, { timeout: 5000 });
    await page.waitForTimeout(200);
    const tile = await fill('Costco'), white = await fill('Shell'), disc = await fill("Trader Joe's"), mark = await fill('Verizon');
    if (tile !== 100) throw new Error(`the square tile takes ${tile}% of its circle, not all of it`);
    if (disc !== 100) throw new Error(`the disc takes ${disc}% of its circle, not all of it`);
    if (!(white < 90) || !(mark && mark < 90)) throw new Error(`a mark on clear or white isn't inset: white ${white}%, clear ${mark}%`);
    if (!(await page.locator('.fx-txday li:has-text("Costco") .fmark.own.full').count())) throw new Error('the tile has no .full');
    if (await page.locator('.fx-txday li:has-text("Shell") .fmark.own.full, .fx-txday li:has-text("Verizon") .fmark.own.full').count()) throw new Error('a clear or white logo is drawn as a tile');
  } },
  // Fidelity and American Express are drawn in the app itself (the owner asked): no key, no website, sharp at any size, and
  // over any picture kept before they were (Amex's here, as the owner's was); one picked by hand since still wins.
  { name: 'Finances: Fidelity and American Express have their own logos, unless you picked another', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan,
    logos: { americanexpress: LOGO_FX.tiny, chase: LOGO_FX.tiny, fidelity: LOGO_FX.tile }, logosPicked: ['fidelity'],
    accounts: finances.plan.accounts.map((a) => (a.id === 'chk' ? { ...a, name: 'Amex Gold', institution: 'americanexpress' } : a.id === 'sav' ? { ...a, name: 'Fidelity', institution: 'fidelity' } : a)) } } }, run: async (page) => {
    await finTab(page, 'Accounts', { timeout: 5000 });
    const src = (name) => page.locator(`.fx-acctgroup li:has-text("${name}") .fmark img`).first().getAttribute('src');
    await page.waitForSelector('.fx-acctgroup li:has-text("Amex Gold") .fmark.whole img', { timeout: 5000 });
    if (!(await src('Amex Gold')).startsWith('data:image/svg+xml')) throw new Error('the picture kept from before is drawn, not the app’s own Amex');
    if ((await src('Fidelity')).startsWith('data:image/svg+xml')) throw new Error('the logo picked by hand for Fidelity is not used');
    const w = await page.locator('.fx-acctgroup li:has-text("Amex Gold") .fmark').first().evaluate((m) => m.querySelector('img').getBoundingClientRect().width / m.getBoundingClientRect().width);
    if (w < 0.99) throw new Error(`Amex fills ${Math.round(w * 100)}% of its circle`);
  } },
  { name: "Finances: a site's tiny icon is refused, not blown up", screen: 'finances', mock: { logoImage: LOGO_FX.tiny }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.click('#finSheet button:text-is("Get the real logo")');
    await page.waitForSelector('#finSheet [role=alert]:has-text("too small")', { timeout: 5000 });
    if (await page.locator('#finSheet .getlogofrom').count()) throw new Error('a tiny icon was taken');
  } },
  // A transaction's logo: Change logo offers its website, and the real logo got is kept for that payee with the transaction.
  { name: 'Finances: a transaction gets its payee\'s real logo from the website', screen: 'finances', run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Change logo")');
    const site = page.locator('#finSheet .getlogo input');
    if (await site.inputValue() !== 'costco.com') throw new Error(`guessed ${await site.inputValue()}`);
    await page.click('#finSheet button:text-is("Get the real logo")');
    await page.waitForSelector('#finSheet .getlogofrom:text("From costco.com")', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    const logos = await page.evaluate(() => window.__MOCK.financesSaved?.at(-1)?.logos || {});
    if (!logos.costco || !(await page.evaluate(() => window.__MOCK.ledgerSaved?.length))) throw new Error(`kept ${Object.keys(logos)}`);
  } },
  // On Finances every mark is round, a logo on a coin: a payment's logo on Recurring, an account's on Net worth, a
  // category's icon on Transactions.
  { name: 'Finances: logos and icons are round on every row', screen: 'finances', run: async (page) => {
    const round = (sel) => page.$eval(sel, (e) => getComputedStyle(e).borderRadius === '50%');
    await finTab(page, 'Recurring', { timeout: 5000 });
    await page.waitForSelector('.fx-payments li:has-text("Netflix") .fmark.logo', { timeout: 5000 });
    if (!(await round('.fx-payments li:has-text("Netflix") .fmark'))) throw new Error('a payment\'s logo is not round');
    await finTab(page, 'Accounts');
    await page.waitForSelector('.fx-acctgroup li:has-text("RAV4") .fmark', { timeout: 5000 });
    if (!(await round('.fx-acctgroup li:has-text("RAV4") .fmark'))) throw new Error('an account\'s logo is not round');
    await finTab(page, 'Transactions');
    await page.waitForSelector('.fx-txday .fmark', { timeout: 5000 });
    if (!(await page.$$eval('.fx-txday .fmark', (ms) => ms.every((e) => getComputedStyle(e).borderRadius === '50%')))) throw new Error('a transaction\'s mark is not round');
  } },
  // A logo picked on a transaction is its payee's: every transaction to it takes it, and a new one too; None picked stays none.
  { name: 'Finances: a logo picked on a transaction goes with its payee', screen: 'finances', mock: { ledger: { ...ledger, transactions: [{ id: 'bb1', date: '2026-10-20', account: 'chk', amount: -5.75, payee: 'Blue Bottle', category: 'Eating out' }, { id: 'bb2', date: '2026-10-21', account: 'chk', amount: -6.25, payee: 'Blue Bottle', category: 'Eating out' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Blue Bottle") button');
    if (await page.$('#finSheet .formhead .fmark.logo:not(.auto)')) throw new Error('Blue Bottle has a logo to start');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.fill('#finSheet .txlogo .brandsearch', 'kroger');
    await page.click('#finSheet .txlogo .brandgrid button:has-text("Kroger")');
    await page.waitForSelector('#finSheet .formhead .fmark.logo:not(.auto)', { timeout: 5000 });
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    let txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.filter((t) => t.payee === 'Blue Bottle').map((t) => t.institution));
    if (txs.join() !== 'kroger,kroger') throw new Error(`Blue Bottle took ${txs}`);
    await finAdd(page, 'Add a transaction');
    await page.fill('#finSheet label:has-text("Paid to") input', 'Blue Bottle');
    await page.waitForSelector('#finSheet .formhead .fmark.logo:not(.auto)', { timeout: 5000 });
    await page.fill('#finSheet label:has-text("Amount") input', '12');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    txs = await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.filter((t) => t.payee === 'Blue Bottle').map((t) => t.institution));
    if (txs.join() !== 'kroger,kroger,kroger') throw new Error(`a new one took ${txs}`);
    // None picked for Costco: no logo, though its name has one.
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.click('#finSheet button:text-is("Change logo")');
    await page.click('#finSheet .txlogo .brandgrid button:has-text("None")');
    await page.click('#finSheet button:text-is("Save")');
    await page.waitForSelector('#finSheet', { state: 'hidden', timeout: 5000 });
    if ((await page.evaluate(() => window.__MOCK.ledgerSaved.at(-1).transactions.find((t) => t.id === 't7').institution)) !== 'none') throw new Error('None not kept');
    await page.waitForSelector('.fx-txday li:has-text("Costco") .fmark:not(.logo)', { timeout: 5000 });
  } },
  // A payee with no brand and no category's icon gets its own mark: its initials on the colour its name picks, the same for each
  // of its transactions; a brand keeps its logo, a category its icon, and money moved between accounts its arrows.
  { name: "Finances: a payee with no brand has a mark of its own", screen: 'finances', mock: { ledger: { ...ledger, transactions: [{ id: 'bb1', date: '2026-10-20', account: 'chk', amount: -5.75, payee: 'SQ *BLUE BOTTLE' }, { id: 'bb2', date: '2026-10-21', account: 'chk', amount: -6.25, payee: 'Blue Bottle' }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const marks = await page.$$eval('.fx-txday li:has-text("BLUE BOTTLE"), .fx-txday li:has-text("Blue Bottle")', (ls) => ls.map((l) => { const m = l.querySelector('.fmark'); return `${m.textContent}|${m.className}`; }));
    if (marks.length !== 2 || new Set(marks).size !== 1 || !/^BB\|fmark logo mono auto a[0-7] two$/.test(marks[0])) throw new Error(`Blue Bottle's marks: ${marks}`);
    // A category's icon comes first: the paycheck keeps its Income icon.
    await page.waitForSelector(".fx-txday li:has-text(\"Jordan's paycheck\") .fmark.icon[data-icon=\"savings\"]", { timeout: 5000 });
    await page.waitForSelector('.fx-txday li:has-text("Costco") .fmark.logo:not(.auto)', { timeout: 5000 });
    if (await page.$('.fx-txday li:has-text("Roth IRA") .fmark.auto')) throw new Error('money moved between accounts took a mark of its own');
  } },
  // Everyday chains have their logos, from a bank's wording too: a mark from simple-icons, or initials on the brand's colour;
  // an everyday word that is also a brand's name gets none unless it is the brand itself.
  { name: 'Finances: everyday chains show their logos', screen: 'finances', mock: { ledger: { ...ledger, transactions: [
    { id: 'c1', date: '2026-10-21', account: 'chk', amount: -4.5, payee: 'DUNKIN #3456' }, { id: 'c2', date: '2026-10-21', account: 'chk', amount: -210, payee: 'BOOKING.COM' },
    { id: 'c3', date: '2026-10-21', account: 'chk', amount: -89, payee: 'IKEA' }, { id: 'c4', date: '2026-10-21', account: 'chk', amount: -2.9, payee: 'MTA NYC SUBWAY FARE' },
    { id: 'c5', date: '2026-10-21', account: 'chk', amount: -9.25, payee: "TRADER JOE'S #552" }, ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const mark = (who) => page.$eval(`.fx-txday li:has-text("${who}") .fmark`, (m) => `${m.className}|${m.textContent}`);
    const got = { dunkin: await mark('DUNKIN'), booking: await mark('BOOKING.COM'), ikea: await mark('IKEA'), subway: await mark('SUBWAY FARE'), tj: await mark("TRADER JOE'S") };
    if (got.dunkin !== 'fmark logo art whole|' || got.booking !== 'fmark logo art whole|' || got.ikea !== 'fmark logo art whole|' || !/ auto /.test(got.subway) || got.tj !== 'fmark logo art whole|') throw new Error(`marks ${JSON.stringify(got)}`);
  } },
  // The payees the owner found without a logo, or with a blurred one (Dec 22); an ordinary word or a name in one gets none.
  { name: 'Finances: pests, pets, eating out and software show their own drawn logos, a like word none', screen: 'finances', mock: { ledger: { ...ledger, transactions: [
    ...['ROYAL CARIBBEAN CRUISES', 'TRULY NOLEN PEST CONTROL', 'PET SUPERMARKET 123', 'Terminix', 'Dutch Bros', 'Adobe Photoshop', 'Adobe', 'Microsoft Word', 'OnlyOffice', 'Instagram', 'Harper Lane Dental', 'Bruno Auto Repair', 'Norton Heights HOA', 'Vans for Rent']
      .map((payee, i) => ({ id: 'n' + i, date: '2026-10-21', account: 'chk', amount: -10 - i, payee })), ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const marks = await page.$$eval('.fx-txday li', (rows) => rows.map((r) => [r.querySelector('strong')?.textContent || '', r.querySelector('.fmark')?.className || '', r.querySelector('.fmark img')?.getAttribute('src') || '']));
    const of = (n) => marks.find(([t]) => t.toLowerCase().startsWith(n.toLowerCase())) || (() => { throw new Error(`${n} isn't listed: ${marks.map((m) => m[0])}`); })();
    for (const n of ['Truly Nolen', 'Pet Supermarket', 'Terminix', 'Dutch Bros', 'Adobe Photoshop', 'Microsoft Word', 'OnlyOffice', 'Instagram']) if (of(n)[1] !== 'fmark logo art whole') throw new Error(`${n}: ${of(n)[1]}`);
    // Each drawing stands in the middle of its circle (the owner: "some logos are off center like the royal one").
    const off = await page.$$eval('.fx-txday .fmark.art img', async (is) => { const bad = []; for (const i of is) {
      const c = new OffscreenCanvas(192, 192), g = c.getContext('2d'); await i.decode(); g.drawImage(i, 0, 0, 192, 192);
      const d = g.getImageData(0, 0, 192, 192).data, o = 4 * (4 * 192 + 96); let x0 = 192, x1 = -1, y0 = 192, y1 = -1;
      for (let y = 0; y < 192; y++) for (let x = 0; x < 192; x++) { const p = 4 * (y * 192 + x); if (Math.abs(d[p] - d[o]) + Math.abs(d[p + 1] - d[o + 1]) + Math.abs(d[p + 2] - d[o + 2]) > 90) { x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); } }
      if (x1 >= 0 && x1 - x0 < 176 && (Math.abs(x0 + x1 - 191) > 6 || Math.abs(y0 + y1 - 191) > 6)) bad.push(`${i.closest('li')?.querySelector('strong')?.textContent} ${x0}-${x1} ${y0}-${y1}`); } return bad; });
    if (off.length) throw new Error('not in the middle: ' + off.join('; '));
    // A category too long for its column ends in an ellipsis, never mid-letter.
    const cut = await page.$$eval('.fx-transactions .fx-cattag', (es) => es.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent));
    if (cut.length) throw new Error('cut off without an ellipsis: ' + cut.join(', '));
    if (of('Adobe Photoshop')[2] === marks.find(([t]) => t.trim() === 'Adobe')[2]) throw new Error("Photoshop took Adobe's logo");
    for (const n of ['Harper Lane', 'Bruno Auto', 'Norton Heights', 'Vans for']) if (/ art /.test(of(n)[1] + ' ')) throw new Error(`${n} took a brand's logo`);
  } },
  // Every subscription and shop has a drawing of its own, in its colours: each name its own brand's, never its parent's, and
  // a name that is only a word in it (Ross Smith, Brilliant Cleaning) none.
  { name: 'Finances: subscriptions and shops show their own drawn logos, a like name none', screen: 'finances', mock: { ledger: { ...ledger, transactions: [
    ...['ROYAL CARIBBEAN CRUISES', 'RCL CRUISES LTD', 'LEGO STORE ORLANDO FL', 'TARGET T-1234', 'WM SUPERCENTER #1234', 'YouTube TV', 'YouTube Music', 'YouTube', 'Apple Music', 'Apple One', 'Uber Eats', 'Uber', 'Ross Smith', 'Brilliant Cleaning', 'Michaels Plumbing', 'Factor in the rent']
      .map((payee, i) => ({ id: 'w' + i, date: '2026-10-21', account: 'chk', amount: -10 - i, payee })), ...ledger.transactions] } }, run: async (page) => {
    await finTab(page, 'Transactions', { timeout: 5000 });
    const marks = await page.$$eval('.fx-txday li', (rows) => rows.map((r) => [r.querySelector('strong')?.textContent || '', r.querySelector('.fmark')?.className || '', r.querySelector('.fmark img')?.getAttribute('src') || '']));
    const of = (n) => marks.find(([t]) => t.toLowerCase().includes(n.toLowerCase())) || (() => { throw new Error(`${n} isn't listed: ${marks.map((m) => m[0])}`); })();
    for (const n of ['Royal Caribbean', 'LEGO', 'Target', 'WM Supercenter', 'YouTube TV', 'YouTube Music', 'Apple Music', 'Apple One', 'Uber Eats']) if (of(n)[1] !== 'fmark logo art whole') throw new Error(`${n}: ${of(n)[1]}`);
    const rc = [of('Royal Caribbean'), of('RCL Cruises')];
    if (!rc[0][2] || rc[0][2] !== rc[1][2]) throw new Error("Royal Caribbean's two wordings have different logos");
    const own = ['YouTube TV', 'YouTube Music', 'Apple Music', 'Apple One', 'Uber Eats'].map((n) => of(n)[2]).concat(marks.filter(([t]) => t.trim() === 'YouTube' || t.trim() === 'Uber').map((m) => m[2]));
    if (new Set(own).size !== 7) throw new Error(`${new Set(own).size} different logos, not 7`);
    for (const n of ['Ross Smith', 'Brilliant Cleaning', 'Michaels Plumbing', 'Factor in the rent']) if (/ art /.test(of(n)[1] + ' ')) throw new Error(`${n} took a brand's logo`);
  } },
];
