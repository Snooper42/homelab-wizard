import { createContext, render, type ComponentChildren } from 'preact';
import { useContext, useEffect, useState } from 'preact/hooks';
import { errorText, osName, thisMachine } from '../core';
import { hostOnlyJob, hostOnlyWords, mirrored } from '../mirror';
import { ago, never, startedText } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Hover } from '../parts/Hover';
import { Row, Rows, type Tone } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Sheet } from '../parts/Sheet';
import { Widget } from '../finances/ui/Widget';
import { Stat } from '../finances/ui/Amount';
import { Legend, SplitBar, hue, type Hue } from '../finances/ui/Legend';
import { Donut } from '../finances/ui/charts';
import { causeOf, howFar, needsFirst, pausedLine, problems, stateOf, summary } from './jobWords';

export type TidyTab = 'overview' | 'music' | 'movies' | 'tv' | 'books' | 'audiobooks';

/** A running (or just finished) job, as its events said. */
export interface TidyJob {
  kind: string;
  action: string;
  /** What it was run with, for Try again. */
  args?: string[];
  yes?: boolean;
  title: string;
  started: number;
  /** The step at hand: "Build", 2 of 5. */
  step?: { n: number; total: number; text: string };
  /** The bar: done of total, and what it's on now. */
  progress?: { done: number; total: number; label: string; note?: string; eta?: number };
  /** The lines worth showing: done, notes, failures. */
  lines: { tone: Tone; text: string }[];
  log: string[];
  result?: Record<string, any>;
  /** Set once it ended: ok, or why not. */
  ended?: { ok: boolean; why?: string };
  /** Stop was pressed: it stops at its next safe point, which can take a while. */
  stopping?: boolean;
  /** It was Pause, not Stop: the card stays, with Resume. */
  pause?: boolean;
}

/** What a click asks for. */
export interface TidyActions {
  run: (kind: string, action: string, args?: string[], yes?: boolean) => void;
  /** Stops the job at its next safe point: pause keeps its card, with Resume. */
  stop: (pause?: boolean) => void;
  /** Choose files…: the system's picker, what it chose staged to organize. */
  choose?: () => void;
  /** Takes one staged file off (its ×). */
  unstage?: (id: string) => void;
  /** Organize N files: files the staged IDs into a library (inbox.py organize). */
  organize?: (kind: string, ids: string[]) => void;
  /** Stop on a job this window didn't start: asks the computer to stop that one (its process, and when it took the lock). */
  stopElsewhere: (lock: { pid: number; start: string }) => void;
  ask: (c: TidyConfirm) => void;
  /** Shows a folder or report in the file manager; none on the mirror (the host's own window). */
  reveal?: (path: string) => void;
  /** The text on the clipboard (Tidy up now's Technical log). */
  copy?: (text: string) => void;
  /** Settings; with keys, opened at those settings (Jellyfin's API key). */
  settings: (keys?: string[]) => void;
  review: () => void;
  cover: (id: number, which: 'current' | 'new') => Promise<string>;
  /** Fetches ffmpeg (the check's Install); after: the job to run again once it's in. */
  install: (after?: { kind: string; action: string }) => void;
  /** Keeps the folders Tidy Up watches and when it files what's in them (arrive, daily, manual). */
  inbox: (folders: string[], when: string) => void;
  /** Keeps how fast Tdarr shrinks films and episodes: gentle (one at a time) or fast (two). */
  pace: (pace: string) => void;
  /** The system's folder picker, for a folder to watch: '' when cancelled; none on the mirror. */
  pickFolder?: () => Promise<string>;
  /** Opens a page in the browser (Calibre's download). */
  open: (url: string) => void;
  /** Where should your libraries live?: opens it (Change where your libraries live…) or closes it. */
  places: (open: boolean) => void;
  /** This computer's disk and the drives plugged in, for the libraries. */
  drives: () => Promise<library.TidyDriveChoice[]>;
  /** Where each library would be, were the libraries at root. */
  place: (root: string) => Promise<library.TidyPlace>;
  /** Keeps where the libraries live, then recreates the apps that read them (homelab fix, which lists them and asks). */
  useMediaRoot: (root: string, name: string) => void;
  /** The system's folder picker, for Another folder…: '' when cancelled; none on the mirror. */
  pickMediaFolder?: () => Promise<string>;
  /** Name these songs' Look it up: the albums MusicBrainz has by that name (and artist, if typed). */
  albums: (artist: string, album: string) => Promise<media.Album[]>;
  /** It's a film…'s and It's an episode…'s Look it up: what Radarr, Sonarr, or Jellyfin find for a typed name. */
  titles: (kind: 'movie' | 'show', name: string) => Promise<media.Title[]>;
}

/** A question before a step that changes something. */
export interface TidyConfirm {
  title: string;
  lead: string;
  steps?: string[];
  keep?: string[];
  action: string;
  /** Asks for a second click, for what can't be undone from here. */
  twice?: boolean;
  /** What the person types first (Needs a look's "Which film is it?"): the button waits for the ones not optional. */
  fields?: TidyField[];
  /** Looks what's typed up (Name these songs: the albums by that name), for the person to pick one; the button waits
   * for a pick, and go gets its id as picked. */
  find?: TidyFind;
  go: (typed: Record<string, string>) => void;
}

/** A question's Look it up: what it's called, what it finds, and what it says when it finds nothing. */
export interface TidyFind {
  label: string;
  /** What the list is, for VoiceOver ("Albums found"). */
  what: string;
  run: (typed: Record<string, string>) => Promise<TidyChoice[]>;
  none: string;
  /** The box it looks up (a film's name): Look it up waits for that one alone, and only typing there asks to look again. */
  needs?: string;
  /** A pick helps but isn't needed: the main button goes with what's typed (a film's name and year) when none is picked. */
  optional?: boolean;
}

/** One thing a Look it up found. */
export interface TidyChoice {
  id: string;
  title: string;
  sub?: string;
}

/** One box in a question's sheet. */
export interface TidyField {
  key: string;
  label: string;
  /** A number (a year, a season): the box takes digits only. */
  number?: boolean;
  optional?: boolean;
}

const names: Record<string, string> = { music: 'Music', books: 'Books', movies: 'Movies', tv: 'TV', audiobooks: 'Audiobooks', inbox: 'Downloads', scrubber: 'Leftovers', tdarr: 'Tdarr', arr: 'Downloads' };
/** What each job is called while it runs: "Scanning your films". */
const titles: Record<string, string> = {
  'music scan': 'Scanning your music', 'music run': 'Tidying your music', 'music finalize': 'Swapping in your cleaned library',
  'music verify': 'Checking nothing went missing', 'music free-space': 'Freeing the space', 'music undo': 'Putting the old library back',
  'music navidrome-cleanup': 'Tidying Navidrome', 'music playlists': 'Making playlists', 'music lyrics': 'Adding lyrics',
  'music genres': 'Checking genres', 'music genre-counts': 'Counting your genres', 'movies genre-counts': "Counting your films' genres", 'tv genre-counts': "Counting your shows' genres", 'books genre-counts': "Counting your books' genres", 'books review': 'Reviewing your books', 'books apply': 'Tidying your books', 'books undo': 'Undoing the last apply', 'books build': 'Making your Calibre library', 'inbox undo': 'Putting it back', 'inbox name': 'Filing it as you named it', 'inbox leave': 'Leaving it be',
  'movies scan': 'Scanning your films', 'movies run': 'Handing films to Tdarr', 'movies collect': "Collecting Tdarr's work",
  'tv scan': 'Scanning your TV', 'movies dedupe': 'Removing the extra copies', 'trash restore': 'Putting it back', 'movies posters': 'Asking Jellyfin for posters', 'tv posters': 'Asking Jellyfin for posters', 'tv dedupe': 'Removing the extra copies', 'tv run': 'Handing episodes to Tdarr', 'tv collect': "Collecting Tdarr's work",
  'audiobooks scan': 'Scanning your audiobooks', 'audiobooks run': 'Merging your audiobooks', 'podcasts tend': 'Catching up the podcasts', 'podcasts status': 'Looking at the podcasts',
  'inbox scan': 'Checking Downloads', 'scrubber scan': 'Sweeping up leftovers', 'music delete-backup': 'Removing the old backup', 'install ffmpeg': 'Getting ffmpeg', 'tdarr setup': 'Setting up Tdarr', 'arr apply': 'Handing the downloads over',
};
/** A job's name in words, never its command ("free-space"): for its panel, the lock's card, and one that stopped part-way. */
export function jobTitle(kind: string, action: string, args: string[] = []): string {
  if (kind === 'music' && action === 'lyrics' && args.includes('--tidy')) return 'Tidying lyrics';
  return titles[`${kind} ${action}`] || `${names[kind] || kind}: ${action.replace(/-/g, ' ')}`;
}
/** A size as the engines write it (internal/media's Bytes, video_engine's human): 1000 to a KB, as the Finder and
 * Explorer count a drive, so the screen's "412 GB won back" and Recently done's "412 GB freed" are one figure. */
export function size(v: number): string {
  if (!v) return '—';
  let f = v, i = 0;
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
  while (f >= 1000 && i < units.length - 1) { f /= 1000; i++; }
  if (i === 0) return `${Math.trunc(f)} bytes`;
  if (f >= 100) return `${Math.round(f)} ${units[i]}`;
  const tenths = Math.round(f * 10);
  return `${tenths % 10 ? (tenths / 10).toFixed(1) : tenths / 10} ${units[i]}`;
}
const n = (v: unknown) => (typeof v === 'number' ? v : Number(v) || 0);
const count = (v: number, one: string, many = one + 's') => `${v.toLocaleString()} ${v === 1 ? one : many}`;
const lib = (d: library.TidyUp, kind: string) => d.libraries.find((l) => l.kind === kind)!;
const last = (l: library.TidyLibrary, action: string) => l.last?.[action];
const busy = (job: TidyJob | null) => !!job && !job.ended;
/** The books' last review was applied (and not undone since): its list is what was changed, not what could be. */
function reviewApplied(l: library.TidyLibrary) {
  const rv = last(l, 'review'), ap = last(l, 'apply'), un = last(l, 'undo');
  return !!(rv && ap?.ok && ap.at > rv.at && (!un || un.at < ap.at));
}

// The languages kept, by name: "eng" reads as English, "eng,jpn" as English and Japanese.
const languageNames: Record<string, string> = { eng: 'English', en: 'English', spa: 'Spanish', es: 'Spanish', fra: 'French', fre: 'French', fr: 'French', deu: 'German', ger: 'German', de: 'German', ita: 'Italian', it: 'Italian', por: 'Portuguese', pt: 'Portuguese', nld: 'Dutch', dut: 'Dutch', nl: 'Dutch', swe: 'Swedish', sv: 'Swedish', nor: 'Norwegian', dan: 'Danish', fin: 'Finnish', pol: 'Polish', rus: 'Russian', ukr: 'Ukrainian', jpn: 'Japanese', ja: 'Japanese', kor: 'Korean', ko: 'Korean', zho: 'Chinese', chi: 'Chinese', zh: 'Chinese', hin: 'Hindi', ara: 'Arabic', heb: 'Hebrew', tur: 'Turkish', gre: 'Greek', ell: 'Greek' };
export function languages(codes: string): string {
  const list = codes.split(/[,\s]+/).filter(Boolean).map((c) => languageNames[c.toLowerCase()] || c.toUpperCase());
  return list.length < 2 ? list.join('') : list.length === 2 ? list.join(' and ') : `${list.slice(0, -1).join(', ')}, and ${list.at(-1)}`;
}

/** Whether a line of activity is one to look at: something missing, stopped, or kept back ("Nothing went missing" is good news). */
export const worrying = (text: string) => !/\bnothing went missing\b/i.test(text) && /missing|stopped|kept/i.test(text);

/** A library's tab while its folder is not there (its drive unplugged): its jobs are off. */
const FolderGone = createContext(false);

/** Why a library's folder isn't there: its drive unplugged (the drive check is failing and the folder is on it), or the
 * folder itself gone from a drive that's plugged in (moved or renamed). Library said "its drive isn't plugged in" of
 * both, beside the drive's own card saying it was (Library audit L3). */
export function awayBecause(d: library.TidyUp, l: library.TidyLibrary): 'drive' | 'folder' {
  const drive = d.checks.find((c) => c.id === 'drive' && !c.ok);
  const root = (drive?.note?.replace(/ isn't there$/, '') || '').replace(/[\\/]$/, '');
  return root && (l.folder === root || l.folder.startsWith(root + '/') || l.folder.startsWith(root + '\\')) ? 'drive' : 'folder';
}

/** What a tab says while its library's folder is not there, above everything else. */
function Gone({ l, d, act }: { l: library.TidyLibrary; d: library.TidyUp; act: TidyActions }) {
  if (l.found) return null;
  // A few words and the folder; the why behind ⓘ (CLAUDE.md, Say little; Library audit L14).
  if (awayBecause(d, l) === 'drive') return <Card kind="notice" role="status"><strong>{names[l.kind]}: drive not plugged in<Hover label="" cls="helptip tidyhint" lazy tip="Nothing here runs until it's back." /></strong><span class="muted">{l.folder}</span></Card>;
  return (
    <Card kind="notice" role="status"><strong>{names[l.kind]}: folder not found<Hover label="" cls="helptip tidyhint" lazy tip="Its drive is plugged in: moved or renamed? Nothing here runs until it's found." /></strong>
      <span class="muted">{l.folder}</span>
      <span><button type="button" class="btn small" onClick={() => act.places(true)}>Choose another…</button></span>
    </Card>
  );
}

/** Tidy up now, as one line (the owner, Nov 29: the log box took over every tab). While it runs: what it checks, how
 * far, and Stop. When done: a dot (green all filed, amber something waits, red it failed), what it did, Review N
 * waiting, Show details for each download's fate, and the raw log behind Technical log. */
export function InboxBar({ job, stop, done, review, copy }: { job: TidyJob; stop: () => void; done: () => void; review: () => void; copy?: (text: string) => void }) {
  const [open, setOpen] = useState(false);
  const r = job.result || {};
  const filed = Object.entries((r.filed || {}) as Record<string, string[]>).flatMap(([kind, paths]) => (paths || []).map((path) => ({ kind, path })));
  const waiting = ((r.waiting || []) as { path: string; why?: string }[]);
  const failed = ((r.failed || []) as string[]);
  const name = (path: string) => path.split(/[\\/]/).pop() || path;
  const p = job.progress;
  if (!job.ended) {
    return (
      <Card kind="tidyjob tidybar running" id="tidyJob">
        <p class="sr" role="status">{job.stopping ? `${job.title}: stopping` : `${job.title}: started`}</p>
        <span class="tidybarline"><span class="spinner" aria-hidden="true" /><strong>{job.stopping ? 'Stopping…' : `${job.title}…`}</strong>
          {p?.total ? <span class="muted">{p.done} of {p.total}</span> : job.lines.length ? <span class="muted">{count(job.lines.length, 'step')}</span> : null}
          {p?.note && <span class="muted tidybarnow">{p.note}</span>}
          {job.stopping ? <button class="small" disabled>Stopping…</button> : <button class="small" onClick={stop} title="It stops at a safe point; run it again to carry on where it left off">Stop</button>}
        </span>
      </Card>
    );
  }
  const tone = !job.ended.ok || failed.length ? 'bad' : waiting.length ? 'warn' : 'ok';
  const said = job.ended.ok ? `${count(filed.length, 'download')} filed${waiting.length ? `, ${waiting.length} waiting` : ''}` : (job.ended.why || "didn't finish");
  return (
    <Card kind={'tidyjob tidybar ' + tone} id="tidyJob">
      <p class="sr" role="status">{`${job.title}: ${said}`}</p>
      <span class="tidybarline"><span class={'dot ' + tone} aria-hidden="true" /><strong>Checked Downloads</strong><span class="muted">{said}</span>
        {waiting.length > 0 && <button type="button" class="linkbtn" onClick={review}>Review {waiting.length} waiting</button>}
        <button type="button" class="linkbtn tidybartoggle" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Hide details' : 'Show details'}</button>
        <button type="button" class="tidybarclose" aria-label="Close" title="Close" onClick={done}>×</button>
      </span>
      {open && <div class="tidybardetails">
        {filed.length + waiting.length + failed.length ? (
          <Rows kind="tidylines">
            {filed.map((f) => <Row key={'f' + f.path} dot="ok" title={name(f.path)} sub={`Filed in ${names[f.kind as TidyTab] || f.kind}`} />)}
            {waiting.map((w) => <Row key={'w' + w.path} dot="warn" title={name(w.path)} sub={waitWords(w.why)} />)}
            {failed.map((f) => <Row key={'x' + f} dot="bad" title={name(f)} sub="Couldn't be filed: Needs a look says why" />)}
          </Rows>
        ) : <Empty>Nothing new in Downloads.</Empty>}
        <details class="jobdetails"><summary>Technical log</summary>
          {copy && <button class="small" onClick={() => copy(job.log.join('\n'))}>Copy log</button>}
          <pre role="log">{job.log.join('\n')}</pre>
        </details>
      </div>}
    </Card>
  );
}

/** The sweep's reason for waiting, in the household's words. */
function waitWords(why?: string): string {
  if (!why) return 'Waiting';
  if (/^waiting \(/.test(why)) return 'Just arrived: filed once it has stopped changing for a few minutes';
  if (why === 'still downloading') return 'Still downloading';
  return why.charAt(0).toUpperCase() + why.slice(1);
}

/** A job this window didn't start holds the lock (the agent's Collect, a terminal's run): what it is, for the buttons' hover. */
const Elsewhere = createContext('');

/** A button that runs a job; every one waits while a job runs, this window's or another's. */
/** Something else is the page's one main button (Organize N files): every Go steps back to a secondary one. */
const Demoted = createContext(false);

/** On the mirror, in place of what only someone at the host does: Only on the Mac. */
const OnHost = ({ what }: { what?: string }) => <span class="muted hostonly">{what ? `${what} · ${hostOnlyWords}` : hostOnlyWords}</span>;

function Go({ label, primary: asked, job, title, onClick }: { label: string; primary?: boolean; job: TidyJob | null; title?: string; onClick: () => void }) {
  const gone = useContext(FolderGone), other = useContext(Elsewhere), primary = asked && !useContext(Demoted);
  const why = gone ? "Its folder isn't there: plug in its drive" : other ? `Waits for ${other.charAt(0).toLowerCase() + other.slice(1)} to finish` : busy(job) ? 'Waits for the job above to finish' : title;
  return <button class={primary ? 'primary small' : 'small'} disabled={busy(job) || gone || !!other} title={why} onClick={onClick}>{label}</button>;
}

/** The job at hand: its step, its bar, what it's on, its notes, and its log. */
/** What a line's dot says, for VoiceOver (the dot alone is a colour). */
const toneWords: Record<string, string> = { ok: 'Done', warn: 'To look at', bad: 'Failed' };

/** A job's bar: done of total, and about how long is left. */
function Bar({ title, p, idle }: { title: string; p?: TidyJob['progress']; idle: string }) {
  const pct = p && p.total ? Math.min(100, Math.round((p.done / p.total) * 100)) : undefined;
  const left = p?.eta ? (p.eta > 3600 ? `~${Math.floor(p.eta / 3600)}h ${Math.round((p.eta % 3600) / 60)}m left` : `~${Math.max(1, Math.round(p.eta / 60))}m left`) : '';
  return (
    <div class="progress">
      <div class="track" role="progressbar" aria-label={title} aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}><span class="fill" style={{ width: `${pct ?? 0}%` }} /></div>
      <p class="step">{p ? `${p.label} ${p.done.toLocaleString()} of ${p.total.toLocaleString()}${pct !== undefined ? ` · ${pct}%` : ''}${left ? ' · ' + left : ''}` : idle}</p>
    </div>
  );
}

/** The job card, in its four states (the owner, Nov 29). Running: one row (what, how far, Stop), the bar, and the file
 * in hand. Done: a headline of what changed, its figures as chips, and a panel only for a real problem, with the
 * button it asks for. Didn't finish: the cause, once. Stopped: a calm pause, with Resume. The raw output stays in the
 * technical log, closed on each new run. */
export function JobPanel({ job, stop, done, fix, again, settings, copy: copyText }: { job: TidyJob; stop: (pause?: boolean) => void; done: () => void; fix?: { label: string; run: () => void }; again?: () => void; settings?: (keys?: string[]) => void; copy?: (text: string) => void }) {
  const st = stateOf(job);
  // Files waiting to be organized: Organize N files is the page's one main button, so Resume steps back.
  const demoted = useContext(Demoted);
  const [log, setLog] = useState(false);
  // A new run starts with its log closed, whatever the last one was left at.
  useEffect(() => setLog(false), [job.started]);
  const p = job.progress;
  const cause = st === 'failed' ? causeOf(job) : '';
  // A step it needs first isn't a failure: said calmly, with nothing to try again.
  const calm = !!cause && needsFirst(cause);
  const sum = st === 'done' ? summary(job) : null;
  const trouble = st === 'done' || st === 'failed' ? problems(job) : [];
  const close = <button type="button" class="iconbtn jobclose" aria-label="Close" title="Close" onClick={done}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg></button>;
  const icon = (k: 'ok' | 'bad' | 'pause') => <span class={'jobicon ' + k} aria-hidden="true"><svg viewBox="0 0 24 24"><path d={k === 'ok' ? 'M20 6 9 17l-5-5' : k === 'bad' ? 'M12 8v5M12 16.5v.5' : 'M9 6v12M15 6v12'} /></svg></span>;
  const said = st === 'done' ? sum!.headline : st === 'failed' ? `${job.title}: ${calm ? 'nothing to compare with yet' : "didn't finish"}` : st === 'paused' ? pausedLine(job) : st === 'stopping' ? `${job.title}: stopping` : `${job.title}${p ? ': ' + howFar(p) : ''}`;
  return (
    <Card kind={'tidyjob jobcard ' + st + (calm ? ' calm' : '')} id="tidyJob">
      <p class="sr" role="status">{said}</p>
      <div class="jobtop">
        {st === 'done' ? <>{icon('ok')}<h2 class="jobhead">{sum!.headline}</h2></>
          : st === 'failed' ? (calm ? <>{icon('pause')}<h2 class="jobhead">{job.title}: nothing to compare with yet</h2></> : <>{icon('bad')}<h2 class="jobhead">{job.title}: didn't finish</h2></>)
          : st === 'paused' ? <>{icon('pause')}<h2 class="jobhead">{pausedLine(job)}</h2></>
          : <><h2 class="jobhead">{st === 'stopping' ? `${job.title}: stopping` : job.title}</h2>{p && <span class="jobfar">{howFar(p)}</span>}</>}
        <span class="jobacts">
          {st === 'running' && <>
            <button type="button" class="small" onClick={() => stop(true)} title="It stops at a safe point and waits here, ready to resume">Pause</button>
            <button type="button" class="small" onClick={() => stop(false)} title="It stops at a safe point, and picks up from there next time">Stop</button></>}
          {st === 'stopping' && <button type="button" class="small" disabled title="It stops at its next safe point, so nothing is left half done">Stopping…</button>}
          {st === 'paused' && again && <button type="button" class={'small' + (demoted ? '' : ' primary')} onClick={again}>Resume</button>}
          {st === 'failed' && !calm && again && !fix && <button type="button" class="small" onClick={again}>Try again</button>}
          {(st === 'done' || st === 'failed' || st === 'paused') && close}
        </span>
      </div>
      {(st === 'running' || st === 'stopping') && <>
        <div class="track jobtrack" role="progressbar" aria-label={job.title} aria-valuemin={0} aria-valuemax={100} aria-valuenow={p && p.total ? Math.floor((p.done / p.total) * 100) : undefined}>
          <span class="fill" style={{ width: `${p && p.total ? Math.min(100, (p.done / p.total) * 100) : 0}%` }} /></div>
        <p class="muted jobnow">{st === 'stopping' ? 'Stopping at the next safe point.' : [
          // A step only when there's more than one (never Step 1 of 1), the file in hand, and about how long is left.
          job.step && job.step.total > 1 ? `Step ${job.step.n} of ${job.step.total} · ${job.step.text}` : '',
          p?.note ? `Now: ${p.note}` : '',
          p?.eta ? (p.eta > 3600 ? `~${Math.floor(p.eta / 3600)}h ${Math.round((p.eta % 3600) / 60)}m left` : `~${Math.max(1, Math.round(p.eta / 60))}m left`) : '',
        ].filter(Boolean).join(' · ') || 'Starting…'}</p>
      </>}
      {st === 'failed' && <p class={'jobcause' + (calm ? ' muted' : '')}>{cause}{calm ? ' It checks the new library against the backup the swap makes, so it runs after Swap in and before the old library is freed.' : ''}</p>}
      {sum && sum.chips.length > 0 && <ul class="jobchips" aria-label="What it counted">{sum.chips.map((c) => <li key={c.words} title={c.title}><strong>{c.n.toLocaleString('en-US')}</strong> {c.words}</li>)}</ul>}
      {(trouble.length > 0 || (fix && st !== 'paused')) && <div class={'jobproblems ' + (trouble.some((t) => t.tone === 'bad') || st === 'failed' ? 'bad' : 'warn')}>
        {trouble.map((t) => (
          <p key={t.text}><span>{t.text}</span>
            {t.retry && again && <button type="button" class="small" onClick={again}>Retry {t.retry.toLocaleString('en-US')}</button>}
            {t.settings && settings && <button type="button" class="linkbtn" onClick={() => settings(t.settings!.keys)}>Open {t.settings.name} settings →</button>}</p>
        ))}
        {fix && st !== 'paused' && <p><span>Then it carries on by itself.</span><button type="button" class="small primary" onClick={fix.run}>{fix.label}</button></p>}
      </div>}
      <details class="jobdetails joblog" open={log} onToggle={(e) => setLog((e.currentTarget as HTMLDetailsElement).open)}>
        <summary>{log ? 'Hide technical log' : 'Show technical log'}</summary>
        {log && <>
          {copyText && <button type="button" class="linkbtn jobcopy" onClick={() => copyText(job.log.join('\n'))}>Copy log</button>}
          {!!job.lines.length && <Rows kind="tidylines">{job.lines.map((l, i) => <Row key={i} dot={l.tone} title={<>{toneWords[l.tone] && <span class="sr">{toneWords[l.tone]}: </span>}{l.text}</>} />)}</Rows>}
          <pre role="log">{job.log.join('\n')}</pre>
        </>}
      </details>
    </Card>
  );
}

/** A job this window didn't start (the agent's, a terminal's): what it is, since when, and where it has got to. */
function RunningCard({ lock, now, stop, stopping }: { lock: library.TidyUp['lock'] & {}; now?: library.TidyRunning['now']; stop?: () => void; stopping?: boolean }) {
  const title = jobTitle(lock.kind, lock.action, lock.flags || []);
  const p = now?.progress && now.progress.total ? { done: now.progress.done || 0, total: now.progress.total, label: now.progress.label || '', note: now.progress.note, eta: now.progress.eta } : undefined;
  return (
    <Card kind="tidyjob" id="tidyRunning">
      <p class="sr" role="status">{title}: {stopping ? 'stopping' : now?.step ? `step ${now.step.n} of ${now.step.total}, ${now.step.text}` : 'running'}</p>
      <CardHead title={stopping ? `${title}: stopping` : title}>
        {stopping ? <button class="small" disabled title="It stops at its next safe point, so nothing is left half done">Stopping…</button>
          : stop && <button class="small" onClick={stop} title="It stops at a safe point; run it again to carry on where it left off">Stop</button>}
      </CardHead>
      {now?.step && <p class="tidystep">Step {now.step.n} of {now.step.total} · {now.step.text}</p>}
      <Bar title={title} p={p} idle="Working…" />
      {stopping ? <p class="muted tidynow">Stopping at the next safe point.</p>
        : p?.note && <p class="muted tidynow">Now: {p.note}</p>}
      <p class="muted">Started {startedText(lock.start)}, outside this window, and carries on with it closed. The buttons below wait until it's done.</p>
    </Card>
  );
}

export function staleFlags(s: { kind: string; action: string; flags?: string[] | null }): string[] | undefined {
  if (s.flags) return s.flags;
  const what = `${s.kind} ${s.action}`;
  if (what === 'tdarr setup' || what === 'inbox scan') return ['--apply'];
  return what === 'music lyrics' ? undefined : [];
}

/** A job that stopped part-way, and how to carry it on: as it is (with its flags), after asking again, or from where its choices were made. */
export function carryOn(s: { kind: string; action: string; flags?: string[] | null }, d: library.TidyUp, act: TidyActions, pick: (t: TidyTab) => void): { label: string; run: () => void } | { say: string } {
  const flags = staleFlags(s);
  const title = jobTitle(s.kind, s.action, flags), what = `${s.kind} ${s.action}`;
  // A lock that can't say how its job ran: start it again from its page, as it was meant.
  if (!flags) return { say: 'Start Add lyrics or Tidy lyrics again from Music: it picks up where it left off.' };
  // Which books were left alone isn't kept with the job: Apply again from the review, where they're chosen.
  if (what === 'books apply') return { label: 'Open the review', run: () => pick('books') };
  // Which run to put back isn't kept either: its Undo is still in Recently done.
  if (what === 'trash restore') return { say: "Press Undo beside it in Recently done again: what's back stays back." };
  // A step that asks first asks again, then carries on with that OK.
  const asks: Record<string, string> = {
    'music finalize': 'Navidrome is paused again while the swap finishes.',
    'music undo': 'Navidrome is paused again while the old library goes back.',
    'music free-space': `What is left of the old library goes to ${d.trash}.`,
    'books undo': "Calibre-Web is paused again while Calibre's database is put back.",
    'movies dedupe': `The extra copies left go to ${d.trash}, each checked again first.`,
    'tv dedupe': `The extra copies left go to ${d.trash}, each checked again first.`,
  };
  if (asks[what]) {
    return { label: 'Carry on…', run: () => act.ask({ title: `Carry on: ${title.charAt(0).toLowerCase() + title.slice(1)}?`, action: 'Carry on', lead: `It stopped part-way. It picks up where it left off. ${asks[what]}`, go: () => act.run(s.kind, s.action, [], true) }) };
  }
  return { label: 'Carry on', run: () => act.run(s.kind, s.action, flags) };
}

/** A films', TV's, or audiobooks' job stopped for want of ffmpeg, where the app can fetch it: Install, then the job again. */
function installFix(job: TidyJob, d: library.TidyUp | null | undefined, act: TidyActions) {
  const ff = d?.checks.find((c) => c.id === 'ffmpeg' && !c.ok && c.install);
  if (!job.ended || job.ended.ok || !ff || !['movies', 'tv', 'audiobooks'].includes(job.kind)) return undefined;
  return { label: 'Install ffmpeg', run: () => act.install({ kind: job.kind, action: job.action }) };
}

/** The question before a step that changes something, in a sheet. */
export function ConfirmSheet({ c, close }: { c: TidyConfirm | null; close: () => void }) {
  const [sure, setSure] = useState(false);
  // What's typed belongs to the question it was typed for: a new question starts empty at once, with no effect after
  // the sheet shows that could wipe what was already typed (a busy machine ran it after the first keys, and File it stayed grey).
  const [entry, setEntry] = useState<{ c: TidyConfirm | null; v: Record<string, string> }>({ c: null, v: {} });
  const typed = entry.c === c ? entry.v : {};
  const type = (key: string, v: string) => setEntry((e) => ({ c, v: { ...(e.c === c ? e.v : {}), [key]: v } }));
  useEffect(() => setSure(false), [c]);
  // What Look it up found belongs to its question and to what was typed: typing again asks to look again.
  const [found, setFound] = useState<{ c: TidyConfirm | null; list?: TidyChoice[]; busy?: boolean; error?: string; picked?: string } | null>(null);
  const look = found?.c === c ? found : null;
  const val = (f: TidyField) => (typed[f.key] || '').trim();
  const ready = (c?.fields || []).every((f) => (f.optional || val(f)) && (!f.number || /^\d{0,4}$/.test(val(f))));
  const values = () => Object.fromEntries((c?.fields || []).map((f) => [f.key, val(f)]));
  // What Look it up waits for: the box it looks up, or (with none named) every box the question needs.
  const canFind = !!c?.find && (c.find.needs ? !!(typed[c.find.needs] || '').trim() : ready);
  const find = () => {
    if (!c?.find || !canFind || look?.busy) return;
    const asked = c;
    setFound({ c: asked, busy: true });
    c.find.run(values()).then(
      (list) => setFound((f) => (f?.c === asked && f.busy ? { c: asked, list, picked: list.length === 1 ? list[0].id : undefined } : f)),
      (e) => setFound((f) => (f?.c === asked && f.busy ? { c: asked, error: errorText(e) } : f)));
  };
  const typeAndForget = (key: string, v: string) => { type(key, v); if (look && (!c?.find?.needs || key === c.find.needs)) setFound(null); };
  return (
    <Sheet id="tidySheet" titleId="tidySheetTitle" onClose={close}>
      <h2 id="tidySheetTitle">{c?.title}</h2>
      <p class="lead">{c?.lead}</p>
      {!!c?.steps?.length && <ol class="tidyplan">{c.steps.map((s) => <li key={s}>{s}</li>)}</ol>}
      {!!c?.keep?.length && <><p><strong>Kept either way:</strong></p><ul class="tidykeep">{c.keep.map((s) => <li key={s}>{s}</li>)}</ul></>}
      {!!c?.fields?.length && (
        <div class="tidyfields">
          {c.fields.map((f) => (
            <label key={f.key} class={'field' + (f.number ? ' tidynum' : '')}>{f.label}{f.optional && <span class="muted"> (if known)</span>}
              <input value={typed[f.key] || ''} inputMode={f.number ? 'numeric' : undefined} maxLength={f.number ? 4 : 200}
                onInput={(e) => typeAndForget(f.key, (e.target as HTMLInputElement).value)}
                onKeyDown={c.find ? (e) => { if (e.key === 'Enter') { e.preventDefault(); find(); } } : undefined} /></label>
          ))}
        </div>
      )}
      {c?.find && (
        <div class="tidyfind">
          <button class="small" disabled={!canFind || !!look?.busy} onClick={find}>{look?.busy ? 'Looking…' : look?.list || look?.error ? 'Look again' : c.find.label}</button>
          <div aria-live="polite">
            {look?.error && <p class="warn">{look.error}</p>}
            {look?.list && !look.list.length && <p class="muted">{c.find.none}</p>}
            {!!look?.list?.length && (
              <div class="tidyfound" role="radiogroup" aria-label={c.find.what}>
                {look.list.map((x) => (
                  <label key={x.id} class={'tidyfoundrow' + (look.picked === x.id ? ' on' : '')}>
                    <input type="radio" name="tidyfound" value={x.id} checked={look.picked === x.id} onChange={() => setFound({ ...look, picked: x.id })} />
                    <span><strong>{x.title}</strong>{x.sub && <span class="muted">{x.sub}</span>}</span>
                  </label>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
      <div class="actions">
        <button class="small" onClick={close}>Cancel</button>
        <button class={'primary small' + (sure ? ' confirm' : '')} disabled={!ready || (!!c?.find && !c.find.optional && !look?.picked)} onClick={() => {
          if (c?.twice && !sure) { setSure(true); return; }
          close();
          c?.go({ ...values(), ...(c.find ? { picked: look?.picked || '' } : {}) });
        }}>{c?.twice && sure ? `Click again: ${c.action.toLowerCase()}` : c?.action}</button>
      </div>
    </Sheet>
  );
}

// ------------------------------------------------------------ a book in the review

const fieldNames: Record<string, string> = { title: 'Title', series: 'Series', series_index: 'Number', publisher: 'Publisher', tags: 'Genre' };

function BookRow({ b, on, toggle, cover }: { b: library.TidyBook; on: boolean; toggle: () => void; cover: TidyActions['cover'] }) {
  const [art, setArt] = useState<[string, string] | null>(null);
  useEffect(() => { if (b.cover) Promise.all([cover(b.id, 'current'), cover(b.id, 'new')]).then((c) => setArt([c[0], c[1]])).catch(() => {}); }, [b.id]);
  return (
    <Row dot={b.held ? 'warn' : on ? 'ok' : ''} title={b.title}
      sub={b.held ? 'Looks misfiled, so it is left alone' : b.changes.map((c) => `${fieldNames[c.field] || c.field}: ${c.old || '—'} → ${c.new}`).join(' · ') || 'A sharper cover'}
      end={<>
        {art && <span class="tidycovers">{art[0] ? <img src={art[0]} alt="Cover now" /> : <span class="nocover">No cover</span>}<span aria-hidden="true">→</span>{art[1] ? <img src={art[1]} alt="New cover" /> : <span class="nocover">No cover</span>}</span>}
        {!b.held && <label class="switch"><input type="checkbox" checked={on} onChange={toggle} /><span class="sr">Change {b.title}</span><span aria-hidden="true">{on ? 'Change' : 'Leave'}</span></label>}
      </>} />
  );
}

// ------------------------------------------------------------ the libraries, as things to do

/** Each library's colour (the chart's own hues) and icon, as Finances gives each bank its mark. */
const looks: Record<string, { hue: Hue; icon: string }> = {
  music: { hue: 8, icon: 'M9 18V5l12-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM21 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z' },
  movies: { hue: 7, icon: 'M2 2h20v20H2zM7 2v20M17 2v20M2 12h20M2 7h5M2 17h5M17 17h5M17 7h5' },
  tv: { hue: 1, icon: 'M2 7h20v15H2zM17 2l-5 5-5-5' },
  books: { hue: 2, icon: 'M4 19.5A2.5 2.5 0 0 1 6.5 17H20M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z' },
  audiobooks: { hue: 6, icon: 'M3 18v-6a9 9 0 0 1 18 0v6M21 19a2 2 0 0 1-2 2h-1a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2h3zM3 19a2 2 0 0 0 2 2h1a2 2 0 0 0 2-2v-3a2 2 0 0 0-2-2H3z' },
  inbox: { hue: 3, icon: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3' },
  machine: { hue: 'muted', icon: 'M2 4h20v12H2zM8 20h8M12 16v4' },
  drive: { hue: 3, icon: 'M22 12H2M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11zM6 16h.01M10 16h.01' },
  folder: { hue: 5, icon: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z' },
  podcasts: { hue: 6, icon: 'M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3zM19 10v2a7 7 0 0 1-14 0v-2M12 19v3' },
  lyrics: { hue: 5, icon: 'M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z' },
};
const LIBRARIES = ['music', 'movies', 'tv', 'books', 'audiobooks'] as const;

/** A library's mark: its icon on its colour. */
function LibIcon({ kind }: { kind: string }) {
  const k = looks[kind] || looks.machine;
  return <span class={'fmark logo tidyicon ' + hue(k.hue)} aria-hidden="true"><svg viewBox="0 0 24 24"><path d={k.icon} /></svg></span>;
}

/** One thing a library could do now: what, why, what it wins back, and its one button. */
interface Todo {
  kind: string;
  title: string;
  sub: string;
  /** How it works, behind ⓘ beside the title (on hover or a click), as Settings has it, not a line under it: the page
   * says little. Its "i" is drawn by the style sheet and its card only while it shows, so the title's words are all
   * the row's name holds
   * (CLAUDE.md, Say little, as System Settings does). */
  hint?: string;
  /** What Tdarr is shrinking: on a film or TV tab, its own card says it (ShrinkWidget), so the row is Overview's alone. */
  shrink?: boolean;
  /** Bytes it wins back, when known. */
  gain?: number;
  /** risky: it throws things away (to the Trash), so it is never the screen's one main button. */
  /** onHost: on the mirror, a job only someone at the host runs (companion.OnlyOnHostJobs): said in its place. */
  go?: { label: string; run: () => void; quiet?: boolean; risky?: boolean; onHost?: boolean };
  /** Something wrong (a drive away, a tool missing): said, in amber. */
  warn?: boolean;
  /** A drive or a folder away: fixed (plugged in, or chosen), not OK'd, so not in the count of things that need your OK. */
  away?: boolean;
}

const unit: Record<string, [string, string]> = { movies: ['film', 'films'], tv: ['episode', 'episodes'], books: ['book', 'books'], audiobooks: ['audiobook', 'audiobooks'], music: ['song', 'songs'] };
const things = (kind: string, v: number) => count(v, unit[kind][0], unit[kind][1]);
const lead = (s: string) => s[0].toUpperCase() + s.slice(1);

/** What each library could do now, from where it stands. The order is the order to do them in. */
export function todosFor(l: library.TidyLibrary, d: library.TidyUp, act: TidyActions, review: library.TidyBook[] | null, pick: (t: TidyTab) => void): Todo[] {
  if (!l.found) return [];
  const k = l.kind, out: Todo[] = [];
  const scan = last(l, 'scan')?.result;
  if (k === 'music') {
    const run = last(l, 'run')?.result, files = n(scan?.files), songs = n(run?.in_library);
    const swap = () => act.ask({
      title: 'Swap in your tidy library?', action: 'Swap in',
      lead: `${songs ? count(songs, 'song') + ' are ready. ' : ''}It takes about a minute, and you can undo it until you free the space.`,
      steps: ['Pause the apps that use your music (Navidrome, beets, Lidarr)', 'Back up Navidrome: plays, favourites, and playlists', "Clear Navidrome's artwork cache, so covers don't show as blank records", 'Swap the folders: your old library is kept as a hidden backup', 'Start everything again: Navidrome rescans on its own'],
      go: () => act.run('music', 'finalize', [], true),
    });
    const free = () => act.ask({
      title: 'Free the space?', action: 'Free the space', twice: true,
      lead: `Every song is checked first. Then the old library and the duplicates set aside go to ${d.trash}; after that, the swap can't be undone from here.`,
      keep: ['Your new library and everything Navidrome shows', 'The Navidrome backup from the swap', "Songs that weren't imported or couldn't be read, in the reports folder"],
      go: () => act.run('music', 'free-space'),
    });
    const step: Record<string, Todo> = {
      new: { kind: k, title: 'Look at your music first', sub: '', hint: 'A scan reads every song and changes nothing', go: { label: 'Scan', run: () => act.run('music', 'scan') } },
      scanned: { kind: k, title: `Build a tidy copy of ${files ? count(files, 'song') : 'your music'}`, sub: '', hint: 'Your originals stay as they are, and Navidrome keeps playing', go: { label: 'Build', run: () => act.run('music', 'run') } },
      built: { kind: k, title: 'Swap in your tidy library', sub: songs ? count(songs, 'song') + ' ready' : '', hint: 'Navidrome is paused and backed up first', go: { label: 'Swap in…', run: swap } },
      swapped: { kind: k, title: 'Check nothing went missing', sub: '', hint: 'Every song in the old library is looked for in the new one', go: { label: 'Check', run: () => act.run('music', 'verify') } },
      verified: { kind: k, title: 'Free the old music library', sub: 'Every song made it', hint: n(run?.set_aside) ? `${lead(count(n(run?.set_aside), 'copy', 'copies'))} set aside go with it, to ${d.trash}` : undefined, go: { label: 'Free it…', run: free, risky: true, onHost: hostOnlyJob('music', 'free-space') } },
    };
    // A check that found songs missing: said, with what's short, and both ways on (the old library is still kept).
    const ver = last(l, 'verify');
    if (l.stage === 'swapped' && ver && !ver.ok && n(ver.result?.missing) > 0) {
      const short = ((ver.result?.artists_with_fewer || []) as { artist: string; fewer: number; folder_missing?: boolean }[]);
      const who = short.slice(0, 3).map((a) => a.folder_missing ? `${a.artist} (all of it)` : `${a.artist} (${a.fewer} fewer)`).join(', ') + (short.length > 3 ? `, and ${short.length - 3} more` : '');
      out.push({ kind: k, title: `${count(n(ver.result!.missing), 'song')} didn't make it into the new library`, warn: true,
        sub: `${who ? who + ' · ' : ''}Your old library is still kept, so nothing is lost: put it back, or check again once they're in`,
        go: { label: 'Put the old library back…', quiet: true, onHost: hostOnlyJob('music', 'undo'), run: () => act.ask({ title: 'Put the old library back?', action: 'Put it back', lead: 'Navidrome is paused while the folders swap back, exactly as they were.', go: () => act.run('music', 'undo', [], true) }) } });
      out.push({ kind: k, title: 'Check again', sub: '', hint: 'Every song in the old library is looked for in the new one', go: { label: 'Check', run: () => act.run('music', 'verify'), quiet: true } });
    } else if (step[l.stage]) out.push(step[l.stage]);
    const lyr = last(l, 'lyrics')?.result;
    // Only songs not yet asked about: those LRCLIB had nothing for wait a month before they're asked again. Songs whose
    // lyrics carry a translation after a caret on each line (two languages on one line) are set apart by the same job.
    const none = n(lyr?.none), apart = n(lyr?.to_clean);
    const notOn = n(lyr?.not_found) ? ` · ${count(n(lyr!.not_found), 'song')} without online lyrics yet` : '';
    // Setting lyrics right is done on this computer (--tidy): it never waits for LRCLIB, which thousands of songs would.
    if (lyr && apart > 0) out.push({ kind: 'lyrics', title: `${count(apart, 'song')} show two languages on one line`, sub: '', go: { label: 'Tidy lyrics', run: () => act.run('music', 'lyrics', ['--tidy']) } });
    if (lyr && none > 0) out.push({ kind: 'lyrics', title: `${count(none, 'song')} could get lyrics`, sub: notOn.replace(/^ · /, ''), go: { label: 'Add lyrics', run: () => act.run('music', 'lyrics') } });
    // A check from before Tidy Up counted those: one more, which changes nothing, finds them.
    // Never checked: say so on Overview too (it was on the Music tab only, so lyrics seemed to have no option at all).
    if (!lyr) out.push({ kind: 'lyrics', title: 'See how many songs have lyrics', sub: '', go: { label: 'Check lyrics', run: () => act.run('music', 'lyrics', ['--check']), quiet: true } });
    if (lyr && lyr.to_clean === undefined && none === 0) out.push({ kind: 'lyrics', title: 'Look over the lyrics again', sub: '', go: { label: 'Check lyrics', run: () => act.run('music', 'lyrics', ['--check']), quiet: true } });
  } else if (k === 'movies' || k === 'tv') {
    const c = l.counts || {}, bloated = n(c.bloated), withTdarr = n(c.queued) + n(l.waiting);
    const reasons = Object.keys((scan?.reasons || {}) as Record<string, number>).slice(0, 2).map((r) => r.replace(/\b([Hh])\.?26([45])\b/g, 'H.26$2')).join(', ');
    if (!scan) out.push({ kind: k, title: `Look at your ${k === 'tv' ? 'TV' : 'films'} first`, sub: '', go: { label: 'Scan', run: () => act.run(k, 'scan') } });
    else if (bloated && !d.tdarr?.[k]) out.push({ kind: k, title: `Set up Tdarr to shrink ${things(k, bloated)}`, sub: '', gain: n(scan.saving), go: { label: 'Set up Tdarr', run: () => act.run('tdarr', 'setup', ['--apply']) } });
    else if (bloated) out.push({ kind: k, title: `Shrink ${things(k, bloated)}`, sub: reasons ? lead(reasons) : '', gain: n(scan.saving), go: { label: 'Shrink', run: () => act.run(k, 'run') } });
    // The same film or episode twice, as the last scan found (until the extras are removed).
    const dupes = n(scan?.duplicates), dd = last(l, 'dedupe'), scanned = last(l, 'scan');
    if (dupes && !(dd?.ok && scanned && dd.at > scanned.at)) {
      const list = ((scan?.duplicate_list || []) as { keep: string; extra: string[] }[]);
      const extras = list.reduce((t, x) => t + x.extra.length, 0) || dupes;
      const file = (p: string) => p.split(/[\\/]/).pop() || p;
      out.push({ kind: k, title: `${lead(things(k, dupes))} ${dupes === 1 ? 'is' : 'are'} in the library twice`, sub: '', gain: n(scan?.duplicate_bytes),
        go: { label: 'Remove extras…', risky: true, onHost: hostOnlyJob(k, 'dedupe'), run: () => act.ask({
          title: 'Put the extra copies in the Trash?', action: 'Put them in the Trash',
          lead: `${count(extras, 'copy', 'copies')}, each checked again first: one changed since the scan, or of another length, stays. They go to ${d.trash}, never straight away.`,
          steps: [...list.slice(0, 4).map((x) => `${x.extra.map(file).join(' and ')} ${x.extra.length === 1 ? 'goes' : 'go'}; ${file(x.keep)} stays`), ...(list.length > 4 ? [`And ${things(k, list.length - 4)} more`] : [])],
          go: () => act.run(k, 'dedupe', [], true),
        }) } });
    }
    // What Jellyfin shows with no poster (the scan asks it), until it's been asked to look again.
    const bare = n(scan?.posterless), asked = last(l, 'posters');
    if (bare && !(asked?.ok && scanned && asked.at > scanned.at)) {
      const names = ((scan?.posterless_list || []) as string[]);
      out.push({ kind: k, title: `${count(bare, k === 'tv' ? 'show' : 'film')} ${bare === 1 ? 'has' : 'have'} no poster in Jellyfin`, sub: names.slice(0, 3).join(', ') + (bare > 3 ? `, and ${bare - 3} more` : ''),
        go: { label: 'Fetch posters', quiet: true, run: () => act.run(k, 'posters') } });
    }
    // The last look at Tdarr's work couldn't reach it (paused on battery, or stopped): said, rather than a row that seems stuck.
    const away = tdarrAway(l), sh = l.shrinking;
    if (withTdarr) out.push({ kind: k, title: `Making ${things(k, withTdarr)} smaller`, warn: away, shrink: true,
      sub: away ? "Tdarr isn't answering, so nothing is shrinking: it's paused on battery until this computer is plugged in, or stopped (start it from Home)"
        : [sh?.on[0]?.name, sh?.doneAt ? `all done in ${about(sh.doneAt - Date.now() / 1000)}` : ''].filter(Boolean).join(' · '),
      go: { label: 'Apply smaller files', run: () => act.run(k, 'collect'), quiet: true } });
  } else if (k === 'books') {
    const rv = last(l, 'review');
    // Before the review's list is read (it is, on the Books tab), its count says how many.
    const changing = review ? review.filter((b) => !b.held).map((b) => b.title) : [];
    const many = review ? changing.length : Math.max(0, n(rv?.result?.changes) - ((rv?.result?.held as unknown[]) || []).length);
    // A folder of books with no Calibre library (no metadata.db): made first, or nothing else here can read them.
    if (l.noCalibre) {
      const many = n(l.loose);
      if (many) out.push({ kind: k, title: `Make a Calibre library from your ${things(k, many)}`, sub: '',
        go: { label: 'Make it…', run: () => act.ask({ title: `Make a Calibre library from ${things(k, many)}?`, action: 'Make it',
          lead: `Calibre adds each book with the details and cover beside it. Calibre-Web is paused meanwhile. Nothing is deleted: your books' folders move to "${l.folder.split(/[\\/]/).pop()} (before Calibre)" beside it, and stay there until you've looked.`,
          steps: ['Their folders move aside, on the same drive', 'Calibre adds each one as a book, its formats together', 'Every book is counted in before it says done'],
          go: () => act.run('books', 'build', [], true) }) } });
      else out.push({ kind: k, title: 'Not a Calibre library yet', sub: 'No books in folders of their own were found here: put each book in a folder of its own, or point Books at your Calibre library in Settings', warn: true });
      return out;
    }
    // A review that came back with nothing to change is the answer: no "Look over your books" beside "Every book already looks tidy".
    if (!rv && !(review && !changing.length)) out.push({ kind: k, title: 'Look over your books', sub: '', go: { label: 'Review', run: () => act.review() } });
    else if (many && !reviewApplied(l)) out.push({ kind: k, title: `${things(k, many)} could look tidier`, sub: changing.length ? changing.slice(0, 2).join(', ') + (changing.length > 2 ? `, and ${changing.length - 2} more` : '') : '', go: { label: 'Look…', run: () => act.review() } });
  } else if (k === 'audiobooks') {
    if (!scan) out.push({ kind: k, title: 'Look at your audiobooks first', sub: '', go: { label: 'Scan', run: () => act.run('audiobooks', 'scan') } });
    else if (n(scan.books)) out.push({ kind: k, title: `Merge ${things(k, n(scan.books))}`, sub: `${count(n(scan.files), 'file')} into one .m4b each, with chapters and one cover`, gain: n(scan.saving), go: { label: 'Merge', run: () => act.run('audiobooks', 'run') } });
    // Nothing split: said with how many are whole, rather than a bare nought.
    else if (n(scan.whole)) out.push({ kind: k, title: `All ${things(k, n(scan.whole))} are one file each`, sub: 'Nothing to merge' });
  }
  return out;
}

/** Whose lines a tab's Recently done shows: its own, music's lyrics, and Audiobooks' the podcasts'. */
const ours = (tab: string, kind: string) => kind === tab || (tab === 'music' && kind === 'lyrics') || (tab === 'audiobooks' && kind === 'podcasts');

/** Audiobookshelf's podcasts, as Library's last look (every half hour) left them: a few words while all keep up, and
 * each that can't, with why (CLAUDE.md, Say little: the warning where the thing is shown). None before the first look,
 * or with no podcasts. */
function PodcastsWidget({ d }: { d: library.TidyUp }) {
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

/** The list: each thing's mark, words, what it wins back, and its button (off while a job runs). */
function TodoRows({ todos, job }: { todos: Todo[]; job: TidyJob | null }) {
  // One main button, on the first thing to do (the list is in the order to do them), never on one that throws things
  // away; the rest are there, quieter.
  const first = todos.findIndex((t) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost);
  let warned = 0;
  while (warned < todos.length && todos[warned].warn) warned++;
  const order = first > warned ? [...todos.slice(0, warned), todos[first], ...todos.slice(warned, first), ...todos.slice(first + 1)] : todos;
  const main = first >= 0 ? todos[first] : undefined;
  return (
    <Rows kind="fx-rows tidytodo">
      {order.map((t, i) => (
        <Row key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} title={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title} sub={t.sub} subTone={t.warn ? 'warn' : undefined}
          end={<>{!!t.gain && <><span class="fx-amount fx-in tidygain">{size(t.gain)}</span><span class="sr"> to win back</span></>}{t.go && (t.go.onHost ? <OnHost /> : <Go label={t.go.label} primary={t === main} job={job} onClick={t.go.run} />)}</>} />
      ))}
    </Rows>
  );
}

// ------------------------------------------------------------ genres, space, the drive, what was done

/** The libraries with genres, and what each counts: songs, films, shows, books. */
const GENRED = ['music', 'movies', 'tv', 'books'] as const;
const genreUnit: Record<string, string> = { music: 'songs', movies: 'films', tv: 'shows', books: 'books' };
/** How a library's genres are counted: behind ⓘ beside Count genres, not a sentence on the card (CLAUDE.md, Say little). */
const genreAsk: Record<string, string> = {
  music: "Reads every song's tags into your 14 genres. Changes nothing.",
  movies: 'From Jellyfin, or the .nfo files beside the films. Changes nothing.',
  tv: "From Jellyfin, or each show's .nfo. Changes nothing.",
  books: "Each book's first tag in Calibre. Only reads Calibre's database.",
};

/** What each library's genre chart reads: its last genre count. */
function genresOf(d: library.TidyUp): Record<string, { total: number; genres: [string, number][]; source: string }> {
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
function GenresWidget({ d, job, act, only, span = 1 }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; only?: string; span?: 1 | 'all' }) {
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
function DriveWidget({ d }: { d: library.TidyUp }) {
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

/** Whether the last look at Tdarr's work couldn't reach it (paused on battery, or stopped). */
function tdarrAway(l: library.TidyLibrary): boolean {
  const looked = last(l, 'collect');
  return !!looked && !looked.ok && /answering|reach/i.test(looked.why || '');
}

/** Roughly how long, as a person says it: "about 4 min", "about 3 hours", "about 70 days"; "a minute or so" at the end. */
export function about(secs: number): string {
  if (secs < 90) return 'a minute or so';
  if (secs < 3600) return `about ${Math.round(secs / 60)} min`;
  if (secs < 48 * 3600) return `about ${count(Math.round(secs / 3600), 'hour')}`;
  return `about ${count(Math.round(secs / 86400), 'day')}`;
}

/** How fast Tdarr shrinks (TIDY_TDARR_PACE): gentle, one video at a time, or fast, two; Library sets Tdarr's nodes to it. */
const PACES: [string, string][] = [['gentle', 'Gentle'], ['fast', 'Fast']];

/** A film or TV library's videos with Tdarr (the owner, Dec 2: "i actually just don't understand how to use tdarr"): how
 * many are left, the one it is on and how far, and roughly when all are done, as Collect last read Tdarr's workers. The
 * pace behind the estimate is on hover. */
function ShrinkWidget({ l, job, act, pace }: { l: library.TidyLibrary; job: TidyJob | null; act: TidyActions; pace?: string }) {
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
function SpaceWidget({ l, d }: { l: library.TidyLibrary; d: library.TidyUp }) {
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

/** What was done lately, newest first; Undo where an undo exists (the music swap, the books' apply). */
function DoneWidget({ d, job, act, kind, span = 'all' }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; kind?: string; span?: 1 | 'all' }) {
  const items = d.activity.map((a, i) => ({ a, i })).filter(({ a }) => !kind || ours(kind, a.kind)).reverse().slice(0, 6);
  const music = lib(d, 'music'), books = lib(d, 'books');
  // Each line by what it was (its action); a line kept before lines said so, by its words.
  const was = (kind: string, action: string, words: string) => d.activity.map((a) => a.kind === kind && (a.action ? a.action === action : a.text.startsWith(words))).lastIndexOf(true);
  const swapIdx = was('music', 'finalize', 'Cleaned library swapped in');
  const applyIdx = was('books', 'apply', 'Books tidied');
  const undo = (i: number) => {
    // Every Undo is the host's (rule 6; the owner, Dec 4): on the mirror the lines show, without it.
    if (mirrored()) return null;
    if (i === swapIdx && (music.stage === 'swapped' || music.stage === 'verified')) {
      return () => act.ask({ title: 'Put the old library back?', action: 'Put it back', lead: 'Navidrome is paused while the folders swap back, exactly as they were.', go: () => act.run('music', 'undo', [], true) });
    }
    // Anything else that put things in the Trash: put them back.
    if (d.activity[i].undo) {
      const run = d.activity[i].undo!;
      return () => act.ask({ title: 'Put it all back?', action: 'Put it back', lead: `What this put in ${d.trash} goes back where it was. Anything since moved, replaced, or emptied from ${d.trash} stays as it is.`, go: () => act.run('trash', 'restore', [run], true) });
    }
    const ap = last(books, 'apply'), un = last(books, 'undo');
    if (i === applyIdx && ap?.ok && (!un || un.at < ap.at)) {
      return () => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) });
    }
    return null;
  };
  return (
    <Widget title="Recently done" span={span} kind="fx-renewing tidydone">
      {items.length ? (
        <Rows kind="fx-rows tidydone">
          {items.map(({ a, i }) => {
            const u = undo(i);
            return <Row key={i} lead={<LibIcon kind={a.kind === 'inbox' || a.kind === 'scrubber' || a.kind === 'downloads' ? 'inbox' : a.kind} />} title={a.text} sub={a.sub} subTone={worrying(a.text) ? 'warn' : undefined}
              end={<>{!!a.freed && <><span class="fx-amount fx-in tidygain">{size(a.freed)}</span><span class="sr"> freed</span></>}<span class="muted tidywhen">{ago(a.at)}</span>{u && <Go label="Undo" job={job} onClick={u} />}</>} />;
          })}
        </Rows>
      ) : <Empty>Nothing yet.</Empty>}
    </Widget>
  );
}

// ------------------------------------------------------------ Overview

/** The tools a library needs (a check's needs): ffmpeg for films and TV, Calibre's for books; Python for every one. */
const toolFor: Record<string, string[]> = { all: [...LIBRARIES], video: ['movies', 'tv'], books: ['books'] };
const TOOLS = new Set(['python', 'ffmpeg', 'calibredb']);

/** A fix without its own "Install Python 3: " at the start, which the row's title already says. */
const dropTitle = (fix: string, name: string) => (fix.toLowerCase().startsWith(`install ${name.toLowerCase()}: `) ? fix.slice(`install ${name}: `.length) : fix);

/** The tools missing, in one row: "Install Python 3 and ffmpeg", each one's fix under it, and Install when the app can
 * fetch one (ffmpeg). only: the libraries they're for (a tool no library here needs yet isn't asked for). */
function toolsRow(d: library.TidyUp, act: TidyActions, only: (needs: string) => boolean): Todo[] {
  const missing = d.checks.filter((c) => !c.ok && TOOLS.has(c.id) && only(c.needs || ''));
  if (!missing.length) return [];
  const short: Record<string, string> = { ffmpeg: 'ffmpeg' }; // "ffmpeg and ffprobe" in a list of three reads badly
  const names = missing.map((c) => short[c.id] || c.name);
  const listed = names.length === 1 ? names[0] : names.slice(0, -1).join(', ') + ' and ' + names[names.length - 1];
  const fetch = missing.find((c) => c.install);
  const calibre = missing.length === 1 && missing[0].id === 'calibredb';
  return [{ kind: 'machine', title: `Install ${listed}`, warn: true,
    // Each one's fix, without its own "Install Python 3:" (the row's title says that).
    sub: missing.map((c) => (missing.length > 1 ? `${short[c.id] || c.name}: ` : '') + dropTitle(c.fix || c.note || '', short[c.id] || c.name)).join(' · '),
    go: fetch ? { label: names.length > 1 ? `Install ${short[fetch.id] || fetch.name}` : 'Install', run: () => act.install() }
      : calibre ? { label: 'Get Calibre', run: () => act.open('https://calibre-ebook.com/download'), quiet: true } : undefined }];
}

function needsFor(d: library.TidyUp, act: TidyActions, review: library.TidyBook[] | null, pick: (t: TidyTab) => void): Todo[] {
  const drive = d.checks.find((c) => c.id === 'drive' && !c.ok);
  const root = drive?.note?.replace(/ isn't there$/, '') || '';
  const away = d.libraries.filter((l) => !l.found);
  const onIt = root ? away.filter((l) => l.folder === root || l.folder.startsWith(root.replace(/[\\/]$/, '') + '/') || l.folder.startsWith(root.replace(/[\\/]$/, '') + '\\')) : [];
  const listed = (ls: library.TidyLibrary[]) => { const w = ls.map((l) => names[l.kind]); return w.length === 1 ? w[0] : w.slice(0, -1).join(', ') + ' and ' + w[w.length - 1]; };
  const plug: Todo[] = drive ? [{ kind: 'machine', warn: true, away: true, title: `Plug in ${drive.name.replace(/^The /, 'the ')}`,
    sub: onIt.length ? `${listed(onIt)} ${onIt.length === 1 ? 'is' : 'are'} on it` : root,
    hint: `${onIt.length ? root + '. ' : ''}Each library shows up once it's back; or choose the folder your media is in.`,
    go: { label: 'Choose another…', run: () => act.places(true), quiet: true } }] : [];
  // Not on the missing drive: the folder itself is gone from a drive that's here (moved or renamed): choosing where the libraries live is the fix.
  const gone: Todo[] = away.filter((l) => !onIt.includes(l)).map((l) => ({ kind: l.kind, title: `${names[l.kind]}: folder not found`, sub: l.folder, hint: 'Its drive is plugged in: moved or renamed?', warn: true, away: true,
    go: { label: 'Choose another…', run: () => act.places(true), quiet: true } }));
  // A tool only a library that's away needs waits for it: with the drive unplugged, only Python is asked for.
  const here = new Set(d.libraries.filter((l) => l.found).map((l) => l.kind));
  const tools = toolsRow(d, act, (needs) => needs === 'all' || (toolFor[needs] || []).some((k) => here.has(k)));
  const machine: Todo[] = d.checks.filter((c) => !c.ok && c.needs && c.id !== 'drive' && !TOOLS.has(c.id)).map((c) => ({ kind: 'machine', title: c.name, sub: `${c.note}. ${c.fix}`, warn: true }));
  return [...plug, ...tools, ...machine, ...LIBRARIES.flatMap((k) => todosFor(lib(d, k), d, act, review, pick)), ...gone];
}

function Overview({ d, job, act, review, pick, placing, folders }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void; placing?: boolean; folders?: boolean }) {
  // The first time (no library anywhere, and no drive Tidy Up waits for), or when asked: where the libraries live, first.
  const first = d.libraries.every((l) => !l.found) && !d.checks.some((c) => c.id === 'drive' && !c.ok);
  if (first || placing) return <div class="fx-board"><PlacesWidget d={d} job={job} act={act} first={first && !placing} /></div>;
  const todos = needsFor(d, act, review, pick);
  // What waits on you: the things with a button (a drive away or a tool missing is said, not counted), as the heading counts.
  const waiting = todos.filter((t) => t.go && !t.away).length;
  const gain = todos.reduce((t, x) => t + (x.gain || 0), 0);
  // What came in today, and what couldn't be placed: first when there's any; on a quiet day (nothing filed, nothing to look
  // at) after what needs your OK, not a card of "Nothing yet today" across the top (Library audit L2).
  // With nothing filed today, Needs a look (if anything waits there) has the top to itself, across the page; the empty
  // today card waits below too (Library audit L8: it took two thirds of the top beside what needed a look).
  const quiet = !(d.today || []).length;
  const needsLook = !!(d.needs || []).length;
  const now = <div class="fx-board tidynow"><TodayWidget d={d} job={job} act={act} wide={!needsLook} /><NeedsLookWidget d={d} job={job} act={act} /></div>;
  const look = <div class="fx-board tidynow"><NeedsLookWidget d={d} job={job} act={act} wide /></div>;
  const later = <div class="fx-board tidynow"><TodayWidget d={d} job={job} act={act} wide /></div>;
  // Three questions, in order: what to do now (the list, its first thing larger, beside the drive), how each library is
  // doing (the shelf), and what was done (beside the genres).
  return (
    <>
      {folders && <div class="fx-board"><InboxWidget d={d} job={job} act={act} /></div>}
      {!quiet ? now : needsLook && look}
      <div class="fx-board tidytop">
        <Widget title="Needs your OK" kind="fx-paycheck tidyneeds" actions={waiting ? <span class="muted">{count(waiting, 'thing')}{gain ? ' · ' + size(gain) + ' to win back' : ''}</span> : undefined}>
          {todos.length ? <TodoRows todos={todos} job={job} /> : (
            <div class="tidyclear"><span class="fmark logo tidyicon fx-h-in" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M20 6 9 17l-5-5" /></svg></span>
              <div><strong>Everything's tidy</strong></div></div>
          )}
        </Widget>
        <DriveWidget d={d} />
      </div>
      {quiet && later}
      <Shelf d={d} act={act} review={review} pick={pick} />
      <div class="fx-board tidybottom">
        <GenresWidget d={d} job={job} act={act} />
        <DoneWidget d={d} job={job} act={act} span={1} />
      </div>
    </>
  );
}

/** When Tidy Up files what's in the watched folders (TIDY_INBOX_WHEN). */
const WHENS: [string, string][] = [['arrive', 'As things arrive'], ['daily', 'Once a day, 3 AM'], ['manual', 'Only when I press it']];

/** A folder's own name, the last part of its path. */
const folderName = (p: string) => p.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || p;

function InboxWidget({ d, job, act }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions }) {
  const ib = d.inbox;
  const folders = ib.folders || [];
  const gone = new Set(ib.gone || []);
  const when = ib.when || 'arrive';
  const add = async () => {
    const p = await act.pickFolder?.();
    if (p && !folders.includes(p)) act.inbox([...folders, p], when);
  };
  // While a job runs (here or elsewhere), the card's controls wait, as every button on the screen does.
  const other = useContext(Elsewhere);
  const waits = busy(job) || !!other;
  const state = (f: string) => gone.has(f) ? "Not there now: plug in its drive" : !ib.watching ? "Not watched: the homelab's background work is off in Settings" : when === 'manual' ? 'Tidied when you press Tidy up now' : when === 'daily' ? 'Tidied once a day, after 3 AM' : 'Watched: tidied as things arrive';
  return (
    <Widget title="Drop anything here" span="all" kind="tidyinbox">
      <fieldset class="tidyinboxset" disabled={waits}>
      <Rows kind="fx-rows tidytodo">
        {folders.map((f) => (
          <Row key={f} lead={<LibIcon kind="folder" />} title={folderName(f)} sub={`${f} · ${state(f)}`} subTone={gone.has(f) ? 'warn' : undefined}
            end={folders.length > 1 && <button class="small" aria-label={`Remove ${folderName(f)}`} onClick={() => act.inbox(folders.filter((x) => x !== f), when)}>Remove</button>} />
        ))}
        <Row lead={<LibIcon kind="inbox" />} title="Add a folder…" sub="Another folder, or a folder on a drive, to watch" end={act.pickFolder ? <button class="small" onClick={add}>Add…</button> : <OnHost />} />
      </Rows>
      <div class="tidyinboxwhen">
        <span class="muted">Tidy up</span>
        <Segmented label="When what's in these folders is filed" value={when} pick={(v) => act.inbox(folders, v)} options={WHENS} />
      </div>
      </fieldset>
      <div class="tidyinboxgo"><button class="small" onClick={() => act.settings()}>More in Settings…</button></div>
      <p class="tidyinboxwhere muted">Your libraries live in {d.mediaRoot}. <button type="button" class="linkbtn" disabled={waits} title={waits ? "Waits for the job to finish" : undefined} onClick={() => act.places(true)}>Change where your libraries live…</button></p>
    </Widget>
  );
}

/** A time of day as the clock reads it: 9:41 AM. */
const clock = (at: string) => new Date(at).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });

/** What a library's folders are, counted: artists in music, films, shows, authors. */
const shelfUnit: Record<string, [string, string]> = { music: ['artist', 'artists'], movies: ['film', 'films'], tv: ['show', 'shows'], books: ['author', 'authors'], audiobooks: ['author', 'authors'] };
const kindWords: Record<string, string> = { music: 'music', movies: 'films', tv: 'TV', books: 'books', audiobooks: 'audiobooks' };
const listWords = (w: string[]) => w.length < 2 ? w.join('') : w.slice(0, -1).join(', ') + ' and ' + w[w.length - 1];

/** Where should your libraries live?: this computer's disk and each drive plugged in (its space, what's on it), or
 * another folder; then where each library would be on the one picked, and Use it. Saving keeps MEDIA_ROOT and runs
 * homelab fix, which lists the apps that read the libraries and recreates them once, after asking. Nothing is moved. */
function PlacesWidget({ d, job, act, first }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; first: boolean }) {
  const [drives, setDrives] = useState<library.TidyDriveChoice[] | null>(null);
  const [picked, setPicked] = useState('');
  const [place, setPlace] = useState<library.TidyPlace | null>(null);
  useEffect(() => {
    act.drives().then((ds) => {
      setDrives(ds);
      // The one they're on, else one with libraries already, else the roomiest drive plugged in, else this computer.
      const pick = ds.find((x) => x.current) || ds.find((x) => x.found.length && !x.backups) || [...ds].filter((x) => !x.internal && !x.backups).sort((a, b) => b.free - a.free)[0] || ds[0];
      if (pick) setPicked(pick.root);
    }).catch(() => setDrives([]));
  }, []);
  useEffect(() => {
    setPlace(null);
    if (picked) act.place(picked).then(setPlace).catch(() => setPlace(null));
  }, [picked]);
  const label = (x: library.TidyDriveChoice) => x.internal ? thisMachine : x.name;
  const chosen = drives?.find((x) => x.root === picked);
  const other = async () => {
    const p = await act.pickMediaFolder?.();
    if (!p) return;
    if (!drives?.some((x) => x.root === p)) setDrives([...(drives || []), { root: p, name: p.split(/[\\/]/).filter(Boolean).pop() || p, internal: false, free: 0, total: 0, found: [] }]);
    setPicked(p);
  };
  const note = (x: library.TidyDriveChoice) => {
    const free = x.total ? `${size(x.free)} free. ` : '';
    if (x.backups) return 'Duplicati backs up to it, so your libraries stay off it';
    if (x.current) return `${free}Your libraries are here now`;
    if (x.found.length) return `${free}Your ${listWords(x.found.map((k) => kindWords[k]))} ${x.found.length === 1 && x.found[0] !== 'books' && x.found[0] !== 'films' ? 'is' : 'are'} already here`;
    if (x.internal) return `${free}It fills up fast: better for a few things`;
    return x.total ? `${free}Nothing here yet` : 'A folder you chose';
  };
  return (
    <Widget title="Where should your libraries live?" span="all" kind="tidyplaces">
      <p class="muted tidyinboxlead">{first ? "Pick the drive for your music, films, shows, books, and audiobooks. The homelab looks for libraries already on it, and files everything new there. You can change this later." : 'Pick the drive or folder for your music, films, shows, books, and audiobooks. Nothing is moved or copied: the homelab and your apps look there from now on.'}</p>
      {!drives ? <Empty>Looking at your drives…</Empty> : (
        <div class="tidydrives" role="radiogroup" aria-label="Where your libraries live">
          {drives.map((x) => (
            <button key={x.root} role="radio" aria-checked={x.root === picked} class={'tidydrive' + (x.root === picked ? ' picked' : '')} disabled={x.backups} onClick={() => setPicked(x.root)}>
              <LibIcon kind={x.internal ? 'machine' : 'drive'} />
              <span class="tidydrivetext">
                <strong>{label(x)}</strong>
                <span class="muted">{x.internal ? `This computer's own disk${x.total ? ' · ' + size(x.total) : ''}` : x.total ? `Drive · ${size(x.total)}` : x.root}</span>
                {!!x.total && <span class="tidydrivebar" aria-hidden="true"><span style={{ width: `${Math.round(100 * (x.total - x.free) / x.total)}%` }} /></span>}
                <span class="tidydrivenote">{note(x)}</span>
              </span>
            </button>
          ))}
          <button class="tidydrive" onClick={other} disabled={!act.pickMediaFolder}>
            <LibIcon kind="folder" />
            <span class="tidydrivetext"><strong>Another folder…</strong><span class="muted">A folder on any drive, or on the network</span><span class="tidydrivenote">{act.pickMediaFolder ? 'For a NAS, or one folder for everything' : hostOnlyWords}</span></span>
          </button>
        </div>
      )}
      {chosen && place && (
        <>
          <h3 class="tidyplacehead">On {label(chosen)}, each library goes here</h3>
          <Rows kind="fx-rows tidytodo">
            {place.libraries.map((s) => (
              <Row key={s.kind} lead={<LibIcon kind={s.kind} />} title={names[s.kind]}
                sub={`${s.folder} · ${s.own ? 'kept where you set it in Settings' : !s.found ? 'new: made when the first one arrives' : s.calibre ? `a Calibre library, ${count(s.items, 'author')}` : s.items ? `found ${count(s.items, shelfUnit[s.kind][0], shelfUnit[s.kind][1])}` : 'found, empty'}`} />
            ))}
          </Rows>
        </>
      )}
      <div class="tidyplacego">
        {chosen?.current ? <span class="muted">Your libraries are here now.</span>
          : <Go primary label={chosen ? `Use ${label(chosen)}` : 'Use it'} job={job} onClick={() => chosen && act.useMediaRoot(chosen.root, label(chosen))} />}
        {!first && <button class="small" onClick={() => act.places(false)}>{chosen?.current ? 'Close' : 'Cancel'}</button>}
      </div>
      {!chosen?.current && <p class="muted tidyplacenote">The apps that read the libraries restart once. Nothing is moved or copied.</p>}
    </Widget>
  );
}

/** The file manager's name, for its button. */
const showIn = osName === 'mac' ? 'Show in Finder' : osName === 'windows' ? 'Show in Explorer' : 'Show the folder';

/** Needs a look: the downloads Tidy Up couldn't place (or Undo put back), each with why, and what the person can
 * say: it's a film, it's an episode, or leave it. Nothing else waits on them. */
function NeedsLookWidget({ d, job, act, wide }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; wide?: boolean }) {
  const needs = d.needs || [];
  if (!needs.length) return null;
  const opt = (v: string) => v ? [v] : [];
  // What Look it up found, as the choice's id: the name and year it files under.
  const titleChoices = (kind: 'movie' | 'show') => (v: Record<string, string>) => act.titles(kind, kind === 'movie' ? v.title : v.show).then((list) => list.map((t) => ({
    id: JSON.stringify([t.name, t.year || 0]), title: t.name, sub: [t.year ? String(t.year) : '', 'from ' + t.from].filter(Boolean).join(' · '),
  })));
  const picked = (v: Record<string, string>): [string, string] | null => {
    try { const [n, y] = JSON.parse(v.picked || ''); return [String(n), y ? String(y) : '']; } catch { return null; }
  };
  const film = (x: media.Need) => act.ask({
    title: `Which film is ${x.name}?`, lead: "Its title, and its year if you know it, or Look it up and pick it: it's renamed to that and filed in Movies.", action: 'File it',
    fields: [{ key: 'title', label: 'Film' }, { key: 'year', label: 'Year', number: true, optional: true }],
    find: { label: 'Look it up', what: 'Films found', needs: 'title', optional: true, run: titleChoices('movie'),
      none: 'Nothing by that name. Check the spelling, or file it as typed.' },
    go: (v) => { const p = picked(v); act.run('inbox', 'name', [x.path, 'movie', ...(p ? [p[0], ...opt(p[1])] : [v.title, ...opt(v.year)])]); },
  });
  // Songs with no names: the artist and album, looked up on MusicBrainz, and the one they are picked.
  const album = (x: media.Need) => act.ask({
    title: `Which album is ${x.name}?`, action: 'File them',
    lead: "Its name, and the artist if you know it. It's looked up on MusicBrainz: pick the one these songs are, and they get the album's names and are filed in Music.",
    fields: [{ key: 'artist', label: 'Artist', optional: true }, { key: 'album', label: 'Album' }],
    find: {
      label: 'Look it up', what: 'Albums found',
      run: (v) => act.albums(v.artist, v.album).then((list) => list.map((a) => ({
        id: a.id, title: a.title, sub: [a.artist, a.year, count(a.songs, 'song'), [a.format, a.country].filter(Boolean).join(', ')].filter(Boolean).join(' · '),
      }))),
      none: 'MusicBrainz has no album by that name. Check the spelling, or leave the artist out.',
    },
    go: (v) => act.run('inbox', 'name', [x.path, 'album', v.picked]),
  });
  const episode = (x: media.Need) => act.ask({
    title: `Which show is ${x.name}?`, lead: "The show and the season, and the episode if it's one: it's renamed to that and filed in TV. A folder of episodes keeps each one's own number.", action: 'File it',
    fields: [{ key: 'show', label: 'Show' }, { key: 'season', label: 'Season', number: true }, { key: 'episode', label: 'Episode', number: true, optional: true }],
    find: { label: 'Look it up', what: 'Shows found', needs: 'show', optional: true, run: titleChoices('show'),
      none: 'Nothing by that name. Check the spelling, or file it as typed.' },
    go: (v) => act.run('inbox', 'name', [x.path, 'episode', picked(v)?.[0] || v.show, v.season, ...opt(v.episode)]),
  });
  // Songs the library has already (music_tidy's DUPE): Keep both, or Trash it, rather than naming them.
  const dupe = (x: media.Need) => /^(Still couldn't file it: )?Already in your library/.test(x.why);
  return (
    <Widget title="Needs a look" span={wide ? 'all' : 1} kind="tidyneedslook" actions={<span class="tidycount" title={count(needs.length, 'thing')}>{needs.length}</span>}>
      <p class="muted tidyneedslead">{needs.length === 1 ? "It couldn't be placed; nothing else waits on it." : "These couldn't be placed; nothing else waits on them."}</p>
      <Rows kind="fx-rows tidytodo">
        {needs.map((x) => (
          <Row key={x.path} lead={<LibIcon kind={x.kind || 'inbox'} />} title={x.name} sub={x.why} subTone="warn"
            end={<span class="tidyneedsgo">
              {x.kind === 'music' && (dupe(x) ? <>
                <Go label="Keep both" job={job} title={`File ${x.name} beside the copy you have`} onClick={() => act.run('inbox', 'keep', [x.path])} />
                {!hostOnlyJob('inbox', 'discard') && <Go label="Trash it" job={job} title={`${x.name} goes to the Trash: the copy in your library stays`} onClick={() => act.run('inbox', 'discard', [x.path])} />}
              </> : <Go label="Name these songs…" job={job} onClick={() => album(x)} />)}
              {(x.kind === 'movies' || x.kind === 'tv') && <>
                <Go label="It's a film…" job={job} onClick={() => film(x)} />
                <Go label="It's an episode…" job={job} onClick={() => episode(x)} />
              </>}
              {act.reveal && <button class="small" onClick={() => act.reveal!(x.path)}>{showIn}</button>}
              <Go label="Leave it" job={job} title={`Leave ${x.name} where it is: it won't be filed`} onClick={() => act.run('inbox', 'leave', [x.path])} />
            </span>} />
        ))}
      </Rows>
    </Widget>
  );
}

function TodayWidget({ d, job, act, wide }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; wide?: boolean }) {
  const today = d.today || [];
  return (
    <Widget title="What I did today" span={wide ? 'all' : 1} kind="tidytoday">
      {!!today.length && <Stat value={<span class="fx-amount">{today.filter((f) => !f.undone).length}<small> {today.filter((f) => !f.undone).length === 1 ? 'download' : 'downloads'} filed</small></span>} caption="Since midnight" />}
      {today.length ? (
        <Rows kind="fx-rows tidytoday">
          {today.map((f) => (
            <Row key={f.id} lead={<LibIcon kind={f.kind} />} title={f.title}
              sub={f.undone ? 'Put back where it came from' : `${f.where} · ${(f.did || []).join(' · ')}`}
              end={<>{f.undo && !f.undone && !hostOnlyJob('inbox', 'undo') && <Go label="Undo" job={job} title={`Put ${f.title} back where it came from`} onClick={() => act.run('inbox', 'undo', [f.id])} />}<span class="muted tidywhen">{clock(f.at)}</span></>} />
          ))}
        </Rows>
      ) : <Empty>Nothing yet today.</Empty>}
    </Widget>
  );
}

/** How far along a library is, where the record can say so: songs with lyrics, videos already lean. Nothing is guessed. */
function meterOf(l: library.TidyLibrary): { share: number; words: string } | undefined {
  if (l.kind === 'music') {
    const ly = last(l, 'lyrics')?.result;
    if (!ly) return undefined;
    const has = n(ly.synced) + n(ly.plain), all = has + n(ly.none) + n(ly.not_found);
    return all ? { share: has / all, words: 'with lyrics' } : undefined;
  }
  if (l.kind === 'movies' || l.kind === 'tv') {
    const c = l.counts || {}, lean = n(c.lean), all = lean + n(c.bloated) + n(c.queued) + n(l.waiting);
    return all ? { share: lean / all, words: 'space-optimized' } : undefined;
  }
  return undefined;
}

/** What a library holds, in a few words: "13,929 songs · 520 GB". */
function factsOf(l: library.TidyLibrary): string {
  const c = l.counts || {};
  const many = l.kind === 'music' ? n(last(l, 'run')?.result?.in_library) || n(last(l, 'scan')?.result?.files)
    : l.kind === 'movies' || l.kind === 'tv' ? n(c.lean) + n(c.bloated) + n(c.queued) + n(l.waiting)
    : l.kind === 'books' ? n(last(l, 'review')?.result?.books) : 0;
  // Each figure whole (12 GB, never 12 / GB): a narrow tile breaks at the dot.
  return [many ? things(l.kind, many) : '', l.size ? size(l.size) : ''].filter(Boolean).map((f) => f.replace(/ /g, '\u00a0')).join(' · ');
}

/** The libraries side by side, each in its colour: what it holds, how far along it is, and what it waits on. A tile
 * opens its tab. It sits outside the boards: it starts no job, so it never waits on one. */
function Shelf({ d, act, review, pick }: { d: library.TidyUp; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void }) {
  return (
    <section class="tidyshelf" aria-labelledby="tidyShelfTitle">
      <h2 id="tidyShelfTitle">Your libraries</h2>
      <ul>
        {LIBRARIES.map((k) => {
          const l = lib(d, k);
          if (!l) return null;
          const todos = l.found ? todosFor(l, d, act, review, pick) : [];
          const next = todos.find((t) => t.go && !t.go.risky) || todos[0];
          const m = l.found ? meterOf(l) : undefined;
          const facts = l.found ? factsOf(l) : '';
          const pct = m ? Math.round(m.share * 100) : 0;
          return (
            <li key={k}>
              <button type="button" class={'tidytile ' + hue(looks[k].hue) + (l.found ? '' : ' away')} onClick={() => pick(k)}>
                <LibIcon kind={k} />
                <span class="tidytilename">{names[k]}</span>
                <span class="tidytilefacts">{l.found ? facts || 'Not looked at yet' : awayBecause(d, l) === 'drive' ? 'Drive not plugged in' : 'Folder not found'}</span>
                {m && <span class="tidymeter" aria-hidden="true"><span style={{ width: `${pct}%` }} /></span>}
                <span class="tidytilenext">{m && <strong>{pct}% {m.words}</strong>}{m && next && <br />}{l.found ? next ? next.title : 'Nothing to tidy' : 'Shows up again once it is back'}</span>
              </button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

/** Music's clean-up, as the steps it goes through: each one done (and when), the next, and those after. */
const MUSIC_STEPS: [string, string, string][] = [['scanned', 'scan', 'Scanned'], ['built', 'run', 'Tidy copy built'], ['swapped', 'finalize', 'Swapped in'], ['verified', 'verify', 'Every song checked'], ['freed', 'free-space', 'Old library freed']];
const STAGES = ['new', 'scanned', 'built', 'swapped', 'verified', 'freed'];
function MusicSteps({ l }: { l: library.TidyLibrary }) {
  const at = Math.max(0, STAGES.indexOf(l.stage));
  return (
    <ol class="tidysteps tidytrack" aria-label="The clean-up, step by step">
      {MUSIC_STEPS.map(([, action, label], i) => {
        const done = at > i, now = at === i, r = last(l, action);
        return (
          <li key={label} class={done ? 'done' : now ? 'now' : ''}>
            <span class="num" aria-hidden="true">{done ? <svg viewBox="0 0 24 24"><path d="M20 6 9 17l-5-5" /></svg> : i + 1}</span>
            <span class="grow"><strong>{label}</strong><span class="muted">{done ? (r ? ago(r.at) : 'Done') : now ? 'Next' : 'Later'}</span></span>
          </li>
        );
      })}
    </ol>
  );
}

/** A library's tab opens on it: its mark and colour, where it is, what it holds, and (music) how far its clean-up is. */
function LibHero({ l }: { l: library.TidyLibrary }) {
  const c = l.counts || {};
  const many = l.kind === 'music' ? n(last(l, 'run')?.result?.in_library) || n(last(l, 'scan')?.result?.files)
    : l.kind === 'movies' || l.kind === 'tv' ? n(c.lean) + n(c.bloated) + n(c.queued) + n(l.waiting)
    : l.kind === 'books' ? n(last(l, 'review')?.result?.books) || n(l.loose) : 0;
  const m = meterOf(l);
  const facts: [string, string][] = [
    ...(many ? [[lead(unit[l.kind][1]), many.toLocaleString()] as [string, string]] : []),
    ...(l.size ? [['On the drive', size(l.size)] as [string, string]] : []),
    ...(m ? [[lead(m.words), `${Math.round(m.share * 100)}%`] as [string, string]] : []),
    ...(l.freed ? [['Won back', size(l.freed)] as [string, string]] : []),
  ];
  return (
    <Widget title={<><LibIcon kind={l.kind} />{names[l.kind]}</>} span="all" kind={'tidyhero ' + hue(looks[l.kind].hue)}>
      <div class="tidyherorow">
        <span class="muted tidyfolder">{l.folder}</span>
        {!!facts.length && <dl class="tidyfacts">{facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
      </div>
      {l.kind === 'music' && <MusicSteps l={l} />}
    </Widget>
  );
}

// ------------------------------------------------------------ a library's own tab

function LibraryTab({ kind, d, job, act, review, reviewError, reloadReview, skip, toggle, pick }: { kind: string; d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; reviewError?: string; reloadReview?: () => void; skip: Set<number>; toggle: (id: number) => void; pick: (t: TidyTab) => void }) {
  const l = lib(d, kind);
  const todos = todosFor(l, d, act, review, pick);
  const scanned = !!last(l, 'scan') || !!last(l, 'review');
  const again = kind === 'books' ? (last(l, 'review') && <Go label="Review again" job={job} onClick={() => act.run('books', 'review')} />)
    : kind !== 'music' && scanned ? <Go label="Scan again" job={job} onClick={() => act.run(kind, 'scan')} /> : null;
  const extra: Todo[] = [];
  if (kind === 'music' && l.found) {
    const genres = last(l, 'genres');
    if (!genres || n(genres.result?.to_fix) > 0) extra.push({ kind: 'music', title: n(genres?.result?.to_fix) ? `${count(n(genres!.result!.to_fix), 'song')} outside your 14 genres` : 'Fold every song into one of your 14 genres', sub: '', hint: 'Looks first: you see the list before anything changes', go: { label: 'Check genres', run: () => act.run('music', 'genres'), quiet: true } });
    if ((l.stage === 'swapped' || l.stage === 'verified' || l.stage === 'freed') && !last(l, 'navidrome-cleanup')?.ok) extra.push({ kind: 'music', title: 'Tidy Navidrome after the swap', sub: '', hint: 'A full scan, and the old paths it still lists removed', go: { label: 'Tidy Navidrome', run: () => act.run('music', 'navidrome-cleanup'), quiet: true } });
    if (!last(l, 'playlists')?.ok) extra.push({ kind: 'music', title: 'A smart playlist for each genre', sub: '', hint: 'Navidrome fills them by itself as music is added', go: { label: 'Make playlists', run: () => act.run('music', 'playlists'), quiet: true } });
    // Lyrics always have a row here once checked: when, and Check again; what the check counted is behind ⓘ (the rows
    // above already say what to add or tidy). Before, a check that found nothing to tidy or add left no lyrics option anywhere.
    const lr = last(l, 'lyrics'), ly = lr?.result;
    if (lr && ly) {
      const parts = [['synced', 'time-synced'], ['plain', 'plain'], ['none', 'without lyrics'], ['not_found', "without online lyrics yet"]]
        .filter(([key]) => n(ly[key]) > 0).map(([key, words], i) => `${i ? n(ly[key]).toLocaleString() : count(n(ly[key]), 'song')} ${words}`);
      const found = n(ly.to_clean) ? `${count(n(ly.to_clean), 'song')} with two languages on one line` : 'none with two languages on one line';
      extra.push({ kind: 'lyrics', title: 'Lyrics', sub: `Checked ${ago(lr.at)}`, hint: `${parts.join(' · ') || 'No songs read yet'} · ${found}`,
        go: { label: 'Check again', run: () => act.run('music', 'lyrics', ['--check']), quiet: true } });
    }
  }
  // Episodes missing from a season (a gap in its numbering, as the scan read it): said, with nothing to press.
  const gaps = kind === 'tv' && l.found ? n(last(l, 'scan')?.result?.missing) : 0;
  if (gaps) {
    const list = (last(l, 'scan')?.result?.missing_list || []) as { show: string; season: number | null; episodes: number[] }[];
    const where = list.slice(0, 3).map((g) => `${g.show}${g.season ? ' season ' + g.season : ''}: ${g.episodes.slice(0, 6).join(', ')}${g.episodes.length > 6 ? '…' : ''}`).join(' · ');
    extra.push({ kind: 'tv', title: `${count(gaps, 'episode')} ${gaps === 1 ? 'is' : 'are'} missing from ${count(new Set(list.map((g) => g.show)).size, 'show')}`, sub: where + (list.length > 3 ? ` · and ${count(list.length - 3, 'season')} more` : '') });
  }
  // Until the download apps are handed over (that leaves a line in what was done), it's offered here.
  if ((kind === 'movies' || kind === 'tv') && l.found && !d.activity.some((a) => a.kind === 'arr')) {
    extra.push({ kind: 'inbox', title: kind === 'tv' ? 'Auto-file new TV downloads' : 'Auto-file new movie downloads', sub: "They find and download; it's renamed and filed here", go: { label: 'Turn on…', quiet: true, run: () => act.ask({ title: 'File the downloads in Library?', action: 'Turn on', lead: "Sonarr, Radarr, and Lidarr keep finding and downloading; they stop renaming files and stop moving finished downloads into the libraries. They're filed here instead, so the two never rename each other's files.", go: () => act.run('arr', 'apply') }) } });
  }
  // The tools this library needs and hasn't got (Calibre's for books, ffmpeg for films and TV), as one row.
  const tools = l.found ? toolsRow(d, act, (needs) => needs === 'all' || (toolFor[needs] || []).includes(kind)) : [];
  // With the review open below, its Apply is the one main button: Look… (which opens that review) is the quiet one here
  // (Library audit L10: two main buttons, one opening what was already open).
  const reviewOpen = kind === 'books' && !l.noCalibre && !!review;
  const rows = [...tools, ...todos.filter((t) => !t.shrink).map((t) => (reviewOpen && t.go && t.go.label === 'Look…' ? { ...t, go: { ...t.go, quiet: true } } : t)), ...extra];
  const changing = (review || []).filter((b) => !b.held && !skip.has(b.id));
  const apply = () => act.ask({
    title: `Apply the changes to ${count(changing.length, 'book')}?`, action: 'Apply',
    lead: `Calibre-Web is paused while Calibre's database is written, and started again after. ${skip.size ? count(skip.size, 'book') + ' you left alone stay as they are. ' : ''}Undo puts back what this changes.`,
    go: () => act.run('books', 'apply', skip.size ? ['--skip', [...skip].join(',')] : [], true),
  });
  const recent = d.activity.some((a) => ours(kind, a.kind));
  // Tidy, with nothing done lately: one card that says so, not "Can be tidier" and "Recently done" both empty.
  const allClear = l.found && !rows.length && !recent && kind !== 'books' && !todos.some((t) => t.shrink);
  return (
    <FolderGone.Provider value={!l.found}>
      <Gone l={l} d={d} act={act} />
      <div class="fx-board">
        {l.found && <LibHero l={l} />}
        {/* A library that's away has its notice above: no card of "Plug in its drive…" or "Nothing yet" below it (Library audit L5). */}
        {(l.found || !!rows.length) && !(allClear && !rows.length) && <Widget title="Can be tidier" span="all" kind="fx-paycheck tidyneeds" actions={again || undefined}>
          {rows.length ? <TodoRows todos={rows} job={job} /> : <Empty>{l.found ? `Your ${names[kind].toLowerCase()} ${kind === 'music' ? 'is' : 'are'} tidy. Anything new shows up here.` : 'Plug in its drive to see what could be tidier.'}</Empty>}
        </Widget>}
        {kind === 'audiobooks' && <PodcastsWidget d={d} />}
        {(kind === 'movies' || kind === 'tv') && l.found && <ShrinkWidget l={l} job={job} act={act} pace={d.settings.TIDY_TDARR_PACE} />}
        {kind === 'books' && !l.noCalibre && !review && reviewError && (
          <Widget title="The review" id="tidyReviewError" span="all" kind="fx-renewing tidyreview">
            <p class="warn" role="alert">Couldn't read the last review: {reviewError}</p>
            <div class="actions"><button class="small" onClick={reloadReview}>Try again</button></div>
          </Widget>
        )}
        {kind === 'books' && !l.noCalibre && !review && !reviewError && last(l, 'review') && (
          <Widget title="The review" span="all" kind="fx-renewing tidyreview"><Empty>Reading the last review…</Empty></Widget>
        )}
        {kind === 'books' && !l.noCalibre && review && (
          <Widget title="The review" id="tidyReview" span="all" kind="fx-renewing tidyreview" actions={!!changing.length && !reviewApplied(l) && <Go primary label={`Apply to ${count(changing.length, 'book')}…`} job={job} onClick={apply} />}>
            {reviewApplied(l) ? (
              <Empty>Applied {ago(last(l, 'apply')!.at)}: the books in it were changed. <strong>Review again</strong> to see whether anything is left.</Empty>
            ) : review.length ? (
              <Rows kind="tidybooks">
                {review.map((b) => <BookRow key={b.id} b={b} on={!b.held && !skip.has(b.id)} toggle={() => toggle(b.id)} cover={act.cover} />)}
              </Rows>
            ) : <Empty>Every book already looks tidy.</Empty>}
            {reviewApplied(l) && <div class="actions">{hostOnlyJob('books', 'undo') ? <OnHost what="Undo the last apply" /> : <Go label="Undo the last apply" job={job} onClick={() => act.ask({ title: 'Undo the last apply?', action: 'Undo', lead: 'Puts back the titles, series, tags, and covers it changed.', go: () => act.run('books', 'undo', [], true) })} />}</div>}
          </Widget>
        )}
        {/* Films and TV pair Genres with Space (lean, could shrink, with Tdarr); elsewhere the space is the header's
            (On the drive, Won back), so Genres takes the row rather than sit beside a card of one figure. */}
        {kind in genreAsk && !l.noCalibre && <GenresWidget d={d} job={job} act={act} only={kind} span={kind === 'movies' || kind === 'tv' ? 1 : 'all'} />}
        {(kind === 'movies' || kind === 'tv') && <SpaceWidget l={l} d={d} />}
        {/* Only with something in it: no card of "Nothing yet" (Library audit L13). */}
        {!allClear && recent && <DoneWidget d={d} job={job} act={act} kind={kind} />}
        {allClear && <Widget title="All clear" span="all" kind="fx-renewing tidyclear"><Empty>{`Your ${names[kind].toLowerCase()} ${kind === 'music' ? 'is' : 'are'} tidy, and nothing was done lately. Anything new shows up here.`}</Empty></Widget>}
      </div>
    </FolderGone.Provider>
  );
}

// ------------------------------------------------------------ the screen

export interface TidyProps {
  d: library.TidyUp | null;
  /** Files dropped on Library or chosen with Choose files…, waiting to be organized. */
  staged?: app.TidyStaged[];
  /** The job holding the lock, as last followed (a job this window didn't start). */
  running?: library.TidyRunning | null;
  /** That job was asked to stop: when it took the lock, so a job after it isn't shown stopping. */
  stoppingElsewhere?: string;
  error?: string;
  tab: TidyTab;
  pick: (t: TidyTab) => void;
  job: TidyJob | null;
  closeJob: () => void;
  act: TidyActions;
  review: library.TidyBook[] | null;
  /** Why the review couldn't be read, when it couldn't. */
  reviewError?: string;
  skip: Set<number>;
  toggle: (id: number) => void;
  /** Reads Tidy Up's record again (Try again when it couldn't be read). */
  reload?: () => void;
  /** Reads the books' review again. */
  reloadReview?: () => void;
  /** Where should your libraries live? is open (Change where your libraries live…, or Choose folder…). */
  placing?: boolean;
}

/** A tab kept from before (New downloads, Lyrics) opens where those things are now. */
export const tabNow = (t: string): TidyTab => (t === 'inbox' ? 'overview' : t === 'lyrics' ? 'music' : ((['overview', ...LIBRARIES] as string[]).includes(t) ? t as TidyTab : 'overview'));

/** The library a job is about (the owner, Nov 29: Adding lyrics never on TV): its own kind, or for Organize the
 * library it files into; the inbox's are Overview's. */
export function mediaTypeOf(job: { kind: string; action: string; args?: string[] }): string {
  if ((LIBRARIES as readonly string[]).includes(job.kind)) return job.kind;
  const into = job.args?.[0] || '';
  return job.kind === 'inbox' && job.action === 'organize' && (LIBRARIES as readonly string[]).includes(into) ? into : 'inbox';
}

/** A job running while another tab shows: one slim bar at the bottom, with Pause, Stop and the way to its tab. */
function JobBar({ job, stop, open }: { job: TidyJob; stop: (pause?: boolean) => void; open: () => void }) {
  const far = howFar(job.progress);
  return (
    <div class="jobbar" role="status" aria-label={`${job.title}${far ? ': ' + far : ''}`}>
      <span class="jobbarname">{job.title}</span>
      {far && <span class="jobfar">{far}</span>}
      <span class="jobacts">
        {job.stopping ? <button type="button" class="small" disabled>Stopping…</button> : <>
          <button type="button" class="small" onClick={() => stop(true)}>Pause</button>
          <button type="button" class="small" onClick={() => stop(false)}>Stop</button></>}
        <button type="button" class="linkbtn" onClick={open}>Open {names[mediaTypeOf(job)] === 'Downloads' ? 'Inbox' : names[mediaTypeOf(job)]} →</button>
      </span>
    </div>
  );
}

const kindName = (k: string) => (k === 'auto' ? 'Each where it belongs' : names[k] || k);

/** What was dropped on Library (or chosen), waiting: each with its size and × , the library it goes to, and
 * Organize N files, the page's one main button while it shows. Dropped on another library's tab, it says so with
 * Switch to <Type>. */
function StagingCard({ staged, tab, act, job }: { staged: app.TidyStaged[]; tab: TidyTab; act: TidyActions; job: TidyJob | null }) {
  const counts = new Map<string, number>();
  for (const f of staged) if (f.kind) counts.set(f.kind, (counts.get(f.kind) || 0) + 1);
  const looks = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  const guess = looks.length === 1 ? looks[0][0] : looks.length ? 'auto' : '';
  const onLib = (LIBRARIES as readonly string[]).includes(tab);
  const [lib, setLib] = useState(onLib ? tab : guess || 'auto');
  // A new tab, or other files, start from where they look like they go.
  useEffect(() => { setLib(onLib ? tab : guess || 'auto'); }, [tab, guess]);
  const odd = onLib && lib === tab && guess && guess !== 'auto' && guess !== tab;
  const n = staged.length;
  return (
    <Card kind="tidystaging" id="tidyStaging">
      <div class="jobtop"><h2 class="jobhead">{count(n, 'file')} to organize</h2>
        <span class="jobacts">{act.choose && <button type="button" class="small" onClick={act.choose}>Choose files…</button>}</span></div>
      <ul class="stagelist">{staged.map((f) => (
        <li key={f.id}>
          <span class="stagename" title={f.name}>{f.name}</span>
          <span class="muted stagesize">{f.size ? size(f.size) : ''}{f.kind ? ` · ${names[f.kind]}` : ' · not media'}</span>
          {act.unstage && <button type="button" class="iconbtn jobclose" aria-label={`Take ${f.name} off`} title="Take it off" onClick={() => act.unstage!(f.id)}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg></button>}
        </li>
      ))}</ul>
      {odd && <p class="stagenudge">{n === 1 ? 'It looks like' : 'They look like'} {names[guess].toLowerCase()}, not {names[tab].toLowerCase()}. <button type="button" class="small" onClick={() => setLib(guess)}>Switch to {names[guess]}</button></p>}
      <div class="stagego">
        <label>Into <select value={lib} onChange={(e) => setLib((e.target as HTMLSelectElement).value)}>
          {[...LIBRARIES, 'auto'].map((k) => <option key={k} value={k}>{kindName(k)}</option>)}</select></label>
        <button type="button" class="primary small" disabled={busy(job) || !act.organize} onClick={() => act.organize!(lib, staged.map((f) => f.id))}>Organize {count(n, 'file')}</button>
      </div>
      <p class="muted stagehow">Moved into the library, renamed and tagged as a download is, with Undo in What I did today.</p>
    </Card>
  );
}

export function TidyScreen(p: TidyProps) {
  const { d, job, act } = p;
  const [folders, setFolders] = useState(false);
  const tab = tabNow(p.tab);
  const waiting = d ? needsFor(d, act, p.review, p.pick).filter((t) => t.go && !t.away).length : 0;
  // A job this window didn't start holds the lock: followed as it goes (screens/tidy.ts asks every few seconds).
  const other = job && !job.ended ? null : (p.running ? p.running.lock : d?.lock) || null;
  const say = !d ? '' : (d.freed ? `${size(d.freed)} won back so far · ` : '') + (waiting ? `${count(waiting, 'thing')} ${waiting === 1 ? 'needs' : 'need'} your OK` : 'Everything is tidy');
  const staged = p.staged || [];
  // One main button on the page (the owner, Nov 29): Organize N files while files wait, else the tab's next step.
  // Tidy up now, the screen's standing action, is a secondary button beside Folders and when….
  const organizing = staged.length > 0;
  const jobHere = !!job && (tab === 'overview' || tab === mediaTypeOf(job));
  return (
    <>
      <div class="row header">
        <div><h1>Library</h1><p class="lead">{say || 'Your music, films, TV, books, and audiobooks: sorted, tagged, and lean'}</p></div>
        <div class="toolbar tidytools">
          {act.choose && !organizing && <button type="button" class="btn" title="Or drop files on Library" onClick={act.choose}>Choose files…</button>}
          <button type="button" class={'btn tidyfoldersbtn' + (folders ? ' on' : '')} aria-expanded={folders} title="The folders watched, and when they're tidied" onClick={() => setFolders(!folders)}>Folders and when…</button>
          {d && <Elsewhere.Provider value={other ? jobTitle(other.kind, other.action, other.flags || []) : ''}><Go label="Tidy up now" job={job} onClick={() => act.run('inbox', 'scan', ['--apply'])} /></Elsewhere.Provider>}
        </div>
      </div>
      <div class="tidytabs"><Segmented label="Library's sections" value={tab} pick={(v) => p.pick(v as TidyTab)} options={[['overview', 'Inbox'], ...LIBRARIES.map((k): [string, string] => [k, names[k]])]} /></div>
      {other && <RunningCard lock={other} now={p.running?.lock ? p.running.now : undefined} stop={() => p.act.stopElsewhere(other)} stopping={p.stoppingElsewhere === other.start} />}
      {d?.stale && !other && !job && (() => {
        const c = carryOn(d.stale, d, act, p.pick);
        return <Card kind="notice" id="tidyStale"><strong>{jobTitle(d.stale.kind, d.stale.action, staleFlags(d.stale))}: stopped part-way</strong><span class="muted">{!never(d.stale.start) && <>Started {startedText(d.stale.start)}. </>}{'say' in c ? c.say : <>It can pick up where it left off. <button class="small" onClick={c.run}>{c.label}</button></>}</span></Card>;
      })()}
      {job && job.kind === 'inbox' && job.action === 'scan' && tab === 'overview' && <InboxBar job={job} stop={act.stop} done={p.closeJob} copy={act.copy}
        review={() => document.querySelector('#tidy .tidyneedslook')?.scrollIntoView({ block: 'start', behavior: 'smooth' })} />}
      {organizing && <StagingCard staged={staged} tab={tab} act={act} job={job} />}
      {job && !(job.kind === 'inbox' && job.action === 'scan') && jobHere && <Demoted.Provider value={organizing}><JobPanel job={job} stop={act.stop} done={p.closeJob} fix={installFix(job, p.d, act)} settings={act.settings} copy={act.copy}
        // A job that asked first (a swap, an apply) is tried again from its own button, which asks again.
        again={job.yes ? undefined : () => act.run(job.kind, job.action, job.args || [])} /></Demoted.Provider>}
      {p.error && !d && <Card kind="notice" id="tidyError" role="alert"><strong>Library's record couldn't be read</strong><span class="muted">{p.error}. Nothing in your libraries changed. <button class="small" onClick={p.reload}>Try again</button></span></Card>}
      {!d ? (!p.error && <Empty>Reading…</Empty>) : (
        <Elsewhere.Provider value={other ? jobTitle(other.kind, other.action, other.flags || []) : ''}>
          <Demoted.Provider value={organizing || (!!job && stateOf(job) === 'paused')}><div class="finbody tidybody tidydrop">
            {tab === 'overview' ? <Overview d={d} job={job} act={act} review={p.review} pick={p.pick} placing={p.placing} folders={folders} />
              : <LibraryTab kind={tab} d={d} job={job} act={act} review={p.review} reviewError={p.reviewError} reloadReview={p.reloadReview} skip={p.skip} toggle={p.toggle} pick={p.pick} />}
          </div></Demoted.Provider>
        </Elsewhere.Provider>
      )}
      {job && !job.ended && !jobHere && <JobBar job={job} stop={act.stop} open={() => p.pick(mediaTypeOf(job) === 'inbox' ? 'overview' : mediaTypeOf(job) as TidyTab)} />}
    </>
  );
}

function TidyMenu({ tab, pick, d }: { tab: TidyTab; pick: (t: TidyTab) => void; d: library.TidyUp | null }) {
  const here = tabNow(tab);
  const dr = d?.drive;
  const item = (key: TidyTab, label: string, icon: string, n?: number) => (
    <li key={key}>
      <button type="button" class={'finmenuitem tidymenuitem' + (here === key ? ' on' : '')} data-tab={key} aria-current={here === key ? 'page' : undefined} onClick={() => pick(key)}>
        <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={icon} /></svg><span>{label}</span>{!!n && <span class="count">{n}</span>}
      </button>
    </li>
  );
  return (
    <>
      <ul class="finmenu tidymenu" aria-label="Library">
        {item('overview', 'Overview', 'M3 3h7v7H3zM14 3h7v7h-7zM14 14h7v7h-7zM3 14h7v7H3z', (d?.needs || []).length || undefined)}
        {LIBRARIES.map((k) => item(k, names[k], looks[k].icon))}
      </ul>
      {dr && <div class="tidynavdrives">
        <p class="fx-caption">Drives</p>
        <div class="tidydriveline" title={`${size(dr.free)} free of ${size(dr.total)}`}>
          <span class="tidydrivename"><span>{dr.name || thisMachine}</span><span class="muted">{size(dr.free)} free</span></span>
          <span class="tidydrivebar" aria-hidden="true"><span style={{ width: `${dr.total ? Math.round((1 - dr.free / dr.total) * 100) : 0}%` }} /></span>
        </div>
      </div>}
    </>
  );
}

/** Tidy Up's menu, into the sidebar (index.html's #tidyMenu); the sidebar shows it only while Tidy Up does. */
export function mountTidyMenu(el: Element, props: { tab: TidyTab; pick: (t: TidyTab) => void; d: library.TidyUp | null }) { render(<TidyMenu {...props} />, el); }

/** Draws the screen into its box. */
export function mountTidy(el: Element, props: TidyProps) { render(<TidyScreen {...props} />, el); }
/** Draws the question sheet (closed until asked). */
export function mountTidySheet(el: Element, c: TidyConfirm | null, close: () => void) { render(<ConfirmSheet c={c} close={close} />, el); }
