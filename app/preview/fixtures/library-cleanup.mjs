// Music cleanup (homelab media music cleanup), for Library's smokes and the layout check.
import { tidy, tidyRun } from './library.mjs';

const found = {
  names: [
    { id: 'f00000000001', artist: 'The Weeknd', name: 'Blinding Lights', album: 'After Hours', was: 'Blinding Lights · The Weeknd [mp3xa.fm] · mp3xa.fm' },
    { id: 'f00000000002', artist: 'ABBA', name: 'Waterloo', album: 'Waterloo', was: 'ABBA - Waterloo' }],
  unnamed: [{ id: 'x/track 7.mp3', name: 'track 7.mp3', sub: 'New folder' }],
  twice: [
    { id: 'a00000000001', artist: 'Fleetwood Mac', name: 'Rumours', songs: 11, keep: 'FLAC', drop: 'MP3 128', size: 9e7, at: 'Fleetwood Mac/Rumours' },
    { id: 'a00000000002', artist: 'Daft Punk', name: 'One More Time', songs: 0, keep: 'AAC 256', drop: 'AAC 256', size: 9e6, at: 'Daft Punk/Discovery' }],
  artists: [
    { id: 'b00000000001', names: [{ name: 'Jay-Z', songs: 212 }, { name: 'JAY Z', songs: 31 }] },
    { id: 'b00000000002', names: [{ name: 'Beyoncé', songs: 140 }, { name: 'Beyonce', songs: 12 }] }],
  albums: [
    { id: 'e00000000001', artist: 'Drake', name: 'Views (explicit)', to: 'Views', songs: 20 },
    { id: 'e00000000002', artist: 'Green Day', name: '39/Smooth (PBTHAL 24/96)', to: '39/Smooth', songs: 10 },
    { id: 'e00000000003', artist: 'Drake', name: 'Maid of Honour (clean)', to: 'Maid of Honour', songs: 14 }],
  missing: [
    { id: 'c00000000001', artist: 'Radiohead', name: 'OK Computer', have: 11, of: 12, songs: ['7. Fitter Happier'] },
    { id: 'c00000000002', artist: 'The Smashing Pumpkins', name: 'Mellon Collie and the Infinite Sadness', have: 26, of: 28, songs: ['1-4', '2-9'] }],
  loose: [
    { id: 'd00000000001', kind: 'song', name: 'Go Your Own Way', sub: 'Rumours' }, { id: 'd00000000002', kind: 'empty', name: 'New folder', sub: '' },
    { id: 'd00000000003', kind: 'stray', name: 'rip.log', sub: 'OK Computer' }],
};
const none = { names: [], unnamed: [], twice: [], artists: [], albums: [], missing: [], loose: [] };
/** Library with Music cleanup's last look: found, none, or (without one) not looked yet. */
const cleanupTidy = (r, more = {}) => ({ ...tidy, ...more, libraries: tidy.libraries.map((l) => (l.kind !== 'music' ? l
  : { ...l, last: { ...l.last, ...(r ? { cleanup: tidyRun('cleanup', 0.1, { part: '', done: 0, ...r, counts: Object.fromEntries(Object.entries(r).map(([k, v]) => [k, (v || []).length])) }) } : {}) } })) });

export { cleanupTidy, found, none };
