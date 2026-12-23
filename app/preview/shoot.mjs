// Screenshots of the desktop app for the docs, taken in Chromium with the
// fake backend in mock.js (no Wails, Docker, or Mac needed):
//
//   make screenshots          (or: node app/preview/shoot.mjs)
//
// The catalog comes from the real CLI (`homelab apps --json`) and the
// addresses from docs/Inventory.md, so the pictures follow the compose
// files. The state shown (which apps run, which setup steps are done) is
// an example. Writes docs/images/app-*.png in light and dark.
import { execFileSync } from 'node:child_process';
import { mkdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { mock } from './fixtures.mjs';
import { here, hoursAgo, phoneMock, root } from './fixtures/base.mjs';
import { backups, crashed, host, pageMock, runningToo, status, update, withWallos } from './fixtures/home.mjs';
import { collected, finances, ledger, ledgerMonths, movedIn, ratedLoans, since, wallosSubs } from './fixtures/finances.mjs';
import { tidy } from './fixtures/library.mjs';
import { chromium, open, phoneSize, require } from './fixtures/browser.mjs';
import { homeRows } from './fixtures/steps.mjs';
import { acctForm, finAdd, finTab, receiptPicture } from './fixtures/steps-finances.mjs';
import { tidyTab } from './fixtures/steps-library.mjs';
import { shots } from './fixtures/shots.mjs';
import { layoutSmokes, webLayoutSmokes } from './fixtures/layout.mjs';
import { shellSmokes } from './smokes/shell.mjs';
import { homeSmokes } from './smokes/home.mjs';
import { librarySmokes } from './smokes/library.mjs';
import { financesSmokes } from './smokes/finances.mjs';
import { settingsSmokes } from './smokes/settings.mjs';

// Every smoke, by the part of the app it checks (app/preview/smokes/).
const smokes = [...shellSmokes, ...homeSmokes, ...librarySmokes, ...financesSmokes, ...settingsSmokes];

// Every screen as each system draws it, for the accessibility and layout
// pass: the platform the page believes it runs on, and the classes the
// phone companion adds.
const screens = [
  { name: 'Status', screen: 'status' },
  { name: 'Status, every app open', screen: 'status', mock: { statusOpen: 'all' } },
  { name: 'Command palette, an app typed', screen: 'status', before: async (page) => { await page.waitForSelector(homeRows, { timeout: 5000 }); await page.keyboard.press((await page.evaluate(() => /Mac/.test(navigator.platform))) ? 'Meta+k' : 'Control+k'); await page.keyboard.type('navi'); await page.waitForSelector('.palette [role=option]'); } },
  { name: 'Status after a crash', screen: 'status', mock: { crash: crashed } },
  { name: 'Status, Analytics', screen: 'status', before: async (page) => { await page.click('#statusSide button[data-key="analytics"]', { timeout: 5000 }); await page.waitForSelector('#statusPart .antpage', { timeout: 5000 }); } },
  { name: "Status, a category's page", screen: 'status', before: async (page) => { await page.click('#statusSide button[data-key="media"]', { timeout: 5000 }); await page.waitForSelector('#statusPart .cattile', { timeout: 5000 }); } },
  { name: 'Find an app', screen: 'status', before: async (page) => { await page.evaluate(() => window.__emit('navigate', 'choose')); await page.waitForSelector('#statusPart .catpage', { timeout: 5000 }); } },
  { name: 'An app’s page to add', screen: 'status', before: async (page) => { await page.evaluate(() => window.__emit('navigate', 'choose')); await page.click('#statusPart .cattile.toadd[data-app="kavita"] .catname', { timeout: 5000 }); await page.waitForSelector('#storePlan #installBtn', { timeout: 5000 }); } },
  { name: 'Backups', screen: 'backups' },
  { name: 'Setup', screen: 'setup' },
  // The runtime down and no folder yet; each system's hint and folder are its own (systems).
  { name: 'Setup on a new machine', screen: 'setup', mock: { host: { runtimeOK: false, runtimeInstalled: true, rootOK: false, root: '', disks: [], kit: true } } },
  { name: 'Settings', screen: 'settings' },
  { name: 'Finances', screen: 'finances' },
  { name: 'Finances before anything is typed in', screen: 'finances', mock: { finances: null } },
  { name: 'Finances, with what has happened since the balances', screen: 'finances', mock: { finances: since } },
  { name: 'Finances, money moved in from savings', screen: 'finances', mock: { finances: movedIn } },
  { name: 'Finances, Net worth', screen: 'finances', before: async (page) => { await finTab(page, 'Net worth', { timeout: 5000 }); } },
  { name: 'Finances, Recurring, found in the transactions', screen: 'finances', mock: { finances: { ...finances, found: [{ payee: 'Hulu', account: 'chk', amount: 17.99, every: 'month', since: '2026-06-03', last: '2026-10-03', next: '2026-11-03', times: 5, category: 'Streaming and music' }, { payee: 'Climbing gym', account: 'chk', amount: 22, every: 'week', since: '2026-09-02', last: '2026-10-28', next: '2026-11-04', times: 9 }] } }, before: async (page) => { await finTab(page, 'Recurring', { timeout: 5000 }); await page.waitForSelector('.fx-found', { timeout: 5000 }); } },
  { name: 'Finances, Reports, exported', screen: 'finances', before: async (page) => { await finTab(page, 'Reports', { timeout: 5000 }); await page.click('.fx-reportsum button:text-is("Export CSV")'); await page.waitForSelector('.fx-exported:not(:empty)', { timeout: 5000 }); } },
  { name: 'Finances, a transaction with its receipt', screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-txday li:has-text("Costco") button'); await page.setInputFiles('#finSheet .receipt input[type=file]', { name: 'costco.png', mimeType: 'image/png', buffer: await receiptPicture(page) }); await page.waitForSelector('#finSheet img.receiptview', { timeout: 5000 }); } },
  { name: 'The phone, Finances, a transaction with its receipt', screen: 'finances', phone: ['companion', 'finances'], before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-txday li:has-text("Costco") button'); await page.setInputFiles('#finSheet .receipt input[type=file]', { name: 'costco.png', mimeType: 'image/png', buffer: await receiptPicture(page) }); await page.waitForSelector('#finSheet img.receiptview', { timeout: 5000 }); } },
  { name: 'The phone, Finances, view only, a receipt', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true }, ledger: { ...ledger, transactions: ledger.transactions.map((t) => (t.id === 't7' ? { ...t, receipt: '0'.repeat(31) + '7.jpg' } : t)) } }, before: async (page) => {
    const url = 'data:image/png;base64,' + (await receiptPicture(page)).toString('base64');
    await page.evaluate((u) => { window.__MOCK.receipts = { ['0'.repeat(31) + '7.jpg']: u }; }, url);
    await finTab(page, 'Transactions', { timeout: 5000 });
    await page.click('.fx-txday li:has-text("Costco") button');
    await page.waitForSelector('.fx-receiptshown img.receiptview', { timeout: 5000 });
  } },
  { name: 'Finances, an account in another currency', screen: 'finances', before: async (page) => { await finTab(page, 'Net worth', { timeout: 5000 }); await finAdd(page, 'Add an account'); await page.click('#finSheet button.kindrow:has(strong:text-is("Retirement"))'); await page.fill('#finSheet label:has-text("Name") input', 'UK pension'); await page.fill('#finSheet label:has-text("Worth") input, #finSheet label:has-text("Balance") input', '20000'); await page.fill('#finSheet label:has-text("Currency, if not USD") input', 'GBP'); await page.fill('#finSheet label:has-text("1 GBP is, in USD") input', '1.27'); await page.waitForSelector('#finSheet .formsub:has-text("is about")', { timeout: 5000 }); } },
  { name: 'Finances, Pay, a rate for euros', screen: 'finances', mock: { finances: { ...finances, start: { ...finances.start, sav: 7150 }, plan: { ...finances.plan, rates: { EUR: 1.1 }, accounts: finances.plan.accounts.map((a) => (a.id === 'sav' ? { ...a, currency: 'EUR' } : a)) } } }, before: async (page) => { await finTab(page, 'Pay › More', { timeout: 5000 }); await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 }); await page.waitForSelector('.finrates', { timeout: 5000 }); } },
  { name: 'Finances, a goal', screen: 'finances', before: async (page) => { await finTab(page, 'Goals', { timeout: 5000 }); await page.click('.fx-goals li:has-text("Japan trip") button'); await page.waitForSelector('#finSheet h2:text-is("Japan trip")', { timeout: 5000 }); } },
  { name: 'Finances, goals, what if', screen: 'finances', before: async (page) => { await finTab(page, 'Goals', { timeout: 5000 }); await page.click('.fx-goals button:text-is("What if")'); await page.selectOption('.fx-whatif select[aria-label="Which goal"]', 'japan'); await page.fill('.fx-whatif input[aria-label="Put by a paycheck"]', '300'); await page.waitForSelector('.fx-whatif [role=status]:has-text("gets there by")', { timeout: 5000 }); } },
  { name: 'The phone, Finances, goals, what if', screen: 'finances', phone: ['companion', 'finances'], before: async (page) => { await finTab(page, 'Goals', { timeout: 5000 }); await page.click('.fx-goals button:text-is("What if")'); await page.selectOption('.fx-whatif select[aria-label="Which goal"]', 'japan'); await page.fill('.fx-whatif input[aria-label="Put by a paycheck"]', '300'); await page.waitForSelector('.fx-whatif [role=status]:has-text("gets there by")', { timeout: 5000 }); } },
  { name: 'Finances, loans, pay more', screen: 'finances', mock: { finances: { ...finances, loans: ratedLoans } }, before: async (page) => { await finTab(page, 'Net worth', { timeout: 5000 }); await page.fill('.fx-paymore input[aria-label="More a paycheck"]', '100'); await page.waitForSelector('.fx-ways li', { timeout: 5000 }); } },
  { name: 'The phone, Finances, loans, pay more', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, loans: ratedLoans } }, before: async (page) => { await finTab(page, 'Net worth › Loans', { timeout: 5000 }); await page.fill('.fx-paymore input[aria-label="More a paycheck"]', '100'); await page.waitForSelector('.fx-ways li', { timeout: 5000 }); } },
  { name: "Finances, a car's purchase", screen: 'finances', before: async (page) => { await finTab(page, 'Accounts', { timeout: 5000 }); await acctForm(page, '.fx-acctgroup li:has-text("RAV4") button'); await page.waitForSelector('#finSheet .formsub:has-text("At its age")', { timeout: 5000 }); } },
  { name: 'Finances, Pay, a calendar link', screen: 'finances', mock: { finances: { ...finances, plan: { ...finances.plan, calendarKey: '3f9a1c07be52d84e6a0b19c7d2e8f45a10b6c3d97e2f8a41', calendarAmounts: true } } }, before: async (page) => { await finTab(page, 'Pay › More', { timeout: 5000 }); await page.click('.fx-paysettings button:text-is("Show")', { timeout: 5000 }); await page.waitForSelector('.fincalendar input[aria-label="Calendar link"]', { timeout: 5000 }); } },
  { name: "Finances, Import a bank's wording", screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions button:text-is("Import a file")'); await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'bank.csv', mimeType: 'text/csv', buffer: Buffer.from('Date,Description,Amount\n10/25/2026,SQ *BLUE BOTTLE,-5.75\n10/26/2026,AMZN MKTP US*2K4AB1,-42.10\n10/27/2026,WM SUPERCENTER #1234,-88.30\n10/28/2026,PAYPAL *SPOTIFY,-11.99\n10/29/2026,POS DEBIT SHELL OIL 57444 SAN JOSE CA,-48.00\n') }); await page.waitForSelector('#finSheet .formsub:has-text("5 to bring in")', { timeout: 5000 }); } },
  { name: "Finances, a transaction's logo picked", screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-txday li:has-text("Trader Joe\'s") button'); await page.click('#finSheet button:text-is("Change logo")'); await page.fill('#finSheet .txlogo .brandsearch', 'kroger'); await page.click('#finSheet .txlogo .brandgrid button:has-text("Kroger")'); await page.waitForSelector('#finSheet .formhead .fmark.logo', { timeout: 5000 }); } },
  { name: 'Finances, everyday chains', screen: 'finances', mock: { ledger: { ...ledger, transactions: ['Google', 'IKEA', 'Taco Bell', 'Burger King', 'KFC', 'Uniqlo', 'H&M', 'Zara', 'Lidl', 'Tesco', 'Booking.com', 'Hotels.com', 'JetBlue', 'Shopify', 'Waze', "Trader Joe's", 'Whole Foods', 'Chick-fil-A', "Dunkin'", 'Subway', "Wendy's", 'Publix', 'Aldi', '7-Eleven', "Domino's", 'Pizza Hut', 'Safeway', 'Panera Bread', 'Dollar General', 'Gap', 'Old Navy', 'Nordstrom', 'Sephora', 'Petco', 'PetSmart', 'GameStop', 'Barnes & Noble', 'Wayfair', 'Dollar Tree'].map((payee, i) => ({ id: 'ch' + i, date: '2026-10-29', account: 'chk', amount: -10 - i, payee })) } }, before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.waitForSelector('.fx-txday li:has-text("Dollar Tree")', { timeout: 5000 }); } },
  { name: 'Finances, subscriptions from Wallos', screen: 'finances', mock: { status: withWallos, wallos: wallosSubs }, before: async (page) => { await finTab(page, 'Recurring', { timeout: 5000 }); await page.click('.fx-wallos button:text-is("From Wallos")', { timeout: 5000 }); await page.waitForSelector('.fx-wallos [role=status]', { timeout: 5000 }); await page.$eval('.fx-wallos', (e) => e.scrollIntoView()); } },
  { name: 'Finances, Update balances from Firefly III and Ghostfolio', screen: 'finances', mock: { status: runningToo('firefly-iii', 'ghostfolio'), firefly: [{ name: 'Chase Checking', balance: 2600, currency: 'USD' }, { name: 'BofA Savings', balance: 6550, currency: 'USD' }] }, before: async (page) => { await finAdd(page, 'Update balances', { timeout: 5000 }); await page.click('#finSheet button:text-is("From Firefly III")'); await page.waitForSelector('#finSheet .fromapp [role=status]', { timeout: 5000 }); } },
  { name: 'Finances, Subscriptions', screen: 'finances', before: async (page) => { await finTab(page, 'Recurring', { timeout: 5000 }); await page.click('#finRoot .fx-payments .seg button:has-text("Subscriptions")'); } },
  { name: 'Finances, Transactions', screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.waitForSelector('.fx-txday'); } },
  { name: 'Finances, Logos, got', screen: 'finances', mock: { noLogo: ['centurylink.com'], ledger: { ...ledger, transactions: [{ id: 'g1', date: '2026-10-21', account: 'chk', amount: -88, payee: 'Farmers Insurance' }, { id: 'g2', date: '2026-10-21', account: 'chk', amount: -55, payee: 'CenturyLink' }, ...ledger.transactions] } }, before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Logos")'); await page.click('#finSheet button:has-text("Get them all")'); await page.waitForSelector('#finSheet .logolist li:has-text("Farmers") :text("From farmers.com")'); await page.waitForSelector('#finSheet .logolist .bad'); } },
  { name: 'Finances, Transactions, two selected', screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions button:text-is("Select")'); await page.click('.fx-txday li.opens >> nth=0'); await page.click('.fx-txday li.opens >> nth=2'); await page.waitForSelector('.fx-txpick :text("2 transactions selected")'); } },
  { name: 'Finances, Categories', screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Categories")'); await page.waitForSelector('#finSheet .catlist'); } },
  { name: 'Finances, Budgets', screen: 'finances', before: async (page) => { await finTab(page, 'Budgets', { timeout: 5000 }); await page.click('.fx-budgets button:text-is("Edit budgets")'); await page.waitForSelector('#finSheet .budgetlist'); } },
  { name: 'Finances, Reports', screen: 'finances', mock: { ledger: ledgerMonths }, before: async (page) => { await finTab(page, 'Reports', { timeout: 5000 }); await page.click('.fx-reportsum [role=radio]:text-is("3 months")'); await page.waitForSelector('.fx-inout'); } },
  { name: 'Finances, Import a file', screen: 'finances', before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions button:text-is("Import a file")'); await page.setInputFiles('#finSheet .importfile input[type=file]', { name: 'chase.csv', mimeType: 'text/csv', buffer: Buffer.from('Date,Description,Amount\n10/24/2026,TRADER JOE\'S #552,-63.75\n10/31/2026,STARBUCKS,-6.45\n') }); await page.waitForSelector('#finSheet .importlist'); } },
  // The Dashboard with three months of transactions: Cash flow's six months, Latest transactions and Spent this month.
  { name: 'Finances, Dashboard with months of transactions', screen: 'finances', mock: { ledger: ledgerMonths } },
  { name: 'Finances, Calendar', screen: 'finances', before: async (page) => { await finTab(page, 'Calendar', { timeout: 5000 }); await page.click('.fx-calendar button[aria-label="The month after"]'); await page.waitForSelector('.fx-calendar h2:has-text("November 2026")'); } },
  { name: 'Finances, Net worth with collectibles', screen: 'finances', mock: { finances: collected }, before: async (page) => { await finTab(page, 'Net worth', { timeout: 5000 }); } },
  { name: 'Finances without a checking account', screen: 'finances', mock: { finances: { ...finances, checking: '', plan: { ...finances.plan, accounts: finances.plan.accounts.filter((a) => a.kind !== 'checking') } } } },
  { name: 'Tidy Up', screen: 'tidy' },
  // Music has every part the other tabs share (its list, the genre chart, what was done), so it goes through every
  // system and accent; the other tabs through each platform's look (Mac, Windows, Linux).
  ...['Music', 'Movies', 'TV', 'Books', 'Audiobooks'].map((tab) => ({ name: `Tidy Up, ${tab}`, screen: 'tidy', ...(tab === 'Music' ? {} : { systems: ['Mac', 'Windows', 'Linux'] }), before: async (page) => { await tidyTab(page, tab); await page.waitForTimeout(150); } })),
  { name: 'Tidy Up, a job running', screen: 'tidy', mock: { tidyEvents: { 'music run': [{ type: 'step', n: 2, total: 5, text: 'Matching albums with MusicBrainz' }, { type: 'progress', label: 'Albums', done: 4812, total: 7233, note: "Taylor Swift — Fearless (Taylor's Version)", eta: 3900 }, { type: 'ok', text: 'Read 13,990 songs' }] }, tidy: { ...tidy, libraries: tidy.libraries.map((l) => (l.kind === 'music' ? { ...l, stage: 'scanned' } : l)) } },
    before: async (page) => { await page.evaluate(() => { window.__MOCK.tidyHold = true; }); await tidyTab(page, 'Music'); await page.click('#tidy .tidyswap button:text-is("Build")'); await page.waitForSelector('#tidyJob .jobnow', { timeout: 5000 }); } },
  { name: 'An app’s page', screen: 'app:vikunja', mock: { ...pageMock, explainer: 'llama3.2:latest' } },
  { name: 'The phone', screen: 'status', phone: ['companion'] },
  { name: 'The phone, an app’s page', screen: 'app:vikunja', mock: pageMock, phone: ['companion'] },
  { name: 'The phone, Backups', screen: 'backups', phone: ['companion', 'can-change'] },
  { name: 'The phone, Finances', screen: 'finances', phone: ['companion', 'finances'] },
  { name: 'The phone, Finances, view only', screen: 'finances', phone: ['companion', 'finances'], mock: { finances: { ...finances, readOnly: true } } },
  { name: 'The phone, Finances, Transactions', screen: 'finances', phone: ['companion', 'finances'], before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.waitForSelector('.fx-txday'); } },
  { name: 'The phone, Finances, Transactions, two selected', screen: 'finances', phone: ['companion', 'finances'], before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions .fx-actions button:has-text("Manage")'); await page.click('[role=menuitem]:text-is("Select")'); await page.click('.fx-txday li.opens >> nth=0'); await page.click('.fx-txday li.opens >> nth=2'); await page.waitForSelector('.fx-txpick :text("2 transactions selected")'); } },
  { name: 'The phone, Finances, Categories, one open', screen: 'finances', phone: ['companion', 'finances'], before: async (page) => { await finTab(page, 'Transactions', { timeout: 5000 }); await page.click('.fx-transactions .fx-actions button:has-text("Manage")'); await page.click('.fx-transactions [role=menuitem]:text-is("Categories")'); await page.click('#finSheet .catlist li[data-was="Groceries"] .fx-catrow'); await page.waitForSelector('.fx-catedit'); } },
  { name: 'The phone, Finances, Reports', screen: 'finances', phone: ['companion', 'finances'], mock: { ledger: ledgerMonths }, before: async (page) => { await finTab(page, 'Reports', { timeout: 5000 }); await page.selectOption('.fx-reportsum select[aria-label="Which stretch"]', { label: '3 months' }); await page.waitForSelector('.fx-inout'); } },
  { name: 'The phone, Finances, Calendar', screen: 'finances', phone: ['companion', 'finances'], before: async (page) => { await finTab(page, 'Calendar', { timeout: 5000 }); await page.click('.fx-calendar button[aria-label="The month after"]'); await page.waitForSelector('.fx-calendar h2:has-text("November 2026")'); } },
];
// Each system as its own machine says it: the runtime, the scheduler, and
// the folder are what the Go side reports there (internal/host).
const macHost = { ...host, runtimeHint: shots.find((s) => s.name === 'firstrun').mock.host.runtimeHint, newRoot: '/Users/you/Homelab' };
const windowsHost = { ...host, os: 'Windows 11', machine: 'Surface Laptop (7th Edition)', runtime: 'Docker Desktop', runtimeFound: 'Docker Desktop, engine 28.4.0', runtimeHint: 'start Docker Desktop and turn on Settings > General > Start Docker Desktop when you sign in', scheduler: 'taskscheduler', root: 'C:\\Users\\you\\Homelab', newRoot: 'C:\\Users\\you\\Homelab' };
const linuxHost = { ...host, os: 'Ubuntu 24.04', machine: 'ThinkCentre M75q Gen 5', runtime: 'Docker Engine', runtimeFound: 'Docker Engine 28.4.0', runtimeHint: 'sudo systemctl enable --now docker', scheduler: 'systemd', root: '/home/you/homelab', newRoot: '/home/you/homelab' };
const systems = [
  { name: 'Mac', mock: { platform: 'MacIntel', host: macHost } },
  { name: 'Windows', mock: { platform: 'Win32', host: windowsHost } },
  { name: 'Linux', mock: { platform: 'Linux x86_64', host: linuxHost } },
  { name: 'KDE', mock: { platform: 'Linux x86_64', host: { ...linuxHost, os: 'Fedora Linux 42 (KDE Plasma Desktop Edition)', desktop: 'kde' } } },
  // Plasma in desktop mode, with Docker in the home folder, run as you.
  { name: 'SteamOS', mock: { platform: 'Linux x86_64', host: { ...linuxHost, os: 'Linux (SteamOS 3.7)', machine: 'Steam Machine', runtime: 'Docker', runtimeFound: 'Docker 28.4.0, run as you', runtimeHint: 'systemctl --user start docker', root: '/home/deck/Homelab', newRoot: '/home/deck/Homelab', desktop: 'kde' } } },
  // An accent from the system: the link and button colours worked out from it.
  { name: 'Windows, pink accent', mock: { platform: 'Win32', host: { ...windowsHost, accent: { light: '#c30052', dark: '#ff4fa3' } } } },
  { name: 'Mac, yellow accent', mock: { platform: 'MacIntel', host: { ...macHost, accent: { light: '#ffcc00', dark: '#ffd60a', text: '#000' } } } },
];
// The Mac's own words (internal/host/words_test.go has the same list): as
// another system, no screen may show one, in its text or what a screen
// reader says.
const macWords = ['menu bar', 'Finder', 'this Mac', 'This Mac', 'OrbStack', 'Dock icon', '⌘'];
// What axe must find nothing of: WCAG 2.1 A and AA, at serious or worse.
const axeTags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];
const axeSource = readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8');

// The screenshot of a failing check, kept for CI (app/preview/failures).
const failures = join(here, 'failures');
async function keep(page, label) {
  mkdirSync(failures, { recursive: true });
  await page.screenshot({ path: join(failures, label.replace(/[^\w.-]+/g, '-').slice(0, 120) + '.png'), fullPage: true }).catch(() => {});
}

// Clicks through every smoke check in light and dark; then each screen, as
// each system, in both themes, with and without more contrast, through axe
// and a layout check. `--smoke light` or `--smoke dark` runs one theme;
// SMOKE_ONLY=text runs the checks whose name has it, SMOKE_SHARD=i/n runs
// every nth from the ith (CI runs n at once: together they are every
// check), SMOKE_DEBUG=1 prints what axe measured, and SMOKE_SHOTS=folder
// keeps a picture of each screen and each check that passed (for a pull
// request's after; a failing check's picture in app/preview/failures is
// its before).
smokes.push(...layoutSmokes, ...webLayoutSmokes);
if (process.argv.includes('--smoke')) {
  const schemes = ['light', 'dark'].filter((t) => !process.argv.includes(t === 'light' ? 'dark' : 'light'));
  const [shard, shards] = (process.env.SMOKE_SHARD || '1/1').split('/').map(Number);
  if (!(shards >= 1 && shard >= 1 && shard <= shards)) throw new Error(`SMOKE_SHARD is i/n, not ${process.env.SMOKE_SHARD}`);
  let seen = 0;
  // SMOKE_LIST=file: only the checks whose name has one of its lines (a few named checks in one run).
  const listed = process.env.SMOKE_LIST ? readFileSync(process.env.SMOKE_LIST, 'utf8').split('\n').map((l) => l.trim()).filter(Boolean) : null;
  // SMOKE_SKIP=file: leaves out the checks named in it, whole (a run picked up again after an interruption).
  const skipped = process.env.SMOKE_SKIP ? new Set(readFileSync(process.env.SMOKE_SKIP, 'utf8').split('\n').map((l) => l.trim()).filter(Boolean)) : null;
  const picked = (label) => (!process.env.SMOKE_ONLY || label.includes(process.env.SMOKE_ONLY)) && (!listed || listed.some((l) => label.includes(l))) && !skipped?.has(label) && seen++ % shards === shard - 1;
  const browser = await chromium.launch();
  let failed = 0;
  for (const scheme of schemes) {
    for (const s of smokes) {
      if (!picked(`${s.name} (${scheme})`)) continue;
      const { ctx, page, errors } = await open(browser, s, { scheme });
      try {
        await s.run(page);
        if (errors.length) throw new Error(errors.join('; '));
        console.log('ok  ', `${s.name} (${scheme})`);
        // The screen as the check left it, for a pull request's after (a failing check's is its before).
        if (process.env.SMOKE_SHOTS) {
          mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
          await page.screenshot({ path: join(process.env.SMOKE_SHOTS, `${scheme}-${s.name}`.replace(/[^\w.-]+/g, '-').slice(0, 120) + '.png'), fullPage: true });
        }
      } catch (e) {
        failed++;
        // The first line, and what it was waiting for (Playwright's call log), so a timeout says which step.
        const lines = String(e.message || e).split('\n');
        const waiting = lines.find((l) => /waiting for/.test(l));
        console.log('FAIL', `${s.name} (${scheme}):`, lines[0] + (waiting ? ` (${waiting.trim()})` : ''));
        await keep(page, `${scheme}-${s.name}`);
      }
      await ctx.close();
    }
    for (const sys of systems) {
      for (const contrast of ['no-preference', 'more']) {
        for (const s of screens) {
          const label = `${s.name}, ${sys.name}, ${scheme}${contrast === 'more' ? ', more contrast' : ''}`;
          // A screen may name the systems it needs (s.systems): one whose parts are
          // all checked elsewhere in every accent needs only each platform's look.
          if (s.systems && !s.systems.includes(sys.name)) continue;
          if (!picked(label)) continue;
          const { ctx, page, errors } = await open(browser, s, { scheme, contrast, mock: sys.mock });
          try {
            // A screen in a state a click puts it in (a Finances view), as the pictures' before does.
            if (s.before) { await s.before(page); await page.waitForTimeout(200); }
            if (errors.length) throw new Error(errors.join('; '));
            const layout = await page.evaluate(() => {
              const wide = document.documentElement.scrollWidth > innerWidth + 1 ? [`the page is ${document.documentElement.scrollWidth}px wide in a ${innerWidth}px window`] : [];
              const shown = [...document.querySelectorAll('[hidden]')].filter((e) => getComputedStyle(e).display !== 'none').map((e) => `hidden but displayed: ${e.id || e.className || e.tagName}`);
              return [...wide, ...shown];
            });
            if (layout.length) throw new Error(layout.join('; '));
            if (sys.mock.platform !== 'MacIntel') {
              const said = await page.evaluate((words) => {
                const text = [document.body.innerText, ...[...document.querySelectorAll('[aria-label], [title]')].filter((e) => e.checkVisibility()).map((e) => `${e.getAttribute('aria-label') || ''} ${e.getAttribute('title') || ''}`)].join('\n');
                return words.flatMap((w) => { const at = text.indexOf(w); return at < 0 ? [] : [`says "${w}": …${text.slice(Math.max(0, at - 40), at + w.length + 40).replace(/\s+/g, ' ')}…`]; });
              }, macWords);
              if (said.length) throw new Error(said.join('; '));
            }
            await page.evaluate(axeSource);
            const found = await page.evaluate((tags) => window.axe.run(document, { runOnly: { type: 'tag', values: tags }, resultTypes: ['violations'] }), axeTags);
            const bad = found.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
            if (process.env.SMOKE_DEBUG) for (const v of bad) for (const n of v.nodes) console.log('  ', v.id, n.target.join(' '), JSON.stringify(n.any[0]?.data || {}));
            if (bad.length) throw new Error(bad.map((v) => `${v.id} (${v.impact}): ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(', ')}${v.nodes.length > 3 ? ` and ${v.nodes.length - 3} more` : ''}`).join('; '));
            console.log('ok  ', label);
            if (process.env.SMOKE_SHOTS) {
              // The whole screen, for a pull request: the window made tall enough to hold it.
              const tall = await page.evaluate(() => document.querySelector('main').scrollHeight + 60);
              await page.setViewportSize({ width: s.phone ? phoneSize.width : 1280, height: Math.max(s.phone ? phoneSize.height : 800, tall) });
              mkdirSync(process.env.SMOKE_SHOTS, { recursive: true });
              await page.screenshot({ path: join(process.env.SMOKE_SHOTS, label.replace(/[^\w.-]+/g, '-').slice(0, 120) + '.png') });
            }
          } catch (e) {
            failed++;
            console.log('FAIL', `${label}:`, String(e.message || e));
            await keep(page, label);
          }
          await ctx.close();
        }
      }
    }
  }
  await browser.close();
  process.exit(failed ? 1 : 0);
}

// The docs' pictures show a homelab that is well: Mealie, stopped in the example
// state for the checks above (which have exited by now), runs here, with a
// fresh backup, so no screen opens on a red bar. A shot that sets its own
// status or backups keeps them.
{
  const fine = status.apps.find((a) => a.id === 'vikunja');
  mock.status = { ...status, apps: status.apps.map((a) => (a.id === 'mealie' ? { ...a, state: 'running', health: 'healthy', since: fine.since, updatedAt: fine.updatedAt } : a)) };
  mock.backups = { ...backups, stale: 0, copies: backups.copies.map((c) => (c.id === 'mealie' ? { ...c, newest: hoursAgo(7.5), state: 'fresh' } : c)) };
}
// And the version a visitor sees on GitHub: the newest release runs in the
// pictures, and the update line offers the one after it. VERSION is only the
// floor builds count from (docs/Releasing.md), so 0.17.0 there would read as old.
{
  let latest = '';
  try { latest = execFileSync('git', ['describe', '--tags', '--abbrev=0', '--match', 'v[0-9]*'], { cwd: root, stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim().replace(/^v/, ''); } catch { /* no tags here: VERSION stays */ }
  if (/^\d+\.\d+\.\d+$/.test(latest)) {
    const [major, minor, patch] = latest.split('.').map(Number);
    host.version = latest;
    for (const shot of shots) if (shot.mock?.host) shot.mock.host = { ...shot.mock.host, version: latest }; // made with the host before this
    update.version = `${major}.${minor}.${patch + 1}`;
  }
}
const out = join(root, 'docs', 'images');
mkdirSync(out, { recursive: true });
const only = process.argv.slice(2);
const written = [];
const browser = await chromium.launch();
for (const scheme of ['light', 'dark']) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2, colorScheme: scheme });
  for (const shot of shots) {
    if (only.length && !only.includes(shot.name)) continue;
    const page = await ctx.newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(String(e)));
    // Each picture starts as a first visit: the app keeps a screen's scroll in localStorage (Remember where you were), which one shot would hand to the next.
    await page.addInitScript(() => { if (!sessionStorage.getItem('shotFresh')) { localStorage.clear(); sessionStorage.setItem('shotFresh', '1'); } });
    await page.addInitScript({ content: `window.__MOCK = ${JSON.stringify({ ...mock, ...phoneMock(shot.phone), ...shot.mock, screen: shot.screen })};\n${readFileSync(join(here, 'mock.js'), 'utf8')}` });
    if (shot.phone) await page.setViewportSize(phoneSize);
    if (shot.clock) await page.clock.install();
    await page.goto(pathToFileURL(join(root, 'web', 'dist', 'index.html')).href);
    await page.evaluate((c) => document.documentElement.classList.add('preview', ...c), shot.phone || []);
    await page.waitForTimeout(600);
    if (shot.before) await shot.before(page);
    await page.waitForTimeout(300);
    if (errors.length) throw new Error(`${shot.name}: ${errors.join('; ')}`);
    // An element the page hid must not show (a class's display style once beat the hidden attribute).
    const shown = await page.evaluate(() => [...document.querySelectorAll('[hidden]')]
      .filter((e) => getComputedStyle(e).display !== 'none').map((e) => e.id || e.className || e.tagName));
    if (shown.length) throw new Error(`${shot.name}: hidden but displayed: ${shown.join(', ')}`);
    const file = join(out, `app-${shot.name}${scheme === 'dark' ? '-dark' : ''}.png`);
    await page.screenshot({ path: file });
    written.push(file);
    console.log('wrote', file.replace(root + '/', ''));
    await page.close();
  }
  await ctx.close();
}
await browser.close();

// Shrink the files to 256 colours when Pillow is around (shrink.py).
try {
  execFileSync('python3', ['-I', join(here, 'shrink.py'), ...written], { stdio: 'pipe' });
  console.log(`shrank ${written.length} file(s)`);
} catch {
  console.log('Pillow not found: kept the full-colour files');
}
