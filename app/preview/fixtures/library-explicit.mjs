// Music's clean albums (homelab media music explicit), for Library's smokes and the layout check.
import { tidy, tidyRun } from './library.mjs';

const clean = [
  { artist: 'Olivia Rodrigo', album: 'SOUR', songs: 11 },
  { artist: 'Taylor Swift', album: 'evermore (deluxe)', songs: 17 },
  { artist: 'Ariana Grande', album: 'eternal sunshine deluxe: brighter days ahead', songs: 19, why: 'Soulseek shows nothing for it' },
  { artist: 'Beyoncé', album: 'RENAISSANCE', songs: 16, why: 'Nobody shares a whole one now' },
];
/** Library with slskd set up, and Music's last look at the clean albums (none yet without one). */
const explicitTidy = (found, activity = []) => ({ ...tidy, activity: [...tidy.activity, ...activity], libraries: tidy.libraries.map((l) => (l.kind !== 'music' ? l
  : { ...l, soulseek: true, last: { ...l.last, ...(found ? { explicit: tidyRun('explicit', 0.1, { swapped: 0, clean: found }) } : {}) } })) });

export { clean, explicitTidy };
