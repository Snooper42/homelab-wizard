// Home's state (screens/status.ts): what more than one of its parts reads or changes (its side menu, the board's
// reading, the rows' actions, the apps' usage), in one place so each part can live in a file of its own. What only
// one part uses stays with that part.
import type { SideItem } from '../parts/SideMenu';
import type { AppListProps } from './AppList';
import type { MachineFacts } from './Tiles';

// Status' menu in the sidebar (parts/SideMenu): Overview, then each category, your own apps last; a pick shows that
// category's page (status/CategoryPage) in place of the overview.
export interface StatusPart { id: string; label: string; apps: api.AppStatus[]; add: api.App[];
  /** Your own apps' other containers that are watched. */
  others?: outside.Other[] }

// The latest status, best effort: empty while the runtime is down. A binding of its own, as the other screens read
// it (screens/status.ts passes it on); setStatusById changes it.
export let statusById: Record<string, api.AppStatus> = {};
export function setStatusById(byId: Record<string, api.AppStatus>) { statusById = byId; }

export const state = {
  // The apps the battery saver paused, and those stopped on purpose, from the last Status.
  batteryPaused: new Set<string>(),
  held: {} as Record<string, stopped.Stop>,
  savingsHistory: [] as savings.Point[],
  // The app list from the status last loaded; opening or folding a category
  // is the list's own (AppList.tsx), so it never asks the runtime.
  lastStatus: null as api.Status | null,
  statusParts: [] as StatusPart[],
  statusSide: [] as SideItem[],
  statusHere: 'overview',
  /** The computer's free space and power, on a phone (the machine card), for This machine; null until read, or from a computer that doesn't send it. */
  phoneMachine: null as MachineFacts | null,
  /** The drives as Settings › Storage has them, on a browser: read for Analytics (side.ts). */
  phoneDisks: null as app.Disk[] | null,
  boardStatus: null as api.Status | null, // its Status, once in
  boardAnswers: null as Record<string, string> | null, // its pages' answers, once in
  // The watchdog's summary: the failing checks that are no app's, for the line on the other screens, and each app's
  // week and outages, for its row.
  lastWatch: null as health.Summary | null,
  // What each person keeps in Immich, as the nightly backup last read it (Analytics' drives).
  lastStorage: null as storage.Record | null,
  // Each running app's processor and memory now (docker stats), read at most every 9 seconds, for Analytics.
  usageAt: 0,
  memory: undefined as Record<string, number> | undefined,
  /** The latest stats, and the whole machine's since Status opened (Analytics). */
  lastStats: [] as docker.Stat[],
  appList: null as AppListProps | null,
};
