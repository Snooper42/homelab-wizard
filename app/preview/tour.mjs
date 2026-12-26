// The README's moving picture (docs/images/tour.gif, and tour-dark.gif in dark): the app in a window on its own
// colours, a headline to each screen, a cursor that goes from one to the next, and the web page on a phone at the end.
//
//   node app/preview/tour.mjs            (light; needs Playwright, Chromium and ffmpeg)
//   node app/preview/tour.mjs dark       (the same in dark)
//
// Not a recording: each screen is a sharp still of the app against the fake backend, and the frames between them are
// drawn one by one. A screen that stands is one frame shown for long, so the file stays small and runs the same twice.
// The example state is shoot.mjs's own (fixtures.mjs's mock), so the two never drift apart.
import { existsSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { mock } from './fixtures.mjs';
import { phoneMock, here, root } from './fixtures/base.mjs';
import { chromium } from './fixtures/browser.mjs';

const dark = process.argv.includes('dark'), scheme = dark ? 'dark' : 'light';
const work = mkdtempSync(join(tmpdir(), 'homelab-tour-'));

// The whole catalog, installed and well: an app added to the homelab is in the next picture by itself. Left out: what
// only helps another app, and a second form of one (Jellyfin in a container beside the Mac's own).
const base = JSON.parse(JSON.stringify(mock));
const second = new Set(['jellyfin-container', 'tailnet-dns', 'firefly-iii-importer', 'beszel-agent']);
const every = base.catalog.apps.filter((a) => a.kind !== 'helper' && !second.has(a.id));
const vik = base.status.apps.find((x) => x.id === 'vikunja');
const well = { state: 'running', health: 'healthy', since: vik.since, updatedAt: vik.updatedAt };
base.status.apps = every.map((a) => ({ id: a.id, name: a.name, ...base.status.apps.find((x) => x.id === a.id), ...well }));
// Each copied last night; its own drive is there.
const copy = base.backups.copies.find((c) => c.id === 'vikunja');
base.backups.copies = base.backups.copies.map((c) => ({ ...c, state: 'fresh', newest: copy.newest }));
base.backups.nights = base.backups.nights.map((n) => ({ ...n, apps: Object.fromEntries(Object.keys(n.apps || {}).map((id) => [id, 'copied'])) }));
base.tidy.libraries = base.tidy.libraries.map((l) => ({ ...l, found: true, notSetUp: false }));
// Set up already, so the phone's Home shows the homelab and not what is left to do.
if (base.setup) base.setup = Array.isArray(base.setup) ? base.setup.map((x) => ({ ...x, state: 'done' })) : base.setup;

const browser = await chromium.launch();
const APP = { width: 1120, height: 730 }, PHONE = { width: 390, height: 844 };
async function openApp(viewport, screen, phone) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, colorScheme: scheme });
  const page = await ctx.newPage();
  page.on('pageerror', (e) => { throw e; });
  await page.addInitScript({ content: `window.__MOCK = ${JSON.stringify({ ...base, ...phoneMock(phone), screen })};\n${readFileSync(join(here, 'mock.js'), 'utf8')}` });
  await page.addInitScript(() => { try { localStorage.setItem('homelab.overnightHidden', new Date().toDateString()); } catch { /* none */ } });
  await page.goto(pathToFileURL(join(root, 'web', 'dist', 'index.html')).href);
  await page.evaluate((c) => document.documentElement.classList.add('preview', ...c), phone || []);
  await page.waitForTimeout(900);
  return page;
}

// ---- The stills: each screen, and where on it the cursor presses to reach the next.
const side = (key) => `#statusSide button[data-key="${key}"]`;
const nav = (key) => `nav button[data-screen=${key}]`;
const scenes = [
  { says: 'Everything you run, at a glance', hold: 2200, press: side('media-automation') },
  { says: 'Ask for a film, an album, a book or a game', hold: 900, scrollTo: '#statusPart .cattile[data-app="droppedneedle"]' },
  { says: 'Ask for a film, an album, a book or a game', hold: 2400, press: side('household') },
  { hold: 350, press: '#statusPart .cattile[data-app="vikunja"] .catname' },
  { says: 'Restart it, read its log, undo an update', hold: 2200, press: side('backups') },
  { says: 'Copied every night, proven to restore', hold: 2200, press: side('subscriptions') },
  { says: 'See what you no longer pay for', hold: 2600, press: nav('tidy') },
  { says: 'Music, films and books, filed for you', hold: 2200, press: nav('finances') },
  { hold: 350, press: '#finMenu .finmenu > li > button:has(span:text-is("Net worth"))' },
  { says: 'Your money, counted at home', hold: 2200 },
];
const app = await openApp(APP, 'status');
for (const [i, s] of scenes.entries()) {
  await app.mouse.move(APP.width - 2, APP.height - 2);
  await app.waitForTimeout(700);
  if (s.press) await app.locator(s.press).first().scrollIntoViewIfNeeded(); // in the picture, before it's taken
  await app.waitForTimeout(150);
  s.png = join(work, `scene${i}.png`);
  await app.screenshot({ path: s.png });
  if (s.scrollTo) await app.locator(s.scrollTo).first().evaluate((e) => e.scrollIntoView({ block: 'start', behavior: 'instant' }));
  if (!s.press) continue;
  const to = app.locator(s.press).first();
  const box = await to.boundingBox();
  if (!box || box.y + box.height > APP.height) throw new Error('out of the picture: ' + s.press);
  s.at = [box.x + Math.min(box.width / 2, 60), box.y + box.height / 2];
  await to.click();
}
const phone = await openApp(PHONE, 'status', ['companion', 'can-change']);
const phonePng = join(work, 'phone.png');
await phone.screenshot({ path: phonePng });

/** An app's logo as the page finds it (parts/AppMark.tsx): its own, or its app's. */
function logo(id) {
  for (let b = id; ; b = b.slice(0, b.lastIndexOf('-'))) {
    for (const c of [b, `${b}-server`, `${b}-frontend`]) { const f = join(root, 'web', 'dist', 'applogos', '192', `${c}.png`); if (existsSync(f)) return f; }
    if (!b.includes('-')) throw new Error('no logo for ' + id);
  }
}

// ---- The stage they are shown on.
const W = 1200, H = 808, scale = 0.94, top = 92; // the window's scale, and where it begins
const left = Math.round((W - APP.width * scale) / 2);
const data = (file, type = 'png') => `data:image/${type};base64,${readFileSync(file).toString('base64')}`;
const stage = await (await browser.newContext({ viewport: { width: W, height: H }, colorScheme: scheme })).newPage();
await stage.setContent(`<!doctype html><style>
  @font-face { font-family:Inter; src:local("Inter"); font-weight:100 900; }
  * { box-sizing:border-box; margin:0; }
  body { width:${W}px; height:${H}px; overflow:hidden; font-family:Inter, -apple-system, system-ui, sans-serif; background:${dark ? 'linear-gradient(135deg, #1b1a3d, #101b38 60%, #0d2340)' : 'linear-gradient(135deg, #e6e3ff, #dfeaff 60%, #d8f0ff)'}; color:${dark ? '#fff' : '#17163a'}; }
  body > * { position:absolute; }
  #head { left:0; right:0; top:24px; text-align:center; font-size:38px; line-height:1.2; font-weight:700; letter-spacing:-.022em; }
  #title { inset:0; display:flex; flex-direction:column; align-items:center; justify-content:center; padding-bottom:20px; }
  #title img { width:148px; height:148px; border-radius:34px; box-shadow:0 18px 44px rgba(50,60,190,.35); }
  #title h1 { margin-top:30px; font-size:68px; line-height:1.1; letter-spacing:-.035em; }
  #title p { margin-top:12px; font-size:27px; opacity:.72; letter-spacing:-.01em; }
  #win { left:${left}px; top:${top}px; width:${APP.width * scale}px; height:${APP.height * scale}px; border-radius:14px; overflow:hidden; background:${dark ? '#26262a' : '#f2f2f5'}; box-shadow:0 0 0 1px ${dark ? 'rgba(255,255,255,.16)' : 'rgba(20,20,60,.12)'}, 0 20px 50px ${dark ? 'rgba(0,0,0,.5)' : 'rgba(40,40,110,.24)'}; }
  #win i { position:absolute; z-index:1; top:15px; width:12px; height:12px; border-radius:50%; }
  #win img { position:absolute; left:0; top:0; width:100%; }
  #phone { right:70px; top:116px; width:300px; height:${Math.round(300 * PHONE.height / PHONE.width)}px; border-radius:46px; border:9px solid #0c0c0f; background:#0c0c0f; overflow:hidden; box-shadow:0 0 0 1.5px ${dark ? '#5b5b66' : '#3a3a42'}, 0 24px 60px rgba(10,10,50,.45); }
  #phone img { display:block; width:100%; border-radius:37px; }
  #wall { left:34px; right:34px; top:96px; bottom:20px; display:flex; flex-wrap:wrap; justify-content:center; align-content:space-evenly; }
  #wall span { width:8.33%; display:flex; flex-direction:column; align-items:center; gap:7px; min-width:0; }
  #wall img { width:54px; height:54px; padding:7px; border-radius:13px; object-fit:contain; background:#fff; box-shadow:0 2px 8px rgba(30,30,90,.14); }
  #wall b { max-width:92px; font-size:11.5px; font-weight:500; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  #cur { width:26px; height:26px; left:0; top:0; }
</style>
<div id="head"></div>
<div id="title"><img src="${data(join(root, 'web', 'dist', 'icon-512.png'))}"><h1>Homelab Wizard</h1><p>Your household’s own cloud, on a computer you own</p></div>
<div id="win"><i style="left:16px;background:#ff5f57"></i><i style="left:36px;background:#febc2e"></i><i style="left:56px;background:#28c840"></i><img id="a"><img id="b"></div>
<div id="wall">${every.map((a) => `<span><img src="${data(logo(a.id))}"><b>${a.name}</b></span>`).join('')}</div>
<div id="phone"><img src="${data(phonePng)}"></div>
<svg id="cur" viewBox="0 0 24 24"><path d="M4 2l15 11-6.5 1.2L16 21l-3 1.4-3.4-6.6L4 20z" fill="#111" stroke="#fff" stroke-width="1.6" stroke-linejoin="round"/></svg>`);
await stage.evaluate(async (pics) => {
  const imgs = await Promise.all(pics.map(async (src) => { const i = new Image(); i.src = src; await i.decode(); return i; }));
  window.pics = imgs.map((i) => i.src);
}, scenes.map((s) => data(s.png)));

/** One frame: what each part is, 0 to 1 for what fades or slides. */
const now = { title: 0, win: 0, head: '', headOn: 0, from: 0, to: 0, mix: 1, phone: 0, wall: 0, cur: null, press: 0 };
const frames = [];
async function frame(ms, change = {}) {
  Object.assign(now, change);
  await stage.evaluate(async ([s, o]) => {
    const $ = (id) => document.getElementById(id);
    $('title').style.opacity = s.title;
    $('title').style.visibility = s.title ? '' : 'hidden';
    $('win').style.opacity = s.win;
    $('win').style.transform = `translate(${-s.phone * 24}px, ${(1 - s.win) * 46}px)`;
    $('head').textContent = s.head;
    $('head').style.opacity = s.headOn;
    for (const [id, n] of [['a', s.from], ['b', s.to]]) if ($(id).dataset.n !== String(n)) { $(id).src = window.pics[n]; $(id).dataset.n = n; await $(id).decode(); }
    $('b').style.opacity = s.mix;
    $('wall').style.opacity = s.wall;
    $('wall').style.visibility = s.wall ? '' : 'hidden';
    $('phone').style.visibility = s.phone ? '' : 'hidden';
    $('phone').style.opacity = Math.min(1, s.phone * 1.5);
    $('phone').style.transform = `translateY(${(1 - s.phone) * 120}px)`;
    $('cur').style.visibility = s.cur ? '' : 'hidden';
    if (s.cur) $('cur').style.transform = `translate(${o.left + s.cur[0] * o.scale - 4}px, ${o.top + s.cur[1] * o.scale - 2}px) scale(${1 - s.press * 0.2})`;
  }, [now, { left, top, scale }]);
  const file = join(work, `f${String(frames.length).padStart(4, '0')}.png`);
  await stage.screenshot({ path: file });
  frames.push([file, ms]);
}
const ease = (t) => (t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2);
/** n frames from 0 to 1, eased; draw says what each changes. */
async function move(n, draw, ms = 50) { for (let i = 1; i <= n; i++) await frame(ms, draw(ease(i / n))); }

await frame(1500, { title: 1 });
await move(4, (t) => ({ title: 1 - t }));
await move(7, (t) => ({ win: t, head: scenes[0].says, headOn: t }));
let at = [560, 420];
for (const [i, s] of scenes.entries()) {
  if (i) {
    const says = s.says || '';
    await move(4, (t) => ({ from: i - 1, to: i, mix: t, press: 0, ...(says === scenes[i - 1].says ? {} : { headOn: t < 0.5 ? 1 - 2 * t : says ? 2 * t - 1 : 0, head: t < 0.5 ? now.head : says }) }));
  }
  await frame(s.hold);
  if (!s.at) continue;
  const was = at;
  await move(9, (t) => ({ cur: [was[0] + (s.at[0] - was[0]) * t, was[1] + (s.at[1] - was[1]) * t] }));
  await frame(120, { press: 1 });
  at = s.at;
}
const says = (words) => (t) => ({ headOn: t < 0.5 ? 1 - 2 * t : 2 * t - 1, head: t < 0.5 ? now.head : words });
const onPhone = says('And on every phone in the house');
await move(8, (t) => ({ cur: null, phone: t, ...onPhone(t) }));
await frame(2400);
// Every app there is, by its logo.
const all = says(`${every.length} apps, each installed for you`);
await move(6, (t) => ({ win: 1 - t, phone: 1 - t, wall: t, ...all(t) }));
await frame(3800);
await move(4, (t) => ({ wall: 1 - t, headOn: 1 - t }));
await browser.close();

const gif = join(root, 'docs', 'images', dark ? 'tour-dark.gif' : 'tour.gif');
const list = join(work, 'list.txt');
// The last file twice: ffmpeg's list needs one after the last duration.
writeFileSync(list, [...frames, [frames.at(-1)[0], 0]].map(([f, ms]) => `file '${f}'\nduration ${ms / 1000}`).join('\n') + '\n');
execFileSync('ffmpeg', ['-v', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', list, '-filter_complex', 'split[a][b];[a]palettegen=max_colors=255:stats_mode=full[p];[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle', '-fps_mode', 'vfr', '-loop', '0', gif], { stdio: 'inherit' });
if (process.env.TOUR_FRAMES) console.log('frames in', work); else rmSync(work, { recursive: true, force: true });
console.log(`wrote ${gif.replace(root + '/', '')}: ${frames.length} frames, ${(frames.reduce((n, [, ms]) => n + ms, 0) / 1000).toFixed(1)} s, ${(statSync(gif).size / 1e6).toFixed(1)} MB`);
