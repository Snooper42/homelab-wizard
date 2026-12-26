import { Fragment, type ComponentChildren } from 'preact';
import type { Footprint } from './memory';
import { diskTone, diskWord } from '../parts/diskState';
import { render } from '../parts/guard';
import { thisMachine } from '../core';
import { mirrored } from '../mirror';
import { diskBytes, purgeableWords } from '../format';
import { Card } from '../parts/Card';
import { keptRestarting } from './stopFor';
import { dismiss, isDismissed, reason } from './dismissed';
import { AppMark } from '../parts/AppMark';
import { othersLine, othersWrong } from './Others';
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
/** The apps Fix has something for, and what, in a few words that fit the card: "AdGuard Home · settings changed",
 * or "3 apps · settings changed" (names on hover: a list of three was cut before the words that say what's wrong). */
export function fixLine(apps: api.AppStatus[]): string {
  const said: Record<string, string> = { missing: 'not installed', unhealthy: 'unwell', restarting: 'restarting', 'not-answering': 'not answering', settings: 'settings changed' };
  const whys = new Set(apps.map(reason));
  const who = apps.length === 1 ? apps[0].name : `${apps.length} apps`;
  return `${who} · ${whys.size === 1 ? said[[...whys][0]] || 'need a look' : 'need a look'}`;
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
  // One main button in view: a warning across the top with its own (Answer the house, Start them) has it, and the
  // Apps card's Start is a plain one under it.
  const topMain = (!!dns && !!dnsActions && relayFixes) || agentDown;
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
      {st ? <CardGuard id="statusApps" name="Apps"><AppsCard {...props} status={st} plainMain={topMain} /></CardGuard>
        : <Unread id="statusApps" name="Apps" why={failed || 'Not read yet'} />}
      <CardGuard id="statusBackups" name="Backups"><BackupsCard read={backups} open={openBackups} stopped={agentDown} /></CardGuard>
      <CardGuard id={mac ? 'statusMac' : 'statusMachine'} name={thisMachine}><MachineTile mac={mac} machine={machine} appsMemory={appsMemory} updates={st?.updates} failed={st ? '' : failed} open={props.openStorage} /></CardGuard>
    </>
  );
}

/** A card's name, which opens its page: the whole card answers the click (.ovtitle's ::after), its ›, as the rows below have
 * one, saying so. Without a page (a wall screen) it is the name alone. */
function CardTitle({ name, mark, open, children }: { name: string; mark: keyof typeof homeMarks; open?: () => void; children?: ComponentChildren }) {
  return <div class="anthead"><HomeMark of={mark} /><h2>{open ? <button type="button" class="linkbtn ovtitle" onClick={open}>{name}</button> : name}</h2>{children}{open && <Icon name="chevron" />}</div>;
}

function AppsCard({ status: st, week: readWeek, words, start, open, startAll, seeAll, seeOthers, fix, plainMain }: TilesProps & { plainMain: boolean }) {
  const week = readWeek?.();
  // The other containers it watches count too, as their row does.
  const others = (st.others || []).filter((o) => o.watched), wrong = othersWrong(others);
  const running = st.apps.filter((a) => a.state === 'running').length + others.length - wrong.length;
  const counted = st.apps.filter((a) => !awaitingJobs(a)).length + others.length;
  const trouble = st.apps.filter((a) => troubled(a, st.stopped));
  const fixing = st.apps.filter(attention);
  const one = trouble.length === 1 ? trouble[0] : null;
  const outages = week ? week.days.filter((d) => d === 'warn' || d === 'bad').length : 0;
  const span = week && week.days.length > 7 ? 'in two weeks' : 'this week';
  const main = plainMain ? 'btn small' : 'primary small';
  return (
    <Card kind="tile ovcard" id="statusApps">
      <CardTitle mark="apps" name="Apps" open={seeAll} />
      <div class={'antfig' + (trouble.length + wrong.length ? ' warn' : '')}>{trouble.length + wrong.length > 0 && running < counted ? <>{running}<span class="muted"> of {counted} running</span></> : <>{running}<span class="muted"> running</span></>}</div>
      <div class="antline muted">
        {st.missing && !(fixing.length && fix) ? <span class="bad">{st.missing === 1 ? "1 of the homelab's own apps is down" : `${st.missing} of the homelab's own apps are down`}</span>
          // One line whatever stopped (the owner, Dec 21): its name, which opens its page, and Start beside it. When it
          // stopped and why are on hover and on its page, where its log is.
          : one && one.state !== 'missing' ? <span class="antwho"><AppMark id={one.id} name={one.name} icon="" small />
            {open ? <button type="button" class="linkbtn antname" title={whyOf(one) || (words ? words(one) : undefined)} onClick={() => open(one)}>{troubleLine([one])}</button>
              : <span class="antname" title={whyOf(one)}>{troubleLine([one])}</span>}
            {start && one.state !== 'running' && <button type="button" class={main + ' antgo'} onClick={() => start(one)}>Start</button>}</span>
          : trouble.length && !trouble.every((a) => a.state === 'missing') ? <span class="antwho">
            {seeAll ? <button type="button" class="linkbtn antname" title={troubleLine(trouble)} onClick={seeAll}>{trouble.length} need a look</button>
              : <span class="antname" title={troubleLine(trouble)}>{troubleLine(trouble)}</span>}
            {startAll && trouble.some((a) => a.state === 'stopped') && <button type="button" class={main + ' antgo'} onClick={() => startAll(trouble)}>Start all</button>}</span>
          // Running, but Fix has something for them: named in amber, with × to close it (the owner, Dec 1).
          : fixing.length ? <span class="antwho antfix">{fix
            ? <button type="button" class="pillgo warn" title={fixing.map((a) => a.name).join(', ')} onClick={() => fix(fixing)}>{(({ verb, more }) => `${verb}${more}`)(fixAction(fixing))} · {fixing.length === 1 ? fixing[0].name : `${fixing.length} apps`}</button>
            : <span class="antname warn" title={fixing.map((a) => a.name).join(', ')}>{fixLine(fixing)}</span>}
            <button type="button" class="pillx warn" aria-label="Hide this warning" title="Hide this warning until something new goes wrong" onClick={() => dismiss(fixing)}><Icon name="x" /></button></span>
          : wrong.length ? <span class="antwho" id="othersWrong" title={wrong.map((o) => `${o.name}: ${o.wrong}`).join('\n')}>{seeOthers
            ? <button type="button" class="linkbtn antname warn" onClick={seeOthers}>{othersLine(wrong)}</button> : <span class="antname warn">{othersLine(wrong)}</span>}</span>
          // All well: two words, the last days' outages on hover (the owner, Dec 21: the cards were busy; one line each).
          : <span class="antok" title={week ? (outages ? `${outages} ${outages === 1 ? 'day' : 'days'} with an outage ${span}` : `No outage ${span}`) : undefined}><Icon name="check" />All good</span>}
      </div>
    </Card>
  );
}

function BackupsCard({ read, open: openBackups, stopped: agentDown }: { read?: () => LastNight | null; open?: () => void; stopped: boolean }) {
  const backups = read?.();
  return (
    <Card kind="tile ovcard" id="statusBackups">
      <CardTitle mark="backups" name="Backups" open={openBackups} />
      <div class={'antfig' + (backups?.skipped.length || backups?.notYet?.length || agentDown ? ' warn' : '')}>{backups ? <>{backups.copied}<span class="muted"> of {backups.of} copied</span></> : '—'}</div>
      <div class="antline muted">{agentDown ? <span class="bad">None tonight: backups are stopped</span> : backups?.skipped.length || backups?.notYet?.length
        // A count in a word or two, the names on hover (the owner, Dec 21: four names ran over three lines).
        ? <span class="antwhat">{[backups.skipped.length ? <span key="s" class="warn" id="backupsSkipped" title={backups.skipped.join(', ')}>{backups.skipped.length} skipped</span> : null,
            backups.notYet?.length ? <span key="n" class="warn" id="backupsNotYet" title={backups.notYet.join(', ')}>{backups.notYet.length} not copied yet</span> : null]
            .filter(Boolean).map((el, i) => <Fragment key={i}>{i ? ' · ' : ''}{el}</Fragment>)}</span> : null}</div>
    </Card>
  );
}

/** This Mac as Setup read it, or the computer as a phone's page has it; the updates' word where neither is known. */
function MachineTile({ mac: readMac, machine: readMachine, appsMemory: readMemory, updates: u, failed, open }: Pick<TilesProps, 'mac' | 'machine' | 'appsMemory'> & { updates?: api.Status['updates']; failed?: string; open?: () => void }) {
  const mac = readMac?.(), m = readMachine?.(), appsMemory = readMemory?.();
  if (mac) return <MacCard mac={mac} facts={m} appsMemory={appsMemory} updates={u} open={open} />;
  if (m?.total) return <MachineCard m={m} appsMemory={appsMemory} updates={u} open={open} />;
  if (!u && failed) return <Unread id="statusMachine" name={thisMachine} why={failed} />;
  return (
    <Card kind="tile ovcard" id="statusMachine">
      <div class="anthead"><h2>Updates</h2></div>
      <div class="antfig">{!u ? '—' : u.paused ? 'Paused' : 'On'}</div>
    </Card>
  );
}

function MachineCard({ m, appsMemory, updates: u, open }: { m: MachineFacts; appsMemory?: number; updates?: api.Status['updates']; open?: () => void }) {
  const power = m.power === 'battery' ? { words: 'On battery', tone: 'warn' } : m.power === 'plugged' && !m.keptAwake ? { words: 'May sleep', tone: 'warn' } : null;
  // A mirror names the Mac as the Mac's own window does (This Mac); the phone's page, the computer.
  return <Machine id="statusMachine" name={mirrored() ? thisMachine : 'This machine'} free={m.free} total={m.total} low={m.low} line={power ? <span class={power.tone}>{power.words}</span> : null} u={u} memory={m.memory} memoryUsed={m.memoryUsed} appsMemory={appsMemory} open={open} />;
}

function MacCard({ mac, facts: m, appsMemory, updates: u, open }: { mac: HealthProps; facts?: MachineFacts | null; appsMemory?: number; updates?: api.Status['updates']; open?: () => void }) {
  const all = facts(mac);
  const stopped = mac.h.agent === 'stopped' || mac.h.agent === 'quit';
  const wrong = all.filter((f) => f.tone !== 'ok' && f.key !== 'disk' && !(stopped && f.key === 'agent')); // a stopped agent is the banner's
  const d = (mac.i.disks || [])[0];
  const name = mac.machine.charAt(0).toUpperCase() + mac.machine.slice(1);
  // A disk down to DISK_WARN_PERCENT free: a few words in yellow, the details on hover (the owner, Dec 2: say little,
  // as System Settings does). Its own disk is the yellow figure above; a drive is named.
  const filling = (mac.i.disks || []).filter((x) => diskTone(x));
  const hover = (x: app.Disk) => [x.space, x.grew && `Grew this week: ${x.grew}`].filter(Boolean).join('. ');
  return (
    <Machine id="statusMac" name={name} free={d?.free || 0} total={d?.total || 0} purgeable={d?.purgeable} low={!!d?.low} filling={!!d?.filling} u={u}
      line={!filling.length && !wrong.length ? null : <>{[...filling.map((x) => <span key={x.label} class={diskTone(x) + ' diskfull'} title={hover(x)}>{x === d ? diskWord(x) : d && filling.includes(d) && diskWord(x) === diskWord(d) ? `${x.name || 'Drive'} too` : `${x.name || 'Drive'} ${diskWord(x).toLowerCase()}`}</span>),
        ...wrong.map((f) => <span key={f.key} class={f.tone}>{f.short}</span>)].map((el, i) => <Fragment key={i}>{i ? ' · ' : ''}{el}</Fragment>)}</>}
      memory={m?.memory} memoryUsed={m?.memoryUsed} appsMemory={appsMemory} open={open} />
  );
}

function Machine({ id, name, free, total, purgeable, low, filling, line, u, extra, memory, memoryUsed, appsMemory, open }: { open?: () => void; id: string; name: string; free: number; total: number; purgeable?: number; low: boolean; filling?: boolean; line: ComponentChildren; u?: api.Status['updates']; extra?: ComponentChildren; memory?: number; memoryUsed?: number; appsMemory?: number }) {
  // The machine's memory in use, as its own monitor says (the apps' alone read 1.7 of 16 GB on a Mac using 12.5, the
  // owner, Dec 19); the apps' sum where the machine's can't be told, and the apps' part beside it.
  const inUse = memoryUsed && memoryUsed >= (appsMemory || 0) ? memoryUsed : appsMemory;
  const share = memory && inUse ? Math.min(1, inUse / memory) : 0;
  // One line under the free space: what's wrong, else what's used. No bars: the storage and memory bars were two
  // lengths of track side by side (the owner, Dec 21: busy, and uneven). Memory and the parts are on hover and in
  // Settings › Storage.
  const memWords = memory ? `Memory: ${inUse ? `${gb(inUse)} of ${gb(memory)} GB` : `${gb(memory)} GB`}${appsMemory && inUse !== appsMemory ? ` · Apps: ${gb(appsMemory)} GB` : ''}` : '';
  const tight = share > 0.85;
  const tone = diskTone({ low, filling });
  return (
    <Card kind="tile ovcard" id={id}>
      <CardTitle mark="machine" name={name} open={open}>{u?.paused ? <span class="warn">Updates paused</span> : null}</CardTitle>
      <div class={'antfig' + (tone ? ' ' + tone : '')} title={purgeableWords(purgeable) || undefined}>{total ? <>{diskBytes(free).replace(/ \S+$/, '')}<span class="muted"> {diskBytes(free).replace(/^\S+ /, '')} free</span></> : '—'}</div>
      <div class="antline muted" id={id + 'Line'} title={memWords || undefined}><span class="antsay">{line}{extra}
        {tight ? <>{line ? ' · ' : ''}<span class="warn" id="memoryTight">Memory nearly full</span></> : null}
        {!line && !tight && total ? <span class="antused">{diskBytes(total - free)} of {diskBytes(total)} used</span> : null}
        {!line && !tight && !total && memory ? <span class="antused">{memWords.replace(/^Memory: /, '')} memory</span> : null}</span></div>
    </Card>
  );
}

/** Draws the tiles into el, updating what changed since the last time: each card reads its own figures as it draws, so
 * one that can't be read says so in its place and the others stay. */
export function mountTiles(el: Element, props: TilesProps) {
  render(<Tiles {...props} />, el);
}
