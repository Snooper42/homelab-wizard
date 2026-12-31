// Finances' smokes, one file per part of Finances (finances-*.mjs). Each is { name, screen, mock?, phone?, run }: shoot.mjs
// opens the screen with the mock and runs it, in light and dark.
import { financesDashboardSmokes } from './finances-dashboard.mjs';
import { financesPrivacySmokes } from './finances-privacy.mjs';
import { financesAccountsSmokes } from './finances-accounts.mjs';
import { financesBillsSmokes } from './finances-bills.mjs';
import { financesCalendarSmokes } from './finances-calendar.mjs';
import { financesGoalsSmokes } from './finances-goals.mjs';
import { financesHiddenSmokes } from './finances-hidden.mjs';
import { financesTrustSmokes } from './finances-trust.mjs';
import { financesTransactionsSmokes } from './finances-transactions.mjs';
import { financesReportsSmokes } from './finances-reports.mjs';
import { financesImportsSmokes } from './finances-imports.mjs';
import { financesSourcesSmokes } from './finances-sources.mjs';
import { financesAwaySmokes } from './finances-away.mjs';
import { financesReviewSmokes } from './finances-review.mjs';
import { financesInvestmentsSmokes } from './finances-investments.mjs';
import { financesLogosSmokes } from './finances-logos.mjs';

export const financesSmokes = [
  ...financesDashboardSmokes,
  ...financesPrivacySmokes,
  ...financesAccountsSmokes,
  ...financesBillsSmokes,
  ...financesCalendarSmokes,
  ...financesGoalsSmokes, ...financesHiddenSmokes, ...financesTrustSmokes,
  ...financesTransactionsSmokes,
  ...financesReportsSmokes,
  ...financesSourcesSmokes,
  ...financesImportsSmokes,
  ...financesAwaySmokes, ...financesReviewSmokes,
  ...financesInvestmentsSmokes,
  ...financesLogosSmokes,
];
