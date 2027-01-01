// What a household member's own Homelab is drawn from (serve_phone_mine.go): who they are, how they keep it, and their
// apps. The page is theirs when companion.js says so (html.member), from what it kept before /api/me answers.
import { go } from '../../core';
import { openAt } from '../../status/openAt';
import { store } from '../../store';

export interface Home { order?: string[]; hidden?: string[]; start?: string; colour?: string; look?: string }
export interface Mine { name: string; home: Home; restart: string[]; lockFirst?: boolean; links?: { name: string; address: string }[] }

interface MineCalls {
  MyHome(): Promise<Mine>;
  SaveMyHome(home: Home): Promise<void>;
  RestartMine(id: string): Promise<void>;
  MyLibrary(): Promise<{ kinds: string[] }>;
  MyNewest(): Promise<library.TidyNew[]>;
  MyItems(kind: string, find: string, order: string, offset: number, limit: number): Promise<library.TidyItems>;
  MyItem(kind: string, id: string): Promise<library.TidyItemDetail>;
  MyCovers(kind: string, ids: string[]): Promise<Record<string, string>>;
}
/** The calls only a member's own phone has: no part of the app's window, so not in backend.d.ts. */
export const mine = () => go() as unknown as MineCalls;

export const isMember = () => document.documentElement.classList.contains('member');
export const homeData = store(() => mine().MyHome());

/** What an app is to someone who only uses it, said above its own name. */
const what: Record<string, string> = {
  'immich-server': 'Photos', jellyfin: 'Films and shows', 'jellyfin-container': 'Films and shows', seerr: 'Ask for a film', navidrome: 'Music', droppedneedle: 'Ask for music',
  readmeabook: 'Ask for an audiobook', seerrng: 'Ask for a book or a game',
  audiobookshelf: 'Audiobooks', 'calibre-web': 'Books', 'calibre-web-automated': 'Books', komga: 'Comics', kavita: 'Comics', romm: 'Games', mealie: 'Recipes',
  vaultwarden: 'Passwords', nextcloud: 'Files', paperless: 'Documents', 'home-assistant': 'The house', vikunja: 'To-dos', freshrss: 'News', 'open-webui': 'Ask AI',
};
export const words = (a: { id: string; name: string }): [string, string] => (what[a.id] ? [what[a.id], a.name] : [a.name, '']);

/** Their apps with a page this phone can open, in the order they put them, a new one last. */
export function theirApps(apps: api.AppStatus[], home: Home): api.AppStatus[] {
  const place = new Map((home.order || []).map((id, i) => [id, i]));
  return apps.filter((a) => a.state !== 'missing' && !!openAt(a))
    .map((a, i) => ({ a, at: place.get(a.id) ?? 1000 + i })).sort((x, y) => x.at - y.at).map((x) => x.a);
}

export const hello = (hour: number) => (hour < 5 ? 'Good night' : hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening');
