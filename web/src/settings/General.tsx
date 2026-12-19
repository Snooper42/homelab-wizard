import { render } from '../parts/guard';
import { ago, never } from '../format';
import { Hover } from '../parts/Hover';
import { Box, BoxRow } from './Box';

export interface GeneralProps {
  /** The household (Settings › People), or null while it's read or where it can't be. */
  people: people.Person[] | null;
  phones: companion.Phone[] | null;
  /** The .env settings as last read, by key. */
  values: Record<string, string | undefined>;
  /** The computer's name for itself: "This Mac". */
  machine: string;
  /** A device that only looks (the web page paired without changes): every switch locked, no button, and no People
   * or Phones, which it isn't shown. */
  readOnly?: boolean;
  /** Whether Appearance is a page here: the computer's own window's, not the web page's. */
  appearance?: boolean;
  /** Storage and power in a few words ("412 GB free of 994 GB", "Plugged in"), when known. */
  storage?: string;
  power?: string;
  /** A mirror on another computer (mirror.ts): the Mac it shows, and Disconnect, which opens this computer's own. */
  mirror?: { host: string; forget: () => void } | null;
  /** Opens a page of Settings by its name. */
  open: (page: string) => void;
  /** Saves one setting at once. */
  set: (key: string, value: string) => void;
  /** Pauses or resumes the nightly updates (as Status' Pause). */
  pauseUpdates: (paused: boolean) => void;
}

/** A setting that is on unless it says false (AUTO_HEAL, AUTO_ROLLBACK, DESKTOP_ALERTS). */
const onUnlessFalse = (v?: string) => !/^false$/i.test(v || '');

/** Quiet hours, 22-7, as "10 PM – 7 AM"; "Off" when empty. */
function quietWords(v?: string): string {
  const m = /^(\d{1,2})-(\d{1,2})$/.exec((v || '').trim());
  if (!m) return v?.trim() ? v.trim() : 'Off';
  const h = (n: number) => (n % 12 || 12) + (n < 12 ? ' AM' : ' PM');
  return `${h(+m[1])} – ${h(+m[2])}`;
}

function Switch({ label, on, set, locked }: { label: string; on: boolean; set: (on: boolean) => void; locked?: boolean }) {
  return <input type="checkbox" class="switch" role="switch" aria-label={label} checked={on} disabled={locked} onChange={(e) => set(e.currentTarget.checked)} />;
}

/** A row's name with its ⓘ: how it works on hover or a tap, not under it (the owner, Dec 2). */
const Named = ({ name, tip }: { name: string; tip: string }) => <>{name}<Hover label="i" cls="helptip" tip={tip} /></>;

const Letter = ({ name }: { name: string }) => <span class="genletter" aria-hidden="true">{name.slice(0, 1).toUpperCase()}</span>;

export function General(p: GeneralProps) {
  const v = p.values;
  const people = (p.people || []).filter((x) => never(x.removed));
  const phones = p.phones || [];
  const domain = (v.HOMELAB_DOMAIN || '').trim();
  return (
    <div class="genboard">
      {p.mirror && <Box head="This computer" id="genMirror">
        <BoxRow name={p.mirror.host} sub="Mirrored here" end={<button type="button" id="mirrorForget" class="small" onClick={p.mirror.forget}>Disconnect</button>} />
      </Box>}
      {!p.readOnly && <Box head="People" id="genPeople" foot={<button type="button" class="small" onClick={() => p.open('People')}>Add a person</button>}>
        {people.length ? people.slice(0, 4).map((x) => (
          <BoxRow key={x.username} lead={<Letter name={x.name} />} name={x.name} sub={x.apps?.length ? `${x.apps.length} ${x.apps.length === 1 ? 'app' : 'apps'}` : 'Signs in with Pocket ID'}
            onOpen={() => p.open('People')} />
        )) : <BoxRow name={<span class="muted">Nobody yet</span>} />}
      </Box>}
      {!p.readOnly && <Box head="Devices" id="genPhones" foot={<button type="button" class="small" onClick={() => p.open('Devices')}>Pair a phone</button>}>
        {phones.length ? phones.slice(0, 4).map((x) => (
          <BoxRow key={x.id} lead={<Letter name={x.name} />} name={x.name}
            sub={[x.canChange ? 'Can make changes' : 'Looks only', x.personName ? `${x.personName}'s` : '', never(x.lastSeen) ? 'not seen yet' : `seen ${ago(x.lastSeen)}`].filter(Boolean).join(' · ')}
            onOpen={() => p.open('Devices')} />
        )) : <BoxRow name={<span class="muted">None paired</span>} />}
      </Box>}
      <Box head="Automatic care" id="genCare">
        <BoxRow name={<Named name="Update apps every night" tip="At 4:00 AM, each app backed up first" />} end={<Switch locked={p.readOnly} label="Update apps every night" on={!/^true$/i.test(v.UPDATES_PAUSED || '')} set={(on) => p.pauseUpdates(!on)} />} />
        <BoxRow name={<Named name="Restart an app that stops answering" tip="Checked every 15 minutes" />} end={<Switch locked={p.readOnly} label="Restart an app that stops answering" on={onUnlessFalse(v.AUTO_HEAL)} set={(on) => p.set('AUTO_HEAL', on ? 'true' : 'false')} />} />
        <BoxRow name={<Named name="Undo an update that breaks an app" tip="Puts the version before back by itself" />} end={<Switch locked={p.readOnly} label="Undo an update that breaks an app" on={onUnlessFalse(v.AUTO_ROLLBACK)} set={(on) => p.set('AUTO_ROLLBACK', on ? 'true' : 'false')} />} />
      </Box>
      <Box head="Alerts" id="genAlerts">
        <BoxRow name={<Named name={`On ${p.machine}'s screen`} tip="A notification in the corner, as well as on your phones" />} end={<Switch locked={p.readOnly} label={`Alerts on ${p.machine}'s screen`} on={onUnlessFalse(v.DESKTOP_ALERTS)} set={(on) => p.set('DESKTOP_ALERTS', on ? 'true' : 'false')} />} />
        <BoxRow name="Quiet hours" end={<span class="muted">{quietWords(v.QUIET_HOURS)}</span>} onOpen={() => p.open('Alerts')} />
      </Box>
      <Box head="Reaching the apps" id="genReach">
        {domain
          ? <BoxRow name="Your own domain" end={<span class="muted">{domain}</span>} onOpen={() => p.open('Reaching the apps')} />
          : <BoxRow name={<Named name="Home only" tip="Your phones and computers reach the apps through Tailscale, at home and away. Nothing is on the internet." />} />}
        {!domain && !p.readOnly && <BoxRow name={<Named name="Use your own domain" tip="Addresses like photos.yourname.com" />} end={<button type="button" class="small" onClick={() => p.open('Reaching the apps')}>Set it up…</button>} />}
      </Box>
      <Box head={p.machine} id="genMac">
        <BoxRow name="Storage" end={p.storage && <span class="muted">{p.storage}</span>} onOpen={() => p.open(p.machine)} />
        <BoxRow name="Power" end={p.power && <span class="muted">{p.power}</span>} onOpen={() => p.open(p.machine)} />
        {p.appearance !== false && <BoxRow name="Appearance" onOpen={() => p.open('Appearance')} />}
        <BoxRow name="Advanced" onOpen={() => p.open(p.machine)} />
      </Box>
    </div>
  );
}

export const mountGeneral = (el: Element, props: GeneralProps | null) => render(props && <General {...props} />, el);
