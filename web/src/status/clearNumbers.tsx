// The numbers on Home, Library, Finances and Backups (the owner, Dec 23: "a global one click to run the necessary script
// to fix to have them disappear"). A click on one does what puts it right, and it goes; what no job can put right (a
// drive to plug in) is listed, each with where to see to it, and Hide puts the number away until something new needs a look.
import { useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { Sheet } from '../parts/Sheet';
import { openPage, pasted } from '../parts/paste';
import { $, $$, errorText, go, mayChange, showError, sectionOn } from '../core';
import { navigate } from '../app';
import { hostOnlyJob } from '../mirror';
import { backUpNow, backupTrouble, offsite, redrawBackups } from '../screens/backups';
import { financesData, showPaychecks } from '../screens/finances';
import { showSettings, showSettingsPage } from '../screens/settings';
import { redrawTidy, showNeeds, tidyData } from '../screens/tidy';
import { needsYou, songsShort, swapped } from '../tidy/needsYou';
import { pageOpener, statusById, statusData } from '../screens/status';
import { bgAside } from '../job/Background';
import { checkNow } from './checkNow';
import { toFix } from './TestSheet';
import { fixFlow, startStopped } from './commandSheet';
import { backupsNamed, drawHealth, healthItems, reason, type Fix } from './healthCount';
import { turnOnLoginItem } from './loginItem';
import { isPutAway, putAway, stillThere } from './putAway';

interface Needs { key: string; name: string; why: string; tip?: string; how?: string; open: () => void; fix?: Fix }
/** The row whose backups this tab began, for the page Safari loads anew meanwhile. */
const BEGUN = 'homelab.backup.row';
/** Where a row's Open goes: the place that has the fix. */
function place(x: ReturnType<typeof healthItems>[number]) {
  if (x.app) pageOpener.open(x.app);
  else if (x.setting) showSettings([x.setting]);
  else if (x.page === 'storage' || x.page === 'general') { navigate('settings'); showSettingsPage(x.page === 'general' ? 'General' : 'Storage'); }
  else navigate(x.page || 'status');
}

interface Counted { id: string; name: string; now: () => Needs[]; fix?: () => Promise<unknown>; redraw: () => void }

const payday = (start: string) => new Date(start.slice(0, 10) + 'T12:00').toLocaleDateString(undefined, { month: 'long', day: 'numeric' });
/** Library's and Finances' numbers are drawn by their own screens: put away, one is only not shown. */
const shade = (which: string) => {
  const keys = numbers[which].now().map((x) => x.key);
  if (which === 'tidy' ? tidyData.value : financesData.value) stillThere(which, keys);
  $(numbers[which].id).toggleAttribute('data-away', isPutAway(which, keys));
};

const numbers: Record<string, Counted> = {
  status: {
    id: 'statusCount', name: 'Home', redraw: drawHealth,
    now: () => healthItems().map((x) => ({ key: x.key, name: x.name, why: x.why, tip: x.tip, how: x.how, fix: x.fix, open: () => place(x) })),
    fix: async () => {
      await fixFlow(true);
      const down = healthItems().map((x) => statusById[x.app || '']).filter((a) => a?.state === 'stopped');
      if (down.length) await startStopped(down);
      await statusData.load();
    },
  },
  backups: {
    id: 'backupsCount', name: 'Backups', redraw: redrawBackups,
    now: () => backupTrouble().map((x) => ({ ...x, open: () => navigate('backups') })),
    fix: backUpNow,
  },
  tidy: {
    id: 'tidyCount', name: 'Library', redraw: () => { shade('tidy'); redrawTidy(); },
    // Open leads to Needs you, where each has its own buttons.
    now: () => needsYou(tidyData.value).map((x) => ({ ...x, open: () => { navigate('tidy'); showNeeds(); } })),
    // Looks in the new library for every song of the old one: nothing in either changes. One that came up short already
    // isn't run again for a tap: the same answer would come back.
    fix: async () => {
      const lib = swapped(tidyData.value)[0];
      if (!lib || songsShort(lib) || hostOnlyJob('music', 'verify')) return;
      try { await go().TidyRun('music', 'verify', [], false); } catch (e) {
        // With the old library gone already there was nothing to compare: the clean-up is over, and that is no fault.
        await tidyData.load();
        if (swapped(tidyData.value).some((l) => !songsShort(l))) throw e;
      }
      await tidyData.load();
    },
  },
  finances: {
    id: 'financesCount', name: 'Finances', redraw: () => shade('finances'),
    now: () => (financesData.value?.periods || []).filter((p) => p.left < (financesData.value!.plan.cushion || 0))
      .map((p) => ({ key: p.start, name: `Paycheck of ${payday(p.start)}`, why: 'Under your cushion', open: showPaychecks })),
  },
};

const elements = (which: string): Element[] => [document.getElementById(numbers[which].id), ...(which === 'backups' ? $$('.finmenuitem[data-key="backups"] .count') : [])].filter((e): e is Element => !!e);
const working = new Set<string>();
const mark = (which: string) => elements(which).forEach((e) => { e.classList.toggle('working', working.has(which)); });

/** The numbers that show now, by screen. */
export const numbersShown = () => Object.keys(numbers).filter((w) => sectionOn(w)).filter((w) => { const keys = numbers[w].now().map((x) => x.key); return keys.length > 0 && !isPutAway(w, keys); });

let list: (which: string[]) => void = () => {};
/** Puts right what these numbers count, then lists what is left, if anything. */
export async function clearNumbers(which: string[]) {
  const mine = which.filter((w) => !working.has(w));
  for (const w of mine) {
    const fix = numbers[w].fix;
    if (!fix || !numbers[w].now().length) continue;
    working.add(w);
    mark(w);
    try { await fix(); } catch (e) { showError(e); } finally { working.delete(w); mark(w); }
  }
  const left = mine.filter((w) => numbers[w].now().length);
  // Fix it's sheet, still open over what didn't work, says it itself.
  if (left.length && $('cliPanel').hidden) list(left);
}

/** How a row's own fix is getting on. It goes on with the sheet closed, and shows again when it opens. */
interface Doing { row: Needs; busy?: string; done?: string; bad?: string; token?: 'press' | 'field' }
const doing = new Map<string, Doing>();
let redraw: () => void = () => {};
/** Home's second column (HomeColumn.tsx) lists Home's rows too: told as one's fix gets on, and whether it shows them now,
 * where a chip would only repeat it. */
export const homeNeeds = { told: () => {}, shows: () => false };
const say = (row: Needs, d: Omit<Doing, 'row'>) => { doing.set(row.key, { row, ...d }); redraw(); homeNeeds.told(); chip(); };
/** Minimize: with the list closed, a fix that runs is a chip where a hidden command's is, and how it ended stays there
 * until it is tapped or put away. */
let minimized = false;
/** The rows put right from Home's column. While it shows, it says how they go; one done is over once its row has gone. */
const inColumn = new Set<string>();
export function chip() {
  if (homeNeeds.shows()) for (const k of inColumn) if (doing.get(k)?.done && !homeRows().some((x) => x.key === k)) { doing.delete(k); inColumn.delete(k); }
  const all = [...doing.values()], d = all.find((x) => x.busy) || all.find((x) => x.bad) || all.find((x) => x.done);
  if (!minimized || !d || (homeNeeds.shows() && inColumn.has(d.row.key))) return bgAside(null);
  const [, at = 1, of = 1] = /(\d+) of (\d+)/.exec(d.busy || '') || [], [, pct = 0] = /(\d+)%/.exec(d.busy || '') || [], jobs = d.row.fix?.jobs?.length || 0;
  bgAside({
    b: { title: jobs > 1 ? 'Backups' : d.row.name, state: d.busy ? 'running' : d.bad ? 'failed' : 'done', pct: (100 * (+at - 1) + +pct) / +of, step: d.busy || (d.bad ? sentence(d.bad) : d.done!) },
    open: () => list([]), drop: () => { for (const [k, x] of doing) if (!x.busy) doing.delete(k); chip(); },
  });
}

/** All the jobs in one command, each in turn on the homelab's computer: it goes on with the page closed. Which one it is at
 * comes from what it prints ("Homelab Photos: backing up…"). */
async function backUpJobs({ jobs = [] }: Fix, at: (words: string) => void, again?: () => Promise<unknown>) {
  let still = false;
  if (jobs.length > 1) at(`Backing up 1 of ${jobs.length}…`);
  const off = window.runtime.EventsOn('cli:log', (line: string) => {
    if (/is still being backed up/.test(line)) still = true;
    if (/starting Duplicati again/.test(line)) return at('Restarting Duplicati…');
    const i = jobs.findIndex((j) => line.includes(`${j}: `));
    if (i < 0) return;
    const now = line.slice(line.indexOf(`${jobs[i]}: `) + jobs[i].length + 2), of = jobs.length > 1 ? ` ${i + 1} of ${jobs.length}` : '';
    if (/^\d+%$/.test(now)) at(`Backing up${of} · ${now}`);
    else if (/^backing up/.test(now)) at(`Backing up${of}…`);
    else if (now === 'checking the folder') at(`Checking the backup folder${of && ` ·${of}`}`);
    else if (now === 'checking' || now === 'finishing') at(`${sentence(now)}${of}…`);
    // What comes first, and what it waits behind: neither said a word before, which looked stuck (the owner, Dec 25).
    else if (/^fetching/.test(now)) at(`Getting files ready${of} · ${now.slice(9)}`);
    else if (now === 'paused') at(`Paused while Library works${of && ` ·${of}`}`);
    else if (/^waiting for (?!the backup folder)/.test(now)) at(`Waiting for ${now.slice(12).replace(/^Homelab /, '')}${of && ` ·${of}`}`);
    // Nothing has moved for a while (internal/duplicati, Waiting): said, or it looks stuck.
    else if (/^waiting/.test(now)) at(`Waiting for the backup folder${of && ` ·${of}`}`);
  });
  try { await (again || (() => go().Homelab('duplicati-run', jobs.join(', '), true)))(); return still ? 'Still going' : undefined; } catch (e) {
    throw new Error(jobs.reduce((s, j) => s.replace(`${j}: `, ''), errorText(e)));
  } finally { off(); }
}
/** Each fix: its words while it runs, once done, and what it runs. */
const fixes: Record<Fix['does'], { busy: string; done: string; run: (f: Fix, at: (words: string) => void, again?: () => Promise<unknown>) => Promise<unknown> }> = {
  renew: { busy: 'Renewing…', done: 'Renewed', run: () => go().Homelab('domain-renew', '', true) },
  addresses: { busy: 'Fixing…', done: 'Fixed', run: () => go().Homelab('domain-repair', '', true) },
  requests: { busy: 'Restarting Decypharr…', done: 'Sent again', run: () => go().Homelab('links-unstick', '', true) },
  sites: { busy: 'Testing the sites…', done: 'Answering again', run: () => go().Homelab('links-unstick', '', true) },
  drive: { busy: 'Restarting OrbStack…', done: 'Drive is back', run: () => go().Homelab('drives-reconnect', '', true) },
  login: { busy: 'Switch it on there…', done: 'On', run: async () => { if (!(await turnOnLoginItem())) throw new Error('Still off'); } },
  token: { busy: 'Checking…', done: 'Saved', run: async () => {} },
  job: { busy: 'Backing up…', done: 'Backed up', run: backUpJobs },
  backup: { busy: 'Backing up…', done: 'Backed up', run: () => backUpNow() },
  signups: { busy: 'Closing…', done: 'Closed', run: () => go().Homelab('signups-close', '', true) },
};
/** The keys a row takes in place: whose it is, where to get one, and what keeps it once it is known to work. */
const keysTaken = {
  cloudflare: { word: 'token', ask: 'Cloudflare needs a new token', field: 'Cloudflare token', page: 'https://dash.cloudflare.com/profile/api-tokens', tip: 'Zone: Read, DNS: Edit, and Cloudflare Tunnel: Edit',
    keep: (k: string): Promise<unknown> => go().SetCloudflareToken(k) },
  comicvine: { word: 'key', ask: 'Comic Vine needs a new key', field: 'Comic Vine key', page: 'https://comicvine.gamespot.com/api/', tip: 'Free: sign in and copy it',
    keep: async (k: string) => tidyData.set(await go().TidyComicKey(k)) },
};
/** Puts one row right, from the row. A certificate is renewed with the Cloudflare token saved here; only one that
 * Cloudflare refuses asks for another, and it goes on by itself once that is in. */
async function putRight(row: Needs, token?: string, again?: () => Promise<unknown>) {
  const fix = row.fix!, { busy, run } = fixes[fix.does];
  let { done } = fixes[fix.does];
  if (doing.get(row.key)?.busy) return;
  if (fix.does === 'token' && !token) return say(row, { token: 'press' });
  try {
    if (token) {
      say(row, { busy: 'Checking…' });
      try { await keysTaken[fix.key || 'cloudflare'].keep(token); } catch (e) { return say(row, { bad: errorText(e), token: 'press' }); }
    }
    say(row, { busy });
    if (fix.does === 'job') begun(row);
    const ended = await run(fix, (words) => say(row, { busy: words }), again);
    if (typeof ended === 'string') done = ended;
  } catch (e) {
    // Of several backups some may have gone through: the row then names only those that didn't.
    if (fix.jobs && fix.jobs.length > 1) await checkNow();
    const { why: bad, how } = fix.does === 'job' ? reason(errorText(e)) : { why: errorText(e), how: undefined };
    if (how) row = { ...row, how };
    return say(row, fix.does === 'renew' && /Cloudflare API token/.test(bad) ? { token: 'press' } : { bad });
  } finally { if (fix.does === 'job') begun(null); }
  say(row, { done });
  // Every check again, so that the number goes with it.
  await checkNow();
  redraw();
}
const begun = (row: Needs | null) => { try { if (row) sessionStorage.setItem(BEGUN, JSON.stringify(row)); else sessionStorage.removeItem(BEGUN); } catch { /* this page only */ } };
/** The backups this tab began before Safari loaded it anew: followed again, in their small bar. */
function followBegun() {
  if (window.homelabJob?.left()?.action !== 'duplicati-run') return begun(null);
  try {
    const row: Needs | null = JSON.parse(sessionStorage.getItem(BEGUN) || 'null');
    if (!row?.fix) return;
    minimized = true;
    void putRight({ ...row, open: () => navigate('backups') }, undefined, window.homelabJob.again);
  } catch { /* nothing to follow */ }
}
const sentence = (s: string) => s && s[0].toUpperCase() + s.slice(1);

/** A new token or key: one press pastes it, or a field where the clipboard may not be read. */
function NewToken({ row, d }: { row: Needs; d: Doing }) {
  const k = keysTaken[row.fix?.key || 'cloudflare'];
  const give = (text: string) => { if (text.trim()) void putRight(row, text.trim()); };
  const paste = async () => { const text = await pasted(); if (text) give(text); else say(row, { token: 'field' }); };
  return (
    <div class="needstoken" onPaste={(e) => { const text = e.clipboardData?.getData('text') || ''; if (text.trim()) { e.preventDefault(); give(text); } }}>
      <span class={d.bad ? 'bad' : 'muted'} role={d.bad ? 'alert' : undefined}>{d.bad ? sentence(d.bad) : k.ask}</span>
      {d.token === 'field' && <input type="password" aria-label={k.field} placeholder="Paste it here" autocomplete="off" autoFocus onKeyDown={(e) => { if (e.key === 'Enter') give(e.currentTarget.value); }} />}
      <span class="needsbtns">
        {d.token === 'press' && <button type="button" class="primary small" onClick={paste}>Paste {k.word}</button>}
        <button type="button" class="btn small" title={k.tip} onClick={() => openPage(k.page)}>Get one</button>
      </span>
    </div>
  );
}

function Row({ x, from, close, press }: { x: Needs; from: string; close: () => void; press?: () => void }) {
  const d = doing.get(x.key);
  const open = <button type="button" class="linkbtn" aria-label={`Open ${x.name}`} onClick={() => { close(); x.open(); }}>Open</button>;
  return (
    <li>
      <span class="fixname"><strong>{x.name}</strong><span class={d?.bad && !d.token ? 'bad' : 'muted'} title={x.tip || undefined}>{from}{d?.bad && !d.token ? sentence(d.bad) : x.why}</span></span>
      <span class="fixdo" role="status">{d?.busy ? <span class="muted">{d.busy}</span> : d?.done ? <span class="muted">{d.done}</span>
        : !x.fix ? open : d?.token ? null : <>{d?.bad && open}<button type="button" class="btn small" aria-label={`${d?.bad ? 'Try again' : x.fix.label}: ${x.name}`} onClick={() => { press?.(); void putRight(x); }}>{d?.bad ? 'Try again' : x.fix.label}</button></>}</span>
      {(d?.row.how || x.how) && !d?.busy && !d?.done && <span class="needshow">{d?.row.how || x.how}</span>}
      {d?.token && !d.busy && <NewToken row={x} d={d} />}
    </li>
  );
}

/** What needs you on Home that no app's own row there says: the watchdog's checks, less what was put away. */
export function homeRows(): Needs[] {
  const all = numbers.status.now();
  return isPutAway('status', all.map((x) => x.key)) ? [] : all.filter((x) => !x.key.startsWith('app:'));
}
/** Those rows in Home's second column, each put right in place; with Home left meanwhile, a chip says how it goes. */
export const HomeRows = ({ rows }: { rows: Needs[] }) => <>{rows.map((x) => <Row key={x.key} x={x} from="" close={() => {}} press={() => { minimized = true; inColumn.add(x.key); }} />)}</>;

/** Nginx Proxy Manager's page has the same Renew, for the same certificate. */
export function renewCertificate() {
  const row = numbers.status.now().find((x) => x.fix?.does === 'renew')
    || { key: 'check:website certificate', name: 'Website certificate', why: 'Not renewed', open: () => {}, fix: { label: 'Renew', does: 'renew' as const } };
  doing.set(row.key, { row });
  list([]);
  void putRight(row);
}

function NumbersSheet() {
  const [which, setWhich] = useState<string[]>([]);
  const [, again] = useState(0);
  redraw = () => again((n) => n + 1);
  // What was put right is said once: it is gone the next time the list opens.
  const close = () => { $('numbersSheet').hidden = true; for (const [k, d] of doing) if (!d.busy) doing.delete(k); minimized = true; chip(); };
  list = (w) => { setWhich(w.length ? w : ['status']); $('numbersSheet').hidden = false; minimized = false; chip(); };
  const live = which.flatMap((w) => numbers[w].now().map((x) => ({ w, x })));
  const rows = [...[...doing.values()].filter((d) => !live.some((r) => r.x.key === d.row.key)).map((d) => ({ w: 'status', x: d.row })), ...live];
  const asking = rows.some((r) => doing.get(r.x.key)?.token);
  const busy = [...doing.values()].some((d) => d.busy);
  const left = !busy && live.some((r) => !doing.get(r.x.key)?.done);
  const hide = () => {
    for (const w of which) { putAway(w, numbers[w].now().map((x) => x.key)); numbers[w].redraw(); }
    close();
  };
  return (
    <Sheet id="numbersSheet" titleId="numbersTitle" onClose={() => setWhich([])}>
      <h2 id="numbersTitle">Needs you</h2>
      <ul class="fixrows">{rows.map(({ w, x }) => <Row key={w + x.key} x={x} from={which.length > 1 ? `${numbers[w].name} · ` : ''} close={close} />)}</ul>
      <div class="numbersfoot">{left && <button type="button" class="btn" title="Until something new needs a look" onClick={hide}>Hide the number</button>}
        <button type="button" class={asking ? 'btn' : 'primary small'} data-closes title={busy ? 'It goes on with this closed' : undefined} onClick={close}>{busy ? 'Minimize' : 'Done'}</button></div>
    </Sheet>
  );
}

/** Which number was clicked, in the sidebar, the phone's tab bar, or Home's menu. */
function clicked(e: Event): string {
  const el = (e.target as Element | null)?.closest?.('nav .count');
  return el ? Object.keys(numbers).find((w) => elements(w).includes(el)) || '' : '';
}

/** Wires the numbers, once, from app.ts. */
export function wireNumbers() {
  toFix.open = () => { void clearNumbers(['status']); };
  render(<NumbersSheet />, $('numbersSheetBox'));
  tidyData.watch(() => shade('tidy'));
  financesData.watch(() => shade('finances'));
  document.addEventListener('click', (e) => {
    const which = clicked(e);
    // On a device that only looks the number opens its screen, as the button under it does.
    if (!which || !mayChange()) return;
    e.preventDefault();
    e.stopPropagation();
    void clearNumbers([which]);
  }, true);
  // Backups' own Back up now: the row Needs you has for them, or one like it.
  offsite.run = async (jobs, why) => {
    const said = why[0].toUpperCase() + why.slice(1);
    const row: Needs = { key: `check:backups: ${said}`, name: backupsNamed(jobs), why: said, open: () => navigate('backups'), fix: { label: 'Back up now', does: 'job', jobs } };
    const going = doing.get(row.key)?.busy;
    if (!going) doing.set(row.key, { row });
    list([]);
    if (!going) await putRight(row);
  };
  followBegun();
}
