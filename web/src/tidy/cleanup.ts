// Music cleanup (homelab media music cleanup, tools/media/music_tidy_cleanup.py): one look finds what's there twice, artists
// under several names, albums missing a song, and what's out of place. Its rows in Music's To do, and the question each asks.
import { hostOnlyJob } from '../mirror';
import { ago } from '../format';
import type { Todo } from './todos';
import type { TidyActions, TidyConfirm } from './types';
import { count, last } from './words';

export interface Cleanup {
  counts: Record<'twice' | 'artists' | 'albums' | 'missing' | 'loose', number> & { names?: number; unnamed?: number };
  /** null: no ffmpeg to compare two copies by. */
  twice: { id: string; artist: string; name: string; songs: number; keep: string; drop: string; at: string }[] | null;
  artists: { id: string; names: { name: string; songs: number }[] }[];
  /** Songs a download site signed, or with no artist, title or album; and those nobody can name. None in an older look. */
  names?: { id: string; artist: string; name: string; album: string; was: string }[];
  unnamed?: { id: string; name: string; sub: string }[];
  /** Names with a note about the copy in them; none in a look from before it was looked for. */
  albums?: { id: string; artist: string; name: string; to: string; songs: number }[];
  missing: { id: string; artist: string; name: string; have: number; of: number; songs: string[] }[];
  loose: { id: string; kind: 'song' | 'empty' | 'stray'; name: string; sub: string }[];
}

const fix = (act: TidyActions, part: string) => (_: Record<string, string>, picked: string[]) => act.run('music', 'cleanup', [part, ...picked, '--apply'], true);
const onHost = () => hostOnlyJob('music', 'cleanup');

export const twiceAsk = (rows: NonNullable<Cleanup['twice']>, act: TidyActions, trash: string): TidyConfirm => ({
  title: `Remove ${count(rows.length, 'copy', 'copies')}?`, lead: `Heard to be the same recording. The lesser copy goes to ${trash}.`, onHost: onHost(), action: 'Remove', go: fix(act, 'twice'),
  picks: [{ name: 'Albums', rows: rows.filter((r) => r.songs) }, { name: 'Songs', rows: rows.filter((r) => !r.songs) }].filter((g) => g.rows.length)
    .map((g) => ({ name: g.name, rows: g.rows.map((r) => ({ id: r.id, name: `${r.name} · ${r.artist}`, sub: r.keep === r.drop ? `${r.keep}, twice` : `${r.keep} kept, ${r.drop} goes` })) })) });

export const artistsAsk = (rows: Cleanup['artists'], act: TidyActions): TidyConfirm => ({
  title: `One name for ${count(rows.length, 'artist')}?`, lead: 'Pick the name to keep. Its songs and folder take it.', onHost: onHost(), action: 'Rename', go: fix(act, 'artists'),
  picks: [{ name: 'Artists', rows: rows.map((r) => ({ id: r.id, name: r.names.map((n) => n.name).join(', '), sub: r.names[0].name,
    choices: r.names.map((n) => ({ value: n.name, label: `${n.name} (${n.songs.toLocaleString()})` })) })) }] });

export const namesAsk = (rows: NonNullable<Cleanup['names']>, act: TidyActions): TidyConfirm => ({
  title: `Name ${count(rows.length, 'song')}?`, lead: '', onHost: onHost(), action: 'Name', go: fix(act, 'names'),
  picks: [{ name: 'Songs', rows: rows.map((r) => ({ id: r.id, name: [r.name, r.artist, r.album].filter(Boolean).join(' · '), sub: `Now ${r.was}` })) }] });

export const unnamedList = (rows: NonNullable<Cleanup['unnamed']>): TidyConfirm => ({
  title: `${count(rows.length, 'song')} without a name`, lead: '', read: true, action: '', go: () => undefined, groups: [{ name: 'Songs', n: rows.length.toLocaleString(), rows: rows.map((r) => ({ name: r.name, sub: r.sub })) }] });

export const albumsAsk = (rows: NonNullable<Cleanup['albums']>, act: TidyActions): TidyConfirm => ({
  title: `Rename ${count(rows.length, 'album')}?`, lead: 'Deluxe, live and remastered stay in the name.', onHost: onHost(), action: 'Rename', go: fix(act, 'albums'),
  picks: [{ name: 'Albums', rows: rows.map((r) => ({ id: r.id, name: `${r.to} · ${r.artist}`, sub: `Now ${r.name}` })) }] });

export const looseAsk = (rows: Cleanup['loose'], act: TidyActions, trash: string): TidyConfirm => ({
  title: `Tidy ${count(rows.length, 'thing')}?`, lead: `Songs move to their album. The rest goes to ${trash}.`, onHost: onHost(), action: 'Tidy', go: fix(act, 'loose'),
  picks: ([['song', 'Songs away from their album'], ['empty', 'Empty folders'], ['stray', 'Leftover files']] as const).map(([k, name]) => ({ name, rows: rows.filter((r) => r.kind === k) })).filter((g) => g.rows.length) });

export const missingList = (rows: Cleanup['missing']): TidyConfirm => ({
  title: `${count(rows.length, 'album')} missing songs`, lead: '', read: true, action: '', go: () => undefined,
  groups: rows.map((r) => ({ name: `${r.name} · ${r.artist}`, n: `${r.have} of ${r.of}`, rows: r.songs.map((s) => ({ name: /^[\d-]+$/.test(s) ? `Song ${s}` : s, sub: '' })) })) });

/** Not looked yet: one row to look. Looked: a row for each part with something in it, or that there's nothing. */
export function cleanupRows(l: library.TidyLibrary, d: library.TidyUp, act: TidyActions): Todo[] {
  const run = last(l, 'cleanup'), c = run?.result as unknown as Cleanup | undefined;
  const check = () => act.run('music', 'cleanup');
  if (!c?.counts) return [{ kind: 'music', fixAll: true, title: 'Music cleanup', sub: '', hint: 'Finds copies, artists under two names, untidy album names, missing songs and leftovers. Changes nothing.', go: { label: 'Check', run: check, quiet: true } }];
  const out: Todo[] = [];
  const row = (title: string, label: string, ask: TidyConfirm, hint?: string, fixAll?: boolean) => out.push({ kind: 'music', fixAll, title, sub: '', hint, go: { label, run: () => act.ask(ask), quiet: true } });
  if (c.names?.length) row(`${count(c.names.length, 'song')} to name`, 'Name…', namesAsk(c.names, act), 'A download site in the name, or no artist or album', true);
  if (c.twice?.length) row(`${count(c.twice.length, 'copy', 'copies')} of the same music`, 'Remove…', twiceAsk(c.twice, act, d.trash), 'Live, remix and deluxe versions are left alone', true);
  if (c.artists.length) row(`${count(c.artists.length, 'artist')} under several names`, 'Rename…', artistsAsk(c.artists, act));
  if (c.albums?.length) row(`${count(c.albums.length, 'album name')} to tidy`, 'Rename…', albumsAsk(c.albums, act), 'Notes about the copy, like explicit, clean or FLAC 24-96', true);
  if (c.loose.length) row(`${count(c.loose.length, 'thing')} out of place`, 'Tidy…', looseAsk(c.loose, act, d.trash), 'Songs away from their album, empty folders, and what a rip left', true);
  if (c.unnamed?.length) row(`${count(c.unnamed.length, 'song')} without a name`, 'Show', unnamedList(c.unnamed), 'MusicBrainz doesn\'t know them');
  if (c.missing.length) row(`${count(c.missing.length, 'album')} missing songs`, 'Show', missingList(c.missing));
  if (c.twice === null) {
    const ff = d.checks.find((x) => x.id === 'ffmpeg' && !x.ok && x.install);
    out.push({ kind: 'music', title: 'Copies not compared', sub: '', hint: 'ffmpeg hears whether two are the same recording', go: ff && { label: 'Install ffmpeg', run: () => act.install({ kind: 'music', action: 'cleanup' }), quiet: true } });
  }
  if (!c.albums) out.push({ kind: 'music', title: 'Album names', sub: '', hint: 'Finds notes about the copy, like explicit or FLAC 24-96. Changes nothing.', go: { label: 'Check', run: check, quiet: true } });
  if (!out.length) return [{ kind: 'music', title: 'Nothing to clean up', sub: `Checked ${ago(run!.at)}`, go: { label: 'Check again', run: check, quiet: true } }];
  if (c.albums) out[0].also = { label: 'Check again', run: check };
  return out;
}
