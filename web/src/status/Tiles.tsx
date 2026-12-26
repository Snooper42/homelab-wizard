import { type ComponentChildren } from 'preact';
import type { Footprint } from './memory';
import { diskTone, diskWord } from '../parts/diskState';
import { render } from '../parts/guard';
import { thisMachine } from '../core';
import { mirrored } from '../mirror';
import { diskBytes, purgeableWords } from '../format';
import { Card } from '../parts/Card';
import { keptRestarting } from './stopFor';
import { dismiss, isDismissed, reason } from './dismissed';
import { type State } from '../parts/StateMark';
import { StateButton, type Trouble } from '../parts/StatePop';
import { capital, nameOf, othersWrong, otherWhy } from './Others';
import { HomeMark, type homeMarks } from './HomeMark';
import { Icon } from '../Icon';
import { CardGuard, Unread } from './CardGuard';
import { facts, type HealthProps, StartAgent } from '../setup/Health';

export function Tile({ label, value, sub, tone, id, title }: { label: string; value: ComponentChildren; sub: ComponentChildren; tone?: string; id?: string; title?: string }) {
  return (
    <Card kind={'tile' + (tone ? ' ' + tone : '')} id={id} title={title}>
      <div class="label">{label}</div>
      <div class="value">{value}</div>
      <div class="sub">{sub}</div>
    </Card>
  );
}

/** What the apps have saved since the first record, month by month: each
 * recorded day counts its yearly figure over 365, and a day between two
 * records counts the earlier one's. Months newest first. */
export function savedSoFar(history: savings.Point[]): { total: number; since: string; months: { month: string; amount: number }[] } {
  const pts = [...history].sort((a, b) => a.date.localeCompare(b.date));
  const byMonth = new Map<string, number>();
  let total = 0;
  pts.forEach((p, i) => {
    const day = new Date(p.date + 'T12:00:00');
    const next = pts[i + 1] ? new Date(pts[i + 1].date + 'T12:00:00') : new Date(day.getTime() + 864e5);
    for (const d = new Date(day); d < next; d.setDate(d.getDate() + 1)) {
      const month = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
      byMonth.set(month, (byMonth.get(month) || 0) + p.annual / 365);
      total += p.annual / 365;
    }
  });
  const months = [...byMonth].map(([month, amount]) => ({ month, amount })).sort((a, b) => b.month.localeCompare(a.month));
  return { total, since: pts[0]?.date || '', months };
}


/** The phone companion before the scheduled jobs that run it: not counted yet. */
export const awaitingJobs = (a: api.AppStatus) => a.id === 'homelab-companion' && a.state === 'not running';

/** Apps that need a look: unwell, not answering, or not running; not one stopped on purpose (held). */
export function troubleLine(apps: api.AppStatus[]): string {
  const kind = (a: api.AppStatus) => (a.state === 'missing' ? 'not installed' : a.state === 'running' ? (a.notAnswering ? 'not answering' : 'unwell') : 'stopped');
  const by = new Map<string, string[]>();
  for (const a of apps) by.set(kind(a), [...(by.get(kind(a)) || []), a.name]);
  return [...by].map(([k, names]) => `${names.length > 3 ? `${names.slice(0, 2).join(', ')} +${names.length - 2}` : names.join(', ')} ${k}`).join(' · ');
}
/** Why a running app doesn't answer, as the check read it ("HTTP 502"): for the hover, never on the page. */
export const whyOf = (a: api.AppStatus) => (a.state === 'running' && a.notAnswering ? `Not answering: ${a.notAnswering}` : undefined);
/** What Fix repairs: a homelab app missing, an app unwell or not answering, or one whose settings changed (it's
 * recreated with them). The Fix button, the Apps card, each category's amber pill and the app's own row all count
 * this one way (the owner, Nov 29: "Fix 3 apps" over rows that were all green ticks). */
export const needsFix = (a: api.AppStatus) => a.state === 'missing' || a.health === 'unhealthy' || a.health === 'restarting' || !!a.notAnswering || !!a.settingsChanged;
/** What the yellow does for these apps, as its label (the owner, Dec 1: "the yellow should be interactable and then
 * serve as a call to action"): Apply new settings when that is all, Restart for apps unwell or not answering, Install
 * for one that has no container (its row and page say the same), else Fix. `more` is the part a narrow window leaves out. */
export function fixAction(apps: api.AppStatus[]): { verb: string; more: string } {
  const whys = new Set(apps.map(reason));
  if (whys.size === 1 && whys.has('settings')) return { verb: 'Apply', more: ' new settings' };
  if (whys.size === 1 && whys.has('missing')) return { verb: 'Install', more: '' };
  if ([...whys].every((w) => w !== 'missing' && w !== 'settings')) return { verb: 'Restart', more: '' };
  return { verb: 'Fix', more: '' };
}
/** What Home shows in amber: what Fix repairs, less the warnings closed with × (status/dismissed.ts). */
export const attention = (a: api.AppStatus) => needsFix(a) && !isDismissed(a);
export const troubled = (a: api.AppStatus, held: Record<string, stopped.Stop> = {}) => a.health === 'unhealthy' || a.health === 'restarting' || !!a.notAnswering || a.state === 'missing' || (a.state === 'stopped' && (!held[a.id] || keptRestarting(held[a.id])));

export interface LastNight { copied: number; of: number; skipped: string[]; notYet?: string[]; at: string }

export interface TilesProps {
  /** The apps' last reading; null while they can't be read (why, in failed). */
  status: api.Status | null;
  failed?: string;
  /** Each app's state in a few words, as its row says it (AppList's stateOf). */
  words?: (a: api.AppStatus) => string;
  /** Start an app that needs you; its name opens its page. */
  start?: (a: api.AppStatus) => void;
  open?: (a: api.AppStatus) => void;
  /** Opens Find an app (every app and the starter sets), from a homelab with no apps yet. */
  onChoose: () => void;
  /** Each card's own figures, read as that card draws: one that can't be read costs its card alone (CardGuard). */
  backups?: () => LastNight | null;
  openBackups?: () => void;
  /** Opens Settings › Storage, from the machine's card. */
  openStorage?: () => void;
  /** The last days as the watchdog saw them (ok, warn, bad), said on the Apps card's hover; null before they're read. */
  week?: () => { days: string[] } | null;
  /** Starts each stopped app; and shows them all in the list. */
  startAll?: (apps: api.AppStatus[]) => void;
  /** The yellow's action: restarts (or starts) the apps it names, which applies their new settings. */
  fix?: (apps: api.AppStatus[]) => void;
  seeAll?: () => void;
  /** Opens Your own apps, where a watched container that stopped is. */
  seeOthers?: () => void;
  /** The watchdog's words when the household's devices can't reach AdGuard Home's DNS (this Mac's address moved, say):
   * what changed, then how to fix it for good. Across the top, as the worst news on the page. */
  dns?: string;
  /** The DNS banner's buttons, on this computer: Answer the house (the relay, when the house can't reach AdGuard Home),
   * and AdGuard Home's page. None on a phone. */
  dnsActions?: { answer: () => void; open: () => void };
  /** This machine's facts as Setup read them (none on a phone): the This Mac card. */
  mac?: () => HealthProps | null;
  /** On a phone: the computer's free space and power as it sends them (the machine card), for This machine. */
  machine?: () => MachineFacts | null;
  /** The presses on what each card's mark lists: a new copy of everything, keep the machine awake, its nightly updates on
   * again, and where its memory goes. */
  does?: { backUp: () => void; keepAwake: () => unknown; resumeUpdates: () => unknown; memory: () => void };
  /** What the apps hold in memory now, in bytes (the usage reading's sum), on the machine card's hover; 0 before it's read. */
  appsMemory?: () => number;
}

export interface MachineFacts { free: number; total: number; low: boolean; power?: string; keptAwake: boolean; homelab?: Footprint; memory?: number; memoryUsed?: number; cpuUsed?: number; cores?: number; booted?: string }

/** Memory in GB as the machine's own spec says it (powers of 1024: 32 GB, not 34.4): whole from 10 up, else to a tenth. */
function gb(n: number): string {
  const g = n / 2 ** 30;
  return g >= 10 ? String(Math.round(g)) : g.toFixed(1).replace(/\.0$/, '');
}

/** A figure for a part that can do without it; its own card says when it can't be read. */
function tryRead<T>(read: () => T): T | null {
  try { return read(); } catch { return null; }
}

/** The fix in a phone's words: what helps from here, and where the rest is done, never a command to type. */
export function dnsAway(fix: string) {
  const said = fix.split(/(?<=\.) (?=[A-Z])/).filter((s) => s && !/homelab [a-z]/.test(s));
  return [...said, 'Fix it on the Mac, on AdGuard Home’s page.'].join(' ');
}

export function Tiles(props: TilesProps) {
  const { status: st, failed, onChoose, backups, openBackups, mac, machine, appsMemory, dns, dnsActions } = props;
  // No app yet: no 0-of-0 tiles, but what to do first (the empty list hides with it).
  if (st?.apps && !st.apps.length) {
    return (
      <Card kind="emptystate" id="statusEmpty">
        <h2>No apps yet</h2>
        <button class="btn primary" onClick={onChoose}>Find an app</button>
      </Card>
    );
  }
  // The homelab's own looking-after stopped: no backup, check or update runs. Said across the top, with its Start, not as
  // a line in This Mac's card (the owner, Nov 28: the worst news on the page was its smallest words).
  const here = mac ? tryRead(mac) : null;
  const agentDown = !!here && (here.h.agent === 'stopped' || here.h.agent === 'quit');
  // What changed, said first and strong; how to fix it for good, under it.
  const dnsCut = dns ? dns.indexOf('. ') : -1;
  const [dnsWhat, dnsFixed] = dns ? (dnsCut > 0 ? [dns.slice(0, dnsCut + 1), dns.slice(dnsCut + 2)] : [dns, '']) : ['', ''];
  // On a Mac the fix is a button on AdGuard Home's page, so this window doesn't spell out its command.
  const dnsFix = dnsActions ? dnsFixed.replace(/: homelab adguard names tailnet\.$/, '.') : dnsAway(dnsFixed);
  const machineWord = thisMachine.replace(/^This/, 'this');
  // The relay is the fix only where the watchdog offers it: never on a Mac (ISSUE-0029), whose words lead to Tailscale.
  const relayFixes = !!dns && /reaches it at/.test(dns) && /adguard relay on/.test(dns);
  return (
    <>
      {dns && (
        <Card kind="notice ovbanner" id="statusDNS">
          <span class="ovbannertext"><strong>{dnsWhat}</strong>
            {dnsFix && <span class="muted">{dnsFix}</span>}</span>
          {dnsActions && (
            <span class="ovbanneracts">
              {/* The house can't reach AdGuard Home at all: this computer can answer it itself (the relay). */}
              {relayFixes && <button class="primary small" onClick={dnsActions.answer}>Answer the house from {machineWord}</button>}
              <button class="small" onClick={dnsActions.open}>Open AdGuard Home</button>
            </span>
          )}
        </Card>
      )}
      {agentDown && (
        <Card kind="notice ovbanner" id="statusAgentDown">
          <span class="ovbannertext"><strong>Backups and checks are stopped</strong>
            <span class="muted">{here!.h.agent === 'quit' ? 'Quit stopped them. ' : ''}Nothing is backed up tonight, and no one watches the apps, until they run again.</span></span>
          <StartAgent id="startAgentMac" start={here!.startAgent} label="Start them" cls="primary small" />
        </Card>
      )}
      {st ? <CardGuard id="statusApps" name="Apps"><AppsCard {...props} status={st} /></CardGuard>
        : <Unread id="statusApps" name="Apps" why={failed || 'Not read yet'} />}
      <CardGuard id="statusBackups" name="Backups"><BackupsCard read={backups} open={openBackups} now={props.does?.backUp} stopped={agentDown} start={here?.startAgent} apps={st?.apps || []} startApp={props.start} /></CardGuard>
      <CardGuard id={mac ? 'statusMac' : 'statusMachine'} name={thisMachine}><MachineTile mac={mac} machine={machine} appsMemory={appsMemory} updates={st?.updates} failed={st ? '' : failed} open={props.openStorage} does={props.does} /></CardGuard>
    </>
  );
}

/** A card's name, which opens its page: the whole card answers the click (.ovtitle's ::after), its ›, as the rows below have
 * one, saying so. Without a page (a wall screen) it is the name alone. */
function CardTitle({ name, mark, open, children }: { name: string; mark: keyof typeof homeMarks; open?: () => void; children?: ComponentChildren }) {
  return <div class="anthead"><HomeMark of={mark} /><h2>{open ? <button type="button" class="linkbtn ovtitle" onClick={open}>{name}</button> : name}</h2>{children}{open && <Icon name="chevron" />}</div>;
}

/** What an app that needs you says for itself, in two or three words. */
const appWhy = (a: api.AppStatus) => (a.state === 'missing' ? 'Not installed' : a.state !== 'running' ? 'Stopped' : a.notAnswering ? 'Not answering' : a.health === 'restarting' ? 'Restarting' : a.health === 'unhealthy' ? 'Unwell' : 'New settings');

function AppsCard({ status: st, week: readWeek, words, start, open, startAll, seeAll, seeOthers, fix }: TilesProps) {
  const week = readWeek?.();
  // The other containers it watches count too, as their row does.
  const others = (st.others || []).filter((o) => o.watched), wrong = othersWrong(others);
  const running = st.apps.filter((a) => a.state === 'running').length + others.length - wrong.length;
  const counted = st.apps.filter((a) => !awaitingJobs(a)).length + others.length;
  const trouble = st.apps.filter((a) => troubled(a, st.stopped));
  const down = trouble.filter((a) => a.state === 'stopped');
  // Running, but Fix has something for them (new settings to apply): amber too, with × to close it (the owner, Dec 1).
  const fixing = st.apps.filter((a) => attention(a) && !trouble.includes(a));
  const outages = week ? week.days.filter((d) => d === 'warn' || d === 'bad').length : 0;
  const span = week && week.days.length > 7 ? 'in two weeks' : 'this week';
  // Its page has when it stopped and why, and its log; on hover here.
  const row = (a: api.AppStatus): Trouble => {
    const stopped = a.state !== 'running' && a.state !== 'missing', can = !stopped && !!fix && needsFix(a);
    return { key: a.id, app: a.id, name: a.name, why: appWhy(a), tip: whyOf(a) || (words ? words(a) : undefined), open: open && (() => open(a)),
      fix: stopped ? start && { label: 'Start', run: () => start(a) } : can ? { label: fixAction([a]).verb, run: () => fix!([a]) } : undefined,
      hide: fixing.includes(a) ? () => dismiss([a]) : undefined };
  };
  const mend = [...trouble.filter(needsFix), ...fixing];
  // More of the homelab's own are gone than its list has by name: still said, never a red mark over All good.
  const unnamed = (st.missing || 0) - trouble.filter((a) => a.state === 'missing').length;
  const rows: Trouble[] = [...(unnamed > 0 ? [{ key: 'missing', name: `${unnamed} of the homelab’s own apps`, why: 'Not running', tone: 'bad' as State }] : []), ...[...trouble, ...fixing].map(row), ...wrong.map((o) => ({ key: 'own:' + o.name, name: nameOf(o), why: otherWhy(o), tip: capital(o.wrong || ''), tone: 'warn' as State, open: seeOthers }))];
  return (
    <Card kind="tile ovcard" id="statusApps">
      <CardTitle mark="apps" name="Apps" open={seeAll} />
      <div class={'antfig' + (trouble.length + wrong.length ? ' warn' : '')}>{trouble.length + wrong.length > 0 && running < counted ? <>{running}<span class="muted"> of {counted} running</span></> : <>{running}<span class="muted"> running</span></>}</div>
      <StateButton of="Apps" state={st.missing ? 'bad' : rows.length ? 'warn' : 'ok'} rows={rows}
        good={week ? (outages ? `${outages} ${outages === 1 ? 'day' : 'days'} with an outage ${span}` : `No outage ${span}`) : undefined}
        all={down.length > 1 && down.length === trouble.length && startAll ? { label: 'Start all', run: () => startAll(down) }
          : mend.length > 1 && !down.length && fix ? { label: `${fixAction(mend).verb} all`, run: () => fix(mend) } : undefined}
        more={seeAll && { label: 'All apps', go: seeAll }} />
    </Card>
  );
}

function BackupsCard({ read, open: openBackups, now, stopped: agentDown, start, apps, startApp }: { read?: () => LastNight | null; open?: () => void; now?: () => void; stopped: boolean; start?: () => Promise<void>; apps: api.AppStatus[]; startApp?: (a: api.AppStatus) => void }) {
  const b = read?.();
  const skipped = b?.skipped || [], notYet = b?.notYet || [], short = b ? b.of - b.copied - skipped.length - notYet.length : 0;
  // An app that is stopped has nothing new to copy: starting it is the fix, not another backup.
  const missed = (n: string, why: string): Trouble => {
    const a = apps.find((x) => x.name === n), off = a?.state === 'stopped';
    return { key: 'copy:' + n, name: n, app: a?.id, tone: 'warn', why: off ? `${why}: it’s stopped` : why, fix: off && startApp ? { label: 'Start', run: () => startApp(a) } : undefined };
  };
  const rows: Trouble[] = [
    ...(agentDown ? [{ key: 'agent', name: 'Nightly backups', why: 'Stopped', tone: 'bad' as State, fix: start && { label: 'Start', run: start } }] : []),
    ...skipped.map((n) => missed(n, 'No new copy')), ...notYet.map((n) => missed(n, 'Not copied yet')),
    ...(short > 0 && !skipped.length && !notYet.length ? [{ key: 'short', name: `${short} ${short === 1 ? 'app' : 'apps'}`, why: 'Not copied', tone: 'warn' as State }] : []),
  ];
  return (
    <Card kind="tile ovcard" id="statusBackups">
      <CardTitle mark="backups" name="Backups" open={openBackups} />
      <div class={'antfig' + (rows.length ? ' warn' : '')}>{b ? <>{b.copied}<span class="muted"> of {b.of} copied</span></> : '—'}</div>
      {(agentDown || !!b?.of) && <StateButton of="Backups" state={agentDown ? 'bad' : rows.length ? 'warn' : 'ok'} rows={rows} good={b?.at}
        all={!agentDown && rows.some((r) => !r.fix) && now ? { label: 'Back up now', run: now } : undefined} more={openBackups && { label: 'Backups', go: openBackups }} />}
    </Card>
  );
}

/** This Mac as Setup read it, or the computer as a phone's page has it; the updates' word where neither is known. */
function MachineTile({ mac: readMac, machine: readMachine, appsMemory: readMemory, updates: u, failed, open, does }: Pick<TilesProps, 'mac' | 'machine' | 'appsMemory' | 'does'> & { updates?: api.Status['updates']; failed?: string; open?: () => void }) {
  const mac = readMac?.(), m = readMachine?.(), appsMemory = readMemory?.();
  if (mac) return <MacCard mac={mac} facts={m} appsMemory={appsMemory} updates={u} open={open} does={does} />;
  if (m?.total) return <MachineCard m={m} appsMemory={appsMemory} updates={u} open={open} does={does} />;
  if (!u && failed) return <Unread id="statusMachine" name={thisMachine} why={failed} />;
  return (
    <Card kind="tile ovcard" id="statusMachine">
      <div class="anthead"><h2>Updates</h2></div>
      <div class="antfig">{!u ? '—' : u.paused ? 'Paused' : 'On'}</div>
    </Card>
  );
}

type MachineProps = { appsMemory?: number; updates?: api.Status['updates']; open?: () => void; does?: TilesProps['does'] };

function MachineCard({ m, ...rest }: MachineProps & { m: MachineFacts }) {
  const rows: Trouble[] = m.power === 'battery' ? [onBattery] : m.power === 'plugged' && !m.keptAwake ? [maySleep(rest.does)] : [];
  // A mirror names the Mac as the Mac's own window does (This Mac); the phone's page, the computer.
  return <Machine id="statusMachine" name={mirrored() ? thisMachine : 'This machine'} free={m.free} total={m.total} disk={{ low: m.low }} rows={rows} m={m} {...rest} />;
}

const onBattery: Trouble = { key: 'power', name: 'On battery', why: 'Plug it in', tone: 'warn', tip: 'The apps sleep when it does' };
const maySleep = (does: TilesProps['does']): Trouble => ({ key: 'power', name: 'May sleep', why: 'The apps stop with it', tone: 'warn', fix: does && { label: 'Keep awake', run: does.keepAwake } });

function MacCard({ mac, facts: m, ...rest }: MachineProps & { mac: HealthProps; facts?: MachineFacts | null }) {
  const stopped = mac.h.agent === 'stopped' || mac.h.agent === 'quit';
  const wrong = facts(mac).filter((f) => f.tone !== 'ok' && f.key !== 'disk' && !(stopped && f.key === 'agent')); // a stopped agent is the banner's, and Backups'
  const [d, ...drives] = mac.i.disks || [];
  // Its own disk is the figure above; a drive is named.
  const rows = [...drives.filter((x) => diskTone(x)).map((x): Trouble => ({ key: 'disk:' + x.label, name: x.name || 'Drive', why: diskWord(x), tone: diskTone(x) as State, tip: grew(x), open: rest.open })),
    ...wrong.map((f): Trouble => f.key !== 'power' ? { key: f.key, name: f.label, why: f.value, tone: f.tone as State, tip: f.sub } : mac.h.power === 'battery' ? onBattery : maySleep(rest.does))];
  return <Machine id="statusMac" name={mac.machine.charAt(0).toUpperCase() + mac.machine.slice(1)} free={d?.free || 0} total={d?.total || 0} purgeable={d?.purgeable} disk={d} tip={d && grew(d)} rows={rows} m={m} {...rest} />;
}
const grew = (x: app.Disk) => [x.space, x.grew && `Grew this week: ${x.grew}`].filter(Boolean).join('. ');

function Machine({ id, name, free, total, purgeable, disk, tip, rows: more, m, appsMemory, updates: u, open, does }: MachineProps & { id: string; name: string; free: number; total: number; purgeable?: number; disk?: { low?: boolean; filling?: boolean }; tip?: string; rows: Trouble[]; m?: MachineFacts | null }) {
  // The machine's memory in use, as its own monitor says (the apps' alone read 1.7 of 16 GB on a Mac using 12.5, the
  // owner, Dec 19); the apps' sum where the machine's can't be told, and the apps' part beside it.
  const { memory, memoryUsed } = m || {};
  const inUse = memoryUsed && memoryUsed >= (appsMemory || 0) ? memoryUsed : appsMemory;
  const memWords = memory ? `${inUse ? `${gb(inUse)} of ${gb(memory)} GB` : `${gb(memory)} GB`} memory` : '';
  const memTip = appsMemory && inUse !== appsMemory ? `Apps: ${gb(appsMemory)} GB` : undefined;
  const tone = diskTone(disk);
  const rows: Trouble[] = [
    ...(tone ? [{ key: 'disk', name: 'Storage', why: diskWord(disk), tone: tone as State, tip, open }] : []),
    ...more,
    ...(memory && inUse && inUse / memory > 0.85 ? [{ key: 'memory', name: 'Memory', why: `${gb(inUse)} of ${gb(memory)} GB`, tone: 'warn' as State, tip: memTip, open: does?.memory }] : []),
    ...(u?.paused ? [{ key: 'updates', name: 'Updates', why: 'Paused', tone: 'warn' as State, fix: does && { label: 'Resume', run: does.resumeUpdates } }] : []),
  ];
  return (
    <Card kind="tile ovcard" id={id}>
      <CardTitle mark="machine" name={name} open={open} />
      <div class={'antfig' + (tone ? ' ' + tone : '')} title={purgeableWords(purgeable) || undefined}>{total ? <>{diskBytes(free).replace(/ \S+$/, '')}<span class="muted"> {diskBytes(free).replace(/^\S+ /, '')} free</span></> : '—'}</div>
      {total || memory ? <StateButton of={name} state={rows.some((r) => r.tone === 'bad') ? 'bad' : rows.length ? 'warn' : 'ok'} rows={rows}
        good={<>{total ? <span class="antused">{diskBytes(total - free)} of {diskBytes(total)} used</span> : null}{memWords && <span title={memTip}>{memWords}</span>}</>}
        more={open && { label: 'Storage', go: open }} /> : null}
    </Card>
  );
}

/** Draws the tiles into el, updating what changed since the last time: each card reads its own figures as it draws, so
 * one that can't be read says so in its place and the others stay. */
export function mountTiles(el: Element, props: TilesProps) {
  render(<Tiles {...props} />, el);
}
