// Analytics' Internet card: how fast the connection is, as Speedtest Tracker last tested it, and each day's usual speed
// over the last 30 days. Only where that app is installed and has tested.
import { useEffect, useState } from 'preact/hooks';
import { go } from '../core';
import { ago } from '../format';
import { Card } from '../parts/Card';
import { Chart } from './Analytics';

/** A speed in bits a second: 480 Mbps, 7.5 Mbps, 1.2 Gbps. */
export function speedText(bits: number): string {
  const m = bits / 1e6;
  return m >= 999.5 ? `${(m / 1000).toFixed(1).replace(/\.0$/, '')} Gbps` : `${m >= 10 ? Math.round(m) : m.toFixed(1).replace(/\.0$/, '')} Mbps`;
}

/** A test well under the usual: less than half of it. */
export const isSlow = (s: netspeed.Speed) => !!s.last && s.last.down < s.usual.down / 2;

const dayText = (ms: number) => new Date(ms).toLocaleDateString([], { month: 'short', day: 'numeric' });

export function InternetCard({ open }: { open?: () => void }) {
  const [speed, setSpeed] = useState<netspeed.Speed | null>(null);
  useEffect(() => {
    let here = true;
    // An older homelab has no such reading, and a phone can be out of reach: no card then, as before the first test.
    const read = () => { Promise.resolve().then(() => go().NetSpeed()).then((s) => { if (here) setSpeed(s); }).catch(() => {}); };
    read();
    const timer = setInterval(read, 10 * 60000);
    return () => { here = false; clearInterval(timer); };
  }, []);
  if (!speed || (!speed.last && !speed.failed)) return null;
  const { last, failed, usual, days } = speed;
  const [n, unit] = last ? speedText(last.down).split(' ') : ['—', ''];
  const at = days.map((d) => new Date(d.day + 'T12:00:00').getTime());
  return (
    <Card kind="antweek" id="antNet">
      <div class="anthead"><h2>{open ? <button type="button" class="antopen" onClick={open}>Internet</button> : 'Internet'}</h2>
        {failed ? <span class="warn">Last test failed {ago(failed)}</span> : <span class="muted">{ago(last!.at)}</span>}</div>
      {last && <>
        <div class={'antfig' + (isSlow(speed) ? ' warn' : '')}>{n}<small> {unit}</small> <span class="muted">down</span></div>
        <div class="antline muted"><span class="antwho">{speedText(last.up)} up · {Math.round(last.ping)} ms · usually {speedText(usual.down)}</span></div>
      </>}
      {days.length > 2 && <Chart values={days.map((d) => d.down)} at={at} kind="net" label="Last 30 days" unit={1e6} mark={speedText} when={dayText} end="" />}
    </Card>
  );
}
