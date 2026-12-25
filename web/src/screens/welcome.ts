// The first run (DEV-10): the starter picks, then the homelab's own apps (up --apply) and the picked ones
// (install) under one bar, then Home. Setup stays a page of Settings for what is left.
import { mountWelcome, type WelcomePhase } from '../welcome/Welcome';
import { mountWelcomeSide, sideLines, type SideState } from '../welcome/Side';
import { catalog } from './choose';
import { loadStatus, statusData } from './status';
import { moveInFlow } from '../status/commandSheet';
import { settingsData } from './settings';
import { installRuntime, loadSetup, stepsData } from './setup';
import { clearJob, cliProgress, endJob, startJob } from '../jobs';
import { loadSections, setSections } from '../sections';
import { inTurn } from '../job/queue';
import { $, go, showError } from '../core';
import { navigate, show } from '../app';

const selected = new Set<string>();
let phase: WelcomePhase = 'pick';
let reason = '';
// How far the start is, for the sidebar's lines: null while picking.
let at: { own: SideState; ran: Set<string>; starting: Set<string>; all?: boolean } | null = null;
let uses = { library: false, finances: false };
let host: app.HostInfo | null = null;
let byHand: { name: string; url: string }[] = [];
let watch: ReturnType<typeof setInterval> | undefined;

const starters = () => (catalog?.presets || []).filter((p) => p.starter);
const appName = (id: string) => catalog?.apps.find((a) => a.id === id)?.name || id;

function toggle(p: api.Preset) {
  const on = p.apps.every((id) => selected.has(id));
  p.apps.forEach((id) => (on ? selected.delete(id) : selected.add(id)));
  draw();
}

const picked = () => starters().filter((p) => p.apps.length && p.apps.every((id) => selected.has(id)));
const drawSide = () => mountWelcomeSide($('welcomeSide'), sideLines(picked(), uses, at));

function draw() {
  drawSide();
  mountWelcome($('welcomePick'), {
    presets: starters(), selected, toggle, host, phase, reason, start, byHand,
    here: (statusData.value?.apps || []).filter((a) => a.state === 'elsewhere').map((a) => a.name),
    moveIn: () => { void moveInFlow(draw); },
    uses, use: (which) => { uses = { ...uses, [which]: !uses[which] }; draw(); },
    skip: () => { void keepUses(); navigate('status'); },
    setup: () => navigate('setup'),
    startRuntime: () => { go().StartRuntime().catch(showError); },
    installRuntime,
    open: (url) => { go().Open(url); },
  });
}

// What was picked, kept for every device; a homelab that can't be written to says so in Setup.
const keepUses = () => setSections(uses).catch(showError);

/** Opens on the Welcome: a homelab with no app yet. Library and Finances start off, unless one is in use already. */
export async function showWelcome() {
  const s = await loadSections();
  uses = { library: s.libraryUsed, finances: s.financesUsed };
  host = await go().Host().catch(() => null);
  phase = 'pick';
  at = null;
  $('welcomeProgress').hidden = true;
  draw();
  show('welcome');
  watchEngine();
}

// The container engine's card moves on by itself once the engine answers.
function watchEngine() {
  clearInterval(watch);
  if (!host || host.runtimeOK) return;
  watch = setInterval(async () => {
    const now = await go().Host().catch(() => null);
    if (now?.runtimeOK) { clearInterval(watch); host = now; draw(); }
  }, 5000);
}

// The install's own steps, in plain words, on the same bar.
const words = { env: 'Saving your settings', folders: 'Making the folders', networks: 'Getting the network ready' };

async function start() {
  phase = 'running';
  reason = '';
  at = { own: 'now', ran: new Set(), starting: new Set() };
  draw();
  const log = $('welcomeLog');
  log.textContent = '';
  $('welcomeDetails').hidden = true;
  let ok = false;
  byHand = [];
  await inTurn('Starting the homelab', async () => {
    startJob('welcome');
    const add = (line: string) => {
      $('welcomeDetails').hidden = false;
      log.textContent += line + '\n';
      log.scrollTop = log.scrollHeight;
    };
    const offs = [
      window.runtime.EventsOn('setup:log', add),
      window.runtime.EventsOn('install:log', add),
      window.runtime.EventsOn('progress', (ev) => {
        if (ev.error) return;
        if (at && ev.name === 'start') {
          at.starting.forEach((id) => at!.ran.add(id));
          at.starting = new Set(ev.apps || []);
          drawSide();
        }
        const text = ev.name === 'start' ? `Starting ${(ev.apps || []).map(appName).join(', ')}` : words[ev.name];
        cliProgress({ n: ev.step, total: ev.steps + 1, text });
      }),
    ];
    try {
      // The homelab's own apps (updates, backups, alerts), unless they run already.
      const started = (stepsData.value || []).find((s) => s.id === 'started');
      if (started?.state !== 'done') stepsData.set(await go().RunSetup('started'));
      at = { own: 'done', ran: new Set(), starting: new Set() };
      drawSide();
      if (selected.size) {
        const p = await go().Plan([...selected], {});
        if (!p.ready) throw new Error(p.problems[0] || 'These apps cannot start yet');
        await go().Install([...selected], {});
        // An app this computer installs itself, with no Homebrew to do it: its page, before Home.
        byHand = p.skips.flatMap((s) => {
          const url = /^runs natively/.test(s.reason) && s.reason.match(/https:\/\/[^\s),]+/)?.[0];
          return url ? [{ name: appName(s.app), url }] : [];
        });
      }
      await keepUses();
      at.all = true;
      drawSide();
      cliProgress('done');
      ok = true;
    } catch (e) {
      cliProgress('failed');
      // Said on the page, where it stays: a toast is gone in seconds, and the page then only said that something stopped.
      reason = String((e as Error)?.message || e);
    } finally {
      offs.forEach((off) => { if (typeof off === 'function') off(); });
      endJob();
    }
  });
  if (!ok) { at = null; $('welcomeProgress').hidden = true; phase = 'failed'; draw(); return; }
  selected.clear();
  settingsData.stale();
  await loadStatus();
  loadSetup();
  if (byHand.length) { clearJob('welcome'); $('welcomeDetails').hidden = true; phase = 'byhand'; draw(); return; }
  navigate('status');
}
