
/** The media blocks as written, before a theme or contrast forced them. */
const written = new WeakMap<CSSMediaRule, string>();

function mediaRules(): CSSMediaRule[] {
  const out: CSSMediaRule[] = [];
  for (const sheet of document.styleSheets) {
    let rules: CSSRuleList;
    try { rules = sheet.cssRules; } catch { continue; } // a sheet the page may not read
    for (const r of rules) if (r instanceof CSSMediaRule) out.push(r);
  }
  return out;
}

/** Forces each block about the theme or the contrast, or puts it back. */
function force(theme: string, contrast: string) {
  for (const r of mediaRules()) {
    if (!written.has(r)) written.set(r, r.media.mediaText);
    const was = written.get(r)!;
    let now = was;
    if (/prefers-color-scheme:\s*dark/.test(was) && theme !== 'system') now = theme === 'dark' ? 'all' : 'not all';
    if (/prefers-contrast:\s*more/.test(was) && contrast === 'more') now = 'all';
    if (r.media.mediaText !== now) r.media.mediaText = now;
  }
}

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
const toHex = (c: number[]) => '#' + c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');
/** a mixed with b, share parts of b. */
export const mix = (a: string, b: string, share: number) => toHex(rgb(a).map((v, i) => v + (rgb(b)[i] - v) * share));
/** WCAG relative luminance, 0 to 1. */
function luminance(hex: string) {
  const [r, g, b] = rgb(hex).map((v) => { const c = v / 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
/** The text that reads on the colour: white, or near-black on a light one. */
export const textOn = (hex: string) => (luminance(hex) > 0.4 ? '#0b0f19' : '#ffffff');
/** WCAG contrast between two colours, 1 to 21. */
export function contrast(a: string, b: string) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}
export function linkOn(hex: string, dark: boolean) {
  const page = dark ? mix('#36363a', hex, 0.15) : mix('#e6e6ea', hex, 0.1);
  let c = hex;
  for (let i = 1; contrast(c, page) < 4.5 && i <= 20; i++) c = mix(hex, dark ? '#ffffff' : '#000000', i * 0.05);
  return c;
}
/** A filled button in the accent: dark text on a light accent (the Mac's
 *  yellow), else white text on the accent darkened until it reads. */
export function primaryOn(hex: string, text?: string): [string, string] {
  if (luminance(hex) > 0.4) return [hex, text || '#0b0f19'];
  let c = hex;
  for (let i = 1; contrast(c, '#ffffff') < 4.5 && i <= 20; i++) c = mix(hex, '#000000', i * 0.05);
  return [c, '#ffffff'];
}
const setPrimary = (root: HTMLElement, name: string, hex: string, text?: string) => {
  const [bg, fg] = primaryOn(hex, text);
  root.style.setProperty(`--${name}`, bg);
  root.style.setProperty(`--${name}-text`, fg);
};

// The system's own "reduce motion" and "reduce transparency", followed live
// while Motion or Transparency is Like the system.
const query = (q: string) => (typeof matchMedia === 'function' ? matchMedia(q) : null);
const reduceMotion = query('(prefers-reduced-motion: reduce)');
const reduceTransparency = query('(prefers-reduced-transparency: reduce)');
let lastLook: tray.Appearance | null = null;
const follow = () => { if (lastLook) applyMotion(lastLook); };
reduceMotion?.addEventListener?.('change', follow);
reduceTransparency?.addEventListener?.('change', follow);

/** Sets motion-less (no movement), motion-none (nothing moves), and no-blur on the page. */
export function applyMotion(look: tray.Appearance) {
  lastLook = look;
  const root = document.documentElement;
  const motion = look.motion === 'none' ? 'none' : look.motion === 'less' || reduceMotion?.matches ? 'less' : 'full';
  root.classList.toggle('motion-less', motion !== 'full');
  root.classList.toggle('motion-none', motion === 'none');
  root.classList.toggle('no-blur', look.transparency === 'off' || !!reduceTransparency?.matches);
}

/** Draws the page in look; sys is the accent the system gave, if any (Host). */
export function applyAppearance(look: tray.Appearance, sys?: app.Accent) {
  const root = document.documentElement;
  force(look.theme, look.contrast);
  applyMotion(look);
  root.classList.toggle('islands', look.layout === 'islands');
  // Purple is the app's own (style.css); a picked colour, or the system's when that is picked, takes its place.
  const own = look.accent.startsWith('#') ? look.accent : '', theirs = look.accent === 'system' ? sys : undefined;
  root.classList.toggle('user-accent', !!own);
  root.classList.toggle('sys-accent', !!theirs);
  if (theirs) {
    root.style.setProperty('--sys-accent-light', theirs.light);
    root.style.setProperty('--sys-accent-dark', theirs.dark);
    // Text on it, where white would not read (the Mac's yellow).
    root.style.setProperty('--sys-accent-text-light', theirs.text || textOn(theirs.light));
    root.style.setProperty('--sys-accent-text-dark', theirs.text || textOn(theirs.dark));
    root.style.setProperty('--sys-link-light', linkOn(theirs.light, false));
    root.style.setProperty('--sys-link-dark', linkOn(theirs.dark, true));
    setPrimary(root, 'sys-primary-light', theirs.light, theirs.text);
    setPrimary(root, 'sys-primary-dark', theirs.dark, theirs.text);
  }
  if (own) {
    // On dark, a lighter shade of it, as the systems' own accents are.
    const dark = mix(own, '#ffffff', 0.3);
    root.style.setProperty('--user-accent-light', own);
    root.style.setProperty('--user-accent-dark', dark);
    root.style.setProperty('--user-accent-text-light', textOn(own));
    root.style.setProperty('--user-accent-text-dark', textOn(dark));
    root.style.setProperty('--user-link-light', linkOn(own, false));
    root.style.setProperty('--user-link-dark', linkOn(dark, true));
    setPrimary(root, 'user-primary-light', own);
    setPrimary(root, 'user-primary-dark', dark);
  }
}
