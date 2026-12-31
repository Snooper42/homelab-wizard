// What the Library screen's parts share: the tabs, a job as its events said, what a click asks for, and the question sheet's shape.
import type { RequestActs } from './Requests';
import type { SpaceActs } from './Space';
import type { FixProps } from './FixSheet';
import { type Tone } from '../parts/Row';

export type TidyTab = 'overview' | 'music' | 'movies' | 'tv' | 'books' | 'audiobooks' | 'comics' | 'games' | 'podcasts' | 'requests';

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
  /** Fix all's parts (kind "fix"): where each has got to, by its id. */
  parts?: Record<string, { state: 'looking' | 'looked' | 'checking' | 'waiting' | 'running' | 'done' | 'failed'; done: number; of?: number; why?: string; doing?: string }>;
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
  /** Add BIOS files: the system's picker (a zip, or a folder), then the ones RomM knows are copied in; none on the mirror. */
  addBios?: (zip: boolean) => void;
  /** Connect RomM: its page opens to be told yes, then it looks again by itself; none on the mirror. */
  connectRomm?: () => void;
  /** RomM's page is open, waiting for the yes. */
  rommWaits?: boolean;
  /** Downloads being left, filed or put back this moment, by path (or filing), with the words their row shows. */
  doing?: Record<string, string>;
  /** Takes one staged file off (its ×). */
  unstage?: (id: string) => void;
  /** Organize N files: files the staged IDs into a library (inbox.py organize). */
  organize?: (kind: string, ids: string[]) => void;
  /** Stop on a job this window didn't start: asks the computer to stop that one (its process, and when it took the lock). */
  stopElsewhere: (lock: { pid: number; start: string }) => void;
  ask: (c: TidyConfirm) => void;
  /** Best versions, on this Mac with Decypharr running: how it stands, and its sheet (BestSheet). */
  best?: { data: wiring.BestData; open: () => void };
  /** TV on the drive that could be links, with Best versions on (Space). */
  space?: SpaceActs;
  /** Fix all, where the computer has it: its card (FixSheet's FixCard), and this window's own while it runs (every other job waits). */
  fix?: { card: FixProps; job: TidyJob | null };
  /** Shows a folder or report in the file manager; none on the mirror (the host's own window). */
  reveal?: (path: string) => void;
  /** The text on the clipboard (Tidy up now's Technical log). */
  copy?: (text: string) => void;
  /** Settings; with keys, opened at those settings (Jellyfin's API key). */
  settings: (keys?: string[]) => void;
  /** Comic Vine's key pasted in, where a change may be made from. */
  comicKey?: () => void;
  review: () => void;
  cover: (id: number, which: 'current' | 'new') => Promise<string>;
  /** A page of a library's items matching query, sorted by sortBy (read, never written). */
  /** What the libraries were given lately, with covers (the front page's New row). */
  newest?: () => Promise<library.TidyNew[]>;
  /** Three unwatched films or shows, by length and mood, none of them already shown. */
  /** What the owner is partway through, and opening one in its app. */
  carryOn?: { list: () => Promise<library.TidyCarry[]>; open: (app: string, path: string) => void };
  /** Keep or let go: the ones to go through, a mark (false: it wasn't taken), and that the marks changed. */
  letGo?: { list: () => Promise<library.TidyLetGo | null>; decide: (kind: string, id: string, choice: string) => Promise<boolean>; changed: () => void };
  /** Complete a set: the series with a film missing, and asking Seerr for one (false: it wasn't taken). */
  sets?: { list: () => Promise<library.TidySets | null>; request: (id: number) => Promise<boolean> };
  /** Requests' page: what Seerr needs, from here. */
  requests?: RequestActs;
  /** The audiobook series with a number missing (null: Audiobookshelf didn't answer). */
  gaps?: () => Promise<library.TidyGaps | null>;
  tonight?: (minutes: number, mood: string, shown: string[]) => Promise<library.TidyTonight | null>;
  items?: (kind: string, query: string, sortBy: string, offset: number, limit: number, only?: string) => Promise<library.TidyItems>;
  /** Send a book: who it can go to, its next piece (base64), and where it is. */
  sendBook?: {
    readers: () => Promise<library.Reader[]>;
    piece: (id: string, name: string, to: string, at: number, size: number, piece: string) => Promise<library.SentBook>;
    state: (file: string, since: number) => Promise<library.SentBook>;
  };
  /** Opens one item's own page (ItemPage). */
  openItem?: (kind: string, it: library.TidyItem) => void;
  /** Items' small covers by ID, where the window's own /covers/ files can't be reached (a phone, another computer). */
  covers?: (kind: string, ids: string[]) => Promise<Record<string, string>>;
  /** Up to three small covers from a library, for its stack on Overview (read, never written). */
  artwork?: (kind: string) => Promise<string[]>;
  /** Fetches tool, ffmpeg unless said (the check's Install); after: the job to run again once it's in. */
  install: (after?: { kind: string; action: string }, tool?: string) => void;
  /** Keeps the folders Tidy Up watches and when it files what's in them (arrive, daily, manual). */
  inbox: (folders: string[], when: string) => void;
  /** Keeps how fast Tdarr shrinks films and episodes: gentle (one at a time) or fast (two). */
  pace: (pace: string) => void;
  /** Hides a section from Library, or shows it again (TIDY_HIDDEN); the Mac refuses one with work under way. */
  hide: (section: string, hidden: boolean) => void;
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
  /** Keeps where the libraries live, then recreates the apps that read them (homelab fix, which lists them and asks); none on the mirror. */
  useMediaRoot?: (root: string, name: string) => void;
  /** The system's folder picker, for Another folder…: '' when cancelled; none on the mirror. */
  pickMediaFolder?: () => Promise<string>;
  /** Choose album' Look it up: the albums MusicBrainz has by that name (and artist, if typed). */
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
  /** What it does, listed under headings (the games to file, by console), in a box that scrolls. */
  groups?: { name: string; n: string; rows: { name: string; sub: string }[] }[];
  /** Rows each with a tick, all ticked to start with, some with a name to choose (Music cleanup): go gets the ticked
   * ones' ids, as id=name where there's a choice; the button counts them and waits for one. */
  picks?: { name: string; rows: { id: string; name: string; sub: string; choices?: { value: string; label: string }[] }[] }[];
  /** Only to read: Close, and no other button. */
  read?: boolean;
  /** Only the Mac itself can do it: the list to read, and no button. */
  onHost?: boolean;
  action: string;
  /** Asks for a second click, for what can't be undone from here. */
  twice?: boolean;
  /** What the person types first (Needs a look's "Which film is it?"): the button waits for the ones not optional. */
  fields?: TidyField[];
  /** What the boxes start with (the artist and album a folder's name says); with find, it's looked up at once. */
  start?: Record<string, string>;
  /** Looks what's typed up (Choose album: the albums by that name), for the person to pick one; the button waits
   * for a pick, and go gets its id as picked. */
  find?: TidyFind;
  go: (typed: Record<string, string>, picked: string[]) => void;
}

/** A question's Look it up: what it's called, what it finds, and what it says when it finds nothing. */
export interface TidyFind {
  label: string;
  /** What the list is, for VoiceOver ("Albums found"). */
  what: string;
  run: (typed: Record<string, string>) => Promise<TidyChoice[]>;
  /** The one to have picked already, when one plainly fits ('' or nothing for none). */
  best?: () => string;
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

export interface TidyProps {
  d: library.TidyUp | null;
  /** Files dropped on Library or chosen with Choose files…, waiting to be organized. */
  staged?: app.TidyStaged[];
  /** The job holding the lock, as last followed (a job this window didn't start). */
  running?: library.TidyRunning | null;
  /** That job was asked to stop: when it took the lock, so a job after it isn't shown stopping. */
  stoppingElsewhere?: string;
  /** The drive the Mac doesn't let be read yet; d is none meanwhile. */
  waiting?: string;
  error?: string;
  tab: TidyTab;
  pick: (t: TidyTab) => void;
  job: TidyJob | null;
  closeJob: () => void;
  act: TidyActions;
  review: library.TidyBook[] | null;
  /** Look… or Review was pressed: Books shows its review. */
  reviewing?: boolean;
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
