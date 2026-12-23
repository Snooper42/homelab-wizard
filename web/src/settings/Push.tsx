import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../core';
import { Hover } from '../parts/Hover';
import { render } from '../parts/guard';
import { pushOn, pushProblem, thisDevice, turnPushOff, turnPushOn } from '../phone/push';
import { Box, BoxRow } from './Box';

/** Settings › Alerts on the web page: the homelab's alerts on this very device. */
export function Push() {
  const [on, setOn] = useState<boolean | null>(null), [busy, setBusy] = useState(false), [bad, setBad] = useState('');
  const problem = pushProblem();
  const read = () => pushOn().then(setOn, () => setOn(false));
  useEffect(() => { void read(); }, []);
  const flip = async (want: boolean) => {
    setBusy(true); setBad('');
    try { await (want ? turnPushOn() : turnPushOff()); } catch (e) { setBad(errorText(e)); }
    await read();
    setBusy(false);
  };
  const tip = problem?.how || 'The alerts come here even while the page is closed. They pass through Apple’s, Google’s or Mozilla’s servers encrypted, so only this device can read them.';
  return (
    <Box head={'On ' + thisDevice()}>
      <BoxRow name={<>Notifications<Hover label="i" cls="helptip" tip={tip} /></>} sub={problem ? problem.say : bad ? <span class="bad">{bad}</span> : undefined}
        end={<input type="checkbox" class="switch" role="switch" aria-label={'Notifications on ' + thisDevice()} checked={!!on} disabled={!!problem || on === null || busy}
          onChange={(e) => { void flip(e.currentTarget.checked); }} />} />
    </Box>
  );
}

export const mountPush = (el: Element, show: boolean) => render(show && <Push />, el);
