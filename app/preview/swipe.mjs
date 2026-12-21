// A two-finger swipe (web/src/swipe.ts), checked under Node with wheel deltas shaped as a Mac trackpad sends them:
// a swipe's deltas grow then ease, every 16ms; after the fingers lift, momentum decays for a second or more.
// make frontend-check runs it. (The owner, Dec 3: "It breaks quite a bit. Especially when trying to swipe to the
// right on the trackpad.")
import { build } from 'esbuild';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = await build({ entryPoints: [join(here, '..', '..', 'web', 'src', 'swipe.ts')], bundle: true, format: 'esm', write: false, logLevel: 'warning' });
const { Swipe } = await import('data:text/javascript;base64,' + Buffer.from(out.outputFiles[0].text).toString('base64'));
let failed = 0;
const eq = (got, want, what) => { if (JSON.stringify(got) !== JSON.stringify(want)) { console.error(`swipe.ts: ${what}: ${JSON.stringify(got)}, want ${JSON.stringify(want)}`); failed++; } };

// [dx, dy, ms since the last event]. dir -1 is fingers to the right with natural scrolling (deltaX negative).
const gesture = (dir, dy = () => 0) => [2, 6, 12, 20, 26, 28, 26, 22, 16, 10].map((v, i) => [dir * v, dy(v, i), 16]);
const momentum = (dir) => { const f = []; for (let v = 10; v >= 0.5; v *= 0.93) f.push([dir * Math.round(v * 10) / 10, 0, 16]); return f; };
const then = (gap, frames) => frames.map((f, i) => (i ? f : [f[0], f[1], gap]));
function play(frames, inverted) {
  const s = new Swipe(), ways = [];
  let t = 1000;
  for (const [dx, dy, gap] of frames) { t += gap; const w = s.feed(dx, dy, t, inverted); if (w) ways.push(w); }
  return ways;
}

eq(play(gesture(-1)), ['back'], 'fingers to the right');
eq(play(gesture(1)), ['forward'], 'fingers to the left');
eq(play([...gesture(-1), ...momentum(-1)]), ['back'], 'momentum after a swipe is the same swipe');
// The momentum of the first is still coming when the second starts: each goes back (today's code: only the first).
eq(play([...gesture(-1), ...momentum(-1).slice(0, 20), ...then(40, gesture(-1)), ...momentum(-1)]), ['back', 'back'], 'two swipes back in a row');
eq(play([...gesture(-1), ...momentum(-1), ...then(90, gesture(-1))]), ['back', 'back'], 'a swipe right after momentum ends');
eq(play([...gesture(-1), ...momentum(-1).slice(0, 15), ...then(40, gesture(1))]), ['back', 'forward'], 'back, then forward at once');
// A hand's arc: a little off level, and uneven, still goes back.
eq(play(gesture(-1, (v) => -v * 0.3)), ['back'], 'a swipe at 17°');
eq(play(gesture(-1, (v, i) => (i % 3 === 0 ? -v * 0.7 : -v * 0.2))), ['back'], 'an uneven swipe at about 20°');
// The owner (Dec 21): "If I swipe diagonally it'll go forward or back too". A diagonal stroke is a scroll, never Back or
// Forward, whichever way it leans, with its momentum; and a swipe that starts level and turns diagonal stops counting.
eq(play([...gesture(-1, (v) => -v * 0.9), ...momentum(-1).map(([dx]) => [dx, dx * 0.9, 16])]), [], 'a stroke at 42°');
eq(play(gesture(1, (v) => v * 0.7)), [], 'a stroke at 35°, to the left');
eq(play(gesture(-1, (v, i) => (i % 3 === 0 ? -v * 1.3 : -v * 0.4))), [], 'an uneven stroke at about 35°');
eq(play(gesture(-1, (v, i) => (i < 3 ? 0 : -v * 1.2))), [], 'a swipe that starts level and turns diagonal');
// Scrolling the page up or down never goes back, even drifting sideways.
eq(play([1, 3, 6, 10, 14, 16, 16, 14, 12, 10, 10, 10, 10, 10].map((v, i) => [i % 2 ? -v * 1.2 : -v * 0.3, v * 2, 16])), [], 'a scroll down that drifts sideways');
// A scroll down, its momentum still coming, then a swipe: the swipe goes back.
eq(play([...gesture(-1).map(([dx]) => [0, -dx * 2, 16]), ...momentum(1).slice(0, 20).map(([dx]) => [0, dx * 2, 16]), ...then(40, gesture(-1))]), ['back'], 'a swipe right after a scroll');
// Natural scrolling off: WebKit flips the deltas and says so; the fingers to the right are still Back.
eq(play(gesture(1), false), ['back'], 'fingers to the right, natural scrolling off');
eq(play(gesture(-1), true), ['back'], 'fingers to the right, natural scrolling on');
// A short nudge is no swipe.
eq(play([[-2, 0, 16], [-5, 0, 16], [-8, 0, 16], [-6, 0, 16], [-3, 0, 16]]), [], 'a nudge');
// A pause ends a swipe: two halves 400ms apart are two nudges.
eq(play([...gesture(-1).slice(0, 6), ...then(400, gesture(-1).slice(0, 6))]), [], 'two halves apart');
// A scroller under the pointer took the start of a swipe (it scrolled to its edge): the rest doesn't go back.
{
  const s = new Swipe(), ways = [];
  let t = 1000;
  gesture(-1).forEach(([dx, dy], i) => { t += 16; if (i < 3) s.taken(dx, dy, t); else { const w = s.feed(dx, dy, t); if (w) ways.push(w); } });
  for (const [dx, dy] of momentum(-1)) { t += 16; const w = s.feed(dx, dy, t); if (w) ways.push(w); }
  eq(ways, [], 'a swipe a scroller took');
}
// The owner (Dec 21): "a long gesture goes back multiple pages". One long stroke is one Back, however it goes:
// - fast, slowing to a few pixels mid-way (the fingers' arc), then fast again;
eq(play([...gesture(-1), ...[3, 2, 3].map((v) => [-v, 0, 16]), ...gesture(-1).slice(1), ...momentum(-1)]), ['back'], 'a long stroke that slows mid-way');
// - its momentum, which a Mac sends in whole pixels that wobble on the way down;
eq(play([...gesture(-1), ...[9, 8, 8, 7, 6, 6, 5, 4, 5, 3, 4, 2, 3, 2, 3, 1, 2, 1, 2, 1, 1].map((v) => [-v, 0, 16])]), ['back'], 'momentum that wobbles');
// - slow all the way, a few pixels a frame, for a second and a half.
eq(play(Array.from({ length: 90 }, (_, i) => [-[3, 5, 2, 4, 6, 3][i % 6], 0, 16])), ['back'], 'a long slow stroke');
if (failed) process.exit(1);
console.log('swipe.ts: ok');
