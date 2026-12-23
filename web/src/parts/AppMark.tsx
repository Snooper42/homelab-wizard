// An app's mark: the logo the app ships for it, else its own icon, else its first letter (an app's page; Status's
// categories, small), in that order as the iPhone app's AppIconView.

import { useEffect, useState } from 'preact/hooks';
import { appLogos } from '../status/appLogos';

/** The app whose logo an id shows: its own, else its app's, for a helper (immich-database, paperless-db, moneymatter-db)
 * or an app named without its part (moneymatter, whose logo is moneymatter-frontend's). */
export function logoId(id?: string): string {
  if (!id) return '';
  for (let base = id; ; base = base.slice(0, base.lastIndexOf('-'))) {
    for (const c of [base, base + '-server', base + '-frontend']) if (appLogos.has(c)) return c;
    if (!base.includes('-')) return '';
  }
}

/** The logo shipped for an app (web/dist/applogos, made by web/logos.py), or '' when there's none. */
export const shippedLogo = (id?: string) => { const l = logoId(id); return l ? `applogos/${l}.png` : ''; };
/** Its smaller copies (web/logos.py's SMALLER), for the page to decode no more than it draws: a 512 px logo is a
 * megabyte once decoded, and All apps shows every one. */
const shippedSizes = (src: string) => src.replace(/^applogos\/(.+)$/, 'applogos/96/$1 96w, applogos/192/$1 192w, applogos/$1 512w');

/** Pinched larger (an iPad's Safari picks a picture by its size on the page, never by the pinch): the full logos from
 * then on, so none blurs. */
let pinched = false;
const pinch = globalThis.visualViewport;
function usePinched(): boolean {
  const [is, set] = useState(pinched);
  useEffect(() => {
    if (pinched || !pinch) { set(pinched); return; }
    const look = () => { if (pinch.scale > 1.2) { pinched = true; set(true); pinch.removeEventListener('resize', look); } };
    pinch.addEventListener('resize', look);
    return () => pinch.removeEventListener('resize', look);
  }, []);
  return is;
}

export function AppMark({ name, icon: own, small, id, quiet }: { name: string; icon: string; small?: boolean; id?: string;
  /** Its letter drawn by the stylesheet, out of the text (an app's row on Status, whose words the row's text is). */
  quiet?: boolean }) {
  const shipped = shippedLogo(id), icon = shipped || own;
  const [broken, setBroken] = useState(''), full = usePinched();
  const [drawn, setDrawn] = useState({ of: '', size: '' });
  if (!icon || broken === icon) {
    return quiet ? <span class={'appmark quiet' + (small ? ' mini' : '')} aria-hidden="true" data-letter={name.slice(0, 1)} />
      : <span class={'appmark' + (small ? ' mini' : '')} aria-hidden="true">{name.slice(0, 1)}</span>;
  }
  const picture = /^data:image\/(png|jpeg|webp)/.test(icon), size = drawn.of === icon ? drawn.size : '';
  const measure = (w: number) => setDrawn({ of: icon, size: w > 0 && w <= 24 && !icon.startsWith('data:image/svg') ? 'small' : picture && w >= 120 ? 'fill' : '' });
  return (
    // A shipped logo is a whole rounded tile already (as the iPhone's): it fills the mark.
    <span class={'appmark icon' + (size === 'fill' || (shipped && icon === shipped) ? ' fill' : '') + (small ? ' mini' : '')} aria-hidden="true">
      {/* Drawn with the page, not after it: Safari decodes a large picture (the full logo, on a page zoomed or pinched larger)
          by itself later, and an iPad left the tile blank (the owner, Dec 23). */}
      <img src={icon} alt="" decoding="sync" class={size === 'small' ? 'small' : ''} onError={() => setBroken(icon)}
        // The largest a mark is drawn: 34 pt small (Overview's logos), 88 pt else (an app to add's head).
        {...(shipped && icon === shipped ? { srcset: shippedSizes(shipped), sizes: full ? '512px' : small ? '34px' : '88px' } : {})}
        onLoad={(e) => measure((e.currentTarget as HTMLImageElement).naturalWidth)} />
    </span>
  );
}
