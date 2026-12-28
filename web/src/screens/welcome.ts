// The first run (DEV-10): the starter picks, then the homelab's own apps (up --apply) and the picked ones
// (install) under one bar, then Home. Setup stays a page of Settings for what is left.
import { mountWelcome, type RestoreForm, type WelcomePhase } from '../welcome/Welcome';
import { mountWelcomeSide, sideLines, type SideState } from '../welcome/Side';
import { catalog } from './choose';
import { loadStatus, statusData } from './status';
import { moveInFlow } from '../status/commandSheet';
import { settingsData } from './settings';
import { installRuntime, loadSetup, stepsData } from './setup';
import { clearJob, cliProgress, endJob, startJob } from '../jobs';
import { loadSections, setSections } from '../sections';
import { inTurn } from '../job/queue';
import { $, go, remote, showError } from '../core';
import { navigate, show } from '../app';

const selected = new Set<string>();
let phase: WelcomePhase = 'pick';
let reason = '';
// How far the start is, for the sidebar's lines: null while picking.
let at: { own: SideState; ran: Set<string>; starting: Set<string>; all?: boolean } | null = null;
let uses = { library: false, finances: false };
let host: app.HostInfo | null = null;
let byHand: { name: string; url: string }[] = [];
let form: RestoreForm = { from: '', passphrase: '', restored: false, missing: [], left: false, notBack: [] };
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
    skip: () => { if (phase !== 'restored') void keepUses(); navigate('status'); },
    setup: () => navigate('setup'),
    startRuntime: () => { go().StartRuntime().catch(showError); },
    installRuntime,
    restore: remote() ? null : { ...form, show: () => to('restore'), back: () => to('pick'), choose: chooseBackup, type: (passphrase) => { form = { ...form, passphrase }; draw(); }, run: restore, folder: missingFolder },
    open: (url) => { go().Open(url); },
  });
}

function to(next: WelcomePhase) { reason = ''; phase = next; draw(); }

async function chooseBackup() {
  try {
    const { from } = await go().RestoreFolder();
    if (from) { form = { ...form, from, restored: form.restored && from === form.from, left: form.left && from === form.from }; reason = ''; }
  } catch (e) { reason = String((e as Error)?.message || e); }
  draw();
}

// One it waits for, put right here: what is still missing is read again.
async function missingFolder(key: string) {
  try {
    if (await go().MissingFolder(key)) form = { ...form, missing: (await go().RestoreLeft()).missing || [] };
  } catch (e) { reason = String((e as Error)?.message || e); }
  draw();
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
  const left = remote() ? null : await go().RestoreLeft().catch(() => null);
  form = { from: left?.from || '', passphrase: '', restored: !!left?.restored, missing: left?.missing || [], left: !!left?.from, notBack: [] };
  // One that stopped halfway comes first: the picks would start apps on what is only half here.
  if (form.left) phase = 'restore';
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

/** The whole homelab back from its backups (homelab rebuild), on the Welcome's own bar. Stopped, it says why on the form. */
async function restore() {
  let back = false;
  form = { ...form, running: true, missing: [] };
  phase = 'running';
  reason = '';
  at = { own: 'now', ran: new Set(), starting: new Set() };
  draw();
  const log = $('welcomeLog');
  log.textContent = '';
  $('welcomeDetails').hidden = true;
  await inTurn('Restoring your homelab', async () => {
    startJob('welcome');
    const off = window.runtime.EventsOn('cli:log', (line: string) => {
      $('welcomeDetails').hidden = false;
      log.textContent += line + '\n';
      log.scrollTop = log.scrollHeight;
    });
    try {
      form = { ...form, notBack: (await go().RestoreBackup(form.from, form.passphrase)) || [], passphrase: '', left: false };
      at = { own: 'done', ran: new Set(), starting: new Set(), all: true };
      cliProgress('done');
      phase = 'restored';
      back = true;
    } catch (e) {
      const why = String((e as Error)?.message || e);
      reason = /passphrase does not open/.test(why) ? "That passphrase doesn't open this backup." : /--force/.test(why) ? "Apps already have data in this homelab, so nothing was replaced. Restore into a new one." : why.charAt(0).toUpperCase() + why.slice(1);
      const left = await go().RestoreLeft().catch(() => null);
      form = { ...form, restored: !!left?.restored && left.from === form.from, missing: left?.missing || [], left: !!left?.from && left.from === form.from };
      // The folders themselves say it, each with its own Choose.
      if (form.missing.length && /isn't on this machine/.test(why)) reason = '';
      at = null;
      phase = 'restore';
    } finally {
      if (typeof off === 'function') off();
      endJob();
    }
  });
  form = { ...form, running: false };
  $('welcomeProgress').hidden = true;
  if (back) {
    clearJob('welcome');
    $('welcomeDetails').hidden = true;
    settingsData.stale();
    await Promise.all([loadStatus(), loadSections()]);
    loadSetup();
  }
  draw();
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
