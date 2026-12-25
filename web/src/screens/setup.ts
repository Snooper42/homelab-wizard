import { mountAppearance } from '../settings/Appearance';
import { jobFinished, jobStarted } from '../job/done';
import { noAccentNote, systemOf } from '../differs';
import { applyAppearance, applyMotion } from '../appearance';
import { type HostActions, type HostProps, type VersionProps, mountHost, mountNewHomelab, mountRuntime, mountVersion } from '../setup/Host';
import { mountDisks } from '../settings/Disks';
import { type ChecklistActions, doable, mountChecklist, progress, type Step, waits } from '../setup/Checklist';
import { mountSetupOnStatus, mountWorthDoing } from '../setup/OnStatus';
import { machineLine, mountHealthTiles } from '../setup/Health';
import { setMachine } from '../status/machine';
import { store } from '../store';
import { type FootProps, mountFoot } from '../parts/Foot';
import { mountReportActions } from '../parts/Notes';
import { cliFlow, pickStatusPart, statusData } from './status';
import { showToSave } from '../status/commandSheet';
import { drawSettings, form, renderGeneral, setSetupListed, settingsNavChanged, showSettings } from './settings';
import { loadCatalog } from './choose';
import { showWelcome } from './welcome';
import { cliProgress, endJob, startJob } from '../jobs';
import { inTurn, waitWords } from '../job/queue';
import { mountJobApps } from '../job/Apps';
import { navigate, show } from '../app';
import { lookForUpdates } from './updates';
import { $, $1, errorText, go, mayChange, notOnPhone, onPhone, osName, remote, showError, thisMachine } from '../core';
import { mirrorHost, mirrored } from '../mirror';
import { offerHomelab, openHomelab, type OpenActions } from '../mirror/Open';
import { goToPart, mountSideMenu, sideIcons } from '../parts/SideMenu';

// Setup
export let hostOS = '';

// Where the system lists the background job, in its own words.
function whereBackgroundIs() {
  if (hostOS.startsWith('Windows')) return 'Windows starts them when you sign in: Task Manager › Startup apps lists them as homelab-run.';
  if (hostOS.startsWith('macOS') || !hostOS) return 'macOS lists these in System Settings › General › Login Items & Extensions, under Homelab Wizard.';
  return 'systemd runs them for you as the homelab-agent service: systemctl --user status homelab-agent shows it.';
}

// Settings › Appearance, as kept on this machine, and the accent the system
// gave (Host), which a picked accent replaces.
let look: tray.Appearance = { theme: 'system', accent: '', contrast: 'system', layout: 'classic', icon: '', motion: 'system', transparency: 'system' };
let systemAccent: app.Accent | undefined;
export async function loadAppearance() {
  // The phone keeps no Appearance: it follows its system's motion and transparency.
  if (onPhone()) { applyMotion(look); return; }
  try { look = await go().Appearance(); } catch { applyMotion(look); return; }
  applyAppearance(look, systemAccent);
}
async function setAppearance(next: tray.Appearance) {
  look = next;
  applyAppearance(look, systemAccent); // at once; saving follows
  renderAppearance();
  try { look = await go().SetAppearance(next); } catch (e) { showError(e); }
}
export const renderAppearance = () => mountAppearance($('appearanceCard'), { look, system: systemAccent, noAccent: noAccentNote(systemOf(osName, hostOS)), set: setAppearance });

// The machine as last read (store.ts), with the two switches beside it.
export const hostData = store(async () => {
  const i = await go().Host();
  // The web page asks for the disks by themselves (Settings › Storage): its Host is the machine alone.
  if (onPhone()) i.disks = (await go().Disks?.().catch(() => null)) || [];
  // The switches are the computer's own; a phone is not asked them.
  const [atLogin, menu] = remote() ? [null, null] : await Promise.all([go().TrayAtLogin().catch(() => null), go().MenuEntry().catch(() => null)]);
  return { i, atLogin, menu };
});
hostData.watch(drawHost);
hostData.watch(drawHealth);

// How this machine looks after the homelab (Health.tsx): Setup's tiles and
// Status' This Mac card and the sidebar's foot. The phone has neither, and does not ask.
export const healthData = store(() => (remote() ? Promise.resolve(null) : go().Health()));
healthData.watch(drawHealth);
const machineWords = () => thisMachine.charAt(0).toLowerCase() + thisMachine.slice(1);
function drawHealth() {
  const h = healthData.value, i = hostData.value?.i;
  const props = h && i && !healthData.error ? {
    h, i, machine: machineWords(),
    startAgent: async () => { try { await go().StartAgent(); } catch (e) { showError(e); } await healthData.load(); },
    openSetup: () => navigate('setup'),
  } : null;
  $('healthTiles').hidden = !props || !i!.rootOK;
  mountHealthTiles($('healthTiles'), props);
  setMachine(props);
  drawFoot({ machine: props && i!.rootOK ? machineLine(props) : null });
}
// Reads the machine; a failed read throws, for the caller to say why.
export async function loadHost() {
  await hostData.load();
  if (hostData.error) throw hostData.error;
  return hostData.value!.i;
}

function drawHost() {
  if (hostData.error) return; // loadHost's caller says why
  const { i, atLogin, menu } = hostData.value!;
  hostOS = i.os || '';
  // Windows' Mica behind the side panel (drawn solid when Transparency is off: style.css).
  document.documentElement.classList.toggle('backdrop', !!i.backdrop);
  // The accent picked in the system's settings, in place of the platform's blue.
  const root = document.documentElement;
  // KDE Plasma (SteamOS's desktop) gets Breeze's look instead of GNOME's.
  root.classList.toggle('de-kde', i.desktop === 'kde');
  systemAccent = i.accent;
  applyAppearance(look, systemAccent);
  renderAppearance(); // its notes depend on the system, known from here
  host = { i, atLogin, menu, upgrade: host?.upgrade || null, on: hostActions };
  renderHost();
  if (lastSteps.length) renderSetup(lastSteps); // the checklist waits for the homelab's folder
  drawFoot({ system: i.osVersion || i.os, version: i.version });
  if (i.rootOK && !remote()) loadUpgrade(false); // a mirror doesn't ask the host's own updates
  if (onPhone()) void loadWizard();
  renderNewHomelab(i);
  renderRuntime(i);
}

function setupJob() {
  startJob('setup');
  jobStarted($('setupDetails') as HTMLDetailsElement, $('setupClear'));
}
// Its log folds away when it went fine; Done (setupClear) takes it all off.
function setupJobEnded(ok = true) {
  // One that ended without a step of its own (a drive not plugged in) kept its bar going at "Working…" beside Done.
  if ($('setupProgress').classList.contains('busy')) cliProgress(ok ? 'done' : 'failed');
  endJob();
  jobFinished($('setupDetails') as HTMLDetailsElement, $('setupClear'), ok);
}
$('setupClear').onclick = () => {
  $('setupProgress').hidden = true;
  $('setupProgress').classList.remove('failed');
  mountJobApps($('setupApps'), []);
  const log = $('setupLog');
  log.hidden = true;
  log.textContent = '';
  $('setupClear').hidden = true;
  setupNav();
};

// The machine card as last read; the update check fills in its version line.
let host: HostProps | null = null;
const renderHost = () => {
  if (!host) return;
  mountHost($('hostInfo'), { ...host, remote: remote() });
  mountVersion($('versionRows'), { i: host.i, upgrade: host.upgrade, goBack: hostActions.goBack, update: wizard });
  mountDisks($('storageDisks'), host.i.disks || [], onPhone() && !mayChange() ? undefined : async () => {
    try { return await measureStorage(); } catch (e) { showError(e); throw e; }
  });
  renderGeneral(); // Start at login is General's
};
/** Start at login (Settings › General): the menu bar item, or the tray icon. */
export async function setTrayAtLogin(on: boolean) { await hostActions.setTrayAtLogin(on); }
const hostActions: HostActions = {
  background: async () => { try { return (await go().Background()) || []; } catch (e) { showError(e); throw e; } },
  whereBackground: () => whereBackgroundIs(),
  jobsOff: () => { show('status'); cliFlow('Turn off the scheduled jobs', 'jobs-remove', '', 'Turn them off'); },
  setTrayAtLogin: async (on) => { try { await go().SetTrayAtLogin(on); } catch (e) { showError(e); } await loadHost(); },
  setMenuEntry: async (on) => { try { await go().SetMenuEntry(on); } catch (e) { showError(e); } await loadHost(); },
  chooseRoot: () => chooseRoot(),
  goBack: async () => {
    navigate('setup'); // from Settings › This Mac: its progress shows on Setup
    const log = $('setupLog');
    log.hidden = false;
    log.textContent = 'Going back…\n';
    try {
      await inTurn('Going back', async () => {
        setupJob();
        log.textContent = 'Going back…\n';
        const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
        let ok = false;
        try { await go().Homelab('upgrade-back', '', true); ok = true; } finally { if (typeof off === 'function') off(); setupJobEnded(ok); }
      }, (behind) => { log.textContent = `${waitWords(behind)}, then: going back…\n`; });
    } catch (e) { showError(e); }
    loadUpgrade(true);
  },
};

/** Install OrbStack (DEV-11): brew install --cask orbstack, then OrbStack opens; the watch above moves on once it answers. */
export async function installRuntime() {
  try { await go().InstallRuntime(); } catch (e) { showError(e); }
}

// The container runtime, walked through: download it, open it, and this
// screen notices on its own once it answers.
let runtimeWatch = null;
function renderRuntime(i: app.HostInfo) {
  const card = $('runtimeCard');
  card.hidden = !!i.runtimeOK;
  clearInterval(runtimeWatch);
  if (card.hidden) return;
  runtimeWatch = setInterval(async () => {
    const now = await go().Host().catch(() => null);
    if (now && now.runtimeOK) { clearInterval(runtimeWatch); await loadHost(); loadSetup(); }
  }, 5000);
  mountRuntime(card, { i, start: () => { go().StartRuntime().catch(showError); }, open: (url) => go().Open(url), install: installRuntime });
}

// Open a homelab (mirror/Open.tsx): another computer's, mirrored here, or This computer's own.
const mirrorActions: OpenActions = {
  find: () => go().MirrorFind(),
  pair: async (f, code) => { await go().MirrorPair(f.url, code, f.via); },
  here: () => navigate('setup'),
};

// No homelab folder yet: a build that carries the homelab files makes one.
function renderNewHomelab(i: app.HostInfo) {
  const card = $('newHomelab');
  // A computer without a homelab: first, the ones it can mirror (Open a homelab), or This computer to make one here.
  if (!i.rootOK && !mirrored()) offerHomelab(mirrorActions);
  card.hidden = i.rootOK || !i.kit;
  if (card.hidden) return;
  mountNewHomelab(card, {
    i,
    create: async () => {
      try { await go().CreateHomelab(); await loadHost(); await loadCatalog(); await loadSetup(); } catch (e) { showError(e); throw e; }
      // A new folder has no app yet: on to the Welcome's picks (DEV-10).
      await showWelcome();
    },
    choose: () => chooseRoot(),
    other: () => openHomelab(mirrorActions),
  });
}

// The web page's Version row: an update waiting for Homelab Wizard itself, and Update, which the app on the computer
// puts in place (it closes and opens again there); this page asks until it has gone in.
let wizard: VersionProps['update'];
async function loadWizard() {
  const f = await go().WizardUpdate?.().catch(() => null);
  if (!f) return;
  if (wizard?.busy && f.ready) return;
  const done = wizard?.busy && !f.ready;
  wizard = f.ready ? { version: f.version || '', busy: false, go: mayChange() && !f.asks ? updateWizard : undefined } : undefined;
  if (done) return void loadHost(); // the version it is now
  renderHost();
}
async function updateWizard() {
  if (!wizard || wizard.busy) return;
  wizard = { ...wizard, busy: true };
  renderHost();
  try { await go().UpdateWizard!(); } catch (e) { wizard = { ...wizard, busy: false }; renderHost(); showError(e); return; }
  for (let i = 0; i < 60 && wizard?.busy; i++) {
    await new Promise((r) => { setTimeout(r, 5000); });
    await loadWizard();
  }
  if (wizard?.busy) { wizard = { ...wizard, busy: false }; renderHost(); showError('The update hasn’t finished: look at Homelab Wizard on the computer.'); }
}
async function loadUpgrade(force: boolean) {
  let c: app.UpgradeInfo;
  try { c = await go().UpgradeCheck(force); } catch (e) {
    if (host) { host = { ...host, upgrade: { error: String((e && e.message) || e), behind: 0 } }; renderHost(); }
    return;
  }
  if (host) { host = { ...host, upgrade: { behind: c.behind, unfinished: c.unfinished, appCommit: c.appCommit, previous: c.previous } }; renderHost(); }
}
window.runtime?.EventsOn?.('update:state', () => { if (host?.i.rootOK) loadUpgrade(false); });
// The sidebar's foot (parts/Foot.tsx): this system, the version, and an update waiting.
let foot: FootProps = { system: '', version: '', update: '', openSetup: () => {} };
export function drawFoot(change: Partial<FootProps>) { mountFoot($('foot'), (foot = { ...foot, ...change })); }
// A mirror's foot: the host's name and whether it answers (app/mirror.go sends mirror:state as that changes).
if (mirrored()) {
  drawFoot({ mirror: { host: mirrorHost(), up: null } });
  window.runtime?.EventsOn?.('mirror:state', (s: app.MirrorInfo) => drawFoot({ mirror: { host: s.host || mirrorHost(), up: s.reachable } }));
}

// The diagnostics report, in Settings › This Mac: its log under the button.
$('report').onclick = async () => {
  const log = $('reportLog'), btn = $('report');
  btn.disabled = true;
  mountReportActions($('reportActions'), null);
  log.hidden = false;
  log.textContent = 'Making the report (about a minute)…\n';
  let ok = true;
  await inTurn('Making the report', async () => {
    log.textContent = 'Making the report (about a minute)…\n';
    const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
    try { await go().Homelab('report', '', false); } catch (e) { ok = false; showError(e); } finally { if (typeof off === 'function') off(); }
  }, (behind) => { log.textContent = `${waitWords(behind)}, then: making the report…\n`; });
  btn.disabled = false;
  if (ok) {
    log.hidden = true; // went fine: the actions below say what's next
    const reveal = hostOS.startsWith('macOS') ? 'Show in Finder' : hostOS.startsWith('Windows') ? 'Show in Explorer' : 'Show the file';
    if (mirrored()) { mountReportActions($('reportActions'), 'hostOnly'); return; }
    mountReportActions($('reportActions'), { reveal, show: () => go().RevealReport().catch(showError), email: () => go().EmailReport().catch(showError) });
  }
};
async function chooseRoot() {
  try { await go().ChooseRoot(); await loadHost(); await loadCatalog(); await loadSetup(); } catch (e) { showError(e); }
}

// First-time setup: the checklist from the engine, each step with its
// live check, what to fill in, and a button for what the engine can do.
export let lastSteps: setup.Step[] = [];
let showDoneSteps = false;
let showLaterSteps = false;
// The step running now: its buttons wait.
let runningStep: string | null = null;
// Steps whose last run failed, said on their row until they run again.
const failedSteps: Record<string, { why: string; again: string }> = {};
const failStep = (s: setup.Step, e, choice?: number) => {
  failedSteps[s.id] = { why: errorText(e), again: (choice === undefined ? s.runLabel : s.choices?.[choice]?.label) || 'Run' };
};

$('firstAppsGo').onclick = () => { navigate('status'); pickStatusPart('find'); };
// Whether there are apps yet (first apps, below); watched from the first
// draw, as status.ts is not loaded yet when this module is.
let watchingApps = false;

function renderSetup(steps: setup.Step[]) {
  lastSteps = steps;
  // Before the homelab's folder is made its steps are read from a .env that
  // is not there, and none can run yet: the folder comes first.
  const noHomelab = hostData.value ? !hostData.value.i.rootOK : false;
  $('checkWait').hidden = !noHomelab;
  $('checkHead').hidden = noHomelab;
  $('checklist').hidden = noHomelab;
  if (!watchingApps) { watchingApps = true; statusData.watch(() => renderSetup(lastSteps)); }
  // The homelab is made but holds no apps yet: picking them comes next.
  $('firstApps').hidden = noHomelab || !hostData.value || statusData.value?.apps?.length !== 0;
  const { done, total, left, wait } = progress(steps);
  const all = !left && !wait;
  $('checkTitle').textContent = all ? 'Everything is set up' : 'Finish setting up';
  $('checkCount').textContent = all ? '' : `${done} of ${total} done` + (wait ? ` · ${wait} optional` : '');
  $('setupMeter').parentElement!.hidden = all;
  $('setupMeter').style.width = total ? `${Math.round((100 * done) / total)}%` : '0';
  setupBadge(noHomelab ? 0 : left);
  // The engine's card above has its own button where Homebrew installs it (Install OrbStack, DEV-11): the step's
  // isn't shown twice. Elsewhere (SteamOS's Set up Docker for me) the step keeps its button: the card has none.
  const ownButton = hostData.value?.i.runtimeOK === false && !!hostData.value.i.brew;
  const shown = ownButton ? steps.map((s) => (s.id === 'runtime' ? { ...s, run: undefined, runLabel: undefined } : s)) : steps;
  const ready = runnable(shown);
  $('runAll').hidden = runningAll || ready.length < 2;
  if (!runningAll) $('runAll').textContent = `Do the ${ready.length} I can do for you`;
  mountChecklist($('checklist'), { steps: shown, showDone: showDoneSteps, showLater: showLaterSteps, running: runningStep, failed: failedSteps, on: checklistActions, away: remote() ? { change: mayChange() } : undefined, machine: machineWords() });
  setupNav();
}

export function setupNav() {
  const btn = $1('nav button[data-screen="setup"]');
  if (!btn) return;
  // A page of Settings now (settingsNavChanged): never a button in the sidebar's strip.
  btn.hidden = true;
  const p = lastSteps.length ? progress(lastSteps) : null;
  // Setup leaves Settings' list once its first two stages are done (DEV-12); Home's Worth doing opens it after that.
  setSetupListed(!p || p.left > 0);
  drawSetupSide(p?.left);
  settingsNavChanged();
}

// Setup's menu in the sidebar (parts/SideMenu): its steps, with how many are left, and this machine.
let setupHere = 'steps';
function drawSetupSide(left?: number) {
  mountSideMenu($('setupSide'), onPhone() ? null : {
    label: 'Setup', here: setupHere, pick: (key) => {
      setupHere = key;
      drawSetupSide(left);
      goToPart('setup', key === 'steps' ? null : $('healthTiles'));
    },
    items: [{ key: 'steps', label: 'Steps', icon: sideIcons.steps, count: left || undefined },
      { key: 'machine', label: thisMachine, icon: sideIcons.system }],
  });
}

// What the checklist's buttons do.
const checklistActions: ChecklistActions = {
  fill: (keys) => showSettings(keys),
  turnOn: async (key) => { try { await go().SaveSettings({ [key]: 'true' }); } catch (e) { showError(e); } void stepsData.load(); },
  run: (s, choice) => runStep(s, choice),
  open: (url) => go().Open(url),
  save: (s) => savePasswords(s),
  closeSignups: async () => {
    const log = $('setupLog');
    log.hidden = false;
    try {
      await inTurn('Closing sign-ups', async () => {
        setupJob();
        const off = window.runtime.EventsOn('cli:log', (line) => { log.textContent += line + '\n'; });
        let ok = false;
        try { await go().Homelab('signups-close', '', true); ok = true; } finally { if (typeof off === 'function') off(); setupJobEnded(ok); }
      }, (behind) => { log.textContent += `${waitWords(behind)}, then: closing sign-ups…\n`; });
    } catch (e) { showError(e); }
  },
  markDone: async (s, done) => { try { stepsData.set(await go().MarkSetupDone(s.id, done)); } catch (err) { showError(err); } },
  skip: async (s, skip) => { try { stepsData.set(await go().SkipSetupStep(s.id, skip)); } catch (err) { showError(err); } },
  toggleDone: () => { showDoneSteps = !showDoneSteps; renderSetup(lastSteps); },
  toggleLater: () => { showLaterSteps = !showLaterSteps; renderSetup(lastSteps); },
};

/** Every password still to save, in one list; what is ticked leaves Setup and Home as it closes. */
const savePasswords = (s: setup.Step) => showToSave(s.keep || [], () => { void stepsData.load(); });

// The Setup tab shows how many first-time steps are left.
function setupBadge(left) {
  $('setupCount').textContent = left ? String(left) : '';
}

// The steps as last read (store.ts); a step that runs answers with them all.
export const stepsData = store(() => go().Setup());
stepsData.watch(() => {
  if (stepsData.error) return notOnPhone(stepsData.error) ? undefined : showError(stepsData.error);
  if (onPhone()) mountSetupOnStatus($('setupOnStatus'), { steps: stepsData.value || null, open: () => navigate('setup') });
  // Once the first two stages are done, Home's Worth doing lists what is optional and worth it, each opening Setup with
  // the optional steps shown. On a phone that may change things too.
  if (!onPhone() || mayChange()) mountWorthDoing($('worthDoing'), { steps: stepsData.value || null, open: () => { showLaterSteps = true; navigate('setup'); renderSetup(lastSteps); }, save: savePasswords });
  renderSetup(stepsData.value!);
  if (form) drawSettings(false, false); // each setting's step, marked under it
});
export async function loadSetup() {
  $('checkCount').textContent = 'checking…';
  await stepsData.load();
}
$('recheck').onclick = () => { loadSetup(); healthData.load(); loadHost(); lookForUpdates(); };

// The steps whose button can run now, without a setting or a choice.
// What Do the N runs: the first two stages' steps only (DEV-12); the optional ones, the alerts among them, are done
// one at a time, from Setup or Home's Worth doing.
function runnable(steps) {
  return steps.filter((s) => s.state === 'todo' && doable(s) && !waits(s));
}

// Do the steps I can: each ready step in turn, re-checked after each, until
// none is left or one fails.
let runningAll = false;
$('runAll').onclick = async () => {
  const log = $('setupLog'), btn = $('runAll');
  runningAll = true;
  btn.disabled = true;
  log.hidden = false;
  log.textContent = '';
  // In its turn (job/queue.ts), all the steps as one: the log says what it waits for meanwhile.
  await inTurn('Doing the setup steps', async () => {
    setupJob();
    log.textContent = '';
    const off = window.runtime.EventsOn('setup:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
    const tried = new Set();
    let failing: setup.Step | null = null;
    try {
      for (;;) {
        const next = runnable(lastSteps || []).find((s) => !tried.has(s.id));
        if (!next) break;
        tried.add(next.id);
        failing = next;
        delete failedSteps[next.id];
        btn.textContent = `Doing: ${next.title}…`;
        log.textContent += `\n— ${next.title}\n`;
        stepsData.set(await doStep(next));
      }
      log.textContent += '\nDone. What is left needs you: a setting to fill in, a choice, or a step only a person can do.\n';
      failing = null;
    } catch (e) {
      if (failing) failStep(failing, e);
      showError(e);
      log.textContent += '\nStopped at a step that failed: the log above says why.\n';
    } finally {
      if (typeof off === 'function') off();
      setupJobEnded(!failing);
    }
  }, (behind) => { log.textContent = `${waitWords(behind)}, then: the steps I can do…\n`; });
  runningAll = false;
  btn.disabled = false;
  loadSetup();
};

// Away from the computer, only a step the homelab does by itself, by its name.
const doStep = (s: Step) => (s.forYou ? go().RunSetupStep!(s.id) : go().RunSetup(s.id));

async function runStep(step: setup.Step, choice?: number) {
  const log = $('setupLog');
  log.hidden = false;
  log.textContent = '';
  runningStep = step.id;
  delete failedSteps[step.id];
  renderSetup(lastSteps);
  // In its turn (job/queue.ts): the log says what it waits for meanwhile.
  await inTurn(step.title, async () => {
    setupJob();
    log.textContent = '';
    const off = window.runtime.EventsOn('setup:log', (line) => { log.textContent += line + '\n'; log.scrollTop = log.scrollHeight; });
    let ok = false;
    try {
      const steps = await (choice === undefined ? doStep(step) : go().RunSetupChoice(step.id, choice));
      ok = true;
      runningStep = null;
      stepsData.set(steps);
    } catch (e) {
      runningStep = null;
      failStep(step, e, choice);
      showError(e);
      loadSetup();
    } finally {
      runningStep = null;
      if (typeof off === 'function') off();
      setupJobEnded(ok);
    }
  }, (behind) => { log.textContent = `${waitWords(behind)}, then: ${step.title}…\n`; });
}

let measuring: Promise<app.Disk[]> | null = null;
/** Measures what takes each disk now (Settings' Measure now, Home's Check now), one walk at a time, then reads the
 * computer again so every storage bar shows it. */
export function measureStorage(): Promise<app.Disk[]> {
  measuring ||= (async () => {
    try {
      const d = (await go().MeasureStorage()) || [];
      await hostData.load();
      return d;
    } finally { measuring = null; }
  })();
  return measuring;
}
