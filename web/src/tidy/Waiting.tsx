// Library while its drive can't be read yet: macOS asks whether Homelab Wizard may use it, and holds everything until
// someone answers (the owner, Dec 25: updated from an iPhone away from home, and Library was a blank page).
import { useEffect, useState } from 'preact/hooks';
import { thisMachine } from '../core';
import { Card } from '../parts/Card';

/** A drive only waking up is there within this. */
const WAKES_MS = 9000;

export function Waiting({ drive }: { drive: string }) {
  const [long, setLong] = useState(false);
  useEffect(() => { const t = setTimeout(() => setLong(true), WAKES_MS); return () => clearTimeout(t); }, []);
  const mac = /Mac/.test(thisMachine);
  return (
    <Card kind="notice" id="tidyWaiting" role="status">
      <strong>{mac && long ? 'Click Allow on your Mac' : `Waiting for the ${drive} drive…`}</strong>
      <span class="muted">{mac ? (long ? `Your Mac is asking whether Homelab Wizard may use the ${drive} drive. Library opens by itself after that.` : 'If your Mac asks to use it, click Allow there.') : 'Library opens by itself once it can be read.'}</span>
    </Card>
  );
}
