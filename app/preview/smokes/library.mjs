// Library's smokes, one file per part of Library (library-*.mjs). Each is { name, screen, mock?, phone?, run }: shoot.mjs
// opens the screen with the mock and runs it, in light and dark.
import { libraryOverviewSmokes } from './library-overview.mjs';
import { libraryInboxSmokes } from './library-inbox.mjs';
import { libraryBestSmokes } from './library-best.mjs';
import { libraryRequestsSmokes } from './library-requests.mjs';
import { librarySpaceSmokes } from './library-space.mjs';
import { libraryExplicitSmokes } from './library-explicit.mjs';
import { libraryFixSmokes } from './library-fix.mjs';
import { libraryCleanupSmokes } from './library-cleanup.mjs';
import { libraryTabsSmokes } from './library-tabs.mjs';
import { libraryJobsSmokes } from './library-jobs.mjs';
import { libraryPlacesSmokes } from './library-places.mjs';

export const librarySmokes = [...libraryOverviewSmokes, ...libraryInboxSmokes, ...libraryTabsSmokes, ...libraryBestSmokes, ...libraryRequestsSmokes, ...librarySpaceSmokes, ...libraryFixSmokes, ...libraryExplicitSmokes, ...libraryCleanupSmokes, ...libraryJobsSmokes, ...libraryPlacesSmokes];
