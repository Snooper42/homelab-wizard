// The small controls an app's page and its cards share: a Copy button and a switch row.
import { useState } from 'preact/hooks';
import { Icon } from '../Icon';
import { Row } from '../parts/Row';

/** How long a copy says ✓ Copied (DEV-07). */
export const copiedFor = 2000;

/** Copy, saying it was copied for a moment. */
export function CopyButton({ text, copy }: { text: string; copy: (t: string) => Promise<string> }) {
  const [said, setSaid] = useState('');
  return (
    <button class="small" onClick={() => copy(text).then((s) => { setSaid(s); setTimeout(() => setSaid(''), copiedFor); }, () => {})}>
      {said ? <><Icon name="check" />Copied</> : 'Copy'}
    </button>
  );
}

/** One of its settings as a switch, with what it means beneath. */
export function Switch({ label, sub, on, disabled, set }: { label: string; sub?: string; on: boolean; disabled: boolean; set: (on: boolean) => void }) {
  return (
    <Row title={label} sub={sub}
      end={<>
        <input type="checkbox" class="switch change" role="switch" aria-label={label} checked={on} disabled={disabled} onChange={(e) => set(e.currentTarget.checked)} />
        {/* A phone that may only look sees the setting, not the switch. */}
        <span class="switchstate muted">{on ? 'On' : 'Off'}</span>
      </>} />
  );
}
