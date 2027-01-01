import { render } from '../parts/guard';
import { useEffect, useState } from 'preact/hooks';
import { ago, bytes, clockText, dateTimeText, dayText, never, untilText } from '../format';
import { Card, CardFigure, CardHead } from '../parts/Card';
import { Hover } from '../parts/Hover';
import { AppMark } from '../parts/AppMark';
import { Sheet } from '../parts/Sheet';
import { errorText } from '../core';
import { theHost } from '../mirror';
import { Row, Rows, type Tone } from '../parts/Row';

/** "45 seconds", "3 minutes". */
const tookText = (s: number) => (s < 120 ? `${s} seconds` : `${Math.round(s / 60)} minutes`);

const shortPath = (p: string) => { const parts = p.split('/').filter(Boolean); return parts.length > 2 ? '…/' + parts.slice(-2).join('/') : p; };

const order: Record<string, number> = { stale: 0, none: 1, paused: 2, fresh: 3 };

/** The copies, what needs a look first. */
export const sortedCopies = (o: backup.Overview) => (o.copies || []).slice().sort((a, b) => order[a.state] - order[b.state]);

/** Where the backups go, in words: "Proton Drive", "the Backup drive", else its last folder. */
export function placeName(dest: string): string {
  const clouds: [RegExp, string][] = [[/ProtonDrive/i, 'Proton Drive'], [/OneDrive/i, 'OneDrive'], [/GoogleDrive|Google Drive/i, 'Google Drive'], [/Dropbox/i, 'Dropbox'], [/iCloud|Mobile Documents/i, 'iCloud Drive'], [/pCloud/i, 'pCloud']];
  for (const [re, name] of clouds) if (re.test(dest)) return name;
  const drive = dest.match(/^\/(?:Volumes|media\/[^/]+|run\/media\/[^/]+|mnt)\/([^/]+)/) || dest.match(/^([A-Z]):[\\/]/i);
  if (drive) return `the ${drive[1]} drive`;
  return dest.split(/[\\/]/).filter(Boolean).pop() || dest;
}

/** The folder in the place the backups go: its last folder. */
const lastFolder = (p: string) => p.split(/[\\/]/).filter(Boolean).pop() || p;

/** "/Volumes/Hobbies" → "the Hobbies drive". */
const driveName = (path: string) => placeName(path);

/** Duplicati's sizes ("3.311 GiB") as the app's other sizes ("3.3 GB"). */
export function sizeText(s: string): string {
  const m = s.trim().match(/^([\d.,]+)\s*(bytes|B|KB|KiB|MB|MiB|GB|GiB|TB|TiB)$/i);
  if (!m) return s;
  const power = { b: 0, bytes: 0, kb: 1, kib: 1, mb: 2, mib: 2, gb: 3, gib: 3, tb: 4, tib: 4 }[m[2].toLowerCase()]!;
  return bytes(parseFloat(m[1].replace(',', '.')) * 1024 ** power);
}

/** The restore test tile: when one last passed and how long it took, a failure since, a test with nothing to test yet
 * (Not ready, never Failed: the owner, Dec 20), and the drills on record when hovered; Test a restore once there is a
 * backup to test. Duplicati's tests only: Kopia's are its own card's. */
export function RestoreTile({ t, due, test }: { t: backup.RestoreLog; due: boolean; test?: () => void }) {
  const runs = (t.history || []).filter((r) => !r.engine);
  const newest = runs[runs.length - 1];
  const failed = !!newest && !newest.passed;
  const skipped = !never(t.lastSkipped || '') && (!newest || new Date(t.lastSkipped!) > new Date(newest.when));
  const sub = skipped ? <span class={never(t.lastTest) ? 'warn' : 'muted'}>{never(t.lastTest) ? 'Not ready yet' : 'Nothing new to test yet'}<Hover label="i" cls="helptip" tip={`${t.skipReason || 'Too few settled files yet'}. Nothing failed; it runs once there are.`} /></span>
    : failed ? <span class="bad">{newest.summary.length <= 32 ? newest.summary : <>{newest.summary.split(':')[0]}<Hover label="i" cls="helptip" tip={newest.summary} /></>}</span> : due ? <span class="warn">Due</span> : null;
  const record = runs.slice(-6).reverse().map((r) => `${dayText(new Date(r.when), { day: 'numeric', month: 'short' })}: ${r.passed ? 'passed' : 'failed'}${r.seconds ? ' in ' + tookText(r.seconds) : ''}`);
  const figure = failed ? 'Failed' : !never(t.lastTest) ? 'Passed' : skipped ? 'Not ready' : 'Never';
  const when = failed ? newest.when : never(t.lastTest) ? '' : t.lastTest;
  return (
    <Card kind="bkcard" id="restoreTile" title={record.length ? `Restore drills on record (${runs.length}):\n` + record.join('\n') : undefined}>
      <CardHead title="Restore test" />
      <CardFigure figure={<span class={'value' + (failed ? ' bad' : '')}>{figure}</span>} label={when ? ago(when) : undefined} />
      {sub && <p class="bksub">{sub}</p>}
      {test && <div class="bkactions"><button id="restoreTest" class="small" onClick={test}>Test a restore</button></div>}
    </Card>
  );
}

/** The copies tile's title and time: Last night for the nightly run (it starts at 3:30), else Last backup with the day,
 * so a backup run at 11:07 in the morning isn't called last night's (the owner, Dec 20). */
export function lastRunWords(lastRun: string, now = new Date()): { title: string; label?: string } {
  if (never(lastRun)) return { title: 'Last night' };
  const at = new Date(lastRun);
  const hours = (now.getTime() - at.getTime()) / 3600e3;
  const nightly = at.getHours() < 9 || at.getHours() >= 20;
  if (hours < 30 && nightly) return { title: 'Last night', label: clockText(at) };
  if (at.toDateString() === now.toDateString()) return { title: 'Last backup', label: `Today, ${clockText(at)}` };
  return { title: 'Last backup', label: ago(lastRun) };
}

/** A job's folders, by name: /source/appdata/immich/ is "immich". */
const sourceNames = (sources: string[]) => sources.map((s) => s.split('/').filter(Boolean).pop() || s).join(', ');

/** A job's last run on hover: when, how long it took, what it holds, the versions kept, its folders, and its next run. */
export function JobRun({ j }: { j: duplicati.Job }) {
  const line = (text: string, cls = 'outline') => <span class={cls}>{text}</span>;
  return (
    <>
      {line(never(j.lastFinished) ? 'Never ran' : `Last ran ${dateTimeText(new Date(j.lastFinished))}` + (j.took ? `, in ${tookText(j.took)}` : ''))}
      {j.holds && line(`Holds ${j.holds} of yours` + (j.files ? `, ${j.files.toLocaleString('en-US')} ${j.files === 1 ? 'file' : 'files'}` : ''))}
      {(j.size || j.versions) && line([j.size && `${sizeText(j.size)} where it is kept`, j.versions && `${j.versions} ${j.versions === 1 ? 'version' : 'versions'} to go back to`].filter(Boolean).join(', '))}
      {!!j.sources?.length && line(`Copies ${sourceNames(j.sources)}`)}
      {!never(j.checked) && line(j.checkProblem ? `Checked ${dateTimeText(new Date(j.checked!))}: a file is damaged` : `Checked ${dateTimeText(new Date(j.checked!))}: a sample of its files matched`)}
      {!never(j.nextRun) && line(`Next run ${dateTimeText(new Date(j.nextRun))}`, 'outfoot')}
    </>
  );
}

/** A night's result for one app, as a tone: copied is ok, stopped (so not copied) warn, failed bad; nothing to copy none. */
export const resultTone = (r?: string): Tone => (r === 'copied' ? 'ok' : r === 'stopped' ? 'warn' : r === 'failed' ? 'bad' : '');

export function nightTone(n: backup.Night): Tone {
  const r = Object.values(n.apps || {});
  if (r.includes('failed')) return 'bad';
  if (r.includes('stopped')) return 'warn';
  return r.includes('copied') ? 'ok' : '';
}

const nightDate = (day: string) => { const [y, m, d] = day.split('-').map(Number); return new Date(y, m - 1, d); };

export function nightWords(n: backup.Night, name: (id: string) => string): string {
  const all = Object.entries(n.apps || {}).filter(([, r]) => r !== 'none' && r !== 'outside');
  const copied = all.filter(([, r]) => r === 'copied').length;
  const missed = all.filter(([, r]) => r === 'failed' || r === 'stopped').map(([id, r]) => `${name(id)} ${r}`);
  const day = nightDate(n.date).toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' });
  return `${day}: ${all.length ? `${copied} of ${all.length} copied` : 'nothing to copy'}${missed.length ? ' · ' + missed.join(', ') : ''}`;
}

function Nights({ nights, name }: { nights: backup.Night[]; name: (id: string) => string }) {
  const shown = nights.slice(-14);
  return (
    <div class="bknights" role="list" aria-label={`The last ${shown.length} nights`}>
      {shown.map((n) => {
        const words = nightWords(n, name);
        return (
          <span key={n.date} role="listitem" class={'bknight ' + nightTone(n)} title={words} aria-label={words}>
            <i />
            <small aria-hidden="true">{['Su', 'M', 'Tu', 'W', 'Th', 'F', 'Sa'][nightDate(n.date).getDay()]}</small>
          </span>
        );
      })}
    </div>
  );
}

/** An app's last `count` nights, oldest first: its result each night (undefined where the night didn't have it). */
export const appNights = (nights: backup.Night[], app: string, count = 7) => nights.slice(-count).map((n) => ({ date: n.date, result: n.apps?.[app] }));

/** The drives the paused copies' apps wait for, in words. */
const drivesOf = (copies: backup.Copy[]) => [...new Set(copies.map((c) => driveName(c.waitingFor || '')))].join(' and ');

export interface BackupTilesProps {
  o: backup.Overview; os: string; test?: () => void;
  /** Each app's state by its ID (Status'), to name what no backup copies. */
  apps?: Record<string, api.AppStatus>;
  /** The library's folders its second copy holds. */
  copied?: string[];
}

export function BackupTiles({ o, os, test, apps, copied }: BackupTilesProps) {
  const copies = sortedCopies(o);
  const fresh = copies.filter((c) => c.state === 'fresh');
  const stale = copies.filter((c) => c.state === 'stale');
  const paused = copies.filter((c) => c.state === 'paused');
  const kept = Math.max(0, ...copies.map((c) => c.count));
  const size = fresh.reduce((t, c) => t + c.size, 0);
  const run = lastRunWords(o.lastRun);
  const lastNight = run.title === 'Last night' && !never(o.lastRun);
  // Every copy that isn't in last night's count as copied (the owner, Dec 18: "17 of 18 copied" beside "Every copy is
  // up to date"): skipped, waiting for a drive, or not copied yet (an app added since), each group first in Each app.
  const none = copies.filter((c) => c.state === 'none');
  const missed = [...stale, ...none];
  return (
    <>
      <Card kind="bkcard bklast" id="copiesTile">
        <CardHead title={run.title} />
        <CardFigure
          figure={<span class="value">{copies.length ? <>{fresh.length}<small> of {copies.length - paused.length} copied</small></> : 'None yet'}</span>}
          label={run.label}
          chip={missed.length ? <span class="bkskipped">{missed.length === 1 ? `${missed[0].name} ${missed[0].state === 'none' ? 'not copied yet' : 'skipped'}` : `${missed.length} not copied`}</span> : undefined} />
        {!!o.nights?.length && <Nights nights={o.nights} name={(id) => copies.find((c) => c.app === id)?.name || apps?.[id]?.name || id} />}
        {!copies.length && <p class="bksub">None yet</p>}
        <dl class="bkfacts">
          <div><dt>Next</dt><dd>Tonight, {clockText(new Date(new Date().setHours(3, 30, 0, 0)))}</dd></div>
          <div><dt>{lastNight ? "Last night's size" : 'Its size'}</dt><dd>{size ? bytes(size) : '—'}</dd></div>
          <div><dt>Kept</dt><dd>{kept ? `${kept} ${kept === 1 ? 'night' : 'nights'}` : '—'}</dd></div>
        </dl>
      </Card>
      <RestoreTile t={o.restoreTest || ({} as backup.RestoreLog)} due={o.restoreDue} test={test} />
      <Card kind="bkcard" id="offsiteTile">
        <CardHead title="Off-site" />
        <CardFigure figure={<span class="value">{o.destinationOK ? placeName(o.destination) : <span class="warn">Not set</span>}</span>} label={o.destinationOK ? lastFolder(o.destination) : 'Settings › Backups go to'} />
        {/* The media drive is never in the nightly backup (too large; README, Backups): said where the backups are, so
            nobody takes their rips for covered (the owner, Dec 21). Only with an app that plays them. */}
        {leftOut(apps, copied) && <p class="bksub" id="leftOut">Not backed up: {leftOut(apps, copied).split(' ').slice(0, -1).join(' ')} <span class="lastword">{leftOut(apps, copied).split(' ').pop()}<Hover label="i" cls="helptip" tip="The media drive is too large for the nightly backup. A second copy on another drive holds it." /></span></p>}
      </Card>
    </>
  );
}

/** What the nightly backup leaves out that the homelab plays ("music, films"), or "": the media drive, by the apps that
 * read it, less the folders its second copy holds. */
export function leftOut(apps?: Record<string, api.AppStatus>, copied: string[] = []): string {
  if (!apps) return '';
  const has = (...ids: string[]) => ids.some((id) => !!apps[id]);
  const held = (...folders: string[]) => copied.some((f) => folders.includes(f.toLowerCase()));
  return [has('navidrome') && !held('music') && 'music', has('jellyfin', 'plex') && !held('movies', 'films') && 'films'].filter(Boolean).join(', ');
}

interface CopyGroup { key: string; label: string; tone: Tone; copies: backup.Copy[]; note: string }

/** The copies in groups, what needs a look first: under half the night before's, skipped, not copied yet, waiting for a drive (its label says which), then
 * up to date. Each is said here alone: a Skipped card above listed the same apps again (the owner, Dec 23). */
export function copyGroups(o: backup.Overview): CopyGroup[] {
  const copies = sortedCopies(o);
  const of = (state: string) => copies.filter((c) => c.state === state);
  const paused = of('paused'), none = of('none');
  const names = (cs: backup.Copy[]) => cs.map((c) => c.name).join(', ');
  return [
    { key: 'shrank', label: 'Much smaller', tone: 'bad' as Tone, copies: of('fresh').filter((c) => c.shrank), note: '' },
    { key: 'stale', label: 'Skipped', tone: 'bad' as Tone, copies: of('stale'), note: '' },
    { key: 'none', label: 'Not copied yet', tone: '' as Tone, copies: none, note: `${names(none)}, tonight` },
    { key: 'paused', label: `Waiting for ${drivesOf(paused)}`, tone: '' as Tone, copies: paused, note: names(paused) },
    { key: 'fresh', label: 'Up to date', tone: 'ok' as Tone, copies: of('fresh').filter((c) => !c.shrank), note: '' },
  ].filter((g) => g.copies.length);
}

export type CopySort = { by: 'name' | 'when' | 'size'; down: boolean } | null;

/** A group's copies in the order picked by a column's name (the owner, Dec 19): by name A to Z, newest backup first, or
 * biggest first, each turned around by a second click; none picked keeps the usual order. One never backed up sorts
 * as the oldest. The groups stay as they are: the order is within each. */
export function sortCopies(copies: backup.Copy[], sort: CopySort): backup.Copy[] {
  if (!sort) return copies;
  const t = (c: backup.Copy) => (never(c.newest) ? -Infinity : new Date(c.newest).getTime());
  const cmp: Record<string, (a: backup.Copy, b: backup.Copy) => number> = {
    name: (a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }),
    when: (a, b) => t(b) - t(a),
    size: (a, b) => b.size - a.size,
  };
  const out = copies.slice().sort(cmp[sort.by]);
  return sort.down ? out.reverse() : out;
}

/** Whether a copy's size moved by a tenth or more since the night before's: then both are shown. */
const changed = (c: backup.Copy) => !!c.before && Math.abs(c.size - c.before) >= c.before / 10;

/** Why a copy is stale, from its app's state, and what helps: "" when that isn't known. */
export function staleWhy(c: backup.Copy, apps?: Record<string, api.AppStatus>): string {
  if (!apps || !c.app) return '';
  const a = apps[c.app];
  if (!a) return 'Removed';
  if (a.state === 'stopped') return 'Stopped';
  if (a.state !== 'running') return 'Not running';
  return '';
}

/** A column's name that sorts by it: a first click by its usual way (A to Z, newest, biggest), a second the other way,
 * a third back to the usual order. Its arrow says which. The second header row (a wide window's other column of rows)
 * is the same buttons, kept from screen readers. */
function SortHead({ cls, label, by, sort, set, hidden }: { cls: string; label: string; by: 'name' | 'when' | 'size'; sort: CopySort; set: (s: CopySort) => void; hidden: boolean }) {
  const on = sort?.by === by;
  const next = (): CopySort => (!on ? { by, down: false } : !sort!.down ? { by, down: true } : null);
  const usual = by === 'name' ? 'ascending' : 'descending', other = by === 'name' ? 'descending' : 'ascending';
  return (
    <th class={cls} aria-sort={on ? (sort!.down ? other : usual) : 'none'} aria-hidden={hidden || undefined}>
      <button type="button" class={'sorthead' + (on ? ' on' : '')} tabIndex={hidden ? -1 : undefined} onClick={() => set(next())}>
        {label}{on && <span class="sortarrow" aria-hidden="true">{sort!.down ? '↑' : '↓'}</span>}
      </button>
    </th>
  );
}

interface CopyRowsProps { o: backup.Overview; apps?: Record<string, api.AppStatus>; openApp?: (app: string) => void;
  /** Starts the app a skipped copy waits for. */
  start?: (a: api.AppStatus) => void }

/** Each database copy or volume archive, in groups; what was skipped open, the rest folded:
 * a dozen apps that are fine were three screens of scrolling, above what needs a look. */
export function CopyRows({ o, apps, openApp, start }: CopyRowsProps) {
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const [sort, setSort] = useState<CopySort>(null);
  const groups = copyGroups(o);
  const nights = o.nights || [];
  const cols = (nights.length ? 5 : 4) + 1;
  const isOpen = (g: CopyGroup) => picked[g.key] ?? g.tone === 'bad';
  if (!groups.length) return <tr><td colSpan={cols} class="muted">No installed app has a database to dump yet.</td></tr>;
  // An app's row opens its page, where its backup and Restore are (not a database or volume of no app's own).
  const opens = (c: backup.Copy) => !!(openApp && c.app && apps?.[c.app] && apps[c.app].state !== 'missing');
  const startable = (c: backup.Copy) => !!(start && c.app && apps?.[c.app] && apps[c.app].state === 'stopped');
  return (
    <>
      {/* Its columns named; twice, for the two columns of rows a wide window has (one hidden otherwise). */}
      {groups.some(isOpen) && ['colhead', 'colhead colhead2'].map((cls) => (
        <tr key={cls} class={cls}><SortHead cls="name" label="App" by="name" sort={sort} set={setSort} hidden={cls !== 'colhead'} /><SortHead cls="when" label="Last backup" by="when" sort={sort} set={setSort} hidden={cls !== 'colhead'} /><SortHead cls="size" label="Size" by="size" sort={sort} set={setSort} hidden={cls !== 'colhead'} /><th class="kept" aria-hidden="true">Kept</th>{!!nights.length && <th class="nights">History</th>}<th class="go" /></tr>
      ))}
      {groups.map((g) => {
        const open = isOpen(g);
        const toggle = () => setPicked({ ...picked, [g.key]: !open });
        return [
          <tr key={'g:' + g.key} class={'grouphead fold copygroup ' + g.key + (g.tone === 'bad' ? ' bad' : '') + (open ? ' open' : '')} onClick={toggle}>
            <th colSpan={cols}>
              <button type="button" class="foldbtn" aria-expanded={open} onClick={(e) => { e.stopPropagation(); toggle(); }}>
                <span class="chev" aria-hidden="true">{open ? '▾' : '▸'}</span>{g.label}
              </button>
              <span class="n">{String(g.copies.length)}</span>
              {!open && g.note && <span class="names">{g.note}</span>}
            </th>
          </tr>,
          ...(open ? sortCopies(g.copies, sort).map((c) => (
            <tr key={c.id} class={'copy ' + c.state + (c.shrank ? ' shrank' : '') + (opens(c) ? ' opens' : '')} onClick={opens(c) ? () => openApp!(apps![c.app!].id) : undefined}>
              <td class="name"><span class="copywho">{c.shrank && <span class="dot bad" title="Under half the night before's" />}<AppMark id={c.app} name={c.name} icon="" small /><span class="copyname">{c.name}</span>
                {c.state === 'stale' && startable(c) && <button type="button" class="small change" aria-label={`Start ${c.name}`} onClick={(e) => { e.stopPropagation(); start!(apps![c.app!]); }}>Start</button>}</span>
                {c.shrank && <span class="note bad">Under half the night before's {bytes(c.before || 0)}</span>}
                {c.state === 'stale' && staleWhy(c, apps) && <span class="note muted why">{staleWhy(c, apps)}</span>}
              </td>
              <td class="when muted">{c.state === 'stale' && staleWhy(c, apps) && <span class="whyword">{staleWhy(c, apps)} · </span>}{never(c.newest) ? '—' : ago(c.newest)}</td>
              <td class="size muted" title={c.before ? `The night before: ${bytes(c.before)}` : undefined}>
                {bytes(c.size)}{!c.shrank && changed(c) && <span class="was"> (was {bytes(c.before || 0)})</span>}
              </td>
              <td class="kept muted">{c.count ? <>{c.count}<span class="keptword"> kept</span></> : '—'}</td>
              {!!nights.length && <td class="nights" aria-label={`The last ${Math.min(7, nights.length)} nights`}>
                {appNights(nights, c.app || c.id).map((n) => <span key={n.date} class={'dot ' + resultTone(n.result)} title={`${nightDate(n.date).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}: ${n.result || 'not copied yet'}`} />)}
              </td>}
              <td class="go">{opens(c) && <button type="button" class="iconbtn" aria-label={`Open ${c.name}`} onClick={(e) => { e.stopPropagation(); openApp!(apps![c.app!].id); }}>›</button>}</td>
            </tr>
          )) : []),
        ];
      })}
    </>
  );
}

/** The password vault export, as one line that opens for how. */
export function Vault({ o }: { o: backup.Overview }) {
  const plain = o.plainExports || [];
  const [tone, said]: [Tone, string] = plain.length ? ['bad', 'A plain export is lying in recovery-staging/secrets: delete it']
    : never(o.vaultExport) ? ['warn', 'Never made yet']
    : o.vaultDue ? ['warn', `Due: the last one is from ${ago(o.vaultExport)}`]
    : ['ok', ago(o.vaultExport)];
  return (
    <details class="morerow" open={!!plain.length}>
      <summary>
        <span class={'dot ' + tone} />
        <span class="grow"><strong>Password vault export</strong><span class={'sub ' + (tone === 'bad' ? 'bad' : 'muted')}>{said.charAt(0).toUpperCase() + said.slice(1)}</span></span>
        <span class="btn small">How</span>
      </summary>
      {!!plain.length && <p class="bad">{plain.join(', ')} in recovery-staging/secrets holds every password readable. Delete it, then export again encrypted.</p>}
      <p>The database backup needs the server to open. Once a month, also keep an export you can open anywhere: in the Bitwarden web vault, Tools › Export vault › .json (Encrypted) › Password protected, with that password kept outside the vault. Save it in <code>recovery-staging/secrets</code> and the nightly Secrets job takes it off-site. The backup reminds you when one is due.</p>
    </details>
  );
}

export interface JobsProps {
  /** The jobs, or null when Duplicati could not be asked. */
  jobs: duplicati.Job[] | null;
  /** Where they go, in words ("Proton Drive"); "" when not known. */
  place: string;
  problem?: string;
  /** The drive Duplicati waits for, stopped until it is plugged in. */
  waitingFor?: string;
  create: () => void;
  /** Runs these again, their one reason said meanwhile. */
  run?: (jobs: string[], why: string) => void;
}

const jobMark: Record<string, [Tone, string]> = { ok: ['ok', 'Ran'], failed: ['bad', 'Failed'], stale: ['warn', 'Not run for over a week'], never: ['warn', 'Never run'] };

/** Why the jobs could not be read, in words: not Go's "dial tcp … connection refused". */
export function jobsProblem(problem: string, waitingFor?: string): string {
  if (/DUPLICATI_PASSWORD is empty/.test(problem)) return 'Shown here once DUPLICATI_PASSWORD is in Settings.';
  if (waitingFor) return `Duplicati waits for ${driveName(waitingFor)}: the jobs show here once it is plugged in.`;
  if (/connection refused|dial tcp|no such host|timeout|EOF/i.test(problem)) return 'Duplicati is not answering: start it on Home, and the jobs show here.';
  return problem;
}

const shortJob = (name: string) => name.replace(/^Homelab /, '');
const and = (names: string[]) => (names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : names[0]);

/** Jobs that didn't run, those with one reason together: put right once (the owner, Dec 25: three red rows at the foot of
 * the page, with nothing to press). */
export function jobsToFix(jobs: duplicati.Job[]): { why: string; fix: string; failed: boolean; jobs: string[] }[] {
  const out: ReturnType<typeof jobsToFix> = [];
  for (const j of jobs) {
    if (j.state === 'ok') continue;
    const why = j.why || jobMark[j.state]?.[1] || j.state, fix = j.fix || '';
    const same = out.find((o) => o.why === why && o.fix === fix);
    if (same) same.jobs.push(j.name); else out.push({ why, fix, failed: j.state === 'failed', jobs: [j.name] });
  }
  return out;
}

/** The encrypted off-site jobs: what needs a look first, with its button; the ones that ran are folded under their count. */
export function Jobs({ jobs, place, problem, waitingFor, create, run }: JobsProps) {
  const title = place ? `Encrypted to ${place}` : 'Encrypted off-site';
  if (!jobs) {
    return <CardHead title={title}><span class="muted" title={problem}>{jobsProblem(problem || '', waitingFor)}</span></CardHead>;
  }
  if (!jobs.length) {
    return (
      <>
        <CardHead title={title}><button class="small" onClick={create}>Create the backup jobs</button></CardHead>
        <p class="muted">No jobs yet. Afterwards, copy DUPLICATI_SECRETS_PASSPHRASE from Settings into Vaultwarden.</p>
      </>
    );
  }
  // Sunday's check (homelab backup-check) found a damaged file: a version may not restore.
  const damaged = jobs.filter((j) => j.state === 'ok' && j.checkProblem), well = jobs.filter((j) => j.state === 'ok' && !j.checkProblem);
  const bad = jobs.length - well.length;
  const newest = jobs.map((j) => j.lastFinished).filter((t) => !never(t)).sort().pop();
  const ends = (j: duplicati.Job) => ({
    end: j.size && <span class="size muted">{sizeText(j.size)}</span>,
    when: <Hover label={never(j.nextRun) ? (never(j.lastFinished) ? 'never ran' : 'ran ' + ago(j.lastFinished)) : <span class="next">next {untilText(j.nextRun)}</span>} tip={<JobRun j={j} />} />,
  });
  return (
    <>
      <CardHead title={title}>{bad ? <span class="warn">{bad} need{bad === 1 ? 's' : ''} a look</span> : <span class="muted">All {jobs.length} ran{newest ? ' ' + ago(newest) : ''}</span>}</CardHead>
      {bad > 0 && <Rows kind="jobs jobsfix">
        {jobsToFix(jobs).map((g) => <Row key={g.why + g.fix} dot={g.failed ? 'bad' : 'warn'} title={and(g.jobs.map(shortJob))} sub={g.why} subTone={g.failed ? 'bad' : undefined}
          end={run && <button type="button" class="btn" onClick={() => run(g.jobs, g.why)}>Back up now</button>}>{g.fix && <span class="muted jobhow">{g.fix}</span>}</Row>)}
        {damaged.map((j) => <Row key={j.id} dot="bad" title={shortJob(j.name)} subTone="bad" {...ends(j)}
          sub={`Failed its check ${dateTimeText(new Date(j.checked!))}: ${j.checkProblem}. A version may not restore: open the job in Duplicati.`} />)}
      </Rows>}
      {!!well.length && <details class="gapsfold jobsfold"><summary><span class="chev" aria-hidden="true" /><strong>Up to date</strong><span class="n">{well.length}</span></summary>
        <Rows kind="jobs">{well.map((j) => <Row key={j.id} dot="ok" title={shortJob(j.name)} {...ends(j)} />)}</Rows>
      </details>}
    </>
  );
}

/** Kopia, the second engine beside Duplicati: where its copy is, and its own restore test. */
export function KopiaLine({ k, test }: { k: backup.Engine; test: () => void }) {
  return (
    <>
      <CardHead title="Second copy (Kopia)">
        {k.failed ? <span class="bad">Restore test failed</span>
          : k.due ? <span class="warn">Due: Test Kopia's restore</span>
          : <span class="muted">Restore proven {ago(k.lastTest)}</span>}
      </CardHead>
      <p class="muted">
        In <span title={k.repository}>{shortPath(k.repository)}</span>.
        {' '}{k.failed ? `The last test: ${k.failed}.` : never(k.lastTest) ? 'No restore test yet.' : `Last proven ${ago(k.lastTest)}.`}
      </p>
      <div class="actions"><button class="btn" onClick={test}>Test Kopia's restore</button></div>
    </>
  );
}

export const mountKopia = (el: Element, props: { k: backup.Engine; test: () => void } | null) => render(props && <KopiaLine {...props} />, el);
export const mountBackupTiles = (el: Element, props: BackupTilesProps) => render(<BackupTiles {...props} />, el);
export const mountCopyRows = (el: Element, props: CopyRowsProps | null) => render(props && <CopyRows {...props} />, el);
export const mountVault = (el: Element, props: { o: backup.Overview }) => render(<Vault {...props} />, el);
export const mountJobs = (el: Element, props: JobsProps) => render(<Jobs {...props} />, el);

/** What no backup copies (the owner, Dec 18): one folded row under each app's, opened for the folders and why. */
export function Gaps({ gaps, add }: { gaps: duplicati.Gap[]; add: () => void }) {
  if (!gaps.length) return null;
  return (
    <details class="gapsfold">
      <summary><span class="chev" aria-hidden="true" /><strong>Excluded folders</strong><span class="n">{gaps.length}</span></summary>
      <Rows kind="gaplist">
        {gaps.map((g) => <Row key={g.path} title={g.name} sub={<><span title={g.path}>{shortPath(g.path)}</span> · {g.why}</>}
          end={g.job ? <button type="button" class="small" onClick={add}>Add</button> : undefined} />)}
      </Rows>
    </details>
  );
}

export const mountGaps = (el: Element, props: { gaps: duplicati.Gap[]; add: () => void } | null) => render(props && props.gaps.length ? <Gaps {...props} /> : null, el);

/** What roll backs set aside: each app's data from before one, kept until someone at the homelab's computer deletes it.
 * remove is missing on any other device, which only lists them. */
export function Asides({ asides, remove }: { asides: backup.Aside[]; remove?: (a: backup.Aside) => Promise<unknown> }) {
  const [asked, setAsked] = useState<backup.Aside | null>(null);
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState('');
  const day = (a: backup.Aside) => (never(a.when) ? 'an unknown day' : dateTimeText(new Date(a.when)));
  const close = () => { if (!busy) setAsked(null); };
  useEffect(() => { const el = document.getElementById('asideSheet'); if (el) el.hidden = !asked; }, [asked]);
  const go = async () => {
    setBusy(true); setWhy('');
    try { await remove!(asked!); setAsked(null); } catch (e) { setWhy(errorText(e)); } finally { setBusy(false); }
  };
  return (
    <>
      {!!asides.length && <details class="gapsfold" id="asides">
        <summary><span class="chev" aria-hidden="true" /><strong>Set aside</strong><span class="n">{asides.length}</span><Hover label="i" cls="helptip" tip={`What an app held before it was rolled back. Kept until it's deleted${remove ? '' : `, only on ${theHost}`}.`} /></summary>
        <Rows kind="gaplist">
          {asides.map((a) => <Row key={a.app + a.id} title={a.name} sub={`${never(a.when) ? 'Day unknown' : day(a)} · ${bytes(a.size)}${a.needed ? ' · Needed for Undo' : ''}`}
            end={a.needed ? undefined : remove ? <button type="button" class="small" aria-label={`Delete what ${a.name} held on ${day(a)}`} onClick={() => { setWhy(''); setAsked(a); }}>Delete…</button> : undefined} />)}
        </Rows>
      </details>}
      <Sheet id="asideSheet" titleId="asideTitle">
        <h2 id="asideTitle">{asked && `Delete what ${asked.name} held on ${day(asked)}?`}</h2>
        <p class="lead">{asked && `${bytes(asked.size)}. It can't be brought back.`}</p>
        {why && <p class="bad" role="alert">{why}</p>}
        <div class="actions"><button type="button" class="small" disabled={busy} onClick={close}>Cancel</button><button type="button" class="btn danger" id="asideGo" disabled={busy} onClick={go}>{busy ? 'Deleting…' : 'Delete'}</button></div>
      </Sheet>
    </>
  );
}

export const mountAsides = (el: Element, props: { asides: backup.Aside[]; remove?: (a: backup.Aside) => Promise<unknown> }) => render(<Asides {...props} />, el);
