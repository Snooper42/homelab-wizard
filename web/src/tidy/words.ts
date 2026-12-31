// The Library screen's words and figures, worked out from Tidy Up's record: no drawing here.
import type { TidyJob, TidyTab } from './types';
import { dayText } from '../format';

export const names: Record<string, string> = { music: 'Music', books: 'Books', movies: 'Movies', tv: 'TV', audiobooks: 'Audiobooks', comics: 'Comics', games: 'Games', podcasts: 'Podcasts', requests: 'Requests', inbox: 'Downloads', scrubber: 'Leftovers', tdarr: 'Tdarr', arr: 'Downloads' };
/** What each job is called while it runs: "Scanning your films". */
const titles: Record<string, string> = {
  'music scan': 'Scanning your music', 'music run': 'Tidying your music', 'music finalize': 'Swapping in your cleaned library',
  'music verify': 'Checking nothing went missing', 'music free-space': 'Freeing the space', 'music undo': 'Putting the old library back',
  'music navidrome-cleanup': 'Tidying Navidrome', 'music playlists': 'Making playlists', 'music explicit': 'Finding clean albums', 'music cleanup': 'Looking for what is untidy', 'music lyrics': 'Adding lyrics',
  'music genres': 'Checking genres', 'music genre-counts': 'Counting your genres', 'movies genre-counts': "Counting your films' genres", 'tv genre-counts': "Counting your shows' genres", 'books genre-counts': "Counting your books' genres", 'books review': 'Reviewing your books', 'books apply': 'Tidying your books', 'books undo': 'Undoing the last apply', 'books build': 'Making your Calibre library', 'inbox undo': 'Putting it back', 'inbox name': 'Filing it as you named it', 'inbox leave': 'Leaving it be',
  'movies scan': 'Scanning your films', 'movies run': 'Handing films to Tdarr', 'movies collect': "Collecting Tdarr's work",
  'tv scan': 'Scanning your TV', 'movies dedupe': 'Removing the extra copies', 'movies leftovers': 'Keeping the originals', 'tv leftovers': 'Keeping the originals', 'trash restore': 'Putting it back', 'movies letgo': 'Letting films go', 'tv letgo': 'Letting shows go', 'movies posters': 'Asking Jellyfin for posters', 'tv posters': 'Asking Jellyfin for posters', 'tv dedupe': 'Removing the extra copies', 'tv run': 'Handing episodes to Tdarr', 'tv collect': "Collecting Tdarr's work",
  'audiobooks scan': 'Scanning your audiobooks', 'audiobooks run': 'Merging your audiobooks', 'audiobooks match': 'Matching your audiobooks', 'audiobooks undo': 'Putting the books back',
  'comics scan': 'Checking your comics against Comic Vine', 'comics file': 'Filing your comics', 'comics undo': 'Putting the comics back', 'games scan': 'Checking your games', 'games file': 'Filing your games', 'games undo': 'Putting the games back', 'games bios': 'Adding BIOS files', 'podcasts tend': 'Catching up the podcasts', 'podcasts status': 'Looking at the podcasts',
  'inbox scan': 'Checking Downloads', 'scrubber scan': 'Sweeping up leftovers', 'music delete-backup': 'Removing the old backup', 'install ffmpeg': 'Getting ffmpeg', 'install python': 'Getting Python', 'tdarr setup': 'Setting up Tdarr', 'arr apply': 'Handing the downloads over',
};
/** A job's name in words, never its command ("free-space"): for its panel, the lock's card, and one that stopped part-way. */
export function jobTitle(kind: string, action: string, args: string[] = []): string {
  if (kind === 'music' && action === 'lyrics' && args.includes('--tidy')) return 'Tidying lyrics';
  if (kind === 'music' && action === 'explicit' && args.includes('--apply')) return 'Swapping clean albums';
  if (kind === 'fix') return action === 'look' ? 'Checking your libraries' : action === 'undo' || action === 'untry' ? 'Putting it back' : action === 'try' ? 'Trying one' : 'Tidying up';
  if (kind === 'music' && action === 'cleanup' && args.includes('--apply')) return ({ twice: 'Removing copies', artists: 'Renaming artists', albums: 'Renaming albums' } as Record<string, string>)[args[0]] || 'Putting music in its place';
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
export const n = (v: unknown) => (typeof v === 'number' ? v : Number(v) || 0);
export const count = (v: number, one: string, many = one + 's') => `${v.toLocaleString()} ${v === 1 ? one : many}`;
export const lib = (d: library.TidyUp, kind: string) => d.libraries.find((l) => l.kind === kind)!;
export const last = (l: library.TidyLibrary, action: string) => l.last?.[action];
export const busy = (job: TidyJob | null) => !!job && !job.ended;
/** The books' last review was applied (and not undone since): its list is what was changed, not what could be. */
export function reviewApplied(l: library.TidyLibrary) {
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

/** Why a library's folder isn't there: its drive unplugged (the drive check is failing and the folder is on it), or the
 * folder itself gone from a drive that's plugged in (moved or renamed). Library said "its drive isn't plugged in" of
 * both, beside the drive's own card saying it was (Library audit L3). */
export function awayBecause(d: library.TidyUp, l: { folder: string }): 'drive' | 'folder' {
  const drive = d.checks.find((c) => c.id === 'drive' && !c.ok);
  const root = (drive?.note?.replace(/ isn't there$/, '') || '').replace(/[\\/]$/, '');
  return root && (l.folder === root || l.folder.startsWith(root + '/') || l.folder.startsWith(root + '\\')) ? 'drive' : 'folder';
}

export const LIBRARIES = ['music', 'movies', 'tv', 'books', 'audiobooks', 'comics'] as const;
/** The libraries this homelab has, less those hidden: every one, but a Mac older than this window (one the mirror draws)
 * sends five, without comics. */
export const present = (d: library.TidyUp | null) => LIBRARIES.filter((k) => !d || d.libraries.some((l) => l.kind === k && !l.hidden));
/** Library's sections: the libraries, then Games (RomM's ROMs) and Podcasts (Audiobookshelf's), each its own kind. */
export const SECTIONS = [...LIBRARIES, 'games', 'podcasts'] as const;
/** Games' or Podcasts' folder as the Mac reads it: none from a Mac older than the section. */
const extra = (d: library.TidyUp, k: string): { folder: string; found: boolean; notSetUp?: boolean; hidden?: boolean } | undefined =>
  (k === 'games' ? d.games : k === 'podcasts' ? d.podcastsFolder : undefined) || undefined;
/** The sections Library lists: the libraries present, and Games and Podcasts once the Mac reads them, less those hidden. */
export const shown = (d: library.TidyUp | null): TidyTab[] => [...present(d), ...(['games', 'podcasts'] as const).filter((k) => d && extra(d, k) && !extra(d, k)!.hidden)];
/** The sections hidden (TIDY_HIDDEN), for Show. */
export const hiddenOf = (d: library.TidyUp | null): string[] => (d ? SECTIONS.filter((k) => (k === 'games' || k === 'podcasts' ? !!extra(d, k)?.hidden : d.libraries.some((l) => l.kind === k && l.hidden))) : []);
/** A section's folder, found or not: a library's, Games' or Podcasts'. */
export const folderOf = (d: library.TidyUp, k: string): { folder: string; found: boolean; notSetUp?: boolean; inUse?: string } | undefined => (k === 'games' || k === 'podcasts' ? extra(d, k) : lib(d, k));
/** Where a section stands when its folder isn't there, in two or three words; '' when it is. Never Not set up for a
 * library whose drive is away or that ever ran (internal/library's notSetUp): its files aren't taken as gone. */
export function standing(d: library.TidyUp, k: string): '' | 'Not set up' | 'Drive not plugged in' | 'Folder not found' {
  const l = folderOf(d, k);
  if (!l || l.found) return '';
  if (l.notSetUp) return 'Not set up';
  return awayBecause(d, l) === 'drive' ? 'Drive not plugged in' : 'Folder not found';
}
/** The libraries files dropped on Library are organized into: every one but comics, which the scan files. */
export const ORGANIZED: readonly string[] = ['music', 'movies', 'tv', 'books', 'audiobooks'];

export const unit: Record<string, [string, string]> = { games: ['game', 'games'], movies: ['film', 'films'], tv: ['episode', 'episodes'], books: ['book', 'books'], audiobooks: ['audiobook', 'audiobooks'], music: ['song', 'songs'], comics: ['comic', 'comics'], podcasts: ['podcast', 'podcasts'] };
export const things = (kind: string, v: number) => count(v, unit[kind][0], unit[kind][1]);
export const lead = (s: string) => s[0].toUpperCase() + s.slice(1);

/** Whether the last look at Tdarr's work couldn't reach it (paused on battery, or stopped). */
export function tdarrAway(l: library.TidyLibrary): boolean {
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

export function factsOf(l: library.TidyLibrary): string {
  const c = l.counts || {};
  const many = l.kind === 'music' ? n(last(l, 'run')?.result?.in_library) || n(last(l, 'scan')?.result?.files)
    : l.kind === 'movies' || l.kind === 'tv' ? n(c.lean) + n(c.bloated) + n(c.queued) + n(l.waiting)
    : l.kind === 'books' ? n(last(l, 'review')?.result?.books)
    : l.kind === 'comics' ? n(last(l, 'scan')?.result?.files)
    // Audiobooks' scan: those in many files (to merge) and those one file each already.
    : l.kind === 'audiobooks' ? n(last(l, 'scan')?.result?.books) + n(last(l, 'scan')?.result?.whole) : 0;
  // Each figure whole (12 GB, never 12 / GB): a narrow tile breaks at the dot.
  return [many ? things(l.kind, many) : '', l.size ? size(l.size) : ''].filter(Boolean).map((f) => f.replace(/ /g, '\u00a0')).join(' · ');
}

/** A tab kept from before (New downloads, Lyrics) opens where those things are now. */
export const tabNow = (t: string): TidyTab => (t === 'inbox' ? 'overview' : t === 'lyrics' ? 'music' : ((['overview', 'requests', ...SECTIONS] as string[]).includes(t) ? t as TidyTab : 'overview'));

/** The library a job is about (Adding lyrics is never on TV): its own kind, or for Organize the
 * library it files into; the inbox's are Overview's. */
export function mediaTypeOf(job: { kind: string; action: string; args?: string[] }): string {
  if ((LIBRARIES as readonly string[]).includes(job.kind) || job.kind === 'podcasts' || job.kind === 'games') return job.kind;
  const into = job.args?.[0] || '';
  return job.kind === 'inbox' && job.action === 'organize' && (LIBRARIES as readonly string[]).includes(into) ? into : 'inbox';
}

/** The day of a time, as a heading says it: Today, Yesterday, or Fri, Dec 18 (with its year when that isn't this one). */
export function dayName(at: string, now = new Date()): string {
  const d = new Date(at), from = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((from(now) - from(d)) / 86400e3);
  if (days === 0) return 'Today';
  if (days === 1) return 'Yesterday';
  return dayText(d, { weekday: 'short', month: 'short', day: 'numeric', ...(d.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' }) });
}

/** A line of what went wrong, not of something done: by its own word, or for a line kept before lines said so, by its words. */
export const wrong = (a: media.Activity) => !!a.warn || (!a.action && !a.undo && /\b(can't|couldn't|stopped|full|missing)\b/i.test(a.text) && !/\bnothing went missing\b/i.test(a.text));

/** A problem's line in two: what is wrong, and what to do about it, which is its small print. */
export function inTwo(text: string): [string, string] {
  const at = text.search(/[:.] [A-Z\u2018\u201ca-z]/);
  return at > 0 && at < 90 ? [text.slice(0, at), text.slice(at + 2, at + 3).toUpperCase() + text.slice(at + 3).replace(/\.$/, '')] : [text.replace(/\.$/, ''), ''];
}

export interface DoneRow { a: media.Activity; i: number; times: number; subs: string[]; freed: number }
/** Recently done without repeats, newest first: the same thing done again the same day is one line, with how many times,
 * what each said (for its hover) and what they freed together. */
export function doneRows(items: { a: media.Activity; i: number }[]): DoneRow[] {
  const out: DoneRow[] = [], at = new Map<string, DoneRow>();
  for (const { a, i } of items) {
    const key = [dayName(a.at), a.kind, a.text].join('\n'), had = at.get(key);
    if (had) {
      had.times++;
      had.freed += a.freed || 0;
      if (a.sub) had.subs.push(a.sub);
      continue;
    }
    const row = { a, i, times: 1, subs: a.sub ? [a.sub] : [], freed: a.freed || 0 };
    at.set(key, row);
    out.push(row);
  }
  return out;
}

/** What a film's file name says of its picture and sound: "4K · Blu-ray · TrueHD Atmos"; "" when it says nothing. */
export function filmWords(name: string): string {
  const has = (r: string) => new RegExp(`(^|[^a-z0-9])(${r})(?![a-z0-9])`, 'i').test(name);
  const sound = has('true-?hd([ ._]?\\d[ ._]\\d)?') ? 'TrueHD' : has('dts-?(hd|x)') ? 'DTS-HD' : has('dts') ? 'DTS' : has('(ddp|dd\\+|e-?ac-?3)a?([ ._]?\\d[ ._]\\d)?') ? 'Dolby Digital Plus' : '';
  return [
    has('2160p|4k') ? '4K' : has('1080p') ? '1080p' : has('720p') ? '720p' : has('480p|576p') ? 'SD' : '',
    has('remux') ? 'Blu-ray remux' : has('blu-?ray|bd-?rip|br-?rip') ? 'Blu-ray' : has('web-?(dl|rip)') ? 'Web' : '',
    has('dv|dovi|dolby[ ._-]?vision') ? 'Dolby Vision' : has('hdr(10(\\+|plus)?)?') ? 'HDR' : '',
    [sound, has('atmos') ? 'Atmos' : ''].filter(Boolean).join(' '),
  ].filter(Boolean).join(' · ');
}

/** Words joined with dots that break between them, never inside one. */
export const phrases = (all: (string | false | null)[]) => all.filter((x) => x).map((x) => (x as string).replace(/ /g, '\u00a0')).join('\u00a0· ');
