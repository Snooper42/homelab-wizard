// The steps a smoke takes in Finances.
// A receipt-like picture, drawn in the page: a narrow slip with a few lines of print, as a PNG.
const receiptPicture = async (page) => Buffer.from(await page.evaluate(async () => {
  const c = new OffscreenCanvas(300, 520), g = c.getContext('2d');
  g.fillStyle = '#fbfaf6'; g.fillRect(0, 0, 300, 520);
  g.fillStyle = '#222'; g.font = 'bold 22px sans-serif'; g.fillText('COSTCO', 100, 50);
  g.font = '15px monospace';
  [['KIRKLAND EGGS', '6.49'], ['ROTISSERIE CHKN', '4.99'], ['PAPER TOWELS', '21.99'], ['OLIVE OIL 2L', '17.49'], ['BATH TOWELS', '26.10'], ['BERRIES', '9.04']].forEach(([w, n], i) => { g.fillText(w, 24, 110 + i * 30); g.fillText(n, 230, 110 + i * 30); });
  g.fillText('TOTAL', 24, 330); g.fillText('86.10', 230, 330);
  const b = await c.convertToBlob({ type: 'image/png' });
  return btoa(String.fromCharCode(...new Uint8Array(await b.arrayBuffer())));
}), 'base64');
// Finances' tabs are four: Spending holds Transactions and Reports, Plan holds Calendar, Recurring and Paychecks (Pay),
// each in a second row under it. A page by its name, its tab first.
/** The Finances page open, as the sidebar's menu marks it on the computer ("Net worth"), or the header does ("Recurring"). */
const finAt = (page) => page.evaluate(() => {
  const bill = document.querySelector('#finRoot .fx-topbar .fx-billview [aria-checked="true"]')?.textContent.trim();
  return bill === 'List' ? 'Recurring' : bill || document.querySelector('#finMenu [aria-current="page"]')?.textContent.trim() || '';
});
// What the phone's page keeps: localStorage, the IndexedDB databases, and private Finances' one record (privacy.ts).
async function keptInPage(page) {
  return page.evaluate(async () => {
    const all = Object.keys(localStorage).map((k) => k + '=' + localStorage.getItem(k)).join('\n');
    const dbs = indexedDB.databases ? (await indexedDB.databases()).map((d) => d.name) : [];
    const sealed = !dbs.includes('homelab-private') ? 'null' : await new Promise((ok) => {
      const r = indexedDB.open('homelab-private');
      r.onsuccess = () => {
        const db = r.result;
        if (!db.objectStoreNames.contains('sealed')) { db.close(); ok('null'); return; }
        const g = db.transaction('sealed').objectStore('sealed').get('mine');
        g.onsuccess = () => { db.close(); ok(JSON.stringify(g.result ?? null)); };
        g.onerror = () => { db.close(); ok('null'); };
      };
      r.onerror = () => ok('null');
    });
    return { all, dbs, sealed };
  });
}

// Makes a member's Finances private on her phone's page (Private.tsx), with Face ID or, given one, a passphrase:
// answers her recovery code's 16 words, as shown once.
async function makePrivate(page, passphrase) {
  await page.click('#finPrivateOn button:text-is("Make them private…")', { timeout: 5000 });
  if (!/comes from the homelab computer/.test(await page.textContent('#finPrivateLimit'))) throw new Error('the page’s limit is not said');
  await page.click('#finPrivateOn button:text-is("Continue")');
  const words = await page.locator('#finPrivateCode li').allTextContents();
  if (words.length !== 16) throw new Error('the recovery code is not 16 words: ' + words);
  await page.click('#finPrivateOn button:text-is("I wrote them down")');
  const make = page.locator('#finPrivateOn button:text-is("Make them private with Face ID")');
  if (!(await make.isDisabled())) throw new Error('Face ID offered before two words were typed back');
  for (const label of await page.locator('#finPrivateOn label.field').allTextContents()) {
    const n = Number(/Word (\d+)/.exec(label)[1]);
    await page.locator('#finPrivateOn').getByLabel(`Word ${n}`, { exact: true }).fill(words[n - 1]);
  }
  await make.click();
  if (passphrase) {
    await page.waitForSelector('#finPrivateOn [role=alert]:has-text("choose a passphrase instead")', { timeout: 5000 });
    await page.locator('#finPrivateOn').getByLabel('Passphrase', { exact: true }).fill(passphrase);
    await page.locator('#finPrivateOn').getByLabel('The same again').fill(passphrase);
    await page.click('#finPrivateOn button:text-is("Make them private")');
  }
  await page.waitForSelector('#finPrivateOpen', { timeout: 15000 });
  return words;
}

/** Finances' main action, or one of the rest in the ▾ beside it (the computer's top bar); the phone's header has them as buttons. */
/** A new transaction's form asks who and how much (quick add, the owner, Dec 3): More details opens the rest. */
async function finMore(page) {
  await page.click('#finSheet button:text-is("More details")', { timeout: 5000 });
}
async function finAdd(page, name, opts = {}) {
  await page.waitForSelector('#finRoot .toolbar', { timeout: opts.timeout || 30000 });
  const direct = page.locator(`#finRoot .toolbar > button:text-is("${name}")`);
  if (await direct.isVisible()) return direct.click(opts);
  await page.click('#finRoot .fx-addsplit .fx-addmore', opts);
  return page.click(`#finRoot .fx-addsplit [role=menuitem]:text-is("${name}")`, opts);
}
/**
 * The page a Dashboard card moved to on the computer (the owner, Nov 23; redesign-loop R3): This paycheck to Paychecks,
 * Where it goes and Renewing soon to Recurring, Checking ahead to Calendar, Looking back and Money flow to Reports. The
 * phone's page keeps them on its Dashboard, so there this opens nothing.
 */
const movedTo = { '.fx-txsum': 'Budgets', '.fx-paycheck': 'Paychecks', '.fx-spend': 'Recurring', '.fx-renewing': 'Recurring', '.fx-checking': 'Calendar', '.fx-trend': 'Reports', '.fx-lookback': 'Reports', '.fx-moneyflow': 'Reports' };
/** Money flow (on Reports, it opens on this month) stepped back to a typical month, read from the plan. */
async function flowTypical(page) {
  await page.waitForSelector('#finRoot .fx-moneyflow .fx-periodname', { timeout: 5000 });
  for (let i = 0; i < 40 && (await page.textContent('#finRoot .fx-moneyflow .fx-periodname')) !== 'A typical month'; i++) await page.click('#finRoot .fx-moneyflow button[aria-label="The month before"]');
  await page.waitForSelector('#finRoot .fx-moneyflow .fx-periodname:text-is("A typical month")', { timeout: 5000 });
}
/** The phone's Dashboard is in parts (Today, Paycheck, Spending, Worth): opens the one a card is in. */
const dashPart = { '.fx-paycheck': 'Paycheck', '.fx-lead': 'Paycheck', '.fx-checking': 'Paycheck', '.finperiodbar': 'Paycheck', '.fx-spend': 'Spending', '.fx-renewing': 'Spending', '.fx-cashflow': 'Spending', '.fx-latest': 'Spending', '.fx-spentcard': 'Spending', '.fx-goals': 'Worth', '.fx-trend': 'Worth', '.fx-lookback': 'Worth', '.fx-networth': 'Worth' };
async function finPart(page, name) {
  await page.click(`#finRoot .fx-parts [role=radio]:text-is("${name}")`, { timeout: 30000 });
}
async function finCardPage(page, card, opts = {}) {
  await page.waitForSelector('#finances.active #finRoot .finbody', { timeout: opts.timeout || 30000 });
  if (await page.locator('#finMenu .finmenu').isVisible()) await finTab(page, movedTo[card], opts);
  else if (movedTo[card] === 'Reports' && card === '.fx-moneyflow') await finTab(page, 'Reports › Flow');
  else if (dashPart[card] && await page.locator('#finRoot .fx-parts').isVisible()) await finPart(page, dashPart[card]);
  return page.waitForSelector(`#finances.active ${card}`, { timeout: opts.timeout || 5000 });
}
async function finTab(page, name, opts = {}) {
  // A phone's pages are in parts: 'Dashboard › Spending', 'Net worth › Loans', 'Reports › Flow'.
  const [whole, some] = name.split(' › ');
  if (some && whole !== 'Pay') {
    await finTab(page, whole, opts);
    return finPart(page, some);
  }
  // Paychecks' own views: 'Pay › Income', 'Pay › More', and a phone's 'Pay › Paycheck'.
  if (name.startsWith('Pay › ')) {
    await finTab(page, 'Pay', opts);
    return page.click(`#finRoot .fx-payviews [role=radio]:text-is("${name.slice(6)}")`, { timeout: 5000, ...opts });
  }
  // The calendar is Recurring's other view: List | Calendar over the bills.
  if (name === 'Calendar') {
    await finTab(page, 'Recurring', opts);
    return page.click('#finRoot .fx-billview [role=radio]:text-is("Calendar")', { timeout: 5000, ...opts });
  }
  // On the computer, Finances' menu in the sidebar (redesign-loop R2); a phone has one dropdown.
  if (await page.locator('#finMenu .finmenu').isVisible()) {
    const to = name === 'Pay' ? 'Paychecks' : name;
    if (to === 'Recurring' || to === 'Paychecks') {
      await page.click('#finMenu .finmenu > li > button:has(span:text-is("Bills & paychecks"))', opts);
      return page.click(`#finRoot .fx-billview [role=radio]:text-is("${to === 'Recurring' ? 'List' : to}")`, { timeout: 5000, ...opts });
    }
    return page.click(`#finMenu .finmenu > li > button:has(span:text-is("${to}"))`, opts);
  }
  await page.click('#finRoot .fintabs .sidedropbtn', opts);
  return page.click(`#finRoot .fintabs .finmenuitem:has(.sidelabel:text-is("${name === 'Pay' ? 'Paychecks' : name}"))`, opts);
}
/** An account's form, from Net worth: its row opens the account's own page, whose Edit opens the form. */
async function acctForm(page, row, opts = {}) {
  await page.click(row, opts);
  await page.click('#finRoot .fx-account button:text-is("Edit")', { timeout: 5000 });
}

export { acctForm, finAdd, finAt, finCardPage, finMore, finPart, finTab, flowTypical, keptInPage, makePrivate, movedTo, receiptPicture };
