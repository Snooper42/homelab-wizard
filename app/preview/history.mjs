// Back and Forward's list (web/src/history.ts), checked under Node: a cap of 100 steps, no step twice in a row,
// stale or damaged kept lists dropped, Forward cleared by a new step, the tab each screen was last on kept.
// make frontend-check runs it.
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = await build({ entryPoints: [join(here, '..', '..', 'web', 'src', 'history.ts')], bundle: true, format: 'esm', write: false, logLevel: 'warning' });
const h = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
const fail = (why) => { console.error('history.ts: ' + why); process.exit(1); };
const eq = (a, b, what) => { if (JSON.stringify(a) !== JSON.stringify(b)) fail(`${what}: ${JSON.stringify(a)}, want ${JSON.stringify(b)}`); };
const known = (s) => ['status', 'tidy', 'finances', 'settings', 'app'].includes(s);

// Steps, Back and Forward.
let t = new h.Trail({}, known);
t.move({ screen: 'status' });
eq(t.move({ screen: 'status' }), false, 'the same place again is no step');
t.move({ screen: 'tidy', tab: 'overview' });
t.move({ screen: 'tidy', tab: 'tv' });
eq(t.stepBack(), { screen: 'tidy', tab: 'overview' }, 'back');
eq(t.peekForward(), { screen: 'tidy', tab: 'tv' }, 'forward is where back left');
eq(t.stepBack(), { screen: 'status' }, 'back again');
eq(t.stepBack(), undefined, 'nothing before the first');
eq(t.stepForward(), { screen: 'tidy', tab: 'overview' }, 'forward');
t.move({ screen: 'finances' });
eq(t.ahead, [], 'a new step clears Forward');
eq(t.last, { tidy: 'tv' }, "each screen's last tab");

// A cap of 100, and no step twice in a row.
t = new h.Trail({}, known);
t.move({ screen: 'status' });
for (let i = 0; i < 250; i++) t.move({ screen: 'tidy', tab: 'tab' + i });
eq(t.back.length, h.KEEP, 'kept to 100');
eq(t.back[t.back.length - 1], { screen: 'tidy', tab: 'tab248' }, 'the newest kept');
t = new h.Trail({}, known);
t.move({ screen: 'status' }); t.move({ screen: 'tidy' }); t.move({ screen: 'status' });
t.back.push({ screen: 'status' }); // a list kept by an older build, with the place it is on at its top
eq(t.stepBack(), { screen: 'tidy' }, 'a step to where the window is is skipped');

// The page read again on an older entry of the browser's: two steps back, then one forward.
t = new h.Trail({ back: [{ screen: 'status' }, { screen: 'tidy' }] }, known);
t.land(-2, { screen: 'finances' }); t.settle({ screen: 'status' });
eq(t.back, [], 'nothing before the first entry');
eq(t.ahead, [{ screen: 'finances' }, { screen: 'tidy' }], 'both steps are ahead, the nearest last');
t.land(1, { screen: 'status' }); t.settle({ screen: 'tidy' });
eq([t.back, t.ahead], [[{ screen: 'status' }], [{ screen: 'finances' }]], 'one step forward again');
t.land(0, { screen: 'tidy' }); t.settle({ screen: 'tidy' });
eq([t.back.length, t.ahead.length], [1, 1], 'read again where it was: no step');

// What came from localStorage: damaged, stale, or from a screen there is no more.
t = new h.Trail({ back: [{ screen: 'status' }, { screen: 'status' }, { screen: 'gone' }, null, 7, { screen: 'app' }, { screen: 'app', app: 'jellyfin' }, { screen: 'tidy', tab: 3 }], ahead: 'nope', last: { tidy: 'tv', gone: 'x', finances: 5 } }, known);
eq(t.back, [{ screen: 'status' }, { screen: 'app', app: 'jellyfin' }, { screen: 'tidy' }], 'sanitized back');
eq(t.ahead, [], 'sanitized forward');
eq(t.last, { tidy: 'tv' }, 'sanitized last tabs');
eq(JSON.parse(JSON.stringify(t)).back.length, 3, 'kept as JSON');
eq(new h.Trail(undefined, known).back, [], 'nothing kept');

// Listeners hear each change, and can stop.
t = new h.Trail({}, known);
let heard = 0;
const stop = t.subscribe(() => heard++);
t.move({ screen: 'status' }); t.move({ screen: 'tidy' }); t.stepBack();
stop(); t.stepForward();
eq(heard, 3, 'listeners');
console.log('history.ts: ok');
