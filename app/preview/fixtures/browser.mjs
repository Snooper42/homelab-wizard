// The browser the smokes drive, and a page with the fake backend, the way the app opens it.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';
import { mock } from '../fixtures.mjs';
import { here, phoneMock, root } from './base.mjs';
const require = createRequire(new URL('../fixtures.mjs', import.meta.url)); // resolves as from app/preview
let chromium;
try {
  ({ chromium } = require('playwright'));
} catch {
  ({ chromium } = require(execFileSync('npm', ['root', '-g']).toString().trim() + '/playwright'));
}

// An iPhone's screen, in CSS pixels.
const phoneSize = { width: 390, height: 844 };

// A page with the fake backend, the way the app opens it.
async function open(browser, s, look = {}) {
  const ctx = await browser.newContext({ viewport: s.phone ? phoneSize : { width: 1280, height: 800 }, colorScheme: look.scheme || 'light', contrast: look.contrast || 'no-preference', ...(look.scale ? { deviceScaleFactor: look.scale } : {}), ...(s.locale ? { locale: s.locale } : {}), ...(s.touch ? { hasTouch: true, isMobile: true } : {}) });
  const page = await ctx.newPage();
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  // On the context, not the page: a second page of the window (a smoke's next visit) has the same fake backend.
  await ctx.addInitScript({ content: `window.__MOCK = ${JSON.stringify({ ...mock, ...phoneMock(s.phone), ...look.mock, ...s.mock, host: { ...mock.host, ...look.mock?.host, ...s.mock?.host }, screen: s.screen })};\n${readFileSync(join(here, 'mock.js'), 'utf8')}` });
  // What happened overnight shows only in the morning: kept hidden in every case but its own (mock.overnight), so a
  // case or a picture is the same whatever the hour it runs at.
  // Library's folded boxes (Needs you, To do, Recently done) open, as a person who opened them once sees them; a smoke
  // about the fold itself asks for them folded.
  if (!s.mock?.folded) await ctx.addInitScript(() => { try { for (const id of ['tidyNeeds', 'tidyTodo', 'tidyDone', 'tidyMissing']) localStorage.setItem('tidy.fold.' + id, 'open'); } catch { /* none */ } });
  if (!s.mock?.overnight) await ctx.addInitScript(() => { try { localStorage.setItem('homelab.overnightHidden', new Date().toDateString()); } catch { /* none */ } });
  // served: from an address, as a phone gets the page, for a case whose page opens itself again: Chromium now and then
  // gives a file:// page a new window as it reloads, with nothing in its sessionStorage.
  if (s.served) await ctx.route('http://preview.test/**', (r) => r.fulfill({ path: join(root, 'web', 'dist', ...new URL(r.request().url()).pathname.split('/').filter((x) => x !== '..')) }).catch(() => r.abort()));
  await page.goto(s.served ? 'http://preview.test/index.html' : pathToFileURL(join(root, 'web', 'dist', 'index.html')).href);
  await page.evaluate((c) => document.documentElement.classList.add('preview', ...c), s.phone || []);
  await page.waitForTimeout(600);
  return { ctx, page, errors };
}

// What moves on the page now: running animations and transitions, and any
// element (or ::before, ::after) still given a transition or an animation.
const movingNow = () => {
  const out = document.getAnimations().map((a) => `running ${a.animationName || a.transitionProperty || 'animation'}`);
  for (const e of document.querySelectorAll('*')) {
    for (const pseudo of [null, '::before', '::after']) {
      const cs = getComputedStyle(e, pseudo);
      const t = cs.transitionDuration.split(',').some((d) => parseFloat(d) > 0);
      const a = cs.animationName !== 'none' && cs.animationDuration.split(',').some((d) => parseFloat(d) > 0);
      if (t || a) out.push(`${e.id || e.className || e.tagName}${pseudo || ''}: ${t ? 'transition ' + cs.transitionProperty : 'animation ' + cs.animationName}`);
    }
  }
  return out;
};

// The fake backend's calls so far, by method; and what was called more
// since, leaving out Usage, which the power card samples on a timer.
const backendCalls = (page) => page.evaluate(() => ({ ...window.__MOCK.calls }));
const diffCalls = (before, after) => Object.entries(after).filter(([k, n]) => k !== 'Usage' && n !== (before[k] || 0)).map(([k, n]) => `${k} ×${n - (before[k] || 0)}`);

export { backendCalls, chromium, diffCalls, movingNow, open, phoneSize, require };
