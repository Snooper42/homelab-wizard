// Home's smokes, one file per part of Home (home-*.mjs). Each is { name, screen, mock?, phone?, run }: shoot.mjs opens
// the screen with the mock and runs it, in light and dark.
import { homeOverviewSmokes } from './home-overview.mjs';
import { homeChecksSmokes } from './home-checks.mjs';
import { homeReadingSmokes } from './home-reading.mjs';
import { homePhoneSmokes } from './home-phone.mjs';
import { homeAppsSmokes } from './home-apps.mjs';
import { homeAppPageSmokes } from './home-apppage.mjs';
import { homeTouchSmokes } from './home-touch.mjs';
import { homeAddSmokes } from './home-add.mjs';
import { homeDnsSmokes } from './home-dns.mjs';
import { homeNotesSmokes } from './home-notes.mjs';
import { homeBackupsSmokes } from './home-backups.mjs';
import { homeAnalyticsSmokes } from './home-analytics.mjs';
import { homeTestSmokes } from './home-test.mjs';
import { homeNumbersSmokes } from './home-numbers.mjs';
import { homeUpdatesSmokes } from './home-updates.mjs';
import { homeLooksSmokes } from './home-looks.mjs';
import { homeMineSmokes } from './home-mine.mjs';
import { homeColumnSmokes } from './home-column.mjs';

export const homeSmokes = [
  ...homeOverviewSmokes,
  ...homeChecksSmokes,
  ...homeReadingSmokes,
  ...homePhoneSmokes,
  ...homeAppsSmokes,
  ...homeAppPageSmokes,
  ...homeTouchSmokes,
  ...homeAddSmokes,
  ...homeDnsSmokes,
  ...homeNotesSmokes,
  ...homeBackupsSmokes,
  ...homeAnalyticsSmokes,
  ...homeTestSmokes,
  ...homeNumbersSmokes,
  ...homeUpdatesSmokes,
  ...homeLooksSmokes,
  ...homeMineSmokes,
  ...homeColumnSmokes,
];
