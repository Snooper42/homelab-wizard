// The containers that aren't the homelab's, on Your own apps (the owner, Dec 23: "bring them in and monitor them"): what
// each is doing, and Watch, which has the watchdog check it and alert when it stops. The homelab only looks: there is no
// Start, Stop or Update here.
import { useState } from 'preact/hooks';
import { AppMark, shippedLogo } from '../parts/AppMark';
import { Box, BoxRow } from '../settings/Box';
import { showError } from '../core';
import { upFor } from './upFor';

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
/** Its name as an app's reads: link-keeper is "Link keeper". */
export const nameOf = (o: outside.Other) => capital(o.name.replace(/[-_.]+/g, ' ').trim() || o.name);
/** Its state in a word or two; why, in full, is on hover. */
const words: Record<string, string> = { stopped: 'stopped', restarting: 'keeps restarting', unhealthy: 'unwell', gone: 'gone' };
/** The same with a capital, alone on a line: Stopped. */
export const otherWhy = (o: outside.Other) => capital(words[o.state] || 'stopped');

/** Those with something wrong, of the ones watched: "bot stopped · 2 more". One nobody watches is nobody's worry. */
export const othersWrong = (others: outside.Other[] = []) => others.filter((o) => o.watched && o.wrong);
export function othersLine(wrong: outside.Other[]): string {
  if (!wrong.length) return '';
  return `${nameOf(wrong[0])} ${words[wrong[0].state] || 'stopped'}${wrong.length > 1 ? ` +${wrong.length - 1}` : ''}`;
}

/** The app an image is of, for its logo: "ghcr.io/me/uptime-kuma:1" is uptime-kuma. */
export const imageApp = (image = '') => image.replace(/@.*$/, '').replace(/:[^/:]*$/, '').split('/').pop()!.toLowerCase();

/** Feather's box (feathericons.com, MIT), as Your own apps has in the menu. */
const boxPath = 'M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16zM3.27 6.96 12 12.01l8.73-5.05M12 22.08V12';
const plainMark = (d: string) => <span class="appmark mini othermark" aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={d} /></svg></span>;

/** Its logo where one ships for its image; else a plain box, never a letter as an app's. */
export const OtherMark = ({ o }: { o: outside.Other }) => (shippedLogo(imageApp(o.image)) ? <AppMark id={imageApp(o.image)} name={nameOf(o)} icon="" small />
  : plainMark(boxPath));

function OtherRow({ o, change, watch }: { o: outside.Other; change: boolean; watch: (name: string, on: boolean) => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  const line = o.wrong ? otherWhy(o) : o.since ? upFor(o.since) : 'Running';
  const press = async (e: Event) => {
    const box = e.currentTarget as HTMLInputElement;
    setBusy(true);
    try { await watch(o.name, !o.watched); } catch (err) { box.checked = !!o.watched; showError(err); }
    setBusy(false);
  };
  const name = nameOf(o);
  return (
    <BoxRow id={o.name} name={<span title={o.image || o.name}>{name}</span>} lead={<OtherMark o={o} />}
      sub={<span class={o.wrong ? 'bad' : ''} title={o.wrong ? capital(o.wrong) : undefined}>{line}</span>}
      // The switch is for alerts, and says so: nothing here stops the container. One whose stack data/outside.json lists is ended there.
      end={o.listed ? 'Alerts on' : change ? <label class="otheralerts">Alerts<input type="checkbox" class="switch" role="switch" aria-label={`Alert me when ${name} stops`} checked={!!o.watched} disabled={busy} onChange={press} /></label>
        : o.watched ? 'Alerts on' : undefined} />
  );
}

export function Others({ others, change, watch }: { others: outside.Other[]; change: boolean; watch: (name: string, on: boolean) => Promise<void> }) {
  if (!others.length) return null;
  return <div class="boxes" id="otherContainers"><Box head="Other containers">{others.map((o) => <OtherRow key={o.name} o={o} change={change} watch={watch} />)}</Box></div>;
}

/** Add your own app, a row under them. */
export const AddOwnRow = ({ add }: { add: () => void }) => (
  <div class="boxes"><Box><BoxRow id="addown" name="Add your own app" lead={plainMark('M12 5v14M5 12h14')} onOpen={add} /></Box></div>
);
