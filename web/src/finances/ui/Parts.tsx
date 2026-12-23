import type { JSX } from 'preact';
import { useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';

/**
 * A long page a part at a time on a phone, where all of it was screens of scrolling; whole on anything wider.
 * Answers whether a part shows, and the row that picks one (none where the page is whole).
 */
export function useParts<P extends string>(on: boolean | undefined, label: string, options: [P, string][]): { shows: (p: P) => boolean; bar: JSX.Element | null } {
  const [part, setPart] = useState<P>(options[0][0]);
  const now = options.some(([p]) => p === part) ? part : options[0][0];
  return {
    shows: (p) => !on || p === now,
    bar: on && options.length > 1 ? <div class="fx-payviews fx-parts"><Segmented label={label} value={now} pick={(k) => setPart(k as P)} options={options} /></div> : null,
  };
}
