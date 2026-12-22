// How a logo of one's own is drawn in its circle. One that is a whole tile or disc of colour (Logo.dev's, a site's phone
// icon) fills it; a mark on clear or white is inset on white. Either way the empty margin around the drawing goes first: a
// logo kept with white around it, inset once more, showed as a small, blurry speck.

export interface Shape {
  /** The image to draw: the logo without its margin. */
  src: string;
  /** A tile or a disc of its own: it fills the circle. */
  full: boolean;
  /** Much wider than tall (a name written out): it may take more of the circle's width. */
  wide: boolean;
  /** Drawn in white on nothing: it needs a dark ground to be seen. */
  dark: boolean;
}

/** What each image was found to be, by its data URL. */
const found = new Map<string, Shape>();
const asked = new Map<string, Promise<Shape>>();

/** A logo's shape, when known already (undefined until it has been looked at). */
export const knownShape = (src: string): Shape | undefined => found.get(src);

/** A logo's shape, looked at once per image; one that can't be read is drawn as it is. */
export function shapeOf(src: string): Promise<Shape> {
  const had = asked.get(src);
  if (had) return had;
  const p = look(src).catch((): Shape => ({ src, full: false, wide: false, dark: false })).then((t) => { found.set(src, t); return t; });
  asked.set(src, p);
  return p;
}

async function look(src: string): Promise<Shape> {
  const img = new Image();
  img.src = src;
  await img.decode();
  const w0 = img.naturalWidth || 144, h0 = img.naturalHeight || 144, k = Math.min(1, 256 / Math.max(w0, h0));
  const w = Math.max(1, Math.round(w0 * k)), h = Math.max(1, Math.round(h0 * k));
  const c = new OffscreenCanvas(w, h), g = c.getContext('2d', { willReadFrequently: true })!;
  g.drawImage(img, 0, 0, w, h);
  const m = measure(g.getImageData(0, 0, w, h).data, w, h);
  let out = src;
  // Cropped only where there is a margin worth cutting; the pixels kept are the logo's own, never scaled up.
  if (m.w < w * 0.95 || m.h < h * 0.95) {
    const cut = new OffscreenCanvas(m.w, m.h);
    cut.getContext('2d')!.drawImage(c, m.x, m.y, m.w, m.h, 0, 0, m.w, m.h);
    const b = await cut.convertToBlob({ type: 'image/png' });
    out = await new Promise<string>((ok, bad) => { const r = new FileReader(); r.onload = () => ok(String(r.result)); r.onerror = () => bad(r.error); r.readAsDataURL(b); });
  }
  return { src: out, full: m.full, wide: m.w > m.h * 1.8, dark: m.dark };
}

/** Where a picture's drawing is (its box), and whether it is a whole tile, or white on nothing. */
export function measure(px: ArrayLike<number>, w: number, h: number): { x: number; y: number; w: number; h: number; full: boolean; dark: boolean } {
  const at = (x: number, y: number) => 4 * (y * w + x);
  const clear = (i: number) => px[i + 3] < 40;
  const white = (i: number) => px[i] > 235 && px[i + 1] > 235 && px[i + 2] > 235;
  const corners = [at(0, 0), at(w - 1, 0), at(0, h - 1), at(w - 1, h - 1)];
  // On nothing, whatever is opaque is the drawing, white included; on white, whatever isn't white.
  const onClear = corners.filter(clear).length >= 3, onWhite = !onClear && corners.filter((i) => clear(i) || white(i)).length >= 3;
  const ink = (i: number) => !clear(i) && !(onWhite && white(i));
  let x0 = w, y0 = h, x1 = -1, y1 = -1, light = 0, n = 0;
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
    const i = at(x, y);
    if (!ink(i)) continue;
    if (x < x0) x0 = x; if (x > x1) x1 = x; if (y < y0) y0 = y; if (y > y1) y1 = y;
    n++; if (white(i)) light++;
  }
  if (x1 < 0) return { x: 0, y: 0, w, h, full: false, dark: false };
  const bw = x1 - x0 + 1, bh = y1 - y0 + 1;
  // A tile or a disc is coloured all the way round a circle just inside its box; a mark (a letter, a leaf) isn't.
  let round = 0;
  for (let k = 0; k < 48; k++) {
    const a = (k / 48) * 2 * Math.PI;
    const i = at(Math.round(x0 + (bw - 1) * (0.5 + 0.45 * Math.cos(a))), Math.round(y0 + (bh - 1) * (0.5 + 0.45 * Math.sin(a))));
    if (px[i + 3] >= 200 && !white(i)) round++;
  }
  const square = bw < bh * 1.12 && bh < bw * 1.12;
  return { x: x0, y: y0, w: bw, h: bh, full: square && round >= 38, dark: onClear && light > n * 0.9 };
}
