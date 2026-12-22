// The preview's example state: what the app's fake backend (mock.js) is given, read from the repository as the app
// would see it. Its parts are in fixtures/ (base, home, finances, library), with the steps the smokes share (steps*,
// layout, browser) and the shots. shoot.mjs runs the smokes (app/preview/smokes/*.mjs, one file per part of the app);
// tour.mjs reads the mock from here; the iPhone app's screenshot data (apple-client/scripts/make-screenshot-data.mjs)
// runs this file up to its `const mock` line, so everything above it stays free of Playwright.
import { catalog, guides, mirrorLists, urls } from './fixtures/base.mjs';
import { actionLog, alertLog, alerts, backups, cliLog, cliPreview, cliSteps, duplicatiJobs, envFor, freeSoftware, history, host, logs, phones, protection, savingsHistory, savingsRows, settings, setup, status, tests, upgrade, usage, watchdog } from './fixtures/home.mjs';
import { finances, ledger, ledgerMonths } from './fixtures/finances.mjs';
import { tidy, tidyReview } from './fixtures/library.mjs';
const mock = { ...mirrorLists, savingsRows, freeSoftware, guides, platform: 'MacIntel', tidy, tidyReview, cliSteps, upgrade: { ...upgrade, behind: 0, changes: [], appChanged: false, appCommit: '7d9be080888433f921c9fa860a38b329ac368c88', appBehind: 0 }, catalog, status, setup, settings, host, logs, actionLog, urls, envFor, tests, backups, cliLog, cliPreview, alerts, watchdog, protection, savingsHistory, duplicatiJobs, phones, finances, ledger, history, alertLog, screen: 'status' };

// ledgerMonths and usage: for the screenshot data, which exports them with mock.
export { ledgerMonths, mock, usage };
