// Settings › People: the household, each with a Pocket ID sign-in and a
import { CardBody } from './Box';
// welcome page (homelab person). Adding someone needs Pocket ID running.
import { AppMark } from '../parts/AppMark';
import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { CardHead } from '../parts/Card';
import { Row, Rows } from '../parts/Row';

export interface PeopleActions {
  /** homelab person add|welcome|password|remove, its lines into the log; false when it failed. */
  act: (action: string, who: string, email?: string, apps?: string[]) => Promise<boolean>;
  openWelcome: (username: string) => void;
  /** Their sheet for the fridge: their apps, no sign-in link or password. */
  openSheet: (username: string) => void;
  installPocket: () => void;
  /** After adding someone: the list again, and the note on how to hand them their welcome page. */
  added: (name: string) => void;
  /** The note read: it goes. */
  doneAdding: () => void;
  reload: () => void;
}

export interface PeopleProps {
  people: people.Person[];
  /** Pocket ID runs: people can be added. */
  pocket: boolean;
  /** The apps someone can be given: running ones with an address. */
  apps: { id: string; name: string }[];
  /** What the last command printed. */
  log: string;
  /** Who keeps their Finances private, and when they last saved them (username → RFC 3339): all the computer knows of them. */
  privateFinances?: Record<string, string>;
  /** Just added: the note that says so, and how their welcome page reaches them. */
  justAdded?: { name: string; username: string };
  on: PeopleActions;
}

const active = (p: people.Person) => !p.removed || p.removed.startsWith('0001');

function privately(at: string | undefined) {
  if (at === undefined) return '';
  const d = new Date(at);
  return `Keeps their Finances private${isNaN(d.getTime()) ? '' : ` (last saved ${d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })})`}`;
}

function Person({ p, on, sealed }: { p: people.Person; on: PeopleActions; sealed?: string }) {
  const [busy, setBusy] = useState('');
  const [sure, setSure] = useState(false);
  const run = async (action: string) => {
    setBusy(action);
    const ok = await on.act(action, p.username);
    setBusy('');
    return ok;
  };
  const apps = p.apps || [];
  return (
    <Row dot="ok" title={p.name} sub={[p.email, apps.length ? `${apps.length} app${apps.length === 1 ? '' : 's'}` : 'every app', privately(sealed)].filter(Boolean).join(' · ')} end={<>
      <button class="small" title="Their welcome page again, on this computer: to show them or print" onClick={() => on.openWelcome(p.username)}>Welcome page</button>
      <button class="small" title="Their sign-in link works once: if they never used it, or it ran out, this makes a new one on a fresh welcome page (the old link stops working)" disabled={busy === 'welcome'}
        onClick={async () => { if (await run('welcome')) on.openWelcome(p.username); }}>Make a new sign-in link</button>
      <button class="small" title="A new password for their films and music apps (Jellyfin and Navidrome), on a fresh welcome page" disabled={busy === 'password'}
        onClick={async () => { if (await run('password')) on.openWelcome(p.username); }}>New music and films password</button>
      <button class="small danger" title={'Turn their sign-in off; their photos, documents, and the rest stay' + (sealed !== undefined ? '. Their private Finances stay too: you can delete them, but never open them' : '')} disabled={busy === 'remove'}
        onClick={async () => { if (!sure) { setSure(true); return; } if (await run('remove')) on.reload(); }}>{sure ? 'Click again to remove' : 'Remove'}</button>
    </>} />
  );
}

function Added({ who, on }: { who: { name: string; username: string }; on: PeopleActions }) {
  return (
    <div id="personAdded" class="addednote" role="status">
      <p><strong>{who.name} is added.</strong></p>
      <div class="actions">
        <button class="small primary" onClick={() => on.openWelcome(who.username)}>Show their sign-in to scan</button>
        <button class="small" onClick={() => on.openSheet(who.username)}>Open the fridge sheet</button>
        <button class="small" onClick={on.doneAdding}>Done</button>
      </div>
      <p class="muted">Show or print their sign-in, don't email it. The fridge sheet is safe to send.</p>
    </div>
  );
}

function AddPerson({ apps, open, on }: { apps: { id: string; name: string }[]; open: boolean; on: PeopleActions }) {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [picked, setPicked] = useState<Set<string>>(new Set());
  // All the apps, or only those ticked: ticking one picks Only these.
  const [only, setOnly] = useState(false);
  const [busy, setBusy] = useState(false);
  const toggle = (id: string, on: boolean) => { if (on) setOnly(true); setPicked((s) => { const n = new Set(s); if (on) n.add(id); else n.delete(id); return n; }); };
  const add = async () => {
    const who = name.trim();
    if (!who) { (document.getElementById('personName') as HTMLInputElement | null)?.focus(); return; }
    setBusy(true);
    const ok = await on.act('add', who, email.trim(), only ? apps.map((a) => a.id).filter((id) => picked.has(id)) : []);
    setBusy(false);
    if (ok) on.added(who);
  };
  return (
    <details class="addperson" open={open}>
      <summary><strong>Add a person</strong></summary>
      <div class="inputrow">
        <input id="personName" placeholder="Name, e.g. Anna Smith" autocomplete="off" spellcheck={false} value={name} onInput={(e) => setName(e.currentTarget.value)} />
        <input id="personEmail" type="email" placeholder="Email (optional)" autocomplete="off" spellcheck={false} value={email} onInput={(e) => setEmail(e.currentTarget.value)} />
      </div>
      {!!apps.length && (
        <div class="picks" role="group" aria-label="The apps they use">
          <div class="muted small">The apps they use</div>
          <label class="check"><input type="radio" name="personApps" id="personAllApps" checked={!only} onChange={() => { setOnly(false); setPicked(new Set()); }} /> All the apps</label>
          <label class="check"><input type="radio" name="personApps" id="personOnlyApps" checked={only} onChange={() => setOnly(true)} /> Only these:</label>
          {apps.map((a) => <label key={a.id} class="check"><input type="checkbox" value={a.id} checked={only && picked.has(a.id)} onChange={(e) => toggle(a.id, e.currentTarget.checked)} /> <AppMark id={a.id} name={a.name} icon="" small />{a.name}</label>)}
        </div>
      )}
      <button class="small primary" id="addPerson" disabled={busy} onClick={add}>Add them</button>
    </details>
  );
}

export function People({ people, pocket, apps, log, on, privateFinances, justAdded }: PeopleProps) {
  const here = people.filter(active);
  const head = <CardHead title="Household"><span class="muted">{here.length ? `${here.length} ${here.length === 1 ? 'person' : 'people'}` : 'Just you'}</span></CardHead>;
  if (!pocket) {
    return (
      <>
        {head}
        <CardBody>
        <div class="row">
          <span>One sign-in for everyone<span class="boxsub">Needed first</span></span>
          <button class="small primary" id="installPocket" title="Installs Pocket ID: each person signs in to every app with their face or fingerprint" onClick={on.installPocket}>Set up</button>
        </div>
        </CardBody>
      </>
    );
  }
  return (
    <>
      {head}
      <CardBody>
      {justAdded && <Added who={justAdded} on={on} />}
      {!!here.length && <Rows kind="people">{here.map((p) => <Person key={p.username} p={p} on={on} sealed={privateFinances?.[p.username]} />)}</Rows>}
      <AddPerson apps={apps} open={!here.length} on={on} />
      {!!log && <details class="jobdetails"><summary>Show details</summary><pre id="peopleLog" role="log">{log}</pre></details>}
      </CardBody>
    </>
  );
}

export const mountPeople = (el: Element, props: PeopleProps) => render(<People {...props} />, el);
