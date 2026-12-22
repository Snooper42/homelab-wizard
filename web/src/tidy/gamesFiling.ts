// What Games' engine last said (homelab media games: scan, file, undo), and the two questions its line asks: no drawing here.
import type { TidyActions, TidyConfirm } from './types';
import { count } from './words';

/** How the games stand (tools/media/games_organizer.py's stands). */
export interface GamesNow {
  to_file: number;
  platforms: { folder: string; name: string; games: number; to_file: number }[];
  /** The first 200 of them, each with the folder it is in and where it goes. */
  moves: { name: string; platform: string; from: string; to: string; files: number }[];
  look: { why: string; n: number; paths: string[] }[];
  /** The last filing never reached its end: filing again puts that right first. */
  cut_off: boolean;
  /** There is a filing of the app's own to put back. */
  can_undo: boolean;
}

/** The newest run that read the whole library; null before the first, or while its drive was away. */
export function gamesNow(d: library.TidyUp): GamesNow | null {
  const runs = Object.values(d.games?.last || {}).filter((r) => typeof r.result?.to_file === 'number');
  return runs.length ? runs.reduce((a, b) => (Date.parse(b.at) > Date.parse(a.at) ? b : a)).result as unknown as GamesNow : null;
}

/** A console's BIOS files (tools/media/games_bios.py): complete, part (some, or an extra it can do without), or missing. */
export interface GamesBios { folder: string; state: 'complete' | 'part' | 'missing'; have: number; of: number; missing: string[] }
/** Each console's, by its folder, as the newest run that read them says. */
export function gamesBios(d: library.TidyUp): Record<string, GamesBios> {
  const runs = Object.values(d.games?.last || {}).filter((r) => Array.isArray(r.result?.bios)).sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  return Object.fromEntries(((runs[0]?.result?.bios || []) as GamesBios[]).map((b) => [b.folder, b]));
}

/** How many games the last filing moved, for a day after it; 0 once they were put back. */
export function filedLately(d: library.TidyUp, now = Date.now()): number {
  const f = d.games?.last?.file, u = d.games?.last?.undo;
  if (!f?.result?.applied || (u?.result?.applied && Date.parse(u.at) > Date.parse(f.at)) || now - Date.parse(f.at) > 86400e3) return 0;
  return Number(f.result.filed) || 0;
}

/** Why a game moves, in a few words: the folder it comes out of, or that its files become one game. */
function whyMoves(m: GamesNow['moves'][number]): string {
  const inside = m.from.split('/').slice(2).join('/');
  return m.files > 1 ? `${count(m.files, 'file')}, one game` : inside ? `out of ${inside}` : '';
}

/** What filing would do, by console, with File at the bottom. */
export function gamesPreview(g: GamesNow, act: TidyActions, onHost: boolean): TidyConfirm {
  const by = g.platforms.filter((p) => p.to_file).map((p) => ({ name: p.name, n: String(p.to_file), rows: g.moves.filter((m) => m.platform === p.name).map((m) => ({ name: m.name, sub: whyMoves(m) })) }));
  for (const p of by) if (Number(p.n) > p.rows.length) p.rows.push({ name: `and ${count(Number(p.n) - p.rows.length, 'more', 'more')}`, sub: '' });
  return { title: `File ${count(g.to_file, 'game')}?`, lead: 'Into the folders RomM reads. Names stay the same.', groups: by, onHost,
    action: `File ${g.to_file.toLocaleString()}`, go: () => act.run('games', 'file', ['--apply'], true) };
}

export const gamesBack = (act: TidyActions): TidyConfirm => ({ title: 'Put the games back?', lead: 'Each goes back where it was before the last filing.', action: 'Put them back',
  go: () => act.run('games', 'undo', ['--apply'], true) });
