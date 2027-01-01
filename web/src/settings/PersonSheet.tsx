// One person of the household, in a sheet of Connect apps' shape: their phone, the apps they use, what of your money
// their phone shows, and their sign-in. Nothing of theirs is here but whether their Finances are locked.
import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { DeviceIcon } from '../parts/DeviceIcon';
import { Hover } from '../parts/Hover';
import { Sheet } from '../parts/Sheet';
import { ago, dayText } from '../format';
import { PairCode } from './PairCode';

export interface PersonActions {
  /** homelab person apps|share|until|welcome|password|remove; false when it failed. */
  act: (action: string, who: string, email?: string, picks?: string[]) => Promise<boolean>;
  openWelcome: (username: string) => void;
  /** Their sheet for the fridge: their apps, no sign-in link or password. */
  openSheet: (username: string) => void;
  /** A one-time code for a phone of theirs. */
  pair: (username: string) => Promise<app.PhonePairing>;
  reload: () => void;
  close: () => void;
}

export interface PersonSheetProps {
  /** Whose it is; none while it is closed. */
  p?: people.Person;
  /** Just added: how to get them started comes first. */
  fresh: boolean;
  phones: companion.Phone[];
  apps: { id: string; name: string }[];
  /** When their locked Finances were last saved; undefined when they aren't locked. */
  locked?: string;
  on: PersonActions;
}

/** Every app, or only those ticked: value is their ids, none meaning every app. */
export function AppsPick({ apps, value, set, id }: { apps: { id: string; name: string }[]; value: string[]; set: (ids: string[]) => void; id: string }) {
  const [some, setSome] = useState(value.length > 0);
  return <>
    <div class="boxrow">
      <label class="boxname" for={id}>Apps</label>
      <span class="boxend"><select id={id} value={some ? 'some' : 'all'} onChange={(e) => { const only = e.currentTarget.value === 'some'; setSome(only); if (!only) set([]); }}>
        <option value="all">Every app</option>
        <option value="some">Only these</option>
      </select></span>
    </div>
    {some && <div class="apppicks" role="group" aria-label="The apps they use">
      {apps.map((a) => <label key={a.id} class="check"><input type="checkbox" value={a.id} checked={value.includes(a.id)}
        onChange={(e) => set(e.currentTarget.checked ? [...value, a.id] : value.filter((x) => x !== a.id))} /><AppMark id={a.id} name={a.name} icon="" small /><span>{a.name}</span></label>)}
    </div>}
  </>;
}

/** When a person's access ends, as homelab person until takes it; '' is no change. */
const ends: [string, string][] = [['never', 'Never'], ['1d', 'In a day'], ['7d', 'In a week'], ['30d', 'In a month'], ['day', 'On a day…']];
export const endsAt = (p: people.Person) => (p.until && !String(p.until).startsWith('0001') ? new Date(String(p.until)) : undefined);
// Midnight is the end of the day before: "until Jan 9" is all of the 9th.
export const endText = (d: Date) => dayText(new Date(d.getTime() - 1000), { month: 'short', day: 'numeric' });
const isoDay = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

/** True once a day is picked where one is asked for; else its field says so. */
export const endPicked = (value: string, id: string) => {
  const day = document.getElementById(id + 'Day') as HTMLInputElement | null;
  return value !== 'day' ? !day || day.reportValidity() : !!day?.reportValidity();
};

/** The row that says when someone's access ends: value is what was picked, '' while it stays as it is. */
export function EndsPick({ id, now, value, set }: { id: string; now?: Date; value: string; set: (v: string) => void }) {
  const [day, setDay] = useState(false);
  const shown = day ? 'day' : value || (now ? 'now' : 'never');
  return <div class="boxrow">
    <label class="boxname" for={id}>Access ends<Hover label="i" cls="helptip" tip="For a guest: their sign-in, their phone and the accounts made for them stop by themselves. What they have in the apps stays. An app they have open may stay open until it asks them to sign in again." /></label>
    <span class="boxend">
      {day && <input type="date" required aria-label="The last day" id={id + 'Day'} min={isoDay(new Date())} value={/^\d{4}-/.test(value) ? value : ''} onInput={(e) => set(e.currentTarget.value || 'day')} />}
      <select id={id} value={shown} onChange={(e) => { const v = e.currentTarget.value; setDay(v === 'day'); set(v === 'now' ? '' : v); }}>
        {now && <option value="now">{endText(now)}</option>}
        {ends.map(([v, t]) => <option key={v} value={v}>{t}</option>)}
      </select>
    </span>
  </div>;
}

const kinds: [string, string][] = [['bills', 'Bills'], ['subscriptions', 'Subscriptions'], ['budgets', 'Budgets']];
const same = (a: string[], b: string[]) => a.length === b.length && a.every((x) => b.includes(x));

function lockWords(at: string | undefined, mayRead: boolean): [string, string] {
  if (at !== undefined) {
    const d = new Date(at);
    return ['Locked', isNaN(d.getTime()) ? 'Only they can open them' : `Saved ${d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}. Only they can open them`];
  }
  return mayRead ? ['Not locked', 'They can lock them on their phone'] : ['Not set up yet', 'They lock them on their phone, before anything is in them'];
}

function Body({ p, fresh, phones, apps, locked, on, done }: PersonSheetProps & { p: people.Person; done: () => void }) {
  const [code, setCode] = useState<app.PhonePairing | null>(null);
  const [uses, setUses] = useState(p.apps || []);
  const [shares, setShares] = useState(p.shares || []);
  const [until, setUntil] = useState('');
  const [busy, setBusy] = useState('');
  const [sure, setSure] = useState(false);
  const theirs = phones.filter((x) => x.person === p.username);
  const first = p.name.split(' ')[0];
  const changed = !same(uses, p.apps || []) || !same(shares, p.shares || []) || !!until;
  const run = async (what: string, fn: () => Promise<unknown>) => { setBusy(what); try { return await fn(); } finally { setBusy(''); } };
  const page = (action: string) => run(action, async () => { if (await on.act(action, p.username)) on.openWelcome(p.username); });
  const save = () => endPicked(until, 'personUntil') && run('save', async () => {
    if (!same(uses, p.apps || []) && !(await on.act('apps', p.username, '', uses))) return;
    if (!same(shares, p.shares || []) && !(await on.act('share', p.username, '', shares))) return;
    if (until && !(await on.act('until', p.username, '', [until]))) return;
    setUntil('');
    on.reload();
  });
  const pair = () => run('pair', async () => { try { setCode(await on.pair(p.username)); } catch { /* said by the page */ } });
  const [state, why] = lockWords(locked, !p.lockFinances);
  return <>
    <div class="persontop">
      <span class="initial" aria-hidden="true">{p.name.charAt(0).toUpperCase()}</span>
      <h2 id="personTitle">{p.name}</h2>
      {fresh ? <span class="muted" id="personAdded" role="status">Added</span> : p.email && <span class="muted">{p.email}</span>}
    </div>
    <div class="personbody">
      <section class="setgroup">
        <h3 class="boxhead">{theirs.length ? 'Sign-in and phone' : `Get ${first} started`}</h3>
        <div class="setbox">
          <div class="boxrow">
            <span class="boxname">Sign-in<Hover label="i" cls="helptip" tip="One sign-in for every app, with their face or fingerprint. Show it or print it: don't email it, as whoever opens it first can use it." /></span>
            <span class="boxend"><button class="small" onClick={() => on.openWelcome(p.username)}>Show it</button></span>
          </div>
          {code ? <PairCode p={code} who={first} /> : <div class="boxrow">
            <span class="boxname">Homelab on their phone<Hover label="i" cls="helptip" tip="Their own: their apps, the Library to browse and their own Finances. Never your backups, settings or Finances." /></span>
            <span class="boxend"><button class={'small' + (theirs.length ? '' : ' primary')} id="personPair" disabled={!!busy} onClick={pair}>{theirs.length ? 'Add another' : 'Show the code'}</button></span>
          </div>}
          {theirs.map((x) => <div class="boxrow" key={x.id}><DeviceIcon name={x.name} /><span class="boxname">{x.name}</span><span class="boxend muted">Seen {ago(x.lastSeen)}</span></div>)}
        </div>
      </section>
      <section class="setgroup">
        <h3 class="boxhead">What {first} uses</h3>
        <div class="setbox">
          <AppsPick id="personUses" apps={apps} value={uses} set={setUses} />
          <EndsPick key={String(p.until)} id="personUntil" now={endsAt(p)} value={until} set={setUntil} />
          <div class="boxrow"><span class="boxname">Their Finances<span class="boxsub">{why}</span></span><span class="boxend muted" id="personFinances">{state}</span></div>
        </div>
      </section>
      <section class="setgroup">
        <h3 class="boxhead">Of your Finances, {first} sees</h3>
        <div class="setbox">
          {kinds.map(([k, name]) => <div class="boxrow" key={k}><label class="boxname" for={'share-' + k}>{name}</label>
            <span class="boxend"><input type="checkbox" class="switch" role="switch" id={'share-' + k} checked={shares.includes(k)} onChange={(e) => setShares(e.currentTarget.checked ? [...shares, k] : shares.filter((x) => x !== k))} /></span></div>)}
        </div>
      </section>
      <section class="setgroup">
        <h3 class="boxhead">Can’t get in?</h3>
        <div class="setbox">
          <div class="boxrow"><span class="boxname">New sign-in link<span class="boxsub">The old one stops working</span></span><span class="boxend"><button class="small" disabled={!!busy} onClick={() => page('welcome')}>Make one</button></span></div>
          <div class="boxrow"><span class="boxname">New music and films password<span class="boxsub">For Jellyfin and Navidrome</span></span><span class="boxend"><button class="small" disabled={!!busy} onClick={() => page('password')}>Make one</button></span></div>
          <div class="boxrow"><span class="boxname">Sheet for the fridge<span class="boxsub">Their apps, no sign-in on it</span></span><span class="boxend"><button class="small" onClick={() => on.openSheet(p.username)}>Open</button></span></div>
        </div>
      </section>
    </div>
    <div class="personfoot">
      <button class="small danger" id="personRemove" disabled={busy === 'remove'}
        title={'Turn their sign-in off; their photos, documents, and the rest stay' + (locked !== undefined ? '. Their locked Finances stay too: you can delete them, but never open them' : '')}
        onClick={() => { if (!sure) { setSure(true); return; } void run('remove', async () => { if (await on.act('remove', p.username)) { done(); on.reload(); } }); }}>{sure ? 'Click again to remove' : 'Remove'}</button>
      <span class="grow" />
      {changed && <button class="small primary" id="personSave" disabled={!!busy} onClick={save}>{busy === 'save' ? 'Saving…' : 'Save'}</button>}
      <button class={'small' + (changed ? '' : ' primary')} data-closes onClick={done}>Done</button>
    </div>
  </>;
}

export function PersonSheet(props: PersonSheetProps) {
  const at = useRef<HTMLDivElement>(null);
  const { p, on } = props;
  // Hidden, not taken away, as every sheet is: what a sheet does as it closes (the dimming, the focus) is told by that.
  // The keyboard starts on the sheet itself, not in its first pop-up, and goes back to the row it came from.
  const from = useRef<HTMLElement | null>(null);
  const show = (is: boolean) => {
    const el = at.current?.querySelector<HTMLElement>('#personSheet');
    if (!el || el.hidden === !is) return;
    if (is) from.current = document.activeElement as HTMLElement | null;
    el.hidden = !is;
    if (is) el.focus(); else if (from.current?.isConnected) from.current.focus();
  };
  useLayoutEffect(() => show(!!p), [!!p]);
  return <div ref={at}><Sheet id="personSheet" titleId="personTitle" onClose={on.close}>{p && <Body key={p.username} {...props} p={p} done={() => show(false)} />}</Sheet></div>;
}
