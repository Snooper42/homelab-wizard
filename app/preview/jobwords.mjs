// The job card's words (web/src/tidy/jobWords.ts), checked under Node, from the owner's own cards (Nov 29): a stop is a
// pause, never a failure; a failure says its cause once, never "stopped with an error: the log says why"; a done job's
// headline is what changed, with its figures as chips and no LRCLIB; a real problem gets its button. make frontend-check
// runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = await build({ entryPoints: [join(here, '..', '..', 'web', 'src', 'tidy', 'jobWords.ts')], bundle: true, format: 'esm', write: false, logLevel: 'warning' });
const w = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
const fail = (why) => { console.error('jobWords.ts: ' + why); process.exit(1); };
const eq = (a, b, what) => { if (JSON.stringify(a) !== JSON.stringify(b)) fail(`${what}: ${JSON.stringify(a)}, want ${JSON.stringify(b)}`); };

const base = { title: 'Adding lyrics', kind: 'music', action: 'lyrics', lines: [], progress: { done: 334, total: 13933, label: 'Lyrics', note: '02 Divine (Meditation).m4a' } };

// The four states; a Stop press is a pause.
eq(w.stateOf(base), 'running', 'running');
eq(w.stateOf({ ...base, stopping: true }), 'stopping', 'stopping');
eq(w.stateOf({ ...base, ended: { ok: true } }), 'done', 'done');
eq(w.stateOf({ ...base, ended: { ok: false, why: 'music lyrics stopped with an error: the log says why' } }), 'failed', 'failed');
eq(w.stateOf({ ...base, stopping: true, ended: { ok: false, why: 'music lyrics stopped with an error: the log says why' } }), 'paused', 'stopped by you');

// Running: how far, in one figure.
eq(w.howFar(base.progress), '334 of 13,933 · 2%', 'how far');
eq(w.howFar(undefined), '', 'nothing yet');

// Stopped: one calm line, no command to type.
const paused = w.pausedLine({ ...base, stopping: true, ended: { ok: false } });
eq(paused, 'Paused adding lyrics · 334 of 13,933 checked — ready to pick up where you left off', 'paused line');
if (/again|command|error/i.test(paused)) fail('the pause says ' + paused);

// Didn't finish: the cause from its own line, said once, never the wrapper.
const verify = { title: 'Checking nothing went missing', kind: 'music', action: 'verify', ended: { ok: false, why: 'music verify stopped with an error: the log says why' },
  lines: [{ tone: 'bad', text: "There's no backup of your originals to compare with." }, { tone: 'bad', text: 'music verify stopped with an error: the log says why' }] };
eq(w.causeOf(verify), "There's no backup of your originals to compare with.", 'the cause');
eq(w.problems(verify), [], 'the cause is not said again below it');
eq(w.causeOf({ ...verify, lines: [] }), 'It stopped before it finished.', 'no line: plainly, not the wrapper');
eq(w.causeOf({ ...verify, lines: [], ended: { ok: false, why: 'the drive went away' } }), 'The drive went away.', 'its own why, plain');

// Done: what changed, figures as chips, LRCLIB nowhere, and the problems with their buttons.
const lyrics = { ...base, ended: { ok: true },
  result: { action: 'lyrics', ok: true, songs: 13933, added: 0, upgraded: 2, synced: 10963, plain: 440, instrumental: 673, not_found: 1826, untagged: 0, failed: 33 },
  lines: [
    { tone: 'ok', text: 'Lyrics added to 0 songs; 2 plain ones replaced by time-synced' },
    { tone: '', text: "1,826 aren't on LRCLIB yet: asked again in a month" },
    { tone: 'warn', text: "LRCLIB didn't answer for 33 songs: run it again later" },
    { tone: 'warn', text: "Couldn't tell Navidrome about the new lyrics: no admin login: put a Navidrome administrator's user name and password in Settings › Navidrome" },
    { tone: 'warn', text: "LRCLIB didn't answer for 33 songs: run it again later" },
  ] };
const s = w.summary(lyrics);
eq(s.headline, 'Lyrics updated — 2 songs upgraded to synced lyrics', 'the headline');
eq(s.chips.map((c) => `${c.n} ${c.words}`), ['13933 checked', '10963 synced', '440 plain', '673 instrumental', '1826 no online match'], 'the chips');
const ps = w.problems(lyrics);
eq(ps.length, 2, 'each problem once');
eq(ps[0].retry, 33, 'Retry 33');
if (/LRCLIB/.test(JSON.stringify([s, ps]))) fail('LRCLIB on the card');
if (ps.some((p) => /: .*: /.test(p.text))) fail('a chain of colons: ' + ps.map((p) => p.text).join(' | '));
eq(ps[1].settings, { name: 'Navidrome', keys: ['NAVIDROME_ADMIN_USER', 'NAVIDROME_ADMIN_PASSWORD'] }, 'Open Navidrome settings →');
eq(ps[1].text, "Couldn't tell Navidrome about the new lyrics. Put a Navidrome administrator's user name and password in Settings › Navidrome.", 'what happened, then what to do');

// Any other job: its done line, and a counted note as a chip.
const other = w.summary({ title: 'Checking Downloads', kind: 'inbox', action: 'scan', ended: { ok: true }, lines: [{ tone: 'ok', text: '1 download filed' }, { tone: '', text: '3 wait for your OK' }] });
eq(other, { headline: '1 download filed', chips: [{ n: 3, words: 'wait for your OK', title: 'wait for your OK' }] }, 'another job');

// A TV scan (the owner, Dec 21: "Reading: 495 done", "Could free: about 0 bytes" beside "18 to shrink"): what could
// shrink and about how much; why behind ⓘ; not the 495 files read, which never matched the page's episodes.
const tvScan = { title: 'Scanning TV', kind: 'tv', action: 'scan', lines: [{ tone: 'ok', text: 'Reading: 495 done' }], ended: { ok: true },
  result: { action: 'scan', ok: true, files: 495, bytes: 87.2e9, bloated: 18, saving: 41.3e9, unreadable: 0,
    reasons: { 'video is H264': 18, '2 extra audio tracks': 3, '1 extra audio track': 2 }, duplicates: 2, missing: 670 } };
eq(w.summary(tvScan), { headline: 'Scanned: 18 videos could shrink, about 41.3 GB', chips: [
  { n: 18, words: 'with H264 video' }, { n: 5, words: 'with extra audio tracks' }, { n: 2, words: 'twice in the library' }] }, 'a TV scan');
eq(w.summary({ ...tvScan, result: { ...tvScan.result, bloated: 0, saving: 0, reasons: {}, duplicates: 0, unreadable: 1 } }),
  { headline: 'Scanned: nothing to shrink', chips: [{ n: 1, words: 'unreadable' }] }, 'a TV scan with nothing to shrink');
// A scan whose estimate is unknown says no size, never "about 0 bytes".
eq(w.summary({ ...tvScan, result: { ...tvScan.result, saving: 0 } }).headline, 'Scanned: 18 videos could shrink', 'no estimate');
console.log('jobWords.ts: ok');
