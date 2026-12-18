// AdGuard Home's page: how the household's devices reach its DNS, and the sheet that sets them up.
import { type ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { ago } from '../format';
import { Icon } from '../Icon';
import { Card, CardHead } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { CopyButton, Switch } from './controls';
import { AppPageActions } from './types';

/** The one ad-blocking app that doesn't need the home network: DNS sent to this machine's tailnet address. */
export const tailnetDNS = 'tailnet-dns';

/** AdGuard Home's page (the owner, Nov 30: "make it easy for me to locate the DNS that I have to configure manually
 * on every device"): the address to give the phones and computers, whether the house reaches it right now, the
 * Tailscale one, and how to set it on each. An address that doesn't answer is never offered to copy. */
/** The setup walkthrough (the owner's mockup, Dec 1): the relay answering, the router (or each device), the Mac's
 * address kept, and a real lookup from another device, seen by the relay (its address only). */
export function DNSSetup({ d, machine, on, close }: { d: dnsguard.Devices; machine: string; on: AppPageActions; close: () => void }) {
  const [step, setStep] = useState(0);
  const [from] = useState(() => Date.now());
  // Step 4 asks again every 3 seconds for the last device the relay answered.
  useEffect(() => {
    if (step !== 3 || !on.checkDNS) return;
    const t = setInterval(on.checkDNS, 3000);
    return () => clearInterval(t);
  }, [step]);
  const gateway = d.lan.replace(/\.\d+$/, '.1');
  const seen = !!d.lastDevice && !!d.lastDeviceAt && Date.parse(d.lastDeviceAt) >= from - 120000;
  const steps: [string, ComponentChildren][] = [
    [`Answer the house from ${machine}`, d.lanAnswers
      ? <span class="dnsok"><Icon name="check" /> <strong>{d.lan}</strong> answers.</span>
      : <span>Turn on <strong>Answer the house from {machine}</strong> first.</span>],
    [`Point your devices at ${d.lan}`, <>
      <span><strong>Your router:</strong> its admin page (often <span class="dnsinline">{gateway}</span>) › DNS server › <span class="dnsinline">{d.lan}</span>.</span>
      <span><strong>Or each device:</strong> iPhone and iPad: Settings › Wi-Fi › ⓘ › Configure DNS › Manual. Mac: System Settings › Network › Wi-Fi › Details › DNS. Windows: Settings › Network › DNS server assignment.</span>
    </>],
    [`Keep ${machine}'s address`, <span>In the same admin page, reserve <span class="dnsinline">{d.lan}</span> for {machine} (a DHCP reservation).</span>],
    ['Check a device', seen
      ? <span class="dnsok"><Icon name="check" /> <span class="dnsinline">{d.lastDevice}</span> looked something up {ago(d.lastDeviceAt)}.</span>
      : d.relayOn
        ? <span class="muted">Open any website on a phone. Waiting for its lookup…</span>
        : <span class="muted">Open any website on a phone: if it loads, it works.</span>],
  ];
  return (
    <div class="dnssetup">
      <ol class="dnssteps">
        {steps.map(([title, body], i) => (
          <li key={i} class={i === step ? 'now' : i < step ? 'done' : ''} aria-current={i === step ? 'step' : undefined}>
            <span class="dnsbadge" aria-hidden="true">{i < step ? '✓' : i + 1}</span>
            <div class="dnsstep">
              <strong>{title}</strong>
              {i === step && <div class="dnsbody">{body}</div>}
            </div>
          </li>
        ))}
      </ol>
      <div class="dnsnav">
        {step > 0 ? <button class="small" onClick={() => setStep(step - 1)}>Back</button> : <button class="small" onClick={close}>Close</button>}
        {step < 3
          ? <button class="small" disabled={step === 0 && !d.lanAnswers} onClick={() => setStep(step + 1)}>Next</button>
          : <button class="small" onClick={close}>Done</button>}
      </div>
    </div>
  );
}

export function DevicesDNS({ dns, machine, on, switching }: { dns: dnsguard.Devices | null | 'reading'; machine: string; on: AppPageActions; switching: '' | 'on' | 'off' }) {
  const reading = dns === 'reading', d = reading ? null : dns;
  const reaches = !!d?.lan && d.lanAnswers;
  const Machine = machine.charAt(0).toUpperCase() + machine.slice(1);
  const [setup, setSetup] = useState(false);
  // The relay (the owner, Nov 30: a switch, so no one needs Terminal for it): shown while it is on, or while the house
  // can't reach AdGuard Home and it could; not when the home network reaches AdGuard Home by itself.
  // Never on a Mac (ISSUE-0029: macOS keeps port 53 at its address for administrators), unless it was left on.
  const relayRow = !!d && !!on.relay && (d.relayOn || (!reaches && d.here && !d.noRelay));
  // On a Mac, in the relay's place: the apps' names on the Mac's own Tailscale (ISSUE-0030).
  const namesRow = !!d && !!d.noRelay && !reaches && !d.relayOn && !!d.names && (d.names === 'tailnet' || !!on.namesTailnet);
  const refused = !!d?.relayOn && !reaches && !!d.relayProblem && !switching;
  const [state, tone] = switching === 'on' ? ['Turning on…', 'warn'] : switching === 'off' ? ['Turning off…', 'warn']
    : reaches ? ['Answering', 'ok'] : d?.tailnet ? ['Through Tailscale', 'ok'] : ['Not reachable', 'bad'];
  return (
    <Card kind="alerts pagecard" id="appDNS">
      {/* The household's state, not only the home network's: with Tailscale's way in, its devices have DNS. */}
      <CardHead title="Your devices' DNS">{d && <span class={'dnsstate ' + tone}>{state}</span>}</CardHead>
      {reading && <Empty>Asking AdGuard Home…</Empty>}
      {!d && !reading && <Empty>Can't check right now: AdGuard Home needs to be running.</Empty>}
      {d && setup && reaches && <DNSSetup d={d} machine={machine} on={on} close={() => setSetup(false)} />}
      {d && !(setup && reaches) && (
        <>
          {switching === 'on' ? (
            <Rows><Row dot="warn" title={`Answering the house from ${machine}`} sub="About 10 seconds." /></Rows>
          ) : reaches ? (
            <div class="dnsaddr">
              <span class="dnsip">{d.lan}</span>
              <CopyButton text={d.lan} copy={on.copy} />
              {on.checkDNS && <button class="small" onClick={() => setSetup(true)}>Set up your devices…</button>}
            </div>
          ) : refused ? (
            <Rows>
              <Row dot="bad" title={<span title={d.relayProblem}>{`${Machine} didn't let the relay answer on port 53`}</span>}
                sub="Use Tailscale below instead."
                end={<button class="small" onClick={() => on.relay!(true)}>Try again</button>} />
            </Rows>
          ) : (
            <Rows>
              <Row dot="bad" title={d.lan ? `Your home network can't reach it at ${d.lan}` : `${Machine} has no home-network address`}
                sub={<>Keep your devices' DNS on <strong>Automatic</strong> for now.
                  {d.engine === 'OrbStack' && !d.relayOn && !relayRow && !namesRow && <> Or turn OrbStack on in System Settings › Privacy & Security › Local Network.</>}</>} />
            </Rows>
          )}
          {reaches && switching !== 'on' && !on.checkDNS && (
            <details class="dnshow">
              <summary>How to set it on each device</summary>
              <ul>
                <li><strong>Your router</strong> (best: once for every device): its DNS server setting, <span class="dnsinline">{d.lan}</span>. Reserve that address for {machine} there too (a DHCP reservation), so it never moves.</li>
                <li><strong>iPhone and iPad:</strong> Settings › Wi-Fi › ⓘ beside your network › Configure DNS › Manual › Add Server › <span class="dnsinline">{d.lan}</span>, and delete the others.</li>
                <li><strong>A Mac:</strong> System Settings › Network › Wi-Fi › Details… › DNS › + › <span class="dnsinline">{d.lan}</span>, and remove the others.</li>
                <li><strong>A Windows PC:</strong> Settings › Network &amp; internet › Wi-Fi or Ethernet › your network › DNS server assignment › Edit › Manual › IPv4 › Preferred DNS <span class="dnsinline">{d.lan}</span>.</li>
              </ul>
            </details>
          )}
          {d.recorded && reaches && <Rows><Row dot="warn" title={`Your devices were set up with ${d.recorded}`} sub={`Point them, or the router, at ${d.lan} instead.`} /></Rows>}
          {namesRow && (
            <Rows kind="dnsnames">
              <Row dot={d.names === 'tailnet' ? 'ok' : undefined}
                title={<>Apps' names on Tailscale <Hover label="i" cls="helptip" tip={`macOS lets only an administrator answer DNS at ${machine}'s address. Devices with Tailscale reach AdGuard Home through ${machine}'s own Tailscale.`} /></>}
                end={d.names !== 'tailnet' && <button class="small" onClick={() => on.namesTailnet!()}>Use Tailscale</button>} />
            </Rows>
          )}
          {relayRow && (
            <Rows kind="dnsrelay">
              <Switch label={`Answer the house from ${machine}`} on={switching ? switching === 'on' : d.relayOn} disabled={!!switching}
                sub={d.relayOn && reaches ? `On, answering at ${d.lan}.` : 'Answers your home network here and passes each lookup to AdGuard Home.'}
                set={(v) => on.relay!(v)} />
            </Rows>
          )}
          <Rows>
            {namesRow && !d.tailnet ? null : d.tailnet ? (
              <Row dot="ok" title={<>Tailscale <span class="dnsinline">{d.tailnet}</span></>}
                end={<CopyButton text={d.tailnet} copy={on.copy} />} />
            ) : (
              <Row title="Away from home too" sub="Block ads on mobile data too, with Tailscale."
                end={on.addApp && <button class="small" onClick={() => on.addApp!(tailnetDNS)}>Set it up</button>} />
            )}
          </Rows>
        </>
      )}
    </Card>
  );
}
