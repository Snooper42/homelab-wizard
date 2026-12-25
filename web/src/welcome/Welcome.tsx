// The first run: the starter picks, then one bar for the homelab's own apps and the picked ones (DEV-10).
import { render } from '../parts/guard';
import { Card } from '../parts/Card';
import { Starters } from '../choose/Choose';
import { Runtime } from '../setup/Host';
import { Icon } from '../Icon';
import { Box, BoxRow } from '../settings/Box';
import { ActionLink } from '../ActionLink';

export type WelcomePhase = 'pick' | 'running' | 'failed' | 'byhand';

export interface WelcomeProps {
  presets: api.Preset[];
  selected: Set<string>;
  toggle: (p: api.Preset) => void;
  /** This computer; its container engine's card shows until the engine answers. */
  host: app.HostInfo | null;
  phase: WelcomePhase;
  /** Why the last start stopped, as the engine said it. */
  reason?: string;
  /** Library and Finances, picked or not: both can be turned on later. */
  uses: { library: boolean; finances: boolean };
  use: (which: 'library' | 'finances') => void;
  /** Apps this machine runs already, outside the homelab, and the sheet that moves them in. */
  here: string[];
  moveIn: () => void;
  start: () => void;
  skip: () => void;
  setup: () => void;
  startRuntime: () => void;
  /** Installs the engine with one click where the machine can (a Mac with Homebrew, DEV-11). */
  installRuntime?: () => Promise<void>;
  open: (url: string) => void;
  /** What this computer has to install itself (Jellyfin on a Mac without Homebrew), with its page. */
  byHand?: { name: string; url: string }[];
}

// The app's own icon over each stage's title.
const mark = <img class="welcomemark" src="icon-192.png" alt="" width="72" height="72" />;

export function Welcome({ presets, selected, toggle, host, phase, reason, uses, use, here, moveIn, start, skip, setup, startRuntime, installRuntime, open, byHand = [] }: WelcomeProps) {
  const engine = !!host && !host.runtimeOK;
  if (phase === 'byhand') {
    return (
      <>
        <div class="header">{mark}<h1>Almost done</h1></div>
        <Card id="welcomeByHand">
          <ul>
            {byHand.map((a) => <li key={a.name}><span>{a.name}<small class="muted">Download it, then open it once</small></span><button class="small" onClick={() => open(a.url)}>Download</button></li>)}
          </ul>
        </Card>
        <div class="actions"><button id="welcomeDone" class="primary" onClick={skip}>Go to Home</button></div>
      </>
    );
  }
  if (phase !== 'pick') {
    return (
      <>
        <div class="header">{mark}<h1>{phase === 'failed' ? 'Something stopped' : 'Getting ready'}</h1></div>
        {phase === 'failed' && <>
          {reason && <Card id="welcomeReason"><p role="alert">{reason}</p></Card>}
          <div class="actions">
            <button id="welcomeRetry" class="primary" onClick={start}>Try again</button>
            <ActionLink id="welcomeSetup" onClick={setup}>Open Setup</ActionLink>
          </div>
        </>}
      </>
    );
  }
  return (
    <>
      <div class="header">
        {mark}
        <h1>Welcome</h1>
        <p class="muted">Pick what to start with.</p>
      </div>
      {engine && <Card id="welcomeRuntime"><Runtime i={host!} start={startRuntime} open={open} install={installRuntime} /></Card>}
      {here.length > 0 && !engine && (
        <div id="welcomeHere" class="boxes"><Box><BoxRow lead={<span class="glyph" style="--tint:var(--tint-orange)"><Icon name="archive" /></span>} name={<strong>{here.length === 1 ? '1 app is' : `${here.length} apps are`} already here</strong>} sub={here.join(', ')}
          end={<button id="welcomeMoveIn" class="small" onClick={moveIn}>Move in</button>} /></Box></div>
      )}
      <div id="welcomeStarters" class="starters"><Starters presets={presets} selected={selected} status={{}} toggle={toggle} /></div>
      {/* Switches, not cards: these come with the app and are only shown or not (the owner, Dec 24: "a toggle, blue, as iOS"). */}
      <div id="welcomeSections" class="boxes" title="Change either later in Settings › General">
        {([['library', 'Library', 'Your media, sorted', 'var(--tint-blue)'], ['finances', 'Finances', 'Bills and budgets', 'var(--tint-green)']] as const).map(([id, name, what, tint]) => (
          <Box key={id}><BoxRow lead={<span class="glyph" style={`--tint:${tint}`}><Icon name={id} /></span>} name={<strong>{name}</strong>} sub={what}
            end={<input id={`use-${id}`} type="checkbox" class="switch" role="switch" aria-label={name} checked={uses[id]} onChange={() => use(id)} />} /></Box>
        ))}
      </div>
      <div class="actions">
        <button id="welcomeStart" class="primary" disabled={engine} title={engine ? `After ${host!.runtime} is running` : ''} onClick={start}>
          Start
        </button>
        <ActionLink id="welcomeSkip" onClick={skip}>Not now</ActionLink>
      </div>
    </>
  );
}

export const mountWelcome = (el: Element, props: WelcomeProps) => render(<Welcome {...props} />, el);
