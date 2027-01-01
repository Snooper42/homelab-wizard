import type { ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../core';
import { Icon } from '../Icon';
import { clockText, dayText } from '../format';
import { Hover } from '../parts/Hover';
import { render } from '../parts/guard';
import { Box, BoxRow } from './Box';
import { here } from './words';
import { quietParts } from './Form';
import { loadAlerts, pauseAlerts, setAll, setChoice, setDeviceAlerts, testAlert, useAlerts } from './alertState';

const Switch = ({ label, on, set, disabled }: { label: string; on: boolean; set: (on: boolean) => void; disabled?: boolean }) => (
  <input type="checkbox" class="switch" role="switch" aria-label={label} checked={on} disabled={disabled} onChange={(e) => set(e.currentTarget.checked)} />
);
const hourText = (h: number) => clockText(new Date(2000, 0, 1, h));
const hours = (skip = -1) => Array.from({ length: 24 }, (_, h) => h).filter((h) => h !== skip).map((h) => <option key={h} value={h}>{hourText(h)}</option>);

/** A row that opens its choices under it. */
function More({ id, name, sub, end, gear, children }: { id: string; name: string; sub?: string; end?: string; gear?: boolean; children: ComponentChildren }) {
  const [open, setOpen] = useState(false);
  const panel = `alerts-${id}`;
  return (
    <div class="alertmore" id={`row-${panel}`}>
      {gear ? <BoxRow name={name} sub={sub} end={<button type="button" class="iconbtn alertgear" title={`${name}’s alerts`} aria-label={`${name}’s alerts`} aria-expanded={open} aria-controls={panel} onClick={() => setOpen(!open)}><Icon name="gear" /></button>} />
        : <BoxRow name={name} sub={sub} end={end} expanded={open} controls={panel} onOpen={() => setOpen(!open)} />}
      {open && <div class="alertopen" id={panel}>{children}</div>}
    </div>
  );
}

/** What one device hears: which kinds, whether they say what happened, and the count on its icon. */
export function DeviceRows({ d, kinds }: { d: alertset.Device; kinds: alertset.Kind[] }) {
  const muted = d.muted || [];
  const heard = kinds.filter((k) => !k.choice.off && !k.choice.phonesOff);
  const on = heard.filter((k) => !muted.includes(k.id)).length;
  return <>
    <BoxRow name={<>Show details<Hover label="i" cls="helptip" tip="Off, an alert says only which kind it is, for a screen others can see." /></>}
      end={<Switch label={`Show details on ${d.name}`} on={!d.private} set={(v) => setDeviceAlerts(d, { private: !v })} />} />
    <BoxRow name="Count on the app’s icon" end={<Switch label={`Count on the app’s icon on ${d.name}`} on={!d.noBadge} set={(v) => setDeviceAlerts(d, { noBadge: !v })} />} />
    {heard.length > 0 && <More id={`heard-${d.id}`} name="Alerts" end={on === heard.length ? 'All' : on ? `${on} of ${heard.length}` : 'None'}>
      {heard.map((k) => <BoxRow key={k.id} name={k.name} end={<Switch label={`${k.name} on ${d.name}`} on={!muted.includes(k.id)}
        set={(v) => setDeviceAlerts(d, { muted: v ? muted.filter((m) => m !== k.id) : [...muted, k.id] })} />} />)}
    </More>}
  </>;
}

/** Send a test, and what came of it. */
export function Test({ kind, label = 'Send a test' }: { kind: string; label?: string }) {
  const [said, setSaid] = useState(''), [busy, setBusy] = useState(false);
  const send = async () => {
    setBusy(true); setSaid('');
    try { await testAlert(kind); setSaid('Sent'); } catch (e) { setSaid(errorText(e)); }
    setBusy(false);
  };
  return <span class="alerttest"><span class="muted" role="status">{said}</span><button type="button" class="small" disabled={busy} onClick={() => { void send(); }}>{label}</button></span>;
}

export interface AlertApp { id: string; name: string; quiet?: boolean }

export interface AlertsProps {
  /** The apps installed: whether each is told of when it stops. */
  apps: AlertApp[];
  setApp: (id: string, on: boolean) => void;
  /** The web page: a test comes to this device, which may not take any. */
  phone: boolean;
}

/** One line for what was chosen, at the row's end. */
function chosen(c: notify.Choice, screen: boolean): string {
  if (c.off || (c.phonesOff && (c.screenOff || !screen))) return 'Off';
  if (c.summary) return 'Daily summary';
  if (c.phonesOff) return `Only ${here}`;
  return c.soundOff ? 'Silent' : 'On';
}

function KindRows({ k, v, p }: { k: alertset.Kind; v: alertset.View; p: AlertsProps }) {
  const c = k.choice, off = p.apps.filter((a) => a.quiet).length;
  const mine = v.devices.find((d) => d.me);
  return <>
    <BoxRow name="Allow" end={<Switch label={`Allow: ${k.name}`} on={!c.off} set={(on) => setChoice(k, { off: !on })} />} />
    {!c.off && <>
      {k.canWait && <BoxRow name="When" end={<select aria-label={`When: ${k.name}`} value={c.summary ? 'summary' : 'now'} onChange={(e) => setChoice(k, { summary: e.currentTarget.value === 'summary' })}>
        <option value="now">Right away</option><option value="summary">In the daily summary</option>
      </select>} />}
      {v.screen && <BoxRow name={`On ${here}`} end={<Switch label={`On ${here}: ${k.name}`} on={!c.screenOff} set={(on) => setChoice(k, { screenOff: !on })} />} />}
      <BoxRow name={k.id === 'backups' && p.apps.some((a) => a.id === 'duplicati')
        ? <>On phones and browsers<Hover label="i" cls="helptip" tip="Duplicati also sends its own warnings to the ntfy app, whatever is chosen here." /></> : 'On phones and browsers'} end={<Switch label={`On phones and browsers: ${k.name}`} on={!c.phonesOff} set={(on) => setChoice(k, { phonesOff: !on })} />} />
      {!c.summary && <BoxRow name="Sound" end={<Switch label={`Sound: ${k.name}`} on={!c.soundOff} set={(on) => setChoice(k, { soundOff: !on })} />} />}
      {k.serious && <BoxRow name={<>Serious ones at any hour<Hover label="i" cls="helptip" tip="Backups failing for days, or the password vault out of reach, sound in the quiet hours and while alerts are paused." /></>}
        end={<Switch label={`Serious ones at any hour: ${k.name}`} on={!c.waitsOff} set={(on) => setChoice(k, { waitsOff: !on })} />} />}
      {k.id === 'down' && p.apps.length > 0 && <More id="apps" name="Apps" end={off ? `${p.apps.length - off} of ${p.apps.length}` : 'All'}>
        {p.apps.map((a) => <BoxRow key={a.id} name={a.name} end={<Switch label={`Tell me if ${a.name} stops`} on={!a.quiet} set={(on) => p.setApp(a.id, on)} />} />)}
      </More>}
      {(!p.phone || mine?.on) && <BoxRow name={p.phone ? 'Try it on this device' : `Try it on ${here}`} end={<Test kind={k.id} />} />}
    </>}
  </>;
}

const until = (t: string) => { const d = new Date(t); return d.toDateString() === new Date().toDateString() ? clockText(d) : `${dayText(d, { weekday: 'short' })} ${clockText(d)}`; };

/** Settings › Alerts: each kind of alert and where it comes, each change kept at once (the owner, Jan 1: "as deep as the
 * native notifications settings for macOS"). */
function Alerts(p: AlertsProps) {
  const { view: v, problem } = useAlerts();
  useEffect(() => { void loadAlerts(); }, []);
  if (!v) return problem ? <p class="muted">{problem}</p> : null;
  if (!v.mayChange) return null; // its own device's alone (Push.tsx)
  const q = quietParts(v.quiet), others = v.devices.filter((d) => !d.me && d.on);
  return (
    <div class="alertboard">
      <Box id="alertPause">
        <BoxRow name={v.pausedUntil ? 'Alerts are paused' : 'Pause alerts'} sub={v.pausedUntil ? `Until ${until(v.pausedUntil)}. Serious ones still come.` : undefined}
          end={v.pausedUntil ? <button type="button" class="small" onClick={() => pauseAlerts(0)}>Resume</button>
            : <select aria-label="Pause alerts" value="" onChange={(e) => { const n = Number(e.currentTarget.value); e.currentTarget.value = ''; if (n) pauseAlerts(n); }}>
              <option value="">Not paused</option><option value="1">For an hour</option><option value="4">For 4 hours</option><option value="-1">Until morning</option><option value="24">For a day</option>
            </select>} />
      </Box>
      <Box head="What to tell you" id="alertKinds">
        {v.kinds.map((k) => <More key={k.id} id={k.id} name={k.name} sub={k.says} end={chosen(k.choice, v.screen)}><KindRows k={k} v={v} p={p} /></More>)}
      </Box>
      <Box head="When" id="alertWhen">
        <BoxRow name={<>Quiet hours<Hover label="i" cls="helptip" tip="Alerts come without a sound between these hours, but for serious ones." /></>} end={<Switch label="Quiet hours" on={q.on} set={(on) => setAll({ quiet: on ? `${q.from}-${q.to}` : 'off' })} />} />
        {q.on && <BoxRow name="From" end={<span class="alerthours">
          <select aria-label="Quiet from" value={q.from} onChange={(e) => setAll({ quiet: `${e.currentTarget.value}-${q.to}` })}>{hours(q.to)}</select>
          <span>to</span>
          <select aria-label="Quiet until" value={q.to} onChange={(e) => setAll({ quiet: `${q.from}-${e.currentTarget.value}` })}>{hours(q.from)}</select>
        </span>} />}
        {v.kinds.some((k) => !k.choice.off && k.choice.summary) && <BoxRow name="Daily summary" end={<select aria-label="Daily summary" value={v.summaryHour} onChange={(e) => setAll({ summaryHour: Number(e.currentTarget.value) })}>{hours()}</select>} />}
      </Box>
      <Box head={`On ${here}`} id="alertScreen">
        <BoxRow name="Notifications" end={<Switch label={`Notifications on ${here}`} on={v.screen} set={(screen) => setAll({ screen })} />} />
        {v.screen && <BoxRow name="Sound" end={<Switch label={`Sound on ${here}`} on={v.screenSound} set={(screenSound) => setAll({ screenSound })} />} />}
      </Box>
      {others.length > 0 && <Box head={p.phone ? 'Other devices' : 'Devices'} id="alertDevices">
        {others.map((d) => <More key={d.id} id={d.id} name={d.name} gear><DeviceRows d={d} kinds={v.kinds} /></More>)}
      </Box>}
    </div>
  );
}

export const mountAlerts = (el: Element, p: AlertsProps | null) => render(p && <Alerts {...p} />, el);
