// What a finished job's card says, apart from its drawing so it can be checked under Node
// (app/preview/jobwords.mjs): one headline of what changed, its figures (behind ⓘ), the real problems in plain words with
// the button each asks for, and never the wrapper a failure arrives in ("stopped with an error: the log says why").

export type Tone = 'ok' | 'warn' | 'bad' | '';
export interface Line { tone: Tone; text: string }
export interface JobLike {
  title: string;
  kind: string;
  action: string;
  lines: Line[];
  result?: Record<string, any>;
  ended?: { ok: boolean; why?: string };
  stopping?: boolean;
  progress?: { done: number; total: number; label: string; note?: string };
}

export type JobState = 'running' | 'stopping' | 'done' | 'failed' | 'paused';

/** The card's state: stopped by a Stop press is paused, never a failure. */
export const stateOf = (j: JobLike): JobState => (!j.ended ? (j.stopping ? 'stopping' : 'running') : j.ended.ok ? 'done' : j.stopping ? 'paused' : 'failed');

/** A wrapper that says nothing of its own: the job's lines say what happened. */
const wrapper = /stopped with an error|the log says (why|which|where)|^exit status \d+$/i;
export const isWrapper = (s?: string) => !s || wrapper.test(s);

const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** Plain words for a line: no lyrics-site name, no "the log says which", no chain of colons, no command to type. */
export function plain(text: string): string {
  let s = text.trim()
    .replace(/:?\s*the log says (why|which|where)\.?$/i, '')
    .replace(/\bLRCLIB\b/g, 'the lyrics site')
    .replace(/:?\s*run (it|the same command) again( later)?\.?$/i, '');
  const parts = s.split(/:\s+/);
  // "Couldn't tell Navidrome about x: no admin login: put a … in Settings › Navidrome" is what happened, then what to do.
  // Only a chain: a message already in sentences ("ffmpeg and ffprobe: Not installed. Install gets …") keeps its words.
  if (parts.length >= 3 && !/\.\s/.test(s)) s = parts[0] + '. ' + upper(parts[parts.length - 1]);
  s = s.trim();
  // A sentence starts with a capital, but a tool's own name keeps its own case (ffmpeg, beets, qBittorrent).
  if (!/^(ffmpeg|ffprobe|beets|qbittorrent|yt-dlp|kopia|calibre|exiftool)\b/i.test(s)) s = upper(s);
  return s && !/[.!?]$/.test(s) ? s + '.' : s;
}

/** Why a job didn't finish, said once: its own last failing line, else what it ended with, else plainly. */
export function causeOf(j: JobLike): string {
  const bad = [...j.lines].reverse().find((l) => l.tone === 'bad' && !isWrapper(l.text));
  if (bad) return plain(bad.text);
  if (!isWrapper(j.ended?.why)) return plain(j.ended!.why!);
  return 'It stopped before it finished.';
}

/** A figure the job counted: "13,933 checked". */
export interface Chip { n: number; words: string; title?: string }

const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
/** Bytes as words.ts' size() reads them (41 GB, 1.5 TB), kept here so this file checks under Node on its own. */
const gb = (v: number) => {
  let f = v, i = 0;
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
  while (f >= 1000 && i < units.length - 1) { f /= 1000; i++; }
  if (i === 0) return `${Math.trunc(f)} bytes`;
  if (f >= 100) return `${Math.round(f)} ${units[i]}`;
  const tenths = Math.round(f * 10);
  return `${tenths % 10 ? (tenths / 10).toFixed(1) : tenths / 10} ${units[i]}`;
};
const count = (n: number, one: string, many = one + 's') => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

/** The headline of a finished job, what it changed; and its figures. */
export function summary(j: JobLike): { headline: string; chips: Chip[] } {
  const r = j.result || {};
  if (j.action === 'lyrics' && !r.check && !r.tidy && typeof r.songs === 'number') {
    const upgraded = num(r.upgraded), added = num(r.added);
    const headline = upgraded ? `Lyrics updated — ${count(upgraded, 'song')} upgraded to synced lyrics${added ? `, ${added.toLocaleString('en-US')} added` : ''}`
      : added ? `Lyrics added to ${count(added, 'song')}` : 'Lyrics checked — nothing new to add';
    const chips: Chip[] = ([[num(r.songs), 'checked'], [num(r.synced), 'synced'], [num(r.plain), 'plain'], [num(r.instrumental), 'instrumental'],
      [num(r.not_found), 'no online match'], [num(r.untagged), 'without a title tag']] as [number, string][])
      .filter(([n]) => n > 0).map(([n, words]) => ({ n, words }));
    return { headline, chips };
  }
  // A film or TV scan (the owner, Dec 21: "Reading: 495 done", and "Could free: about 0 bytes" beside "18 to shrink"):
  // what could shrink and about how much, behind ⓘ why and what else it found. Not the files it read: that count takes
  // in extras and Decypharr's links, so it never matched the page's episodes; the missing episodes have their own fold.
  if (j.action === 'scan' && (j.kind === 'movies' || j.kind === 'tv') && typeof r.files === 'number') {
    const bloated = num(r.bloated), saving = num(r.saving);
    const headline = bloated ? `Scanned: ${count(bloated, 'video')} could shrink${saving ? `, about ${gb(saving)}` : ''}` : 'Scanned: nothing to shrink';
    const why: Record<string, number> = {};
    for (const [k, v] of Object.entries((r.reasons || {}) as Record<string, number>)) {
      const words = /^video is /.test(k) ? `with ${k.slice(9)} video` : /extra audio track/.test(k) ? 'with extra audio tracks' : /lossless audio/.test(k) ? 'with lossless audio' : k;
      why[words] = (why[words] || 0) + num(v);
    }
    const chips: Chip[] = [...Object.entries(why).sort((a, b) => b[1] - a[1]), [num(r.duplicates) && 'twice in the library', num(r.duplicates)], ['unreadable', num(r.unreadable)]]
      .filter(([w, n]) => w && (n as number) > 0).map(([words, n]) => ({ n: n as number, words: words as string }));
    return { headline, chips };
  }
  // Any other job: its last done line is the headline; each counted note ("1,826 aren't …") a chip.
  const ok = [...j.lines].reverse().find((l) => l.tone === 'ok');
  const chips: Chip[] = [];
  for (const l of j.lines) {
    if (l.tone !== '') continue;
    const m = l.text.trim().match(/^([\d,]+)\s+(.+)$/);
    if (!m) continue;
    // A chip's words stay as the line has them (lower case), without the lyrics site's name or a pointer to the log.
    const words = m[2].replace(/\bLRCLIB\b/g, 'the lyrics site').replace(/:?\s*the log says (why|which|where)\.?$/i, '').replace(/\.$/, '').trim();
    chips.push({ n: Number(m[1].replace(/,/g, '')), words: words.length > 32 ? words.split(/[:,;(]/)[0].trim() : words, title: words });
  }
  // A done line that says nothing of its own ("Done") gives way to the job's name.
  const said = ok && !/^done\.?$/i.test(ok.text.trim()) ? plain(ok.text).replace(/\.$/, '') : '';
  return { headline: said || `${j.title}: done`, chips };
}

/** A problem worth a panel of its own, and the button it asks for. */
export interface Problem { text: string; tone: 'warn' | 'bad'; retry?: number; settings?: { name: string; keys?: string[] } }

/** Settings a line points at ("… in Settings › Navidrome"), with the keys to open it at. */
const settingsKeys: Record<string, string[]> = { Navidrome: ['NAVIDROME_ADMIN_USER', 'NAVIDROME_ADMIN_PASSWORD'], Jellyfin: ['JELLYFIN_API_KEY'], 'Comic Vine': ['COMICVINE_API_KEY'] };
const settingsIn = (text: string): Problem['settings'] => { const s = text.match(/Settings › ([A-Z][\w-]*(?: [A-Z][\w-]*)?)/); return s ? { name: s[1], keys: settingsKeys[s[1]] } : undefined; };
/** The setting that puts a failed job right, when its own last line names one it can open at. */
export const causeSetting = (j: JobLike) => { const s = settingsIn(causeOf(j)); return s?.keys ? s : undefined; };

/** The real problems of a finished job (warnings and failures), each once, with Retry N or Open X settings →. */
export function problems(j: JobLike): Problem[] {
  const out: Problem[] = [];
  const seen = new Set<string>();
  const cause = stateOf(j) === 'failed' ? causeOf(j) : '';
  for (const l of j.lines) {
    if (l.tone !== 'warn' && l.tone !== 'bad') continue;
    if (isWrapper(l.text)) continue;
    const text = plain(l.text);
    if (text === cause || seen.has(text)) continue; // the cause is the headline: never twice
    seen.add(text);
    const p: Problem = { text, tone: l.tone };
    const again = l.text.match(/\bfor ([\d,]+) (songs?|files?|books?|albums?)\b[^]*\b(again|later)\b/i);
    if (again) p.retry = Number(again[1].replace(/,/g, ''));
    const s = settingsIn(l.text);
    if (s) p.settings = s;
    out.push(p);
  }
  return out;
}

/** A stopped job's one line: what it was doing, how far it got, and that it picks up from there. */
export function pausedLine(j: JobLike): string {
  const what = j.title.charAt(0).toLowerCase() + j.title.slice(1).replace(/…$/, '');
  const p = j.progress;
  const word = /lyric|check|scan|read|look/i.test(`${p?.label || ''} ${j.title}`) ? 'checked' : 'done';
  const far = p && p.total ? ` · ${p.done.toLocaleString('en-US')} of ${p.total.toLocaleString('en-US')} ${word}` : '';
  return `Paused ${what}${far} — ready to pick up where you left off`;
}

/** How far a running job is, for the card's top row: "334 of 13,933 · 2%". */
export function howFar(p?: JobLike['progress']): string {
  if (!p || !p.total) return '';
  const pct = Math.min(100, Math.floor((p.done / p.total) * 100));
  return `${p.done.toLocaleString('en-US')} of ${p.total.toLocaleString('en-US')} · ${pct}%`;
}

/** A failure that's no fault, only a step it needs first (music verify with no backup to compare with): said calmly,
 * without a Try again that is bound to fail. */
export const needsFirst = (cause: string) => /no backup of your originals|nothing to compare/i.test(cause);
