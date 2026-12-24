// Between Settings, which has the page, and Finances, which draws it: neither loads the other for it.
export const connections = {
  /** Whether Settings lists Connections: Finances says. */
  may: () => false,
  /** Draws the page, or takes it away. */
  show: (_on: boolean) => {},
  /** Settings' list again: may() says something else now. */
  changed: () => {},
};
