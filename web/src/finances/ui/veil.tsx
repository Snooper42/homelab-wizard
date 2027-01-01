import { cloneElement, isValidElement, type ComponentChildren, type VNode } from 'preact';
import { amountsHidden, asShown, dotted } from '../money';

// Hiding amounts covers what is there and moves nothing: a card is the same size with them hidden, so none slides into
// another's place. A figure keeps its width (Amount); what can't be said at all keeps its room, empty (veil).

/** Every digit a nought: as wide, in any font, and it says nothing. Only for what a style draws (data-size), never as words on the page. */
export const blank = (s: string): string => s.replace(/\d/g, '0');

/** Words as wide as they were, with nothing to read in them: "Very good" and "Behind" say as much as a figure does. */
const mute = (s: string): string => s.replace(/\d/g, '').replace(/[↑↓]/g, '↕').replace(/\p{L}+/gu, (w) => { const l = [...w].sort(), as = l.join(''); return as === w ? l.reverse().join('') : as; }); // "Up", in order, is "Up".
/** The same, a figure's digits drawn by their style (.fx-n), so none is in the page's words. */
const muted = (s: string): ComponentChildren => {
  const parts = s.split(/(\d+)/);
  // One piece: a row that spaces its parts sees one, as with the words themselves.
  return parts.length === 1 ? mute(s) : <span>{parts.map((x, i) => (i % 2 ? <i key={i} class="fx-n" data-n={blank(x)} /> : mute(x)))}</span>;
};
/** Classes that say which way it went, or how it stands: colour, and no width. */
const tones = /(^|\s)(fx-)?(in|out|warn|good|bad|over|under|up|down)(?=\s|$)/g;

const words = ['value', 'words', 'label'];
function clean(x: ComponentChildren): ComponentChildren {
  if (typeof x === 'string' || typeof x === 'number') return muted(String(x));
  if (Array.isArray(x)) return x.map(clean);
  if (!isValidElement(x)) return x;
  const v = x as VNode<Record<string, any>>, p: Record<string, any> = { title: undefined, 'aria-label': undefined };
  if (typeof v.props.class === 'string') p.class = v.props.class.replace(tones, '').trim();
  if (v.type === 'input') p.value = '';
  // A bar's length is a share, too.
  if (v.props.style && typeof v.props.style === 'object') p.style = Object.fromEntries(Object.entries(v.props.style).filter(([, x]) => !String(x).endsWith('%')));
  if ('good' in v.props) { p.good = null; p.dir = 'flat'; }
  if (typeof v.type === 'function') for (const k of words) if (typeof v.props[k] === 'string') p[k] = k === 'label' ? mute(v.props[k]) : muted(v.props[k]);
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
