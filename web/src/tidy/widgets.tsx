// The cards a library's numbers fill: podcasts, genres, the drive, shrinking, space, and what was done.
import { useState } from 'preact/hooks';
import { remote } from '../core';
import { ago } from '../format';
import { Empty } from '../parts/Empty';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Widget } from '../finances/ui/Widget';
import { Stat } from '../finances/ui/Amount';
import { Legend, SplitBar, type Hue } from '../finances/ui/Legend';
import { Donut } from '../finances/ui/charts';
import type { TidyActions, TidyJob } from './types';
import { about, count, languages, last, lib, n, names, size, tdarrAway, things, worrying } from './words';
import { Go, LibIcon, looks, OnHost } from './shared';
import { Fold, FoldRow } from './Fold';
import { ours } from './todos';

/** Audiobookshelf's podcasts, as Library's last look (every half hour) left them: a few words while all keep up, and
 * each that can't, with why (CLAUDE.md, Say little: the warning where the thing is shown). None before the first look,
 * or with no podcasts. */
export function PodcastsWidget({ d }: { d: library.TidyUp }) {
  const p = d.podcasts;
  if (!p) return null;
  const r = p.result || {};
  const many = n(r.podcasts);
  if (p.ok && !many) return null;
  const behind = ((r.behind || []) as { title: string; why: string }[]);
  const how = 'Every half hour Library asks Audiobookshelf for any new episode it missed, and turns auto-download back on where a failing feed turned it off.';
  return (
    <Widget title="Podcasts" span="all" kind="fx-renewing tidypodcasts" actions={<span class="muted" title={`Looked ${ago(p.at)}`}>{many ? count(many, 'podcast') : ''}<Hover label="" cls="helptip tidyhint" lazy tip={how} /></span>}>
      {!p.ok ? <Rows kind="fx-rows"><Row lead={<LibIcon kind="podcasts" />} title="Audiobookshelf isn't answering" sub={`Looked ${ago(p.at)}`} subTone="warn" /></Rows>
        : behind.length ? (
          <Rows kind="fx-rows">
            {behind.map((b) => <Row key={b.title} lead={<LibIcon kind="podcasts" />} title={b.title} sub={b.why} subTone="warn" />)}
          </Rows>
        ) : <Empty>{many === 1 ? 'Keeping up' : 'All keeping up'}</Empty>}
    </Widget>
  );
}

/** The libraries with genres, and what each counts: songs, films, shows, books. */
const GENRED = ['music', 'movies', 'tv', 'books'] as const;
const genreUnit: Record<string, string> = { music: 'songs', movies: 'films', tv: 'shows', books: 'books' };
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

const hues: Hue[] = [7, 1, 8, 2, 3, 5, 6, 4];

/** One genre chart; a dropdown picks the library when more than one has genres. */
export function GenresWidget({ d, job, act, only, span = 1 }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; only?: string; span?: 1 | 'all' }) {
  const all = genresOf(d);
  const kinds = only ? [only] : GENRED.filter((k) => all[k]) as string[];
  const [picked, setPicked] = useState(kinds[0] || 'music');
  const k = kinds.includes(picked) ? picked : kinds[0] || 'music';
  const g = all[k];
  const top = g ? g.genres.slice(0, 6) : [];
  const rest = g ? g.genres.slice(6).reduce((t, [, v]) => t + v, 0) : 0;
  const slices = [...top.map(([label, value], i) => ({ label, value, color: hues[i] })), ...(rest ? [{ label: `${g!.genres.length - 6} more`, value: rest, color: 'muted' as Hue }] : [])];
  // Whose genres: Finances' switch, as its cards pick what they show (L4); at most four libraries (GENRED).
  const picker = kinds.length > 1 && (
    <Segmented label="Genres of" value={k} pick={setPicked} options={kinds.map((x) => [x, names[x]])} />
  );
  if (!g) {
    // None counted yet: on Overview, music's (or the first library there's to count); on a tab, its own.
    const ask = only || GENRED.find((x) => lib(d, x)?.found);
    if (!ask || !genreAsk[ask] || !lib(d, ask)?.found) return null;
    // Counted, and nothing had a genre: what was counted and why, not the first ask again.
    const tried = last(lib(d, ask), 'genre-counts')?.result;
    const none = tried && n(tried.items) > 0 ? `Counted ${count(n(tried.items), genreUnit[ask].replace(/s$/, ''), genreUnit[ask])}: none has a genre yet.${tried.why ? ' ' + String(tried.why).charAt(0).toUpperCase() + String(tried.why).slice(1) + '.' : ''}` : '';
    return (
      <Widget title="Genres" span={span} kind="fx-spend tidygenres">
        <Empty>{none || <>Not counted yet<Hover label="" cls="helptip tidyhint" lazy tip={genreAsk[ask]} /></>}</Empty>
        <div class="actions">
          {none && /API key isn't set/.test(String(tried.why)) && <button class="small primary" onClick={() => act.settings(['JELLYFIN_API_KEY'])}>Add Jellyfin’s API key</button>}
          <Go label={none ? 'Count again' : 'Count genres'} job={job} onClick={() => act.run(ask, 'genre-counts')} />
        </div>
      </Widget>
    );
  }
  return (
    <Widget title="Genres" span={span} kind="fx-spend tidygenres" actions={picker || undefined}>
      <Stat value={<span class="fx-amount">{g.total.toLocaleString()}<small> {genreUnit[k]}</small></span>} caption={k === 'music' ? 'In your 14 genres' : 'By genre'} />
      <div class="fx-donutrow">
        <Donut slices={slices} label={`${names[k]} by genre`} center={<><strong>{g.total.toLocaleString()}</strong>{genreUnit[k]}</>} />
        <Legend items={slices.map((s) => ({ label: s.label, color: s.color, value: `${Math.round((s.value / g.total) * 100)}%` }))} />
      </div>
    </Widget>
  );
}

/** The media drive: how much each library takes, and what is free. */
export function DriveWidget({ d }: { d: library.TidyUp }) {
  const dr = d.drive;
  if (!dr) return null;
  const parts = d.libraries.filter((l) => l.size).map((l) => ({ label: names[l.kind], value: l.size || 0, color: looks[l.kind].hue }));
  const measuring = d.libraries.some((l) => l.found && !l.size);
  const slices = [...parts, { label: 'Free', value: dr.free, color: 'track' as Hue }];
  return (
    <Widget title={dr.name ? `On the ${dr.name} drive` : 'On this machine'} kind="fx-flow tidydrive">
      <Stat value={<span class="fx-amount">{size(dr.free)}<small> free</small></span>} caption={`Of ${size(dr.total)}${d.freed ? ' · ' + size(d.freed) + ' won back so far' : ''}`} />
      <div class="fx-donutrow">
        <Donut slices={slices} size={124} label="The drive" center={<><strong>{dr.total ? Math.round((dr.free / dr.total) * 100) : 0}%</strong>free</>} />
        <Legend items={slices.map((p) => ({ label: p.label, color: p.color, value: size(p.value) }))} />
      </div>
      {measuring && <p class="fx-sub">Measuring the rest: it takes a few minutes on a big drive.</p>}
    </Widget>
  );
}

/** How fast Tdarr shrinks (TIDY_TDARR_PACE): gentle, one video at a time, or fast, two; Library sets Tdarr's nodes to it. */
export const PACES: [string, string][] = [['gentle', 'Gentle'], ['fast', 'Fast']];

/** A film or TV library's videos with Tdarr: how
 * many are left, the one it is on and how far, and roughly when all are done, as Collect last read Tdarr's workers. The
 * pace behind the estimate is on hover. */
export function ShrinkWidget({ l, job, act, pace }: { l: library.TidyLibrary; job: TidyJob | null; act: TidyActions; pace?: string }) {
  const c = l.counts || {}, sh = l.shrinking;
  const left = sh ? sh.left : n(c.queued) + n(l.waiting);
  if (!left) return null;
  const away = tdarrAway(l), now = Date.now() / 1000;
  const caption = away ? <span class="warn" title="It's paused on battery until this computer is plugged in, or stopped: start it from Home">Tdarr isn't answering</span>
    : sh?.doneAt ? <span title={sh.each ? `About ${about(sh.each).replace(/^about /, '')} each` : undefined}>All done in {about(sh.doneAt - now)}</span> : undefined;
  return (
    <Widget title="Shrinking" span="all" kind="fx-renewing tidyshrink" actions={<>
      <span class="tidypace" title="Gentle: one at a time. Fast: two at a time, with more memory and heat.">
        <Segmented label="How fast Tdarr shrinks" value={pace === 'gentle' ? 'gentle' : 'fast'} pick={act.pace} options={PACES} />
      </span>
      <Go label="Apply smaller files" job={job} title="Puts the smaller ones Tdarr has finished in place now" onClick={() => act.run(l.kind, 'collect')} />
    </>}>
      <Stat value={<span class="fx-amount">{left.toLocaleString()}<small> left</small></span>} caption={caption} />
      {!away && !!sh?.on.length && (
        <Rows kind="fx-rows tidyon">
          {sh.on.map((v) => <Row key={v.name} lead={<LibIcon kind={l.kind} />} title={v.name}
            sub={`${v.percent}%${v.doneAt ? ` · ${about(v.doneAt - now).replace(/^about /, '')} left` : ''}`} />)}
        </Rows>
      )}
    </Widget>
  );
}

/** A film or TV library: what is lean, what could shrink, and what Tdarr has now. */
export function SpaceWidget({ l, d }: { l: library.TidyLibrary; d: library.TidyUp }) {
  const c = l.counts || {};
  const parts = [{ label: 'Lean', value: n(c.lean), color: 'in' as Hue }, { label: 'Could shrink', value: n(c.bloated), color: 'out' as Hue }, { label: 'With Tdarr', value: n(c.queued) + n(l.waiting), color: 'save' as Hue }];
  const total = parts.reduce((t, p) => t + p.value, 0);
  return (
    <Widget title="Space" kind="fx-flow tidyspace">
      <Stat value={<span class="fx-amount">{l.size ? size(l.size) : total ? things(l.kind, total) : '—'}</span>} caption={l.size && total ? things(l.kind, total) : l.freed ? size(l.freed) + ' won back' : 'Measured after a scan'} />
      {total > 0 && <><SplitBar parts={parts} label={names[l.kind]} /><Legend items={parts.map((p) => ({ label: p.label, color: p.color, value: p.value.toLocaleString() }))} /></>}
      {!!l.freed && total > 0 && <p class="fx-sub">{size(l.freed)} won back so far</p>}
      {!!d.tdarr?.[l.kind] && <p class="fx-sub">Tdarr: {(d.settings.TIDY_VIDEO_CODEC || 'hevc').toUpperCase()}, {languages(d.settings.TIDY_KEEP_LANGUAGES || 'eng')} only</p>}
    </Widget>
  );
}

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
    const ap = last(books, 'apply'), un = last(books, 'undo');
    if (i === applyIdx && ap?.ok && (!un || un.at < ap.at)) {
      return () => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) });
    }
    return null;
  };
  // Every Undo is the host's (rule 6): on the mirror and the web page, Only on the Mac in its place.
  const onHost = remote();
  const all = d.activity.map((a, i) => ({ a, i })).filter(({ a }) => !kind || ours(kind, a.kind)).reverse();
  const items = only === 'undo' ? all.filter(({ i }) => undo(i)) : (only === 'rest' ? all.filter(({ i }) => !undo(i)) : all).slice(0, 6);
  const mark = (a: media.Activity) => <LibIcon kind={a.kind === 'inbox' || a.kind === 'scrubber' || a.kind === 'downloads' ? 'inbox' : a.kind} />;
  if (boxed) {
    if (!items.length) return null;
    // Folded to one line, as Needs you, Today and To do are (the owner: nothing that just hangs around).
    const rows = items.slice(0, max || items.length).map(({ a, i }) => {
          const u = onHost ? null : undo(i);
          return <FoldRow key={i} lead={mark(a)} name={a.text} sub={a.sub ? <span class={worrying(a.text) ? 'warn' : undefined}>{a.sub}</span> : undefined}
            end={<>{!!a.freed && <><span class="fx-amount fx-in tidygain">{size(a.freed)}</span><span class="sr"> freed</span></>}<span class="muted tidywhen">{ago(a.at)}</span>{only === 'undo' && onHost ? <OnHost /> : u && <Go label="Undo" job={job} onClick={u} />}</>} />;
    });
    return only === 'undo' ? <Fold id="tidyUndo" kind="tidydone tidyundo" head="Undo" sub={count(items.length, 'thing')}>{rows}</Fold>
      : <Fold id="tidyDone" kind="tidydone" head="Recently done" sub={items[0].a.text}>{rows}</Fold>;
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
              end={<>{!!a.freed && <><span class="fx-amount fx-in tidygain">{size(a.freed)}</span><span class="sr"> freed</span></>}<span class="muted tidywhen">{ago(a.at)}</span>{u && <Go label="Undo" job={job} onClick={u} />}</>} />;
          })}
        </Rows>
      ) : <Empty>Nothing yet.</Empty>}
    </Widget>
  );
}
