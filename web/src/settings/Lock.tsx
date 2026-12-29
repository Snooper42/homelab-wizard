import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../core';
import { Hover } from '../parts/Hover';
import { thisDevice } from '../phone/push';
import { Box, BoxRow } from './Box';

declare global {
  interface Window {
    /** companion.js: this device's own lock, which the homelab holds it to. */
    phoneLock?: { on(): boolean; sure(): boolean; problem(): Promise<string>; turnOn(): Promise<void>; turnOff(): Promise<void> };
  }
}

const tip = 'Asked as the page opens, a minute after you leave it, and before a change. Can’t unlock? Remove this device on the computer and pair it again.';
const name = { 'this iPhone': 'Lock with Face ID', 'this iPad': 'Lock with Face ID or Touch ID' } as Record<string, string>;

// The passkey wasn't saved: cancelled, or by a password app that couldn't (Proton Pass, signed out: the owner's iPad,
// Dec 24). The browser doesn't say which, and only the pop-up can pick another app.
const refused = () => (name[thisDevice()] ? 'Not saved. Pick Passwords in the pop-up.' : 'Not saved');

/** Settings › Devices on the web page: this device's own lock. */
export function Lock() {
  const lock = window.phoneLock!;
  const [on, setOn] = useState(lock.on()), [busy, setBusy] = useState(false), [bad, setBad] = useState(''), [problem, setProblem] = useState<string | null>(null);
  useEffect(() => { void lock.problem().then(setProblem); }, []);
  const flip = async (want: boolean) => {
    setBusy(true); setBad('');
    try { await (want ? lock.turnOn() : lock.turnOff()); } catch (e) { const n = (e as Error)?.name; if (n !== 'Away') setBad(n === 'NotAllowedError' ? refused() : errorText(e)); }
    setOn(lock.on());
    setBusy(false);
  };
  return (
    <Box head={'On ' + thisDevice()}>
      <BoxRow name={<>{name[thisDevice()] || 'Lock this page'}<Hover label="i" cls="helptip" tip={tip} /></>} sub={problem && !on ? problem : bad ? <span class="bad">{bad}</span> : on && !lock.sure() ? 'Turn off and on again' : undefined}
        end={<input type="checkbox" class="switch" role="switch" aria-label={'Lock ' + thisDevice()} checked={on} disabled={busy || problem === null || (!!problem && !on)}
          onChange={(e) => { void flip(e.currentTarget.checked); }} />} />
    </Box>
  );
}
