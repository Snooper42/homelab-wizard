
const units: Record<string, number> = { b: 1, kb: 1e3, mb: 1e6, gb: 1e9, tb: 1e12, kib: 1024, mib: 1024 ** 2, gib: 1024 ** 3, tib: 1024 ** 4 };

/** Bytes from Docker's way of writing memory ("512.3MiB", "1.2GiB", "800kB"); 0 when it cannot tell. */
export function parseMem(s: string): number {
  const m = /^\s*([\d.]+)\s*([a-z]+)?\s*$/i.exec(s || '');
  if (!m) return 0;
  return parseFloat(m[1]) * (units[(m[2] || 'b').toLowerCase()] ?? 0);
}

/** Memory in a few characters: "180 MB", "2.1 GB". */
export function formatMem(bytes: number): string {
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(bytes >= 1e10 ? 0 : 1)} GB`;
  if (bytes >= 1e6) return `${Math.round(bytes / 1e6)} MB`;
  return bytes > 0 ? '<1 MB' : '0 MB';
}

/** Memory on its own screen, as the computer's own monitor writes it (the owner, Dec 29: 277 MB read as 0.1 GB): "277 MB",
 * "4.12 GB", in 1024s. */
export function heldText(bytes: number): string {
  const mb = bytes / 2 ** 20;
  if (mb >= 1023.5) return `${(mb / 1024).toFixed(2)} GB`;
  return mb >= 1 ? `${Math.round(mb)} MB` : bytes > 0 ? '<1 MB' : '0 MB';
}

/** Each helper's app: the first that depends on it, or else the one its name starts as (immich-machine-learning,
 * which no app lists, to immich-server). A helper with neither is left out. */
export function helperOwners(catalog: api.Catalog | null): Record<string, string> {
  const apps = catalog?.apps || [];
  const helper = new Set(apps.filter((a) => a.kind === 'helper').map((a) => a.id));
  const out: Record<string, string> = {};
  for (const a of apps) {
    if (helper.has(a.id)) continue;
    for (const d of a.dependsOn || []) if (helper.has(d) && !out[d]) out[d] = a.id;
  }
  for (const h of helper) {
    if (out[h]) continue;
    const stem = h.split('-')[0];
    const main = apps.find((a) => !helper.has(a.id) && a.id.split('-')[0] === stem);
    if (main) out[h] = main.id;
  }
  return out;
}

export function memoryByApp(stats: docker.Stat[], catalog: api.Catalog | null): Record<string, number> {
  const owners = helperOwners(catalog);
  const helper = new Set((catalog?.apps || []).filter((a) => a.kind === 'helper').map((a) => a.id));
  const apps = new Set((catalog?.apps || []).filter((a) => a.kind !== 'helper').map((a) => a.id));
  const out: Record<string, number> = {};
  for (const s of stats) {
    const id = helper.has(s.name) ? owners[s.name] : s.name;
    if (id && apps.has(id)) out[id] = (out[id] || 0) + parseMem(s.mem);
  }
  return out;
}

/** What each app homelab has put to rest held until then, its helpers with it: the memory its rest gives back. */
export function givenBack(stops: Record<string, stopped.Stop> | undefined, catalog: api.Catalog | null): Record<string, number> {
  const owners = helperOwners(catalog), out: Record<string, number> = {};
  for (const [id, s] of Object.entries(stops || {})) {
    if ((s.why === 'idle' || s.why === 'tidy') && s.freed) out[owners[id] || id] = (out[owners[id] || id] || 0) + s.freed;
  }
  return out;
}

/** What a download app is up for (Record.ArrWhy, internal/media), in a word or three. */
export const upForWords: Record<string, string> = { night: 'Nightly look', request: 'For a request', download: 'Downloading', links: 'Fixing links', library: 'For Library', you: 'You started it' };

/** What makes up each app's memory, biggest first: itself and its helpers. */
export function partsOf(stats: docker.Stat[], catalog: api.Catalog | null): Record<string, { name: string; bytes: number }[]> {
  const owners = helperOwners(catalog), out: Record<string, { name: string; bytes: number }[]> = {};
  for (const s of stats) (out[owners[s.name] || s.name] ||= []).push({ name: catalog?.apps.find((a) => a.id === s.name)?.name || s.name, bytes: parseMem(s.mem) });
  for (const l of Object.values(out)) l.sort((a, b) => b.bytes - a.bytes);
  return out;
}

/** The homelab's own programs in memory, as the computer counts them (internal/host's Footprint); bytes. */
export interface Footprint { engine?: HomelabPart; parts?: HomelabPart[]; unread?: string[] }
export interface HomelabPart { kind: string; name: string; bytes: number }
export interface HomelabMemory { total: number; parts: HomelabPart[]; unread: string[] }

/** What the homelab itself takes of the computer's memory, one figure and its parts, heaviest first. The containers are
 * inside their engine (OrbStack), so the engine's figure is the whole and what is over theirs is its own; without the
 * engine's, the apps' sum stands and the engine is said to be unread. Null where the computer can't tell. */
export function homelabMemory(f: Footprint | undefined, apps: number): HomelabMemory | null {
  if (!f) return null;
  const engine = f.engine?.bytes || 0;
  const mine = Math.max(engine, apps);
  const names: Record<string, string> = { job: 'Jobs running now', self: 'The app itself' };
  const parts = [{ kind: 'apps', name: 'Your apps', bytes: apps }, { kind: 'engine', name: f.engine?.name || '', bytes: engine ? mine - apps : 0 },
    ...(f.parts || []).map((p) => ({ kind: p.kind, name: names[p.kind] || p.name, bytes: p.bytes }))];
  const total = parts.reduce((s, p) => s + p.bytes, 0);
  if (!total) return null;
  return { total, parts: parts.filter((p) => p.bytes >= 1e6).sort((a, b) => b.bytes - a.bytes), unread: f.unread || [] };
}

/** What an app holding more than this is said to be heavy at, in bytes: twice what it usually uses on a busy day (the
 * catalog's figure), and never under 1 GB, so a small app at a few hundred MB is never called heavy. */
export const heavyAt = (usualMB: number): number => Math.max(2 * usualMB * 1e6, 1e9);

/** "Using 2.4 GB" for a running app holding well over its usual memory (the owner, Dec 19: a 16 GB Mac over weeks), else
 * none. Restart frees it; Stop if it isn't needed now: both in its ⋯ menu. */
export function heavyWords(a: api.AppStatus, memory: Record<string, number> | undefined, catalog: api.Catalog | null): string {
  const held = memory?.[a.id] || 0;
  const usual = catalog?.apps.find((c) => c.id === a.id)?.memory || 0;
  return a.state === 'running' && usual > 0 && held > heavyAt(usual) ? `Using ${formatMem(held)}` : '';
}
