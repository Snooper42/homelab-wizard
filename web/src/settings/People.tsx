// Settings › People: the household, a row each that opens their sheet (PersonSheet.tsx), and a box to add someone.
// Adding someone needs Pocket ID running: it is what they sign in with.
import { useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { Box, BoxRow } from './Box';
import { AppsPick, EndsPick, PersonSheet, endPicked, endText, endsAt, type PersonActions } from './PersonSheet';

export interface PeopleActions extends PersonActions {
  installPocket: () => void;
  /** Opens a person's sheet. */
  open: (username: string) => void;
  /** These apps sign in with Pocket ID from now on; false when one could not. */
  connect: (ids: string[]) => Promise<boolean>;
  /** After adding someone: the list again, and their sheet. */
  added: (name: string) => void;
}

export interface PeopleProps {
  people: people.Person[];
  /** Pocket ID runs: people can be added. */
  pocket: boolean;
  /** The apps someone can be given: running ones with an address. */
  apps: { id: string; name: string }[];
  /** The running apps that can sign in with Pocket ID, and whether each does; none without a domain. */
  oneSignIn?: { id: string; name: string; on: boolean }[];
  phones: companion.Phone[];
  /** What the last command printed. */
  /** Who keeps their Finances locked, and when they last saved them (username → RFC 3339): all the computer knows of them. */
  privateFinances?: Record<string, string>;
  /** Whose sheet is open, and whether they were added just now. */
  shown?: { username: string; fresh: boolean };
  on: PeopleActions;
}

const active = (p: people.Person) => !p.removed || p.removed.startsWith('0001');
const several = (n: number, one: string, more: string) => `${n} ${n === 1 ? one : more}`;

function AddPerson({ apps, on }: { apps: { id: string; name: string }[]; on: PeopleActions }) {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [picked, setPicked] = useState<string[]>([]);
  const [until, setUntil] = useState('');
  const [busy, setBusy] = useState(false);
  const [times, setTimes] = useState(0);
  const add = async () => {
    const who = name.trim();
    if (!who) { document.getElementById('personName')?.focus(); return; }
    // Pocket ID takes nobody without an address, and the apps know them by it.
    const mail = document.getElementById('personEmail') as HTMLInputElement;
    if (!mail.reportValidity() || !endPicked(until, 'personEnds')) return;
    setBusy(true);
    const ok = await on.act('add', who, email.trim(), until && until !== 'never' ? [...picked, 'until=' + until] : picked);
    setBusy(false);
    if (!ok) return;
    setName(''); setEmail(''); setPicked([]); setUntil(''); setTimes(times + 1);
    on.added(who);
  };
  return (
    <Box head="Add a person" id="addPersonBox" foot={<button class="small primary" id="addPerson" disabled={busy} onClick={add}>{busy ? 'Adding…' : 'Add them'}</button>}>
      <BoxRow name={<label for="personName">Name</label>} end={<input id="personName" placeholder="Anna Smith" autocomplete="off" spellcheck={false} value={name} onInput={(e) => setName(e.currentTarget.value)} />} />
      <BoxRow name={<label for="personEmail">Email</label>} end={<input id="personEmail" type="email" required placeholder="anna@example.com" autocomplete="off" spellcheck={false} value={email} onInput={(e) => setEmail(e.currentTarget.value)} />} />
      {!!apps.length && <AppsPick key={times} id="personApps" apps={apps} value={picked} set={setPicked} />}
      <EndsPick key={'until' + times} id="personEnds" value={until} set={setUntil} />
    </Box>
  );
}

/** One sign-in: the apps that take the household's passkeys, and a button for the ones that don't yet. */
function OneSignIn({ apps, connect }: { apps: { id: string; name: string; on: boolean }[]; connect: PeopleActions['connect'] }) {
  const [busy, setBusy] = useState(false);
  const off = apps.filter((a) => !a.on);
  const go = async () => { setBusy(true); await connect(off.map((a) => a.id)); setBusy(false); };
  return (
    <Box head="One sign-in" id="oneSignIn" foot={!!off.length && <button class="small" id="oneSignInConnect" disabled={busy} onClick={go}
      title="Each is backed up and restarted, then opens with a face or fingerprint. Accounts with the same email are kept">{busy ? 'Connecting…' : 'Use passkeys'}</button>}>
      {apps.map((a) => <BoxRow key={a.id} name={a.name} end={<span class="muted">{a.on ? 'Passkey' : 'Its own password'}</span>} />)}
    </Box>
  );
}

export function People({ people, pocket, oneSignIn, apps, phones, on, privateFinances, shown }: PeopleProps) {
  const here = people.filter(active);
  const open = shown && here.find((p) => p.username === shown.username);
  if (!pocket) {
    return (
      <Box head="Household">
        <BoxRow name="One sign-in for everyone" sub="Needed first" end={
          <button class="small primary" id="installPocket" title="Installs Pocket ID: each person signs in to every app with their face or fingerprint" onClick={on.installPocket}>Set up</button>} />
      </Box>
    );
  }
  return (
    <>
      {!!here.length && <Box head="Household" id="household">
        {here.map((p) => {
          const n = phones.filter((x) => x.person === p.username).length;
          const ends = endsAt(p);
          return <BoxRow key={p.username} lead={<span class="initial" aria-hidden="true">{p.name.charAt(0).toUpperCase()}</span>} name={p.name}
            sub={(p.apps?.length ? several(p.apps.length, 'app', 'apps') : 'Every app') + (ends ? (ends.getTime() > Date.now() ? ', until ' + endText(ends) : ', ended') : '')} end={<span class="muted">{n ? several(n, 'phone', 'phones') : 'No phone yet'}</span>} onOpen={() => on.open(p.username)} />;
        })}
      </Box>}
      <AddPerson apps={apps} on={on} />
      {!!oneSignIn?.length && <OneSignIn apps={oneSignIn} connect={on.connect} />}
      <PersonSheet p={open || undefined} fresh={!!shown?.fresh} phones={phones} apps={apps} locked={open ? privateFinances?.[open.username] : undefined} on={on} />
    </>
  );
}

export const mountPeople = (el: Element, props: PeopleProps) => render(<People {...props} />, el);
