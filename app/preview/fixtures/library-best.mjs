// Best versions (homelab links best --status), for Library's smokes and the layout check.
import { runningToo } from './home.mjs';

const at = (mins) => new Date(Date.now() + mins * 60_000).toISOString();
const best = { on: true, wanted: 4, looked: 0, sent: 0, later: 0, bettered: 0, status: { key: true,
  waiting: [
    { app: 'radarr', name: 'Avatar: The Way of Water', coming: true, next: at(8) },
    { app: 'sonarr', name: 'Even Stevens', season: 3, why: 'none', next: at(25) },
    { app: 'radarr', name: 'Bee Movie', why: 'resting', next: at(50) },
    { app: 'sonarr', name: 'It’s Always Sunny in Philadelphia: The Complete Anniversary Collection', season: 0, why: 'not-ready', next: at(400) },
  ],
  unreleased: [
    { app: 'sonarr', name: 'Harry Potter', out: at(60 * 24 * 3) },
    { app: 'radarr', name: 'The Odyssey' },
  ],
  done: [
    { app: 'radarr', name: 'Hannibal', quality: 'Remux-2160p', at: at(-12) },
    { app: 'sonarr', name: 'The Simpsons', season: 16, quality: 'WEBDL-1080p', better: true, at: at(-190) },
    { app: 'sonarr', name: 'Better Call Saul', season: 2, quality: 'Bluray-2160p Remux', better: true, at: at(-2900) },
  ] } };
const bestQuiet = { ...best, wanted: 0, status: { key: true, waiting: [], done: [] } };
const bestNoKey = { ...bestQuiet, on: false, status: { key: false, waiting: [], done: [] } };
// Free up space: TV on the drive that could be links (best.status.space).
const space = { shows: [
  { id: 3, name: 'It’s Always Sunny in Philadelphia: The Complete Anniversary Collection', episodes: 24, size: 41_200_000_000 },
  { id: 8, name: 'Robot Chicken', episodes: 18, size: 9_800_000_000 },
  { id: 9, name: 'Even Stevens', episodes: 6, size: 3_100_000_000 },
], size: 54_100_000_000, running: false, episodes: 0, swapped: 0, freed: 0, stay: 0, bin: { path: '/downloads/recycled', size: 0, days: 0 } };
const spaceRunning = { ...space, running: true, episodes: 48, swapped: 12, stay: 2 };
const spaceDone = { ...space, shows: [], size: 0, episodes: 48, swapped: 46, stay: 2, ended: at(-5), bin: { path: '/downloads/recycled', size: 51_000_000_000, days: 7 } };
const withSpace = (s) => bestMock({ ...best, status: { ...best.status, space: s } });
const bestMock = (b) => ({ status: runningToo('decypharr', 'sonarr', 'radarr'), best: b });

export { best, bestMock, bestNoKey, bestQuiet, space, spaceDone, spaceRunning, withSpace };
