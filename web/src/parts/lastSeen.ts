// What a card last had to say, kept while the app is open: coming back to a page draws it at once, and the fresh answer
// takes its place. Without it a card read a moment later came in from nothing each time, and pushed the page down.
const last = new Map<string, unknown>();
export const lastSeen = <T>(card: string, none: T): T => (last.has(card) ? last.get(card) as T : none);
/** Keeps what a card says, and hands it back. */
export function seen<T>(card: string, says: T): T { last.set(card, says); return says; }
