import { cloneElement, isValidElement, type ComponentChildren, type VNode } from 'preact';
import { amountsHidden, asShown, dotted } from '../money';

// Hiding amounts covers what is there and moves nothing: a card is the same size with them hidden, so none slides into
// another's place. A figure keeps its width (Amount); what can't be said at all keeps its room, empty (veil).

/** A digit's own width with nothing in it, so no figure is on the page even for something that reads it. */
export const blank = (s: string): string => s.replace(/\d/g, '\u2007');

/** Words with nothing to read in them, about as wide: "Very good" and "Behind" say as much as a figure does. */
const mute = (s: string): string => blank(s).replace(/[A-Z]/g, 'N').replace(/[mw]/g, 'm').replace(/[fijlrt]/g, 'i').replace(/[a-hknopqsuvxyz]/g, 'n').replace(/[↑↓+−-]/g, 'n');
/** Classes that say which way it went, or how it stands: colour, and no width. */
const tones = /(^|\s)(fx-)?(in|out|warn|good|bad|over|under|up|down)(?=\s|$)/g;

const words = ['value', 'words', 'label'];
function clean(x: ComponentChildren): ComponentChildren {
  if (typeof x === 'string' || typeof x === 'number') return mute(String(x));
  if (Array.isArray(x)) return x.map(clean);
  if (!isValidElement(x)) return x;
  const v = x as VNode<Record<string, any>>, p: Record<string, any> = { title: undefined, 'aria-label': undefined };
  if (typeof v.props.class === 'string') p.class = v.props.class.replace(tones, '').trim();
  if (v.type === 'input') p.value = '';
  // A bar's length is a share, too.
  if (v.props.style && typeof v.props.style === 'object') p.style = Object.fromEntries(Object.entries(v.props.style).filter(([, x]) => !String(x).endsWith('%')));
  if ('good' in v.props) { p.good = null; p.dir = 'flat'; }
  if (typeof v.type === 'function') for (const k of words) if (typeof v.props[k] === 'string') p[k] = mute(v.props[k]);
  return v.props.children === undefined ? cloneElement(v, p) : cloneElement(v, p, clean(v.props.children));
}

/** A sentence with amounts in it: covered, it takes the lines the whole one took, so nothing under it moves up. */
export function sentence(make: () => ComponentChildren): ComponentChildren {
  if (!amountsHidden()) return make();
  return <span class="fx-sentence"><span class="fx-room" aria-hidden="true">{clean(asShown(make))}</span><span>{make()}</span></span>;
}

/** A share or a count, as wide covered as it is shown: "37%" is "••%". */
export function covered(make: () => string): ComponentChildren {
  if (!amountsHidden()) return make();
  const s = asShown(make);
  return <span class="fx-amount fx-masked" title="Amounts are hidden" data-size={blank(s)}><span class="fx-dots">{dotted(s)}</span></span>;
}

/** What make gives; while amounts are hidden, only the room it takes. */
export function veil(make: () => ComponentChildren): ComponentChildren {
  if (!amountsHidden()) return make();
  const x = asShown(make);
  if (x === null || x === undefined || x === '' || typeof x === 'boolean') return null;
  const c = clean(x);
  // An element keeps its own place among the others: a style that looks for it there still finds it.
  if (isValidElement(c) && typeof c.type === 'string') return cloneElement(c as VNode<any>, { class: `${(c.props as any).class || ''} fx-veil`.trim(), 'aria-hidden': 'true' });
  return <span class="fx-veil fx-veilin" aria-hidden="true">{c}</span>;
}
