import { render } from '../parts/guard';
import { DeviceIcon } from '../parts/DeviceIcon';
import { Box, BoxRow, CardBody } from './Box';
import { useState } from 'preact/hooks';
import { ago, clockText, dayText } from '../format';
import { CardHead } from '../parts/Card';
import { Hover } from '../parts/Hover';
import { Icon } from '../Icon';
import { Row, Rows } from '../parts/Row';

export interface PhonesActions {
  setCanChange: (id: string, can: boolean) => Promise<void>;
  /** Gives it to someone in the household, or back to you (''). */
  setPerson: (id: string, username: string) => Promise<void>;
  /** "" hides Finances from the phone, "card" shows only the money card (a wall screen), "view" shows them, "edit" lets it change them. */
  setFinances: (id: string, level: string) => Promise<void>;
  /** Ends its changes and Finances in hours from now; 0: until you change it. */
  setUntil: (id: string, hours: number) => Promise<void>;
  remove: (id: string) => Promise<void>;
  pair: (name: string, canChange: boolean, finances: string) => Promise<app.PhonePairing>;
  /** After pairing: the list again, with the new phone. */
  reload: () => void;
}

const financesChoices: [string, string][] = [['', 'No Finances'], ['view', 'Sees Finances'], ['edit', 'Changes Finances']];
// A screen paired already may show the money card on its Status: the next payday, what is left after it, the next 3 bills.
const pairedChoices: [string, string][] = [['', 'No Finances'], ['card', 'Money card only'], ['view', 'Sees Finances'], ['edit', 'Changes Finances']];

/** What a phone may do on Finances, as a pick; a phone paired without encryption gets none. */
function FinancesPick({ value, set, label, id, paired }: { value: string; set: (level: string) => void; label: string; id?: string; paired?: boolean }) {
  return <select id={id} class="finpick" aria-label={label} value={value} onChange={(e) => set(e.currentTarget.value)}>{(paired ? pairedChoices : financesChoices).map(([v, t]) => <option key={v} value={v}>{t}</option>)}</select>;
}

// How long a phone keeps more than looking: a guest's phone for a week, say.
const untilChoices: [number, string][] = [[0, 'Until you change it'], [24, 'For a day'], [24 * 7, 'For a week'], [24 * 30, 'For a month']];

const untilText = (t: string) => { const d = new Date(t); return `${dayText(d, { weekday: 'short', month: 'short', day: 'numeric' })}, ${clockText(d)}`; };

function Pairing({ p, wall, asked, done }: { p: app.PhonePairing; wall: boolean; asked: { canChange: boolean; finances: string }; done: () => void }) {
  const links = p.links || [];
  const secure = links.find((l) => l.startsWith('https:'));
  const wifi = links.find((l) => l.startsWith('http:'));
  const use = links[0] ? links[0] + (wall ? '&kiosk' : '') : '';
  // With no secure link the phone pairs over the home Wi-Fi, so it can only
  // look, without Finances: say so when something more was picked for it.
  const onlyLooks = !wall && !!links.length && !secure && (asked.canChange || !!asked.finances);
  const qr = wall ? p.wallQR : p.qr;
  return (
    <div id="pairing" data-kind={wall ? 'wall' : 'phone'}>
      <div class="pairing">
        {qr && <img src={qr} alt={wall ? 'QR code for pairing a wall screen' : 'QR code for pairing a phone'} width={180} height={180} />}
        <div>
          {wall
            ? <p id="pairSay">Scan with the screen’s camera, or open the link in its browser, then tap <strong>Pair</strong>.<Hover label="i" cls="helptip" tip="It shows Home only, large, without buttons, and stays on. It never makes changes or shows Finances. Once it’s paired, Money card only beside it adds the next payday, what’s left after it, and the next 3 bills." /></p>
            : <p id="pairSay">Scan with the phone’s camera, tap <strong>Pair</strong>, then in Safari: Share › Add to Home Screen.</p>}
          {use && <p class="pairuse">The link to use{qr ? ' (the QR code holds it)' : ''}: <code>{use}</code></p>}
          <p class="muted">Works once, for 10 minutes · code <code>{p.code}</code></p>
          {onlyLooks && <p class="warn" id="pairOnlyLooks">It will only look, without Finances<Hover label="i" cls="helptip" tip="There is no secure link yet, so it pairs over the home Wi-Fi. Set up your domain in Setup first to give it more." /></p>}
          {p.off && <p class="bad">The phone companion is off: turn it on below and save first.</p>}
          {secure && wifi && (
            <details class="pairwifi">
              <summary>If {wall ? 'the screen' : 'the phone'} can’t open it</summary>
              <p class="muted">Use the home Wi-Fi link instead: <code>{wifi + (wall ? '&kiosk' : '')}</code>. {wall ? 'A screen' : 'A phone'} paired with it can only look, and never sees Finances, so nobody else on the Wi-Fi can copy what it signs in with or read your money.</p>
            </details>
          )}
          <button class="small" onClick={done}>Done</button>
        </div>
      </div>
    </div>
  );
}

/** It may do more than look (make changes, or see Finances beyond the money card): that is what can end. */
const more = (p: companion.Phone) => p.canChange || p.finances === 'view' || p.finances === 'edit';

/** What it may do, in a few words: for its row, whose gear changes it. */
function may(p: companion.Phone) {
  if (p.unencrypted) return 'Looks only, paired over the home Wi-Fi';
  if (p.person) return `${p.personName || p.person}’s own`;
  if (p.canChange && p.finances === 'edit') return 'Makes changes, Finances too';
  const money = { edit: 'changes Finances', view: 'sees Finances', card: 'sees the money card' }[p.finances || ''];
  return (p.canChange ? 'Makes changes' : 'Looks only') + (money ? ', ' + money : '');
}

/** A device: what it may do and when it was here, and a gear that opens its choices under it (the owner, Jan 1: "a lot
 * cleaner with like a gear icon or a drop down"; three lists and Remove stood open under every one). */
function Device({ p, people, pickMay, on }: { p: companion.Phone; people: people.Person[]; pickMay: (p: companion.Phone, v: string) => void; on: PhonesActions }) {
  const [open, setOpen] = useState(false);
  const panel = `device-${p.id}`;
  return (
    <Row lead={<DeviceIcon name={p.name} />} title={p.name}
      sub={<>{may(p)} · {ago(p.lastSeen)}{p.until && more(p) ? <span class="phoneuntil"> · until {untilText(p.until)}, then it only looks</span> : ''}</>} end={<>
        <button type="button" class="iconbtn devicegear" title={`What ${p.name} may do`} aria-label={`What ${p.name} may do`} aria-expanded={open} aria-controls={panel} onClick={() => setOpen(!open)}><Icon name="gear" /></button>
        {open && <div class="deviceset" id={panel}>
          {!p.unencrypted && <>
            <label><span>Access</span>
              <select class="changepick" aria-label={`What ${p.name} may do`} value={p.person ? '@' + p.person : p.canChange ? 'change' : 'look'} onChange={(e) => pickMay(p, e.currentTarget.value)}>
                <option value="look">Look only</option>
                <option value="change">Make changes</option>
                {p.person && !people.some((x) => x.username === p.person) && <option value={'@' + p.person}>{p.personName || p.person}’s own</option>}
                {people.map((x) => <option key={x.username} value={'@' + x.username}>{x.name.split(' ')[0]}’s own</option>)}
              </select></label>
            <label><span>Finances</span><FinancesPick paired value={p.finances || ''} set={(level) => on.setFinances(p.id, level)} label={`Finances on ${p.name}`} /></label>
            {/* Only what may end has an end. */}
            {more(p) && <label><span>For how long</span>
              <select class="untilpick" aria-label={`How long ${p.name} keeps it`} value={p.until ? 'set' : '0'} onChange={(e) => on.setUntil(p.id, Number(e.currentTarget.value))}>
                {p.until && <option value="set" disabled>Until {untilText(p.until)}</option>}
                {untilChoices.map(([h, t]) => <option key={h} value={String(h)}>{t}</option>)}
              </select></label>}
          </>}
          <button type="button" class="small danger" title="Unpair it: it stops working at once" onClick={() => on.remove(p.id)}>Remove</button>
        </div>}
      </>} />
  );
}

export function Phones({ phones, people = [], on }: { phones: companion.Phone[]; people?: people.Person[]; on: PhonesActions }) {
  const [name, setName] = useState('');
  const [canChange, setCanChange] = useState(false);
  const [finances, setFinances] = useState('');
  const [pairing, setPairing] = useState<app.PhonePairing | null>(null);
  const [wall, setWall] = useState(false);
  // Yours to look or to change, or someone's own: their apps and their Finances, nothing else.
  const pickMay = async (p: companion.Phone, v: string) => {
    if (v.startsWith('@')) return on.setPerson(p.id, v.slice(1));
    if (p.person) await on.setPerson(p.id, '');
    await on.setCanChange(p.id, v === 'change');
  };
  // A wall screen pairs to look only, without Finances, whatever is picked for a phone.
  const pair = async (screen: boolean) => {
    try { setWall(screen); setPairing(await on.pair(name || (screen ? 'Wall screen' : ''), screen ? false : canChange, screen ? '' : finances)); } catch { /* shown by app.ts */ }
  };
  return (
    <>
      <CardHead title={<>Paired<Hover label="i" cls="helptip" tip="Never on the internet. A device can only look unless you allow changes." /></>}><span class="muted">{phones.length || 'None yet'}</span></CardHead>
      {!!phones.length && <CardBody>
        <Rows>
          {phones.map((p) => <Device key={p.id} p={p} people={people} pickMay={pickMay} on={on} />)}
        </Rows>
      </CardBody>}
      {/* What the new device may do, a row each, then the buttons that pair it; its code and link take the rows' place. */}
      {pairing
        ? <Box head={wall ? 'New wall screen' : 'New phone'} id="pairBox"><Pairing p={pairing} wall={wall} asked={{ canChange, finances }} done={() => { setPairing(null); on.reload(); }} /></Box>
        : <Box head="Add a device" id="pairBox" foot={<>
            <button class="small" id="pairWall" onClick={() => pair(true)}>Pair a wall screen</button>
            <button class="small primary" id="pairPhone" onClick={() => pair(false)}>Pair a phone</button>
          </>}>
            <BoxRow name={<label for="phoneName">Name</label>} end={<input id="phoneName" placeholder="Anna’s iPhone" autocomplete="off" spellcheck={false} value={name} onInput={(e) => setName(e.currentTarget.value)} />} />
            <BoxRow name={<label for="phoneCanChange">Can make changes</label>} end={<input type="checkbox" id="phoneCanChange" class="switch" role="switch" checked={canChange} onChange={(e) => setCanChange(e.currentTarget.checked)} />} />
            <BoxRow name="Finances" end={<FinancesPick id="phoneFinances" value={finances} set={setFinances} label="Finances on the new phone" />} />
          </Box>}
    </>
  );
}

export const mountPhones = (el: Element, props: { phones: companion.Phone[]; people?: people.Person[]; on: PhonesActions }) => render(<Phones {...props} />, el);
