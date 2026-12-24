import type { ComponentChildren } from 'preact';

/** The icon of each of Finances' pages, in its menu and on it while it has nothing yet. */
export const pageIcons: Record<string, string> = {
  overview: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
  transactions: 'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
  budgets: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10zM12 11a1 1 0 1 0 0 2 1 1 0 0 0 0-2z',
  bills: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM12 7v8M14.5 8.5H10.8a1.6 1.6 0 0 0 0 3.2h2.4a1.6 1.6 0 0 1 0 3.2H9.5',
  goals: 'M5 21V4M5 4h12l-2.5 4L17 12H5',
  investments: 'M4 20h16M7 16v-5M12 16V7M17 16v-8',
  accounts: 'M3 9l9-5 9 5M5 9v9M10 9v9M14 9v9M19 9v9M3 20h18',
  worth: 'M3 17l6-6 4 4 8-8M15 7h6v6',
  collection: 'M7 3h10v18H7zM10 7h4',
  reports: 'M12 3a9 9 0 1 0 9 9h-9zM15 3.5A9 9 0 0 1 20.5 9H15z',
};

export interface BlankProps {
  /** Whose icon it wears: a page's. */
  icon: string;
  /** What isn't there yet, in a few words. */
  children: ComponentChildren;
  /** The one button that starts it; none on a device that may only look. */
  label?: string;
  go?: () => void;
}

/** A page or card with nothing in it yet: its icon, a few words, and the one thing to press. */
export function Blank({ icon, children, label, go }: BlankProps) {
  return (
    <div class="fx-blank">
      <span class="fx-blankicon" aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={pageIcons[icon]} /></svg></span>
      <p>{children}</p>
      {go && label && <button type="button" class="small" onClick={go}>{label}</button>}
    </div>
  );
}
