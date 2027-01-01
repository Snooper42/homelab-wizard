// Tidy Up: reads TidyUp, runs the screen's jobs through TidyRun, and keeps
// the running job's events (media:event) for the job panel.
import { openFold } from '../tidy/Fold';
import { needsYou } from '../tidy/needsYou';
import { driveRows } from '../tidy/Space';
import { hiddenOf, jobTitle, last, lib, tabNow } from '../tidy/words';
import { askComicKey } from '../tidy/ComicKey';
import { mountTidy, mountTidyMenu, mountTidySheet, shutHistory } from '../tidy/Tidy';
import { mountBestSheet } from '../tidy/BestSheet';
import { mountFixSheet, share, type FixAction, type FixProps } from '../tidy/FixSheet';
import { artistsAsk } from '../tidy/cleanup';
import type { TidyActions, TidyConfirm, TidyJob, TidyTab } from '../tidy/types';
import { store } from '../store';
import { navigate } from '../app';
import { keepsTabs, tabChanged } from '../tabs';
import { showSettings } from './settings';
import type { OpenedItem } from '../tidy/ItemPage';
import { appActions, cliFlow, pageOpener, statusById, statusData } from './status';
import { holdStill } from '../finances/ui/steady';
import { $, errorText, go, mayChange, narrowScreen, onPhone, remote, showError } from '../core';

export const tidyData = store(() => go().TidyUp());
let tab: TidyTab = 'overview';
// A tab kept from before the tabs changed (New downloads, Lyrics) opens where those things are now.
try { tab = tabNow(localStorage.getItem('homelab.tidyTab') || 'overview'); } catch { /* none */ }
// Back and Forward step through the tabs as through screens.
keepsTabs('tidy', () => tab, (t) => { tab = tabNow(t); try { localStorage.setItem('homelab.tidyTab', tab); } catch { /* none */ } if (tab === 'books' && !review) loadReview(); draw(); });
let job: TidyJob | null = null;
// Where should your libraries live? is open (Change where your libraries live…, or a drive's Choose another…).
let placing = false;
let review: library.TidyBook[] | null = null;
// Why the review couldn't be read (Calibre's database locked, say): said on Books, with Try again, never "every book looks tidy".
let reviewError = '';
// Look… was pressed: the review is shown, and the keyboard taken to it, once it's there.
let showReview = false;
// Look… (or Review) was pressed: Books shows its review until another section opens.
let reviewing = false;
const skip = new Set<number>();
let confirm: TidyConfirm | null = null;
// The film, album or book whose page is open, and the apps that open each library.
let opened: OpenedItem | null = null;
const opensWith: Record<string, string[]> = { movies: ['jellyfin', 'jellyfin-container'], tv: ['jellyfin', 'jellyfin-container'], music: ['navidrome'],
  books: ['calibre-web', 'calibre-web-automated'], audiobooks: ['audiobookshelf'], podcasts: ['audiobookshelf'], comics: ['komga', 'kavita'], games: ['romm'] };
const appsFor = (kind: string) => (opensWith[kind] || []).flatMap((id) => {
  const a = statusData.value?.apps?.find((x) => x.id === id && x.state === 'running');
  const url = a && (a.address ? 'https://' + a.address : a.url);
  return a && url ? [{ id, name: a.name, url }] : [];
});
// Best versions (homelab links best): read with Decypharr running, on any device.
let best: wiring.BestData | null = null;
let bestBusy = false, bestError = '', bestOpened = 0;
function loadBest() {
  Promise.resolve(statusData.fresh(60_000)).then(() => {
    if (!statusData.value?.apps?.some((a) => a.id === 'decypharr' && a.state === 'running')) { best = null; draw(); return spaceChanged(); }
    return Promise.resolve(go().BestVersions()).then((d) => { if (!bestBusy) best = d; draw(); drawBest(); spaceChanged(); });
  }).catch(() => { /* not read: its line stays away */ });
}
/** What Requests' Missing episodes can't do without: Sonarr and Decypharr in the homelab, and Best versions on. */
function missingNeeds() {
  const apps = statusData.value?.apps;
  if (!apps) return undefined; // not read yet
  const add = remote() ? undefined : () => navigate('choose');
  for (const [id, name] of [['sonarr', 'Sonarr'], ['decypharr', 'Decypharr']]) if (!apps.some((a) => a.id === id)) return { say: `${name} isn’t installed`, label: 'Add', act: add };
  const d = apps.find((a) => a.id === 'decypharr')!;
  if (d.state === 'stopped') return { say: 'Decypharr is stopped', label: 'Start', act: mayChange() ? () => { void appActions.act(d, 'start'); } : undefined };
  return best && !best.on ? { say: 'Needs Best versions', label: 'Turn on…', act: mayChange() ? openBest : undefined } : undefined;
}
const openBest = () => { bestError = ''; bestOpened++; drawBest(); $('bestSheet').hidden = false; loadBest(); };
async function bestDo(call: () => Promise<wiring.BestData>) {
  bestBusy = true; bestError = ''; drawBest();
  try { best = await call(); } catch (e) { bestError = errorText(e); }
  bestBusy = false; drawBest(); draw();
}
// Free up space (homelab links space), beside it: what fails is said at once, as its row has no sheet of its own.
async function spaceDo(call: () => Promise<wiring.BestData>) {
  bestBusy = true; draw();
  try { best = await call(); } catch (e) { showError(e); }
  bestBusy = false; draw(); drawBest(); spaceChanged();
}
const spaceActs = () => (best?.on && best.status?.space || best?.status?.space?.running ? { data: best!.status!.space!, busy: bestBusy,
  start: (shows: number[]) => spaceDo(() => go().FreeUpSpace(shows)), stop: () => spaceDo(() => go().StopFreeUpSpace()), empty: () => spaceDo(() => go().EmptyRecycleBin()) } : undefined);
// Its sheet is on the screen it was asked from: Library's, or Settings' for its Storage.
const askOn = (screen: string) => (c: TidyConfirm) => { const box = $('tidySheetBox'); if (box.parentElement?.id !== screen) $(screen).appendChild(box); confirm = c; drawSheet(); $('tidySheet').hidden = false; };
const ask = askOn('tidy');
let spaceChanged = () => {}, spaceLooked = 0;
/** The same in Settings › Storage, under its drive: its rows now, and a look for what they are. */
export const spaceOnDrives = {
  rows: () => driveRows({ space: spaceActs(), ask: askOn('settings') }),
  look: () => { if (Date.now() - spaceLooked > 60_000) { spaceLooked = Date.now(); loadBest(); } },
  watch: (fn: () => void) => { spaceChanged = fn; },
};
function drawBest() {
  mountBestSheet($('bestSheetBox'), { data: best, busy: bestBusy, error: bestError, opened: bestOpened,
    set: (on) => bestDo(() => go().SetBestVersions(on)), again: () => bestDo(() => go().LookAgain()),
    settings: () => { $('bestSheet').hidden = true; showSettings(['TORBOX_API_KEY']); },
    close: () => { const s = $('bestSheet'); if (!s.hidden) s.hidden = true; } });
}
// Fix all (homelab media fix): this window's own while it runs, apart from the job card: its card and sheet say how it goes.
let fixJob: TidyJob | null = null, fixError = '', fixStopping = false, fixLooked = false;
const fixing = () => !!fixJob || !!tidyData.value?.fix?.now;
const fixOpen = () => { drawFix(); $('fixSheet').hidden = false; };
const fixClose = () => { const s = $('fixSheet'); if (!s.hidden) s.hidden = true; };
function fixProps(): FixProps | null {
  const d = tidyData.value, fix = d?.fix;
  if (!d || !fix) return null;
  // One another window or device started: how far it is, as it wrote it down.
  const g = !fixJob && fix.now ? fix.going : undefined;
  const theirs: TidyJob | null = g ? { kind: 'fix', action: g.action, args: [], yes: true, title: '', started: 0, lines: [], log: [], parts: (g.parts || {}) as TidyJob['parts'], stopping: fixStopping } : null;
  if (!fix.now) fixStopping = false;
  return { fix: g?.found?.length || g?.action === 'new' ? { ...fix, found: g.found || [] } : fix, job: fixJob || theirs, rows: (part) => Promise.resolve(go().TidyFixRows(part)), busy: fixing() || !!(job && !job.ended) || !!Object.keys(doing).length || !!(running ? running.lock : d.lock), error: fixError, looked: fixLooked,
    run: runFix, open: fixOpen, close: fixClose,
    stop: () => { if (!fixJob) { fixStopping = true; drawFix(); Promise.resolve(go().TidyStopFix()).catch((e) => { fixStopping = false; showError(e); drawFix(); }); return; } fixJob.stopping = true; drawFix(); draw(); go().TidyStop(); },
    answer: (id) => {
      fixClose();
      const act = tidyActs!;
      if (id !== 'artists') return act.review();
      act.ask(artistsAsk((last(lib(d, 'music'), 'cleanup')?.result as any)?.artists || [], act));
    } };
}
function drawFix() { mountFixSheet($('fixSheetBox'), fixProps()); }
async function runFix(action: FixAction, part?: string) {
  if (fixing() || (job && !job.ended)) return;
  if (!listening) { listening = true; window.runtime.EventsOn('media:event', onEvent); }
  const args = part ? [part] : [];
  // An earlier job's card has been read: this one takes its place.
  job = null; fixError = '';
  const mine: TidyJob = fixJob = { kind: 'fix', action, args, yes: true, title: jobTitle('fix', action, args), started: Date.now(), lines: [], log: [], parts: {} };
  draw(); drawFix();
  try { await go().TidyRun('fix', action, args, true); } catch (e) { if (!mine.stopping) fixError = errorText(e); }
  if (action === 'look') fixLooked = true;
  // What it did is read before it's said to be over, so nothing old shows between.
  await Promise.resolve(tidyData.load()).catch(() => {});
  // Books' review is of what the books were: read again when it's next opened.
  if (action !== 'look') review = null;
  fixJob = null;
  if (tab === 'books' && !review) loadReview();
  draw(); drawFix();
}
function onFix(ev: Record<string, any>) {
  if (!fixJob || ev.type !== 'fix') return;
  // One part at a time: the one looked at before this has been looked at.
  for (const [id, x] of Object.entries(fixJob.parts!)) if (id !== ev.id && x.state === 'looking') x.state = 'looked';
  fixJob.parts![String(ev.id)] = { state: ev.state, done: Number(ev.done || 0), of: ev.of ? Number(ev.of) : undefined, why: ev.why ? String(ev.why) : undefined, doing: ev.doing ? String(ev.doing) : undefined };
  const p = fixProps();
  // The line at the foot of the other sections.
  if (p && !['look', 'try', 'untry'].includes(fixJob.action)) fixJob.progress = { done: share(p), total: 100, label: '' };
  drawFix(); draw();
}
// One download left where it is, kept, named, put in the Trash or put back: over in a moment, so its own row says it, with
// no card. Several pressed in a row follow each other. Each by its path (or its filing), with what its row says meanwhile.
const smallJobs: Record<string, string> = { leave: 'Leaving…', keep: 'Filing…', name: 'Filing…', discard: 'Moving…', music: 'Moving…', undo: 'Putting back…' };
let doing: Record<string, string> = {};
let lastSmall: Promise<void> = Promise.resolve();
let tidyActs: TidyActions | null = null;
// A job this window didn't start (the agent's Collect, a terminal's run): followed every few seconds while it holds the lock.
let running: library.TidyRunning | null = null;
let following: number | undefined;
// A job this window didn't start that was asked to stop: when it took the lock.
let stoppingElsewhere = '';
// What was dropped on Library, or chosen with Choose files…, waiting for Organize (app/tidydrop.go).
let staged: app.TidyStaged[] = [];
let stagedHeard = false;
// Connect RomM: whether its page is open waiting for the yes, and which press that was.
let rommWaits = false, rommAsk = 0;
function hearStaged() {
  // On the mirror and the web page nothing waits: what's dropped or chosen is the host window's own (app/tidydrop.go).
  if (stagedHeard || remote()) return;
  stagedHeard = true;
  window.runtime?.EventsOn?.('tidy:staged', (s: app.TidyStaged[]) => { staged = s || []; draw(); });
  Promise.resolve((go() as any).TidyStaged?.()).then((s: app.TidyStaged[] | undefined) => { staged = s || []; draw(); }, () => {});
}
const FOLLOW_MS = 3000;

function pickTab(t: TidyTab) { if (t !== 'books') reviewing = false; tab = t; try { localStorage.setItem('homelab.tidyTab', t); } catch { /* none */ } if (t === 'books' && !review) loadReview(); draw(); tabChanged(); }
/** Library's front page with its Needs you open: where a tapped number leads. */
export function showNeeds() { shutHistory(); pickTab('overview'); openFold('tidyNeeds'); }
/** Library with Where should your libraries live? open. */
export function showPlaces() { placing = true; navigate('tidy'); pickTab('overview'); }
export const redrawTidy = () => draw();
/** Draws, and keeps what is being read where it is: a job's card coming or going at the top moves nothing under your finger. */
function draw() {
  const main = $('tidy').closest('main'), body = () => document.querySelector('#tidyRoot .tidybody');
  const from = body(), top = main && main.scrollTop > 0 && from ? from.getBoundingClientRect().top : null;
  drawAll();
  holdStill($('tidyRoot'));
  const now = body();
  if (top === null || !now || now !== from) return;
  const box = $('tidyRoot'), scale = (box.offsetHeight && box.getBoundingClientRect().height / box.offsetHeight) || 1;
  const off = (now.getBoundingClientRect().top - top) / scale;
  if (Math.abs(off) >= 1) main!.scrollTop += off;
}
function drawAll() {
  hearStaged();
  // Its drive can't be read yet: nothing of it is known, so nothing is said to be gone (tidy/Waiting.tsx).
  const waiting = tidyData.value?.waitingFor;
  let d = (!waiting && tidyData.value) || null;
  const onHost = remote();
  const front = tab === 'overview', fix = fixProps();
  // On the front page Fix all's card says how it goes, so the lock it holds isn't a second card there.
  if (d && front && fixing()) d = { ...d, lock: undefined };
  const props: Parameters<typeof mountTidy>[1] = {
    d, waiting, error: tidyData.error ? errorText(tidyData.error) : undefined, tab, job: job || (front ? null : fixJob), review, reviewError, skip, running: front && fixing() ? null : running, placing, stoppingElsewhere, staged, reviewing,
    reload: () => { tidyData.load(); },
    reloadReview: () => { loadReview(); },
    pick: (t) => pickTab(t),
    // Closed from the keyboard, its place goes back to the tabs rather than the top of the window.
    closeJob: () => { job = null; draw(); (document.querySelector('#tidyMenu .tidymenuitem.on, #tidy .sidedropbtn') as HTMLElement | null)?.focus(); },
    toggle: (id) => { if (skip.has(id)) skip.delete(id); else skip.add(id); draw(); },
    act: {
      // Pause stops at a safe point and keeps the card, with Resume; Stop stops there and puts the card away.
      fix: fix ? { card: fix, job: fixJob } : undefined,
      run, stop: (pause?: boolean) => { if (fixJob) return fix?.stop(); if (job && !job.ended) { job.stopping = true; job.pause = !!pause; draw(); } go().TidyStop(); },
      // The host's own window: its file picker, what waits there, its file manager, its folder pickers (companion.OnlyOnHost).
      choose: onHost ? undefined : () => Promise.resolve(go().TidyChooseFiles()).then((s) => { staged = s || []; draw(); }, showError),
      addBios: onHost ? undefined : (zip: boolean) => { Promise.resolve(go().TidyChooseBios(zip)).then((picked) => { if (picked) run('games', 'bios', ['chosen', '--apply']); }, showError); },
      rommWaits, doing,
      connectRomm: onHost ? undefined : () => {
        const mine = ++rommAsk;
        rommWaits = true; draw();
        Promise.resolve(go().TidyConnectRomm()).then((nd) => { if (mine === rommAsk) tidyData.set(nd); }, (e) => { if (mine === rommAsk) showError(e); })
          .finally(() => { if (mine === rommAsk) { rommWaits = false; draw(); } });
      },
      unstage: onHost ? undefined : (id: string) => Promise.resolve(go().TidyUnstage(id)).then((s) => { staged = s || []; draw(); }, showError),
      organize: (kind: string, ids: string[]) => run('inbox', 'organize', [kind, ...ids, '--apply']),
      stopElsewhere: (lock) => {
        stoppingElsewhere = lock.start;
        draw();
        Promise.resolve(go().TidyStopElsewhere(lock.pid, lock.start)).catch((e) => { stoppingElsewhere = ''; showError(e); draw(); });
      },
      best: best ? { data: best, open: openBest } : undefined,
      space: spaceActs(), ask,
      openItem: (kind, it) => {
        opened = { kind, it, apps: appsFor(kind) };
        drawSheet(); $('tidyItem').hidden = false;
        // The apps' state isn't read yet when Library is the first screen opened: their buttons join once it is.
        const at = opened;
        if (!statusData.value) statusData.fresh(60_000).then(() => { if (opened === at) { at.apps = appsFor(kind); drawSheet(); } }, () => {});
      },
      covers: (kind, ids) => Promise.resolve(go().TidyItemCovers(kind, ids)),
      reveal: onHost ? undefined : (path) => { Promise.resolve(go().TidyReveal(path)).catch(showError); },
      copy: (text) => { Promise.resolve(window.runtime.ClipboardSetText ? window.runtime.ClipboardSetText(text) : navigator.clipboard.writeText(text)).catch(showError); },
      settings: (keys) => (keys?.length ? showSettings(keys) : navigate('settings')),
      // Kept, then the comics are checked with it: one paste is all it takes. Not while something else runs: To do has Check.
      comicKey: mayChange() ? () => askComicKey(async (pasted) => {
        tidyData.set(await go().TidyComicKey(pasted));
        if (job?.ended && !job.ended.ok && job.kind === 'comics') job = null;
        draw();
        if (!tidyData.value?.lock && !(job && !job.ended)) run('comics', 'scan');
      }) : undefined,
      review: () => { reviewing = true; tab = 'books'; try { localStorage.setItem('homelab.tidyTab', tab); } catch { /* none */ } showReview = true; tabChanged(); draw(); if (!review) loadReview(); },
      cover: (id, which) => go().TidyCover(id, which),
      sendBook: {
        readers: () => Promise.resolve(go().TidyReaders()).then((r) => r || []),
        piece: (id, name, to, at, size, piece) => Promise.resolve(go().TidySendBook(id, name, to, at, size, piece)),
        state: (file, since) => Promise.resolve(go().TidyBookState(file, since)),
      },
      items: (kind, query, sortBy, offset, limit, only) => Promise.resolve(go().TidyItems(kind, query, sortBy, offset, limit, only || '')),
      // None from a computer whose app is older than this.
      carryOn: {
        list: () => Promise.resolve(go().TidyCarryOn()).then((a) => a || [], () => []),
        open: (id, path) => {
          const url = () => { const a = statusData.value?.apps?.find((x) => (x.id === id || x.id === id + '-container') && x.state === 'running'); return a && (a.address ? 'https://' + a.address : a.url); };
          const show = () => { const u = url(); if (!u) return false; Promise.resolve(go().Open(u.replace(/\/$/, '') + path)).catch(showError); return true; };
          // Library the first screen opened: where the app is comes with the apps' state.
          if (!show()) statusData.fresh(60_000).then(() => { if (!show()) showError(new Error('That app isn’t running')); }, showError);
        },
      },
      newest: () => Promise.resolve(go().TidyNewest()).then((a) => a || [], () => []),
      letGo: {
        list: () => Promise.resolve(go().TidyLetGo()).catch(() => null),
        decide: (kind, id, choice) => Promise.resolve(go().TidyDecide(kind, id, choice)).then(() => true, (e) => { showError(e); return false; }),
        changed: () => { tidyData.load(); },
      },
      sets: {
        list: () => Promise.resolve(go().TidySets()).catch(() => null),
        request: (id) => Promise.resolve(go().TidyRequest(id)).then(() => true, (e) => { showError(e); return false; }),
      },
      requests: {
        start: () => { const a = statusById.seerr; if (a) void appActions.act(a, 'start'); },
        open: () => { const a = statusById.seerr; if (a) pageOpener.open(a.id); },
        add: onHost ? undefined : () => navigate('choose'),
        needs: missingNeeds(),
      },
      gaps: () => Promise.resolve(go().TidyGaps()).catch(() => null),
      tonight: (minutes, mood, shown) => Promise.resolve(go().TidyTonight(minutes, mood, shown)).catch(() => null),
      artwork: (kind) => Promise.resolve(go().TidyArtwork(kind)).then((a) => a || [], () => []),
      // Fetches ffmpeg, or music's Python; once it's in, the job that wanted it runs again.
      install: async (after, tool = 'ffmpeg') => {
        await run('install', tool, [], true);
        if (after && job?.ended?.ok) run(after.kind, after.action);
      },
      open: (url) => { Promise.resolve(go().Open(url)).catch(showError); },
      inbox: (folders, when) => { Promise.resolve(go().TidySetInbox(folders, when)).then((d) => { tidyData.set(d); draw(); }).catch(showError); },
      pace: (pace) => { Promise.resolve(go().TidySetPace(pace)).then((d) => { tidyData.set(d); draw(); }).catch(showError); },
      // Hide goes back to Overview; the Mac refuses one with work under way, and says why.
      hide: (section, hidden) => {
        const keep = hiddenOf(d).filter((k) => k !== section).concat(hidden ? [section] : []);
        Promise.resolve(go().TidySetHidden(keep)).then((nd) => { tidyData.set(nd); if (hidden && tab === section) pickTab('overview'); else draw(); }).catch(showError);
      },
      pickFolder: onHost ? undefined : () => Promise.resolve(go().TidyPickFolder()).catch((e) => { showError(e); return ''; }),
      places: (open) => { placing = open; if (open) { tab = 'overview'; } draw(); if (open) document.querySelector('#tidy .tidyplaces')?.scrollIntoView({ block: 'start' }); },
      drives: () => Promise.resolve(go().TidyDrives()),
      place: (root) => Promise.resolve(go().TidyPlace(root)),
      pickMediaFolder: onHost ? undefined : () => Promise.resolve(go().TidyPickMediaFolder()).catch((e) => { showError(e); return ''; }),
      albums: (artist, album) => Promise.resolve(go().TidyFindAlbums(artist, album)),
      titles: (kind, name) => Promise.resolve(go().TidyFindTitles(kind, name)),
      // Kept, then the apps that read the libraries are recreated on it: homelab fix lists them and asks first.
      useMediaRoot: onHost ? undefined : (root, name) => {
        Promise.resolve(go().TidySetMediaRoot(root)).then((d) => {
          placing = false; tidyData.set(d); draw();
          cliFlow(`Use ${name}`, 'The apps that read your media start again, on the new folder.', 'fix', '', 'Restart them');
        }).catch(showError);
      },
    },
  };
  tidyActs = props.act;
  // Its rows once they are known: drawn sooner, Games and Podcasts would come in after the others.
  if (tidyData.value || tidyData.error) mountTidyMenu($('tidyMenu'), { tab, d, pick: (t) => pickTab(t), act: props.act, review });
  mountTidy($('tidyRoot'), props);
  // The button that started a job waits while it runs, which takes the keyboard's place with it: it goes to the job's own button.
  if (job && (!document.activeElement || document.activeElement === document.body) && $('tidy').classList.contains('active')) (document.querySelector('#tidyJob button:not([disabled])') as HTMLElement | null)?.focus({ preventScroll: true });
  // Look…: once the review is there, it's scrolled to and its first switch (or its Apply) takes the keyboard.
  if (showReview && tab === 'books' && (review || reviewError)) {
    showReview = false;
    const box = document.getElementById('tidyReview') || document.getElementById('tidyReviewError');
    box?.scrollIntoView({ block: 'start' });
    ((box?.querySelector('input') || box?.querySelector('button')) as HTMLElement | null)?.focus({ preventScroll: true }); // its first switch, else its button
  }
  // The sidebar's count: what needs you, as Overview's number has it (tidy/needsYou.ts).
  const looks = needsYou(d).length;
  $('tidyCount').textContent = looks ? String(looks) : '';
  follow();
}
// While a job this window didn't start holds the lock and Tidy Up shows, where it has got to; once it's done, the screen is read again.
function follow() {
  const other = !fixJob && !!tidyData.value?.fix?.now;
  const held = fixJob || (job && !job.ended) ? false : other ? true : running ? !!running.lock : !!tidyData.value?.lock;
  if (held && following === undefined) {
    following = window.setTimeout(async () => {
      following = undefined;
      if (fixJob || (job && !job.ended)) { running = null; return; }
      // Another screen shows: nothing is asked, and it looks again once Tidy Up is back.
      if (!$('tidy').classList.contains('active')) { follow(); return; }
      // Another device's Fix all: its card says which part it's on, read with the rest.
      if (other) { running = null; await Promise.resolve(tidyData.load()).catch(() => {}); drawFix(); follow(); return; }
      // A read that fails (a busy disk) keeps what was known and asks again on the next tick.
      try { running = await go().TidyLock(); } catch { follow(); return; }
      if (!running.lock) { running = null; tidyData.load(); }
      draw();
    }, FOLLOW_MS);
  }
}
// Closing sets hidden only on an open sheet: the sheet calls this again once
// it is hidden (its onClose), and setting hidden again would call it again.
function drawSheet() { mountTidySheet($('tidySheetBox'), confirm, () => { const s = $('tidySheet'); if (!s.hidden) s.hidden = true; }, {
  o: opened, read: (kind, id) => Promise.resolve(go().TidyItem(kind, id)), open: (url) => { Promise.resolve(go().Open(url)).catch(showError); },
  reveal: remote() ? undefined : (path) => { Promise.resolve(go().TidyReveal(path)).catch(showError); },
  close: () => { const s = $('tidyItem'); if (!s.hidden) s.hidden = true; },
}); }

tidyData.watch(draw);
// While its drive can't be read, it is asked again every few seconds, so clicking Allow opens Library by itself.
let asking: number | undefined;
tidyData.watch(() => {
  if (!tidyData.value?.waitingFor || asking !== undefined) return;
  asking = window.setTimeout(() => { asking = undefined; if ($('tidy').classList.contains('active')) tidyData.load(); }, FOLLOW_MS);
});
// An iPad turned, or its window made a phone's width: the page is laid out for it at once, as Finances is.
narrowScreen.addEventListener('change', () => { if (onPhone()) draw(); });
// Best versions is read again each time Library is.
let bestAt = 0;
tidyData.watch(() => { if (tidyData.at && tidyData.at !== bestAt) { bestAt = tidyData.at; loadBest(); } });
// Back from installing a tool another way (Terminal, Calibre's installer): the checks are read again
// as the window comes back, so the screen says it's found without a click.
window.addEventListener('focus', () => {
  if ($('tidy').classList.contains('active') && (!job || job.ended) && (tidyData.value?.checks || []).some((c) => !c.ok && c.needs)) tidyData.load();
});
/** Library is drawn at once, before its first answer: one that was slow left the page blank. */
export function openTidy(maxAge: number) { if (!tidyData.value && !tidyData.error) draw(); tidyData.fresh(maxAge); }
export function loadTidy() { hearStaged(); running = null; if (tab === 'books' && !review) loadReview(); return tidyData.load(); }
async function loadReview() {
  reviewError = '';
  try { review = await go().TidyReview(); } catch (e) { review = null; reviewError = errorText(e); }
  draw();
}

/** One event from the engine: the panel's step, bar, and lines. */
function onEvent(ev: Record<string, any>) {
  if (fixJob) return onFix(ev);
  if (!job || job.ended) return;
  const text = String(ev.text ?? '');
  switch (ev.type) {
    case 'step': job.step = { n: ev.n, total: ev.total, text }; job.progress = undefined; break;
    case 'progress': case 'working':
      if (ev.total) job.progress = { done: Number(ev.done || 0), total: Number(ev.total), label: String(ev.label || ''), note: ev.note ? String(ev.note) : undefined, eta: ev.eta ? Number(ev.eta) : undefined };
      break;
    case 'ok': job.lines.push({ tone: 'ok', text }); break;
    case 'warn': job.lines.push({ tone: 'warn', text }); break;
    case 'fail': job.lines.push({ tone: 'bad', text }); break;
    // What else came of it, said plainly (the lyrics' songs that kept theirs, and why): a grey dot.
    case 'note': job.lines.push({ tone: '', text }); break;
    case 'result': job.result = ev; break;
  }
  const line = ev.type === 'kv' ? `${ev.label}: ${ev.value}` : ev.type === 'step' ? `[${ev.n}/${ev.total}] ${text}` : ev.type === 'progress' ? '' : text;
  if (line) job.log.push(line);
  draw();
}

let listening = false;
function runSmall(action: string, args: string[], yes: boolean) {
  // Leave all leaves several; every other is about its first.
  const keys = action === 'leave' ? args : args.slice(0, 1);
  if (keys.some((k) => doing[k])) return lastSmall;
  // Its row goes, and the keyboard's place with it: to the row that takes its place.
  const rows = () => [...document.querySelectorAll<HTMLElement>('#tidyNeeds .tidyneedsgo')];
  const at = rows().findIndex((r) => r.contains(document.activeElement));
  doing = { ...doing, ...Object.fromEntries(keys.map((k) => [k, smallJobs[action]])) };
  draw();
  lastSmall = lastSmall.then(async () => {
    try { await go().TidyRun('inbox', action, args, yes); } catch (e) { showError(e); }
    await Promise.resolve(tidyData.load()).catch(() => {});
    doing = Object.fromEntries(Object.entries(doing).filter(([k]) => !keys.includes(k)));
    draw();
    if (at >= 0 && document.activeElement === document.body) { const left = rows(); left[Math.min(at, left.length - 1)]?.querySelector<HTMLElement>('button:not([disabled])')?.focus({ preventScroll: true }); }
  });
  return lastSmall;
}
async function run(kind: string, action: string, args: string[] = [], yes = false) {
  if (job && !job.ended) return;
  if (fixing()) return fixOpen();
  if (kind === 'inbox' && smallJobs[action] && args[0]) return runSmall(action, args, yes);
  if (Object.keys(doing).length) { await lastSmall; if (job && !job.ended) return; }
  if (!listening) { listening = true; window.runtime.EventsOn('media:event', onEvent); }
  const title = jobTitle(kind, action, args);
  job = { kind, action, args, yes, title, started: Date.now(), lines: [], log: [`$ homelab media ${kind} ${action} ${args.join(' ')}`.trim()] };
  running = null;
  draw();
  try {
    await go().TidyRun(kind, action, args, yes);
    job.ended = { ok: job.result?.ok !== false };
    if (job.result?.ok === false) job.ended.why = 'It finished with something to look at: see the lines above';
  } catch (e) {
    job.ended = { ok: false, why: errorText(e) };
  }
  if (kind === 'books' && action === 'review') { skip.clear(); reviewing = true; await loadReview(); }
  // Stop (not Pause): stopped where it was safe, and the card put away.
  if (job.stopping && !job.pause && !job.ended.ok) job = null;
  // Games' page says what came of it on its own line, with Undo: a card that only repeats it is put away.
  if (kind === 'games' && job?.ended?.ok && !job.lines.some((l) => l.tone === 'warn' || l.tone === 'bad') && (action === 'file' || action === 'undo' || (action === 'scan' && job.result?.to_file))) {
    await Promise.resolve(tidyData.load()).catch(() => {});
    job = null;
    return draw();
  }
  draw();
  tidyData.load();
}

drawSheet();
drawBest();
drawFix();
