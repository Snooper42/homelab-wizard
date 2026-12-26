import { render } from '../parts/guard';
import { diskTone, diskWord } from '../parts/diskState';
import { useState } from 'preact/hooks';
import { ago, clockText, never } from '../format';
import { Tile } from '../status/Tiles';

export interface HealthProps {
  h: app.HealthInfo;
  i: app.HostInfo;
  /** "this Mac", "this PC", "this machine". */
  machine: string;
  /** Starts the agent again (homelab resume); rejects with why it could not. */
  startAgent: () => Promise<void>;
  /** Opens Setup, where the tiles say more. */
  openSetup?: () => void;
}

type Tone = 'ok' | 'warn' | 'bad' | '';
interface Fact { key: string; label: string; value: string; tone: Tone; sub: string; short: string; used?: number; title?: string }

/** The four facts, each with its tone, its words, and its words for one line. */
export function facts({ h, i, machine }: Pick<HealthProps, 'h' | 'i' | 'machine'>): Fact[] {
  // A status in a few words, what it does on hover, its time as the rest of the app writes one (the Settings handoff, PR 3).
  const checked = never(h.lastCheck) ? 'No check yet' : `Checked ${ago(h.lastCheck)}`;
  const nightly = clockText(new Date(2000, 0, 1, 3, 30));
  const agent: Fact = h.agent === 'running'
    ? { key: 'agent', label: 'Looks after the homelab', value: 'Running', tone: 'ok', sub: checked, title: `Backs up every night at ${nightly} and checks every app every 15 minutes`, short: 'Backups and checks on' }
    : h.agent === 'quit'
      ? { key: 'agent', label: 'Looks after the homelab', value: 'Stopped by Quit', tone: 'warn', sub: 'No backup or check runs until it starts again', short: 'Backups and checks stopped by Quit' }
      : h.agent === 'stopped'
        ? { key: 'agent', label: 'Looks after the homelab', value: 'Stopped', tone: 'bad', sub: 'No nightly backup, check, or update runs until it starts again', short: 'Backups and checks stopped' }
        : { key: 'agent', label: 'Looks after the homelab', value: 'Not set up', tone: 'warn', sub: 'Finish setting up adds it (Scheduled jobs)', short: 'Backups and checks not set up' };
  const name = (i.runtimeFound || i.runtime || 'The runtime').split(',')[0];
  const runtime: Fact = i.runtimeOK
    ? { key: 'runtime', label: 'Runs the apps', value: name, tone: 'ok', sub: (i.runtimeFound || '').split(',').slice(1).join(',').trim() || 'Running', short: name }
    : { key: 'runtime', label: 'Runs the apps', value: `${i.runtime} is not running`, tone: 'bad', sub: i.runtimeHint || '', short: `${i.runtime} is not running` };
  const power: Fact = h.power === 'battery'
    ? { key: 'power', label: 'Power', value: 'On battery', tone: 'warn', sub: `The apps sleep when ${machine} does: plug it in`, short: 'On battery' }
    : h.power === 'plugged'
      ? h.keptAwake
        ? { key: 'power', label: 'Power', value: 'Plugged in', tone: 'ok', sub: 'Kept awake', title: 'Kept awake while plugged in; the screen still sleeps', short: 'Plugged in' }
        : { key: 'power', label: 'Power', value: 'Plugged in', tone: 'warn', sub: `${cap(machine)} may sleep: keeping it awake is off in Settings`, short: 'May sleep' }
      : h.keptAwake
        ? { key: 'power', label: 'Sleep', value: 'Kept awake', tone: 'ok', sub: '', title: 'The screen still sleeps', short: 'Kept awake' }
        : { key: 'power', label: 'Sleep', value: 'May sleep', tone: 'warn', sub: 'Keeping it awake is off in Settings; the apps go away while it sleeps', short: 'May sleep' };
  const d = (i.disks || [])[0];
  const free = d ? d.space.replace(/\s*\(\d+%\)$/, '') : '';
  const [freeWords, ofWords] = free.includes(' free of ') ? free.split(' free of ') : [free, ''];
  const disk: Fact | null = d
    ? { key: 'disk', label: `Room on ${machine}`, value: `${freeWords} free`, tone: diskTone(d) || 'ok', sub: diskWord(d) || (ofWords ? `of ${ofWords}` : ''), short: `${freeWords} free`, title: d.low ? d.hint : undefined,
      used: d.total ? Math.min(100, Math.max(1, Math.round(100 * (1 - d.free / d.total)))) : undefined }
    : null;
  return [agent, runtime, power, ...(disk ? [disk] : [])];
}
const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export function machineLine(p: Pick<HealthProps, 'h' | 'i' | 'machine'>): { words: string; tone: 'ok' | 'warn' | 'bad' } {
  const all = facts(p);
  const tone = all.some((f) => f.tone === 'bad') ? 'bad' : all.some((f) => f.tone === 'warn') ? 'warn' : 'ok';
  const bad = all.find((f) => f.tone === 'bad');
  if (bad) return { words: bad.short, tone };
  const of = (k: string) => all.find((f) => f.key === k)?.short;
  // How it gets its power is said only when something is off: on battery, or free to sleep.
  const disk = of('disk'), power = all.find((f) => f.key === 'power' && (f.tone !== 'ok' || !of('disk')))?.short;
  const words = disk ? [disk, power && power.charAt(0).toLowerCase() + power.slice(1)].filter(Boolean).join(' · ') : power || '';
  return { words, tone };
}

/** The agent's Start it: says why when it could not. */
export function StartAgent({ id, start, label = 'Start it', cls = 'small' }: { id: string; start: () => Promise<void>; label?: string; cls?: string }) {
  const [busy, setBusy] = useState(false);
  const go = async () => { setBusy(true); try { await start(); } finally { setBusy(false); } };
  return <button id={id} class={cls} disabled={busy} onClick={go}>{busy ? 'Starting…' : label}</button>;
}

/** Setup's four tiles. */
export function HealthTiles(p: HealthProps) {
  return (
    <>
      {facts(p).map((f) => (
        <Tile key={f.key} id={'health-' + f.key} label={f.label} tone={f.tone === 'ok' ? '' : f.tone} title={f.title}
          value={<><span class={'dot ' + f.tone} />{f.value}</>}
          sub={<>
            {f.used !== undefined && <span class="storagebar" role="meter" aria-valuenow={f.used} aria-valuemin={0} aria-valuemax={100} aria-label={`${f.used}% used`}><span style={`width:${f.used}%`} /></span>}
            <span>{f.sub}</span>
            {f.key === 'agent' && (p.h.agent === 'stopped' || p.h.agent === 'quit') && <StartAgent id="startAgent" start={p.startAgent} />}
          </>} />
      ))}
    </>
  );
}

export const mountHealthTiles = (el: Element, props: HealthProps | null) => render(props && <HealthTiles {...props} />, el);
