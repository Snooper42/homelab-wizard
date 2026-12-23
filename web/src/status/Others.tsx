// The containers that aren't the homelab's, on Your own apps (the owner, Dec 23: "bring them in and monitor them"): what
// each is doing, and Watch, which has the watchdog check it and alert when it stops. The homelab only looks: there is no
// Start, Stop or Update here.
import { useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { showError } from '../core';
import { upFor } from './upFor';

/** Its first letter as a mark's: a container's name is all small letters. */
export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
/** Its state in a word or two; why, in full, is on hover. */
const words: Record<string, string> = { stopped: 'stopped', restarting: 'keeps restarting', unhealthy: 'unwell', gone: 'gone' };

/** Those with something wrong, of the ones watched: "bot stopped · 2 more". One nobody watches is nobody's worry. */
export const othersWrong = (others: outside.Other[] = []) => others.filter((o) => o.watched && o.wrong);
export function othersLine(wrong: outside.Other[]): string {
  if (!wrong.length) return '';
  return `${wrong[0].name} ${words[wrong[0].state] || 'stopped'}${wrong.length > 1 ? ` +${wrong.length - 1}` : ''}`;
}

/** The app an image is of, for its logo: "ghcr.io/me/uptime-kuma:1" is uptime-kuma. */
export const imageApp = (image = '') => image.replace(/@.*$/, '').replace(/:[^/:]*$/, '').split('/').pop()!.toLowerCase();

function Tile({ o, change, watch }: { o: outside.Other; change: boolean; watch: (name: string, on: boolean) => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  const line = o.wrong ? capital(words[o.state] || 'stopped') : o.since ? upFor(o.since) : 'Running';
  const press = async () => {
    setBusy(true);
    try { await watch(o.name, !o.watched); } catch (e) { showError(e); }
    setBusy(false);
  };
  return (
    <li class="cattile other" data-container={o.name}>
      <span class={'dot ' + (o.wrong ? 'bad' : 'ok')} role="img" aria-label={line} />
      <AppMark id={imageApp(o.image)} name={capital(o.name)} icon="" />
      <strong class="catname" title={o.image || o.name}>{o.name}</strong>
      <span class={'catline' + (o.wrong ? ' bad' : '')} title={o.wrong ? capital(o.wrong) : o.image}>{line}</span>
      {/* One whose stack data/outside.json lists is ended there. */}
      {o.listed ? <span class="catbtn"><span class="pill ok">Watched</span></span>
        : change && <span class="catbtn"><button type="button" class="small" disabled={busy} title={o.watched ? undefined : 'Alerts you when it stops'} aria-label={`${o.watched ? 'Stop watching' : 'Watch'} ${o.name}`} onClick={press}>{o.watched ? 'Stop watching' : 'Watch'}</button></span>}
    </li>
  );
}

export function Others({ others, change, watch }: { others: outside.Other[]; change: boolean; watch: (name: string, on: boolean) => Promise<void> }) {
  if (!others.length) return null;
  return <>
    <h2 class="cathead" id="otherContainers">Other containers <span class="n">{others.length}</span></h2>
    <ul class="cattiles">{others.map((o) => <Tile key={o.name} o={o} change={change} watch={watch} />)}</ul>
  </>;
}
