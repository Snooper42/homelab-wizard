// AdGuard Home's page: ad blocking on, paused until when, or off; and a pause that always ends by itself.
import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../core';
import { Card, CardHead } from '../parts/Card';
import { Row, Rows } from '../parts/Row';
import { AppPageActions } from './types';

const pauses: [number, string, string][] = [[5, '5 min', '5 minutes'], [30, '30 min', '30 minutes'], [60, '1 hour', '1 hour']];
const day = 86_400_000;
const clock = (t: string) => new Date(t).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });

export function AdBlocking({ ads, on }: { ads: core.Blocking | null | 'reading'; on: AppPageActions }) {
  const [busy, setBusy] = useState(false), [wrong, setWrong] = useState('');
  const b = ads === 'reading' ? null : ads, until = b?.until || '';
  // AdGuard Home ends the pause itself: the card asks again once it has, or in a day (a timer too long runs at once).
  useEffect(() => {
    if (!until) return;
    const t = setTimeout(() => on.readAds?.(), Math.min(day, Math.max(0, Date.parse(until) - Date.now()) + 1500));
    return () => clearTimeout(t);
  }, [until]);
  const set = on.pauseAds && ((minutes: number) => {
    setBusy(true);
    setWrong('');
    on.pauseAds!(minutes).catch((e) => setWrong(errorText(e))).finally(() => setBusy(false));
  });
  const settings = on.fix('setting:ADGUARD_PASSWORD');
  const [state, tone] = !b || b.problem ? ['', ''] : b.on ? ['On', 'ok'] : until ? ['Paused', 'warn'] : ['Off', 'bad'];
  const row = ads === 'reading' ? <Row title={<span class="muted">Asking AdGuard Home…</span>} />
    : !b || b.problem === 'silent' ? <Row dot="warn" title="AdGuard Home isn't answering" end={<button class="small" onClick={() => on.readAds?.()}>Try again</button>} />
    : b.problem ? <Row dot="warn" title="AdGuard Home refused the sign-in" end={typeof settings === 'function' && <button class="small" onClick={settings}>Settings</button>} />
    : b.on ? <Row title={set ? 'Pause for' : 'Blocking ads'} end={set && <span class="adsfor">{pauses.map(([m, words, said]) => (
        <button key={m} class="small" disabled={busy} aria-label={`Pause ad blocking for ${said}`} onClick={() => set(m)}>{words}</button>))}</span>} />
    : until ? <Row title={`Back at ${clock(until)}`} end={set && <button class="small" disabled={busy} onClick={() => set(0)}>Turn back on now</button>} />
    : <Row title="Turned off in AdGuard Home" end={set && <button class="small" disabled={busy} onClick={() => set(0)}>Turn on</button>} />;
  return (
    <Card kind="alerts pagecard" id="appAds">
      <CardHead title="Ad blocking">{state && <span class={'adsstate ' + tone} role="status">{state}</span>}</CardHead>
      <Rows>{row}</Rows>
      {wrong && <p class="adswrong" role="alert">{wrong}</p>}
    </Card>
  );
}
