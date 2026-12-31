// The containers that aren't the homelab's, on Your own apps (the owner, Dec 23: "bring them in and monitor them"): what
// each is doing, and Watch, which has the watchdog check it and alert when it stops. The homelab only looks: there is no
// Start, Stop or Update here.
import { useEffect, useState } from 'preact/hooks';
import { AppMark, shippedLogo } from '../parts/AppMark';
import { Box, BoxRow } from '../settings/Box';
import { go, showError } from '../core';
import { upFor } from './upFor';

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
/** Its name as an app's reads: link-keeper is "Link keeper". */
export const nameOf = (o: outside.Other) => (o.address ? o.name : '') || capital(o.name.replace(/[-_.]+/g, ' ').trim() || o.name);
/** Its state in a word or two; why, in full, is on hover. */
const words: Record<string, string> = { stopped: 'stopped', restarting: 'keeps restarting', unhealthy: 'unwell', gone: 'gone', silent: 'doesn’t answer' };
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
/** Feather's globe, for an address you watch. */
const globePath = 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zM2 12h20M12 2a15.300 15.300 0 0 1 4 10 15.300 15.300 0 0 1-4 10 15.300 15.300 0 0 1-4-10 15.300 15.300 0 0 1 4-10z';
export const OtherMark = ({ o }: { o: outside.Other }) => (o.address ? plainMark(globePath) : shippedLogo(imageApp(o.image)) ? <AppMark id={imageApp(o.image)} name={nameOf(o)} icon="" small />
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

export function Others({ others: all, change, watch }: { others: outside.Other[]; change: boolean; watch: (name: string, on: boolean) => Promise<void> }) {
  const others = all.filter((o) => !o.address);
  if (!others.length) return null;
  return <div class="boxes" id="otherContainers"><Box head="Other containers">{others.map((o) => <OtherRow key={o.name} o={o} change={change} watch={watch} />)}</Box></div>;
}

/** An address as its row says it: https://example.com is example.com. */
const short = (address = '') => address.replace(/^https?:\/\//, '').replace(/\/$/, '');

/** A site opens in the browser; a port or a device doesn't. */
export const isSite = (address = '') => /^https?:\/\//.test(address);
export const openSite = (address: string) => { Promise.resolve(go().Open(address)).catch(showError); };

function AddressRow({ o, change, set, save }: { o: outside.Other; change: boolean; set: SetAddress; save: SaveAddresses }) {
  const [busy, setBusy] = useState(false), [open, setOpen] = useState(false);
  const run = async (what: () => Promise<void>) => { setBusy(true); try { await what(); } catch (err) { showError(err); } setBusy(false); };
  const drop = () => run(() => set(o.name, ''));
  const flip = (to: Partial<outside.Address>) => run(() => save([{ name: o.name, address: o.address!, quiet: !o.watched, everyone: !!o.everyone, ...to }]));
  const long = o.since ? upFor(o.since).replace(/^Up /, '') : '', site = isSite(o.address), more = `address-${o.name}`;
  const remove = <button type="button" class="small" disabled={busy} aria-label={`Remove ${o.name}`} onClick={drop}>Remove</button>;
  return (<>
    <BoxRow id={o.name} lead={<OtherMark o={o} />}
      name={site ? <button type="button" class="linkbtn sitename" title={o.address} onClick={() => openSite(o.address!)}>{o.name}</button> : o.name}
      sub={o.wrong ? <span class="bad">{capital(o.wrong)}{long && ` · ${long}`}</span>
        : <span title={long && `Answering for ${long}`}>{short(o.address)}{!o.watched ? '' : o.checked ? ` · ${o.ms || 1} ms` : ' · not checked yet'}</span>}
      end={change && (site ? <button type="button" class="small" aria-expanded={open} aria-controls={open ? more : undefined} aria-label={`Edit ${o.name}`} onClick={() => setOpen(!open)}>{open ? 'Done' : 'Edit'}</button> : remove)} />
    {open && change && site && <div class="siteedit" id={more} role="group" aria-label={o.name}>
      <BoxRow name={<label for={`${more}-alerts`}>Alert me when it stops</label>} end={<input type="checkbox" class="switch" role="switch" id={`${more}-alerts`} disabled={busy} checked={!!o.watched} onChange={() => flip({ quiet: !!o.watched })} />} />
      <BoxRow name={<label for={`${more}-everyone`}>On everyone’s Home</label>} end={<input type="checkbox" class="switch" role="switch" id={`${more}-everyone`} disabled={busy} checked={!!o.everyone} onChange={() => flip({ everyone: !o.everyone })} />} />
      <BoxRow name={<span class="muted">{short(o.address)}</span>} end={remove} />
    </div>}
  </>);
}

export type SetAddress = (name: string, address: string) => Promise<void>;
export type SaveAddresses = (list: outside.Address[]) => Promise<void>;
/** Another app's list, while it is installed (Uptime Kuma's, Homepage's bookmarks): read, and what was ticked added. */
export interface FromApp { id: string; name: string; read: () => Promise<outside.Kuma> }

/** What an app has that isn't here yet: all ticked, and nothing is added before Add. */
function BringOver({ from, save, close }: { from: FromApp; save: SaveAddresses; close: () => void }) {
  const [kuma, setKuma] = useState<outside.Kuma | null>(null);
  const [off, setOff] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  const said = (err: any) => setProblem(capital(String(err?.message || err)));
  useEffect(() => { from.read().then(setKuma, said); }, []);
  const found = kuma?.found || [], picked = found.filter((a) => !off.has(a.name)), left = kuma?.left || [];
  const flip = (name: string) => { const next = new Set(off); if (!next.delete(name)) next.add(name); setOff(next); };
  const add = async () => { setBusy(true); setProblem(''); try { await save(picked); close(); } catch (err) { said(err); setBusy(false); } };
  const known = (kuma?.apps || 0) + (kuma?.already || 0);
  const notes = [known && `${known} more ${known === 1 ? 'is' : 'are'} here already`, left.length && `Stays behind: ${left.join(', ')}`].filter(Boolean);
  return (
    <div class="boxes" id="bringOver">
      <Box head={`From ${from.name}`} foot={<>
        {problem && <span class="bad" role="alert">{problem}</span>}
        <button type="button" class="small" disabled={busy} onClick={close}>{found.length ? 'Cancel' : 'Done'}</button>
        {!!found.length && <button type="button" class="small primary" disabled={busy || !picked.length} onClick={add}>{busy ? 'Checking…' : `Add ${picked.length}`}</button>}
      </>}>
        {!kuma && !problem && <BoxRow name={<span class="muted" role="status">Reading…</span>} />}
        {kuma && !found.length && <BoxRow name="Nothing to bring over" />}
        {found.map((a) => <BoxRow key={a.name} id={a.name} name={<label for={`kuma-${a.name}`}>{a.name}</label>} sub={short(a.address)}
          end={<input type="checkbox" id={`kuma-${a.name}`} disabled={busy} checked={!off.has(a.name)} onChange={() => flip(a.name)} />} />)}
        {notes.map((n) => <BoxRow key={n as string} name={<span class="muted">{n}</span>} />)}
      </Box>
    </div>
  );
}

/** Addresses of your own: a site to open, and any of them for the watchdog to ask (a port, a router). The last row adds one, in place. */
export function Addresses({ list, change, set, save, from = [] }: { list: outside.Other[]; change: boolean; set: SetAddress; save: SaveAddresses; from?: FromApp[] }) {
  const [over, setOver] = useState<FromApp | null>(null);
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState('');
  const [address, setAddress] = useState('');
  const [alerts, setAlerts] = useState(true);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  if (!list.length && !change) return null;
  const close = () => { setAdding(false); setName(''); setAddress(''); setAlerts(true); setProblem(''); };
  const add = async (e: Event) => {
    e.preventDefault();
    setBusy(true); setProblem('');
    const site = isSite(address.trim());
    try { await (site && !alerts ? save([{ name: name.trim(), address: address.trim(), quiet: true }]) : set(name.trim(), address.trim())); close(); } catch (err: any) { setProblem(capital(String(err?.message || err))); }
    setBusy(false);
  };
  const field = { autocomplete: 'off', spellcheck: false, disabled: busy, required: true };
  return (<>
    <form class="boxes" id="ownAddresses" onSubmit={add}>
      <Box head={list.length || adding ? 'Addresses' : undefined} foot={adding && <>
        {problem && <span class="bad" role="alert">{problem}</span>}
        <button type="button" class="small" disabled={busy} onClick={close}>Cancel</button>
        <button type="submit" class="small primary" disabled={busy || !name.trim() || !address.trim()}>{busy ? 'Checking…' : 'Add'}</button>
      </>}>
        {list.map((o) => <AddressRow key={o.name} o={o} change={change} set={set} save={save} />)}
        {adding ? <>
          <BoxRow name={<label for="addressName">Name</label>} end={<input id="addressName" placeholder="My router" maxLength={60} {...field} autoFocus value={name} onInput={(e) => setName(e.currentTarget.value)} />} />
          <BoxRow name={<label for="addressAt">Address</label>} end={<input id="addressAt" placeholder="https://example.com or 192.168.1.1" autocapitalize="off" {...field} value={address} onInput={(e) => setAddress(e.currentTarget.value)} />} />
          {isSite(address.trim()) && <BoxRow name={<label for="addressAlerts">Alert me when it stops</label>} end={<input type="checkbox" class="switch" role="switch" id="addressAlerts" disabled={busy} checked={alerts} onChange={() => setAlerts(!alerts)} />} />}
        </> : change && <BoxRow id="addaddress" name="Add a link or address" lead={plainMark('M12 5v14M5 12h14')} onOpen={() => setAdding(true)} />}
        {change && !adding && !over && from.map((f) => <BoxRow key={f.id} id={`from-${f.id}`} name={`Bring over from ${f.name}`} lead={<AppMark id={f.id} name={f.name} icon="" small />} onOpen={() => setOver(f)} />)}
      </Box>
    </form>
    {change && over && <BringOver from={over} save={save} close={() => setOver(null)} />}
  </>);
}

/** Add your own app, a row under them. */
export const AddOwnRow = ({ add }: { add: () => void }) => (
  <div class="boxes"><Box><BoxRow id="addown" name="Add your own app" lead={plainMark('M12 5v14M5 12h14')} onOpen={add} /></Box></div>
);
