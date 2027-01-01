// An app's page: what it is given (AppPageProps) and what it does (AppPageActions).
import { type Pending } from '../status/AppList';

/** Try one film (Decypharr's page): each says why when it fails. */
export interface FilmsDo {
  find: (words: string) => Promise<links.Films>;
  move: (f: links.Film) => Promise<void>;
  back: (f: links.Film) => Promise<void>;
}

/** What the page does; screens/apppage.ts runs each. */
export interface AppPageActions {
  back: () => void;
  /** What CrowdSec stopped today's Clear, on every screen; none on a device that only looks. */
  clearStopped?: () => void;
  /** The Status page it was opened from (a category, Analytics, All apps), between Status and the app: none from the overview. */
  from?: { label: string; go: () => void } | null;
  /** Status' overview. */
  overview?: () => void;
  /** start, stop, restart, rollback, or undo (a roll back cut short). */
  act: (action: string) => void;
  /** The output of its last command, in a sheet (after a failure). */
  /** Stop for a while: it starts again by itself at until. */
  stopFor: (until: string) => void;
  /** Update: what it brings first, then Update. */
  update: () => void;
  open: (url: string) => void;
  phone: () => void;
  /** Its sign-in details (the ⚙): address, logins, keys, what opens the backups, each to copy. */
  signIn: () => void;
  /** Pocket ID, at the computer: into it with no passkey. */
  wayIn?: () => void;
  /** Copies text and says what was copied. */
  /** Opens an app's page to add it (Home › its tile). */
  addApp?: (id: string) => void;
  /** AdGuard Home's page, on this computer: the house's DNS answered by this computer itself, on or off. */
  relay?: (on: boolean) => void;
  /** AdGuard Home's page on a Mac, on this computer: the apps' names lead to the Mac's own Tailscale (homelab adguard names tailnet). */
  namesTailnet?: () => void;
  checkLinks?: () => Promise<void>;
  playerOff?: () => Promise<void>;
  /** The homelab's own player: find a film, give it that film or take it back; none on a device that only looks. */
  films?: FilmsDo;
  /** AdGuard Home's page: ad blocking paused for so many minutes, 0 turns it on now; none on a device that only looks. */
  pauseAds?: (minutes: number) => Promise<void>;
  /** AdGuard Home's page: ask again whether it blocks ads. */
  readAds?: () => void;
  /** AdGuard Home's page, on this computer: read the house's DNS again (the setup's "check a device"). */
  checkDNS?: () => void;
  /** Syncthing's page, in this window only: add a device that asked to connect, with every vault (homelab notes accept). */
  acceptNotes?: (id: string) => Promise<void>;
  /** Syncthing's and CouchDB's page, in this window only: make a vault (homelab notes add); true once made. */
  addNotes?: (name: string, via: string) => Promise<boolean>;
  copy: (text: string) => Promise<string>;
  /** What went wrong in it over the last day, and the text to copy for help. */
  problems: () => Promise<api.LogReport>;
  /** What the button of a known problem does (logwatch.Fix); none on a device that only looks, and 'host' where it takes the homelab's own computer. */
  fix: (go: string) => (() => void) | 'host' | undefined;
  /** What was done to it (internal/history), newest first. */
  done: () => Promise<history.Entry[]>;
  /** What was done to any app, or anything else, matching search. */
  allDone: (search: string) => Promise<history.Entry[]>;
  /** What the Ollama on this machine says of its log. */
  explain: () => Promise<string>;
  backupNow: () => void;
  openBackups: () => void;
  /** It runs outside the homelab: the sheet that moves it in. */
  moveIn: () => void;
  /** Turns one of its settings on or off: "updates", "sundays", "alerts",
   * or "away" (a public app reached away from home through the tunnel, or
   * home only). */
  setting: (setting: string, on: boolean) => void;
  /** Remove: a backup of it first, then its container goes; its data stays. */
  remove: () => void;
  openPeople: () => void;
  /** Connect apps (qBittorrent's page, when it ties qBittorrent to the VPN's tunnel), then asks again. */
  connect: () => void;
  /** Gives qBittorrent the password homelab keeps, connects the apps that use it, then asks again. */
  givePassword: () => void;
}

/** One day of the week's bars: the watchdog's passing and total runs. */
export interface Day {
  /** M, T, W…, as the system's calendar writes a weekday in one letter. */
  letter: string;
  /** Monday 27 Oct. */
  name: string;
  /** Monday. */
  weekday: string;
  ok: number;
  all: number;
  today: boolean;
  /** The day itself: the bar of the day it was last down says why. */
  date?: Date;
}

export interface AppPageProps {
  a: api.AppStatus;
  /** Its passwords and keys not ticked Saved yet: a dot on its ⚙. */
  unkept?: number;
  entry?: api.App;
  /** The dot's class and the words for its state (AppList's stateOf). */
  state: [string, string];
  /** Why it isn't running and what to do (stopFor's stoppedNext): empty while it runs. */
  next?: [string, string];
  /** Its action since the click, until the runtime confirms it. */
  pending?: Pending;
  /** An app's command runs: the buttons wait. */
  busy: boolean;
  /** docker stats for it, while it runs: undefined until read, null when stats did not list it. */
  usage?: docker.Stat | null;
  /** What it keeps on disk, as the nightly backup last measured it. */
  disk?: number;
  days: Day[];
  /** The watchdog's outages of it this week (none from an older agent). */
  outages?: health.Outage[];
  /** The watchdog has run: its checks are on. */
  watching?: boolean;
  backup: backup.Overview | null;
  /** The household members who use it; null when it is not one people sign in to. */
  people: people.Person[] | null;
  /** The Ollama model that explains a log, "" when there is none. */
  explainer: string;
  /** This machine as the system calls it: "this Mac", "this PC". */
  machine: string;
  /** Its settings switched since the click, until Status says so. */
  switching: Record<string, boolean>;
  /** The app's own icon as a data: URL (its favicon, kept by the Go side); "" for none. */
  icon: string;
  /** The web page (homelab serve). */
  companion: boolean;
  /** The proxy's and CrowdSec's pages: what CrowdSec stopped ('reading' until it answers, null when it could not be read). Left out on other apps' pages. */
  stopped?: crowdsec.Protection | null | 'reading';
  /** qBittorrent's page, on this computer: whether its downloads leave only through the VPN ('reading' until it answers, null when it could not be read). Left out elsewhere. */
  privacy?: wiring.Privacy | null | 'reading';
  /** AdGuard Home's page, on this computer: the address to give the phones and computers, and whether the house reaches it ('reading' until it answers, null when it could not be read). Left out elsewhere. */
  dns?: dnsguard.Devices | null | 'reading';
  /** AdGuard Home's page, while it runs: whether it blocks ads; null when that couldn't be asked. */
  ads?: core.Blocking | null | 'reading';
  /** How many play something from it now (Jellyfin, Navidrome); 0 too when it can't say. */
  playing: number;
  /** Syncthing's and CouchDB's pages, in this window: the Obsidian vaults that sync through it ('reading' until it answers, null when it could not be read). Left out elsewhere, and on the phone and the web page. */
  notes?: companion.NotesView | null | 'reading';
  /** Decypharr's page, in this window only: how its links stand (homelab links). */
  links?: app.LinksView | null | 'reading';
  /** The relay being switched on AdGuard Home's page, until the house's DNS settles: 'on' or 'off'; '' when not. */
  relaySwitching?: '' | 'on' | 'off';
  on: AppPageActions;
}
