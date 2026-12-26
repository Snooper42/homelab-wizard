import { render } from './guard';
import { ActionLink } from '../ActionLink';

export interface FootProps {
  system: string;
  version: string;
  /** The computer in a few words ("412 GB free", and "· on battery" when it is) and how it is, once Setup has read it; until then, and
   *  where it can't be read, the system and version stand in. They're in its tooltip either way. */
  machine?: { words: string; tone: 'ok' | 'warn' | 'bad' } | null;
  /** A mirror of another computer's homelab (mirror.ts): its name, and whether it answers (null until it's known).
   *  It stands where the computer's own words would: "Mac mini · connected". */
  mirror?: { host: string; up: boolean | null } | null;
  /** ready: an update waits, its line hidden by Later; finishing: it goes in place. */
  update: '' | 'ready' | 'finishing';
  /** Shows the update line again. */
  openSetup: () => void;
}

export function Foot({ system, version, machine, mirror, update, openSetup }: FootProps) {
  const about = [system, version].filter(Boolean).join(' · ');
  return (
    <>
      {mirror
        ? <span class="machine" id="footMirror" title={about || undefined}>
            <span class={'dot ' + (mirror.up === false ? 'bad' : mirror.up ? 'ok' : 'off')} aria-hidden="true" />
            <span class="part">{mirror.host + (mirror.up === false ? ' · not connected' : mirror.up ? ' · connected' : '')}</span>
          </span>
        : machine?.words
        ? <span class="machine" title={about || undefined}><span class={'dot ' + machine.tone} aria-hidden="true" /><span class="part">{machine.words}</span></span>
        /* Each part kept whole: a long Windows name wraps before the version, not inside it. */
        : (system || version) && <><span class="part">{system}</span> · <span class="part">{version}</span></>}
      {update && (
        <ActionLink id="footUpdate" cls="update" title={update === 'ready' ? 'Show the update' : 'The line at the top follows it'} onClick={openSetup}>
          {update === 'ready' ? '● Update ready' : '● Updating…'}
        </ActionLink>
      )}
    </>
  );
}

export function mountFoot(el: Element, props: FootProps) { render(<Foot {...props} />, el); }
