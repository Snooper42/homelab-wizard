// An album's files said as its songs (web/src/tidy/songs.ts): numbers read only when the whole folder is numbered, and a
// name that starts with a number kept whole. Checked under Node; make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const out = await build({ stdin: { contents: `export { songs } from './web/src/tidy/songs';`, resolveDir: root, loader: 'ts' }, bundle: true, write: false, format: 'esm' });
const { songs } = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const same = (what, files, want) => {
  const m = songs(files), got = files.map((f) => { const s = m.get(f); return s ? `${s.n}|${s.title}` : null; });
  if (JSON.stringify(got) !== JSON.stringify(want)) { console.error(`songs: ${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`); failed++; }
};

same('numbered', ['01 Harbor.flac', '02. Low Tide.mp3', '10 - Home, Again.m4a'], ['1|Harbor', '2|Low Tide', '10|Home, Again']);
same('two discs', ['Disc 1/01 Harbor.flac', 'Disc 1/02 Tide.flac', 'Disc 2/01 Home.flac', 'Disc 2/02 Away.flac'], ['1|Harbor', '2|Tide', '1|Home', '2|Away']);
same('disc and track', ['1-01 Harbor.flac', '1-02 Tide.flac', '2-01 Home.flac'], ['1|Harbor', '2|Tide', '1|Home']);
same('a song named with a number', ['99 Problems.mp3', 'Encore.mp3'], ['|99 Problems', '|Encore']);
same('a single', ['7 Years.mp3'], ['|7 Years']);
same('songs named with the same number', ['99 Red Balloons.mp3', '99 Problems.mp3'], ['|99 Red Balloons', '|99 Problems']);
same('a numbered song named with a number', ['01 1999.mp3', '02 7 Years.mp3'], ['1|1999', '2|7 Years']);
same('the artist before every name', ['01 - The Lanterns - Harbor.mp3', '02 - The Lanterns - Tide.mp3'], ['1|Harbor', '2|Tide']);
same('a dash in one name only', ['01 Suite - Part 1.mp3', '02 Tide.mp3'], ['1|Suite - Part 1', '2|Tide']);
same('not a song', ['01 Harbor.flac', 'booklet.pdf', '02 Tide.flac'], ['1|Harbor', null, '2|Tide']);

if (failed) process.exit(1);
console.log('songs ok: an album reads as its songs');
