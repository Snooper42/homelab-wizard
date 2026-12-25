// What a library's numbers fill: its genres, how fast Tdarr shrinks, and what was done.
import { remote } from '../core';
import { ago, clockText } from '../format';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Widget } from '../finances/ui/Widget';
import type { TidyActions, TidyJob } from './types';
import { count, dayName, doneRows, last, lib, size, whereDone, worrying } from './words';
import { Go, LibIcon, OnHost } from './shared';
import { Fold, FoldGroup, FoldRow } from './Fold';
import { ours } from './todos';
import { gamesBack, gamesNow } from './gamesFiling';

/** The libraries with genres, and what each counts: songs, films, shows, books. */
const GENRED = ['music', 'movies', 'tv', 'books'] as const;
/** How a library's genres are counted: behind ⓘ beside Count genres, not a sentence on the card (CLAUDE.md, Say little). */
export const genreAsk: Record<string, string> = {
  music: "Reads every song's tags into your 14 genres. Changes nothing.",
  movies: 'From Jellyfin, or the .nfo files beside the films. Changes nothing.',
  tv: "From Jellyfin, or each show's .nfo. Changes nothing.",
  books: "Each book's first tag in Calibre. Only reads Calibre's database.",
};

/** What each library's genre chart reads: its last genre count. */
export function genresOf(d: library.TidyUp): Record<string, { total: number; genres: [string, number][]; source: string }> {
  const out: Record<string, { total: number; genres: [string, number][]; source: string }> = {};
  for (const k of GENRED) {
    const r = last(lib(d, k), 'genre-counts')?.result;
    const g = Object.entries((r?.genres || {}) as Record<string, number>).sort((a, b) => b[1] - a[1]);
    if (g.length) out[k] = { total: g.reduce((t, [, v]) => t + v, 0), genres: g, source: String(r?.source || '') };
  }
  return out;
}

/** How fast Tdarr shrinks (TIDY_TDARR_PACE): gentle, one video at a time, or fast, two; Library sets Tdarr's nodes to it. */
export const PACES: [string, string][] = [['gentle', 'Gentle'], ['fast', 'Fast']];

/** What was done lately, newest first; Undo where an undo exists (the music swap, the books' apply, the audiobooks' match). */
export function DoneWidget({ d, job, act, kind, span = 'all', only, boxed, max }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; kind?: string; span?: 1 | 'all';
  /** Overview's two cards: undo, every run that can still be put back (each its own Undo); rest, everything else (the
   * download apps' lines among them), the last six. */
  only?: 'undo' | 'rest';
  /** A box of rows, as Settings has (Library's front page and Music), not a card; nothing when there's nothing. */
  boxed?: boolean;
  /** At most this many rows (Music's page: three, above its albums). */
  max?: number }) {
  const music = lib(d, 'music'), books = lib(d, 'books');
  // Each line by what it was (its action); a line kept before lines said so, by its words.
  const was = (kind: string, action: string, words: string) => d.activity.map((a) => a.kind === kind && (a.action ? a.action === action : a.text.startsWith(words))).lastIndexOf(true);
  const swapIdx = was('music', 'finalize', 'Cleaned library swapped in');
  const applyIdx = was('books', 'apply', 'Books tidied');
  const matchIdx = was('audiobooks', 'match', 'Audiobooks matched');
  const comicsIdx = was('comics', 'file', 'Comics filed');
  const gamesIdx = was('games', 'file', 'Games filed');
  const undo = (i: number) => {
    if (i === swapIdx && (music.stage === 'swapped' || music.stage === 'verified')) {
      return () => act.ask({ title: 'Put the old library back?', action: 'Put it back', lead: 'Navidrome is paused while the folders swap back, exactly as they were.', go: () => act.run('music', 'undo', [], true) });
    }
    // Anything else that put things in the Trash: put them back.
    if (d.activity[i].undo) {
      const run = d.activity[i].undo!;
      return () => act.ask({ title: 'Put it all back?', action: 'Put it back', lead: `What this put in ${d.trash} goes back where it was. Anything since moved, replaced, or emptied from ${d.trash} stays as it is.`, go: () => act.run('trash', 'restore', [run], true) });
    }
    // The newest match, until it's undone: Undo puts those books back.
    const ab = lib(d, 'audiobooks'), abUndo = last(ab, 'undo');
    if (i === matchIdx && (!abUndo || Date.parse(abUndo.at) < Date.parse(d.activity[i].at))) {
      return () => act.ask({ title: 'Undo the last match?', action: 'Undo', lead: 'Puts back the titles, authors, narrators, series, and covers it changed.', go: () => act.run('audiobooks', 'undo', [], true) });
    }
    // The comics filed, until an Undo: every one filed so far goes back.
    if (i === comicsIdx && lib(d, 'comics')?.stage === 'filed') {
      return () => act.ask({ title: 'Put the comics back?', action: 'Put them back', lead: `Every comic filed goes back where it was, and the copies go to ${d.trash}. The apps that read your comics are paused meanwhile.`, go: () => act.run('comics', 'undo', ['--apply'], true) });
    }
    // The last games filed, until they're put back (the engine keeps each filing's own list).
    if (i === gamesIdx && gamesNow(d)?.can_undo) return () => act.ask(gamesBack(act));
    const ap = last(books, 'apply'), un = last(books, 'undo');
    if (i === applyIdx && ap?.ok && (!un || un.at < ap.at)) {
      return () => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) });
    }
    return null;
  };
  // Every Undo is the host's (rule 6): on the mirror and the web page, Only on the Mac in its place.
  const onHost = remote();
  const all = d.activity.map((a, i) => ({ a, i })).filter(({ a }) => !kind || ours(kind, a.kind)).reverse();
  const picked = only === 'undo' ? all.filter(({ i }) => undo(i)) : only === 'rest' ? all.filter(({ i }) => !undo(i)) : all;
  const items = only === 'undo' ? picked : picked.slice(0, 6);
  const mark = (a: media.Activity) => <LibIcon kind={a.kind === 'inbox' || a.kind === 'scrubber' || a.kind === 'downloads' ? 'inbox' : a.kind} />;
  if (boxed) {
    if (!items.length) return null;
    // Folded to one line, as Needs you, Today and To do are (the owner: nothing that just hangs around).
    if (only === 'undo') return (
      // What, where and when, each with its one Undo.
      <Fold id="tidyUndo" kind="tidydone tidyundo" head="Undo" sub={count(items.length, 'thing')}>
        {items.map(({ a, i }) => <FoldRow key={i} lead={mark(a)} name={a.text} sub={[whereDone(a.kind), a.sub].filter(Boolean).join(' · ')}
          end={<><span class="muted tidywhen">{dayName(a.at)}, {clockText(new Date(a.at))}</span>{onHost ? <OnHost /> : <Go label="Undo" job={job} onClick={undo(i)!} />}</>} />)}
      </Fold>
    );
    // By day, each thing once: the same one again that day is counted on its line. A line with an Undo of its own stays its own.
    const rows = [...doneRows(picked.filter(({ i }) => !undo(i))), ...picked.filter(({ i }) => undo(i)).map(({ a, i }) => ({ a, i, times: 1, subs: a.sub ? [a.sub] : [], freed: a.freed || 0 }))]
      .sort((x, y) => y.i - x.i).slice(0, max || 6);
    let day = '';
    return (
      <Fold id="tidyDone" kind="tidydone" head="Recently done" sub={items[0].a.text} peek>
        {rows.flatMap(({ a, i, times, subs, freed }) => {
          const u = onHost ? null : undo(i), name = dayName(a.at), said = times > 1 ? `${times} times` : a.sub;
          const row = <FoldRow key={i} lead={mark(a)} name={a.text} sub={said ? <span class={worrying(a.text) ? 'warn' : undefined} title={times > 1 ? subs.join('\n') || undefined : undefined}>{said}</span> : undefined}
            end={<>{!!freed && <><span class="fx-amount fx-in tidygain">{size(freed)}</span><span class="tidyfreed"> freed</span></>}<span class="muted tidywhen">{clockText(new Date(a.at))}</span>{u && <Go label="Undo" job={job} onClick={u} />}</>} />;
          if (name === day) return [row];
          day = name;
          return [<FoldGroup key={name} name={name} />, row];
        })}
      </Fold>
    );
  }
  if (only === 'undo') return (
    <Widget title="Undo" span={span} kind="fx-renewing tidydone tidyundo" actions={items.length ? <span class="muted">{items.length}</span> : undefined}>
      {items.length ? (
        <Rows kind="fx-rows tidydone">
          {items.map(({ a, i }) => <Row key={i} lead={<LibIcon kind={a.kind === 'inbox' || a.kind === 'scrubber' || a.kind === 'downloads' ? 'inbox' : a.kind} />} title={a.text} sub={ago(a.at)}
            end={onHost ? <OnHost /> : <Go label="Undo" job={job} onClick={undo(i)!} />} />)}
        </Rows>
      ) : <Empty>Nothing to undo.</Empty>}
    </Widget>
  );
  return (
    <Widget title="Recently done" span={span} kind="fx-renewing tidydone">
      {items.length ? (
        <Rows kind="fx-rows tidydone">
          {items.map(({ a, i }) => {
            const u = onHost ? null : undo(i);
            return <Row key={i} lead={<LibIcon kind={a.kind === 'inbox' || a.kind === 'scrubber' || a.kind === 'downloads' ? 'inbox' : a.kind} />} title={a.text} sub={a.sub} subTone={worrying(a.text) ? 'warn' : undefined}
              end={<>{!!a.freed && <><span class="fx-amount fx-in tidygain">{size(a.freed)}</span><span class="tidyfreed"> freed</span></>}<span class="muted tidywhen">{ago(a.at)}</span>{u && <Go label="Undo" job={job} onClick={u} />}</>} />;
          })}
        </Rows>
      ) : <Empty>Nothing yet.</Empty>}
    </Widget>
  );
}
