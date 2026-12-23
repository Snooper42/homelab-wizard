// Music's clean albums (homelab media music explicit): the row in its To do, and the question before they're swapped, in
// the shape Games asks with before it files.
import { hostOnlyJob } from '../mirror';
import { ago } from '../format';
import type { Todo } from './todos';
import type { TidyActions, TidyConfirm } from './types';
import { count, last } from './words';

/** A clean album (tools/media/music_tidy_explicit.py); why: what the last try came to, none before one. */
export interface CleanAlbum { artist: string; album: string; songs: number; why?: string }

export function explicitAsk(clean: CleanAlbum[], act: TidyActions, trash: string, onHost: boolean): TidyConfirm {
  const fresh = clean.filter((a) => !a.why), tried = clean.filter((a) => a.why);
  const groups = [
    { name: 'Clean albums', n: String(fresh.length), rows: fresh.map((a) => ({ name: a.album, sub: a.artist })) },
    { name: 'Tried before', n: String(tried.length), rows: tried.map((a) => ({ name: a.album, sub: a.why! })) },
  ].filter((g) => g.rows.length);
  return { title: `Swap ${count(clean.length, 'clean album')}?`, lead: `For the explicit ones, from Soulseek. The clean songs go to ${trash}; Undo puts them back.`,
    groups, onHost, action: `Swap ${clean.length.toLocaleString()}`, go: () => act.run('music', 'explicit', ['--apply'], true) };
}

/** Its row: not checked yet, how many are clean, or none. */
export function explicitRow(l: library.TidyLibrary, act: TidyActions, trash: string): Todo {
  const run = last(l, 'explicit'), clean = (run?.result?.clean || []) as CleanAlbum[];
  const check = () => act.run('music', 'explicit');
  if (!run?.result || !Array.isArray(run.result.clean)) return { kind: 'music', title: 'Clean albums', sub: '', hint: "Finds the albums named as the clean version. Changes nothing.", go: { label: 'Check', run: check, quiet: true } };
  if (!clean.length) return { kind: 'music', title: 'No clean albums', sub: `Checked ${ago(run.at)}`, go: { label: 'Check again', run: check, quiet: true } };
  return { kind: 'music', title: count(clean.length, 'clean album'), sub: '', hint: 'Swapped for explicit ones from Soulseek, once every song matches',
    go: { label: 'Swap…', run: () => act.ask(explicitAsk(clean, act, trash, hostOnlyJob('music', 'explicit'))), quiet: true },
    also: { label: 'Check again', run: check } };
}
