// A setting in words: its name, its box, what its number is counted in, the values it can have, and which settings are
// the everyday ones.
import { catalog } from '../screens/choose';
import { thisMachine } from '../core';
import { zoneName, zones } from './General';

// The settings people change: where things are, the accounts the homelab
// uses, and how it behaves. Apps' own inputs and Setup's steps join them.
export const everyday = new Set(['TZ', 'SHOW_LIBRARY', 'SHOW_FINANCES', 'HOMELAB_DOMAIN', 'MEDIA_ROOT', 'DOWNLOADS_ROOT', 'IMMICH_UPLOAD_LOCATION', 'BACKUP_DESTINATION',
  'JELLYFIN_DATA_DIR', 'SYNC_ROOT', 'DISK_WARN_PERCENT', 'DISK_CLEANUP', 'IMPORT_MIN_FREE_GB', 'DIGEST_GROWTH', 'KEEP_AWAKE', 'BATTERY_SAVER', 'PHONE_COMPANION', 'AUTO_DOMAIN', 'CLOUDFLARE_API_TOKEN', 'TUNNEL_TOKEN',
  'ADGUARD_USER', 'ADGUARD_PASSWORD', 'HELPER_EMAIL', 'HEARTBEAT_URL', 'DESKTOP_ALERTS', 'READY_ALERTS', 'QUIET_HOURS', 'UPDATES_PAUSED', 'AUTO_ROLLBACK', 'AUTO_HEAL',
  'UPDATE_CHANNEL', 'VAULTWARDEN_SIGNUPS_ALLOWED', 'DUPLICATI_SECRETS_PASSPHRASE', 'NTFY_PHONE_PASSWORD', 'TAILSCALE_AUTHKEY',
  'PROTONVPN_WIREGUARD_PRIVATE_KEY', 'PROTONVPN_SERVER_COUNTRIES', 'SEARCH_THROUGH_VPN', 'MEDIA_QUALITY', 'STALL_RESCUE_HOURS', 'QBITTORRENT_PASSWORD', 'TORBOX_API_KEY', 'HARDCOVER_API_KEY', 'SOULSEEK_USER', 'SOULSEEK_PASSWORD',
  'USENET_HOST', 'USENET_PORT', 'USENET_USER', 'USENET_PASSWORD', 'USENET_CONNECTIONS', 'TORRENT_DELAY_MINUTES', 'CROWDSEC_ENROLL_KEY',
  'ROMM_IGDB_CLIENT_ID', 'ROMM_IGDB_CLIENT_SECRET', 'ROMM_SCREENSCRAPER_USER', 'ROMM_SCREENSCRAPER_PASSWORD',
  'KINDLE_SMTP_HOST', 'KINDLE_SMTP_PORT', 'KINDLE_SMTP_USER', 'KINDLE_SMTP_PASSWORD', 'KINDLE_SMTP_FROM',
  // Library's everyday ones (the Settings handoff, PR 3): filing, music, video and downloads; the folders it watches, where
  // beets runs, Plex and the apps' keys stay under Show all.
  'TIDY_UP', 'TIDY_INBOX', 'TIDY_INBOX_WHEN', 'TIDY_SCRUB', 'TIDY_SHRINK_LOSSLESS', 'TIDY_LYRICS', 'TIDY_KEEP_LANGUAGES', 'TIDY_VIDEO_CODEC',
  'TIDY_TDARR_PACE', 'TIDY_ARR_REST', 'WHOLE_FILES', 'LIDARR_ALBUMS_A_DAY']);

/** The homelab's computer inside a sentence: "this Mac", "this PC", "this machine". */
export const here = thisMachine.replace(/^This/, 'this');

// A setting's name for people; the .env key stays beside it.
const settingLabels = {
  TZ: 'Time zone', SHOW_LIBRARY: 'Library', SHOW_FINANCES: 'Finances', PUID: 'User ID', PGID: 'Group ID', BIND_IP: 'Apps listen on', LAN_BIND_IP: 'Proxy and DNS listen on',
  KEEP_AWAKE: `Keep ${here} awake`, BATTERY_SAVER: 'Battery saver', MEDIA_ROOT: 'Media drive', DOWNLOADS_ROOT: 'Downloads folder',
  IMMICH_UPLOAD_LOCATION: 'Photos folder', BACKUP_DESTINATION: 'Backups go to', JELLYFIN_DATA_DIR: 'Jellyfin data folder', FRIGATE_RECORDINGS: 'Frigate recordings folder',
  SYNC_ROOT: 'Syncthing folder',
  // Two passphrases side by side: which backup each opens (the recovery kit names them the same way).
  DUPLICATI_SECRETS_PASSPHRASE: 'Duplicati Secrets backup passphrase', DUPLICATI_PASSPHRASE: 'Duplicati app data backup passphrase',
  // Storage protections (the owner, Dec 2): each with its own switch.
  DISK_WARN_PERCENT: 'Low space warning', DISK_CLEANUP: 'Weekly cleanup',
  IMPORT_MIN_FREE_GB: 'Keep free for downloads', DIGEST_GROWTH: 'Growth in the weekly summary', HOMELAB_DOMAIN: 'Domain', HOMELAB_BASELINE: 'Apps started with the homelab', AUTO_DOMAIN: 'Add subdomain automatically',
  CLOUDFLARE_API_TOKEN: 'Cloudflare API token', TUNNEL_TOKEN: 'Cloudflare Tunnel token', DESKTOP_ALERTS: 'Desktop notifications', READY_ALERTS: 'Ready to watch', QUIET_HOURS: 'Quiet hours',
  HELPER_EMAIL: 'Backup contact email', HEARTBEAT_URL: 'Heartbeat ping URL', UPDATES_PAUSED: 'Pause nightly updates',
  VAULTWARDEN_SIGNUPS_ALLOWED: 'Vaultwarden sign-ups open', TAILSCALE_AUTHKEY: 'Tailscale auth key', TAILSCALE_HOST: `${thisMachine} on the tailnet`, TAILNET_ADMIN_APPS: 'Admin apps on the tailnet',
  PROTONVPN_WIREGUARD_PRIVATE_KEY: 'ProtonVPN WireGuard key', PROTONVPN_SERVER_COUNTRIES: 'ProtonVPN server countries', SEARCH_THROUGH_VPN: 'Search through the VPN', MEDIA_QUALITY: 'Film quality', STALL_RESCUE_HOURS: 'Replace a stuck download after', TORBOX_API_KEY: 'TorBox API key', HARDCOVER_API_KEY: 'Hardcover API key', CHAPTARRNG_SEERR_KEY: 'SeerrNG’s key for ChaptarrNG', ROMARRNG_API_KEY: 'ROMarrNG’s own key', ROMARRNG_SEERR_KEY: 'SeerrNG’s key for ROMarrNG', DECYPHARR_API_TOKEN: 'Decypharr sign-in token', STREAM_PORT: 'Homelab player port', SOULSEEK_USER: 'Soulseek user name', SOULSEEK_PASSWORD: 'Soulseek password', SLSKD_USER: 'slskd user name', SLSKD_PASSWORD: 'slskd password', SLSKD_API_KEY: 'slskd API key', READMEABOOK_USER: 'ReadMeABook user name', READMEABOOK_PASSWORD: 'ReadMeABook password', DROPPEDNEEDLE_USER: 'DroppedNeedle user name', DROPPEDNEEDLE_PASSWORD: 'DroppedNeedle password',
  USENET_HOST: 'Usenet server', USENET_PORT: 'Usenet server port', USENET_USER: 'Usenet user name', USENET_PASSWORD: 'Usenet password',
  USENET_CONNECTIONS: 'Usenet connections', TORRENT_DELAY_MINUTES: 'Wait for Usenet',
  ADGUARD_DNS_BIND_IP: 'AdGuard Home DNS listens on', ADGUARD_DNS_RELAY: `Answer the house’s DNS from ${here}`, NAMES_ON_TAILNET: `Apps’ names lead to ${here}’s Tailscale`, HOST_GATEWAY: `Apps reach ${here}’s own apps at`, SSO_HOST: 'Pocket ID address for the apps', HOMEBOX_ALLOW_REGISTRATION: 'Homebox sign-ups open', KARAKEEP_DISABLE_SIGNUPS: 'Karakeep sign-ups closed',
  AUTO_ROLLBACK: 'Undo an update that breaks an app', AUTO_HEAL: 'Restart an app that stops answering', UPDATE_CHANNEL: 'Homelab update channel',
  WATCHTOWER_SCHEDULE: 'When apps update', SPEEDTEST_SCHEDULE: 'When the speed test runs', OLLAMA_MODEL: 'AI model for explaining problems',
  UPDATES_HELD: 'Apps with updates held',
  // Whichever Jellyfin runs, the Mac's own or the container: not named after the container's catalog entry.
  JELLYFIN_API_KEY: 'Jellyfin API key', JELLYFIN_PORT: 'Jellyfin port', COMICVINE_API_KEY: 'Comic Vine API key',
  KOMGA_API_KEY: 'Komga API key', KAVITA_API_KEY: 'Kavita API key',
  TIDY_UP: 'Tidy Up in the background', TIDY_INBOX: 'File finished downloads', TIDY_INBOX_FOLDERS: 'Other folders to watch', TIDY_INBOX_WHEN: 'When to file',
  TIDY_SCRUB: 'Clear leftovers nightly', TIDY_TDARR_REST: 'Rest Tdarr when idle', TIDY_ARR_REST: 'Rest download apps when idle', LIDARR_ALBUMS_A_DAY: 'Most albums from Lidarr', WHOLE_FILES: 'Whole files when there’s no link',
  TIDY_TDARR_PACE: 'Shrinking pace', TIDY_HIDDEN: 'Hidden libraries', TIDY_KEEP_LANGUAGES: 'Languages to keep', TIDY_VIDEO_CODEC: 'Shrink video to', TIDY_SHRINK_LOSSLESS: 'Shrink lossless music',
  TIDY_LYRICS: 'Lyrics', TIDY_MUSIC_ENGINE: 'Where beets runs', PLEX_URL: 'Plex address', PLEX_TOKEN: 'Plex token', PLEX_PATH_MAP: 'Plex folder map',
  KINDLE_SMTP_HOST: 'Kindle mail server', KINDLE_SMTP_PORT: 'Kindle mail port', KINDLE_SMTP_USER: 'Kindle mail user name', KINDLE_SMTP_PASSWORD: 'Kindle mail password', KINDLE_SMTP_FROM: 'Kindle mail address',
  AUDIOBOOKSHELF_API_KEY: 'Audiobookshelf API key', TDARR_API_KEY: 'Tdarr API key', TDARR_USER: 'Tdarr user name', TDARR_PASSWORD: 'Tdarr password',
  // Sonarr's, Radarr's and the rest's one login, and the logos Finances shows: no app of theirs names them.
  ARR_USER: 'Download apps’ user name', ARR_PASSWORD: 'Download apps’ password', LOGO_DEV_TOKEN: 'Logo.dev key',
  NTFY_PUBLISH_AUTH: 'ntfy publish token for links', WEB_PUSH_KEY: 'Web page alerts key', NTFY_READ_TOKEN: 'ntfy read-only token', MONEYMATTER_FRONTEND_IMAGE: 'MoneyMatter frontend image',
};
// The boxes a page's settings sit in, each with its small heading, as System Settings groups its rows (the owner's
// pick, Dec 3); a setting not named here sits in a box with no heading, where its first such setting is on its page.
const settingBoxes: Record<string, string[]> = {
  Folders: ['MEDIA_ROOT', 'DOWNLOADS_ROOT', 'IMMICH_UPLOAD_LOCATION', 'BACKUP_DESTINATION', 'KOPIA_REPOSITORY', 'JELLYFIN_DATA_DIR', 'SYNC_ROOT', 'APPDATA_ROOT'],
  Space: ['DISK_WARN_PERCENT', 'IMPORT_MIN_FREE_GB', 'DISK_CLEANUP', 'DIGEST_GROWTH'],
  Power: ['KEEP_AWAKE', 'BATTERY_SAVER'],
  Devices: ['PHONE_COMPANION', 'COMPANION_BIND_IP'],
  Network: ['BIND_IP', 'LAN_BIND_IP', 'ADGUARD_DNS_BIND_IP', 'ADGUARD_DNS_RELAY', 'NAMES_ON_TAILNET', 'HOST_GATEWAY'],
  'Container runtime': ['DOCKER_SOCKET', 'DOCKER_API'],
  // Not "Domain" over a row named Domain (the Settings handoff, PR 3).
  Addresses: ['HOMELAB_DOMAIN', 'AUTO_DOMAIN'],
  Cloudflare: ['CLOUDFLARE_API_TOKEN', 'TUNNEL_TOKEN'],
  'Away from home': ['COMPANION_PROXY_KEY'],
  'On this screen': ['DESKTOP_ALERTS', 'READY_ALERTS', 'QUIET_HOURS'],
  'Push notifications': ['NTFY_PHONE_PASSWORD', 'NTFY_PORT', 'NTFY_PUBLISH_TOKEN', 'NTFY_PUBLISH_AUTH', 'NTFY_READ_TOKEN', 'WEB_PUSH_KEY'],
  'When something breaks': ['HELPER_EMAIL', 'HEARTBEAT_URL', 'OLLAMA_MODEL'],
  Updates: ['UPDATES_PAUSED', 'WATCHTOWER_SCHEDULE', 'UPDATE_CHANNEL', 'UPDATE_COPY_LIMIT', 'UPDATES_HELD'],
  'Kept at a version': ['SOCKET_PROXY_VERSION', 'DUPLICATI_VERSION', 'BESZEL_AGENT_VERSION', 'FRIGATE_VERSION', 'KOPIA_VERSION'],
  'When an app breaks': ['AUTO_HEAL', 'AUTO_ROLLBACK'],
  Filing: ['TIDY_UP', 'TIDY_INBOX', 'TIDY_INBOX_WHEN', 'TIDY_INBOX_FOLDERS', 'TIDY_SCRUB'],
  Video: ['TIDY_KEEP_LANGUAGES', 'TIDY_VIDEO_CODEC', 'TIDY_TDARR_PACE', 'TIDY_TDARR_REST', 'TDARR_API_KEY', 'TDARR_USER', 'TDARR_PASSWORD'],
  Downloads: ['WHOLE_FILES', 'LIDARR_ALBUMS_A_DAY', 'STALL_RESCUE_HOURS', 'TIDY_ARR_REST', 'ARR_USER', 'ARR_PASSWORD', 'MEDIA_QUALITY', 'PROTONVPN_SERVER_COUNTRIES', 'SEARCH_THROUGH_VPN'],
  Usenet: ['USENET_HOST', 'USENET_PORT', 'USENET_USER', 'USENET_PASSWORD', 'USENET_CONNECTIONS', 'TORRENT_DELAY_MINUTES'],
  Finances: ['LOGO_DEV_TOKEN', 'SIMPLEFIN_ACCESS_SECRET', 'PLAID_CLIENT_ID', 'PLAID_SECRET', 'PLAID_ACCESS_SECRET', 'PLAID_LINK_SECRET', 'FINANCES_TAP_SECRET'],
  Music: ['TIDY_SHRINK_LOSSLESS', 'TIDY_LYRICS', 'TIDY_MUSIC_ENGINE'],
  'Connected apps': ['PLEX_URL', 'PLEX_TOKEN', 'PLEX_PATH_MAP', 'AUDIOBOOKSHELF_API_KEY', 'COMICVINE_API_KEY', 'KOMGA_API_KEY', 'KAVITA_API_KEY'],
  'Send to Kindle': ['KINDLE_SMTP_HOST', 'KINDLE_SMTP_PORT', 'KINDLE_SMTP_USER', 'KINDLE_SMTP_PASSWORD', 'KINDLE_SMTP_FROM'],
};
const boxOf: Record<string, string> = Object.fromEntries(Object.entries(settingBoxes).flatMap(([head, keys]) => keys.map((k) => [k, head])));
export const settingBox = (key: string) => boxOf[key] || '';
// What a number is counted in, after its field; the label stays a name (the owner, Dec 2: a few words).
const settingUnits: Record<string, string> = { DISK_WARN_PERCENT: '% free', IMPORT_MIN_FREE_GB: 'GB', STALL_RESCUE_HOURS: 'hours', LIDARR_ALBUMS_A_DAY: 'a day', TORRENT_DELAY_MINUTES: 'minutes' };
export const settingUnit = (key: string) => settingUnits[key] || '';
// Settings with a few known values (.env.example names them): a pop-up of them, named, rather than a word to type.
const settingChoices: Record<string, [string, string][]> = {
  MEDIA_QUALITY: [['save-space', 'Save space'], ['hd', 'HD'], ['4k', '4K']],
  UPDATE_CHANNEL: [['testing', 'Every release'], ['stable', 'Stable only']],
  TIDY_INBOX_WHEN: [['arrive', 'As they arrive'], ['daily', 'Once a day'], ['manual', 'Only when asked']],
  TIDY_LYRICS: [['embed', 'In the song file'], ['lrc', 'Beside it (.lrc)']],
  TIDY_VIDEO_CODEC: [['hevc', 'HEVC'], ['av1', 'AV1']],
  TIDY_TDARR_PACE: [['gentle', 'Gentle'], ['fast', 'Fast']],
  HOMELAB_BASELINE: [['', 'All but the optional ones'], ['small', 'Only the ones I add']],
  TIDY_MUSIC_ENGINE: [['', 'Automatic'], ['local', 'Local'], ['container', 'Container']],
};
// The time zone: every one the system knows, as General's pop-up has them.
export const settingChoice = (key: string): [string, string][] | undefined => (key === 'TZ' ? zones('').map((z) => [z, zoneName(z)]) : settingChoices[key]);
const upper = new Set(['API', 'URL', 'DNS', 'IP', 'HTTP', 'HTTPS', 'ID', 'PDF', 'AI', 'IGDB', 'SSL', 'UI', 'OCR', 'JWT', 'SSO', 'VPN']);
const wordLabels = { DB: 'database', SIMPLEFIN: 'SimpleFIN', NEXTAUTH: 'NextAuth', MEILI: 'Meilisearch', SCREENSCRAPER: 'ScreenScraper', NPM: 'Nginx Proxy Manager' };
const envPrefix = (t) => t.toUpperCase().replace(/[^A-Z0-9]+/g, '_') + '_';
/** The app a setting is for: its name, the rest of the key after its prefix, and its id. */
export function keyApp(key): [string, string, string] | null {
  let best: [string, string, string] | null = null, score = 0;
  for (const a of catalog?.apps || []) {
    const first = envPrefix(a.id.split('-')[0]);
    const prefixes = [envPrefix(a.id), envPrefix(a.name)];
    if (a.kind !== 'helper' && envPrefix(a.name).startsWith(first)) prefixes.push(first);
    for (const p of prefixes) {
      const sc = key.startsWith(p) ? p.length * 2 + (a.kind === 'helper' ? 0 : 1) : 0;
      if (sc > score) { best = [a.name, key.slice(p.length), a.id]; score = sc; }
    }
  }
  return best;
}
export function settingLabel(key) {
  if (settingLabels[key]) return settingLabels[key];
  const app = keyApp(key);
  const words = (app ? app[1] : key).split('_').filter(Boolean).map((w) => wordLabels[w] || (upper.has(w) ? w : w.toLowerCase()));
  if (app) return [app[0], ...words].join(' ');
  const text = words.join(' ');
  return text.charAt(0).toUpperCase() + text.slice(1);
}
