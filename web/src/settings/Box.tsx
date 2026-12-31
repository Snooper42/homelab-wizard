import type { ComponentChildren } from 'preact';

// Settings' pages as System Settings draws its own (the owner's pick, Dec 3): a few rounded boxes of rows, a small
// heading over each, the thing's name on the left and its control on the right. The .env form's boxes are the same
// (.setgroup, .setbox: Form.tsx).

/** A box of rows, its small heading over it (none when left out), and a button or two under it at the right. */
export function Box({ head, id, foot, children }: { head?: ComponentChildren; id?: string; foot?: ComponentChildren; children: ComponentChildren }) {
  return (
    <section class="setgroup" id={id}>
      {head && <h3 class="boxhead">{head}</h3>}
      <div class="setbox">{children}</div>
      {foot && <div class="boxfoot">{foot}</div>}
    </section>
  );
}

export interface BoxRowProps {
  /** Before the name: a person's initial. */
  lead?: ComponentChildren;
  name: ComponentChildren;
  /** A few grey words under the name. */
  sub?: ComponentChildren;
  /** At the right: a switch, a button, a value in grey. */
  end?: ComponentChildren;
  /** What it opens, for a list of pages. */
  id?: string;
  /** The row opens a page: the whole row is the button, with › at its end. */
  onOpen?: () => void;
  /** It opens in place instead: whether it is open, and what it opens. */
  expanded?: boolean;
  controls?: string;
}

const chevron = <svg class="boxchev" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>;

export function BoxRow({ lead, name, sub, end, id, onOpen, expanded, controls }: BoxRowProps) {
  const body = <>
    {lead}
    <span class="boxname">{name}{sub && <span class="boxsub">{sub}</span>}</span>
    {(end || onOpen) && <span class="boxend">{end}{onOpen && chevron}</span>}
  </>;
  return onOpen ? <button type="button" class="boxrow open" data-page={id} aria-expanded={expanded} aria-controls={expanded ? controls : undefined} onClick={onOpen}>{body}</button> : <div class="boxrow" data-page={id}>{body}</div>;
}

/** The rest of a page's own card (People, Phones, Appearance, Alerts sent), boxed under its title as the other pages' rows are. */
export const CardBody = ({ children }: { children: ComponentChildren }) => <div class="setbox cardbody">{children}</div>;
