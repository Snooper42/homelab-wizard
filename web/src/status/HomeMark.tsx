/** Each of Home's cards has a mark in a colour of its own, as Settings' pages have (the owner, Dec 23: "more lively with
 * colors"). Feather's icons (feathericons.com, MIT). */
export const homeMarks = {
  apps: 'M3 3h7v7H3zM14 3h7v7h-7zM14 14h7v7h-7zM3 14h7v7H3z',
  backups: 'M21 8v13H3V8M1 3h22v5H1zM10 12h4',
  machine: 'M2 3h20v14H2zM8 21h8M12 17v4',
  setup: 'M22 11.08V12a10 10 0 1 1-5.93-9.14M22 4 12 14.01l-3-3',
};
export const HomeMark = ({ of }: { of: keyof typeof homeMarks }) =>
  <span class={'homemark ' + of} aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={homeMarks[of]} /></svg></span>;
