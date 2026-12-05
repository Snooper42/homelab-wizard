// A logo of one's own is one of two shapes. A solid square tile (Logo.dev's logos, a site's phone icon) is already a whole
// icon: it fills its circle. A mark on clear or white is inset on white, so it doesn't touch the edge. The owner, Dec 4:
// tiles drawn inset showed as "a mini square that looks low res and ugly".

/** What each image was found to be, by its data URL. */
const found = new Map<string, boolean>();
const asked = new Map<string, Promise<boolean>>();

/** Whether a logo is a solid tile, when known already (undefined until it has been looked at). */
export const knownTile = (src: string): boolean | undefined => found.get(src);

/** Whether a logo is a solid square tile: its four corners opaque and not white. Looked at once per image. */
export function isTile(src: string): Promise<boolean> {
  const had = asked.get(src);
  if (had) return had;
  const p = look(src).catch(() => false).then((t) => { found.set(src, t); return t; });
  asked.set(src, p);
  return p;
}

async function look(src: string): Promise<boolean> {
  const img = new Image();
  img.src = src;
  await img.decode();
  const n = 24;
  const g = new OffscreenCanvas(n, n).getContext('2d', { willReadFrequently: true });
  if (!g) return false;
  g.drawImage(img, 0, 0, n, n);
  const corners = [[0, 0], [n - 1, 0], [0, n - 1], [n - 1, n - 1]].map(([x, y]) => g.getImageData(x, y, 1, 1).data);
  return tileCorners(corners);
}

/** Four corner pixels (RGBA) make a tile when all are opaque and most are not near-white. */
export function tileCorners(corners: ArrayLike<number>[]): boolean {
  const opaque = corners.every((p) => p[3] >= 240);
  const white = corners.filter((p) => p[0] > 235 && p[1] > 235 && p[2] > 235).length;
  return opaque && white <= 1;
}
