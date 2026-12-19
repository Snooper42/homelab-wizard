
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
