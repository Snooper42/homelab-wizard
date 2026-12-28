// The first run: the starter picks, then one bar for the homelab's own apps and the picked ones (DEV-10).
import { render } from '../parts/guard';
import { Card } from '../parts/Card';
import { Starters } from '../choose/Choose';
import { Runtime } from '../setup/Host';
import { Icon } from '../Icon';
import { MissingFolders } from '../backups/MissingFolders';
import { Box, BoxRow } from '../settings/Box';
import { ActionLink } from '../ActionLink';

export type WelcomePhase = 'pick' | 'running' | 'failed' | 'byhand' | 'restore' | 'restored';

/** A homelab brought back from its backups: the folder, and what it still needs. */
export interface RestoreForm {
  from: string;
  passphrase: string;
  /** Every file is back already (one that stopped halfway): no passphrase. */
  restored: boolean;
  /** The folders it waits for, which this computer doesn't have. */
  missing: move.Folder[];
  /** The bar is its, not a first start's. */
  running?: boolean;
  /** One stopped halfway here, so the Welcome offers to carry on. */
  left: boolean;
  /** What lives on its own drive and isn't here: photos, books. */
  notBack: string[];
}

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
  /** Restore from a backup; none where only the computer itself can (rule 6). */
  restore: null | (RestoreForm & { show: () => void; back: () => void; choose: () => void; type: (passphrase: string) => void; run: () => void; folder: (key: string) => void });
  /** What this computer has to install itself (Jellyfin on a Mac without Homebrew), with its page. */
  byHand?: { name: string; url: string }[];
}

// The app's own icon over each stage's title.
const mark = <img class="welcomemark" src="icon-192.png" alt="" width="72" height="72" />;

export function Welcome({ presets, selected, toggle, host, phase, reason, uses, use, here, moveIn, start, skip, setup, startRuntime, installRuntime, open, restore, byHand = [] }: WelcomeProps) {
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
  if (phase === 'restore' && restore) return <Restoring r={restore} reason={reason} />;
  if (phase === 'restored') {
    return (
      <>
        <div class="header">{mark}<h1>Your homelab is back</h1></div>
        {!!restore?.notBack.length && <div id="welcomeNotBack" class="boxes"><Box>
          {restore.notBack.map((name) => <BoxRow key={name} name={<strong>{name}</strong>} sub="On its own drive: plug it in, or restore it in Duplicati" />)}
        </Box></div>}
        <div class="actions"><button id="welcomeDone" class="primary" onClick={skip}>Go to Home</button></div>
      </>
    );
  }
  if (phase !== 'pick') {
    return (
      <>
        <div class="header">{mark}<h1>{phase === 'failed' ? 'Something stopped' : restore?.running ? 'Restoring' : 'Getting ready'}</h1></div>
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
      {restore?.left && !engine && (
        <div id="welcomeLeft" class="boxes"><Box><BoxRow lead={<span class="glyph" style="--tint:var(--tint-orange)"><Icon name="archive" /></span>} name={<strong>Your restore stopped halfway</strong>} sub={restore.from}
          end={<button id="welcomeCarryOn" class="small" onClick={restore.show}>Carry on</button>} /></Box></div>
      )}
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
      {restore && !engine && !restore.left && <p id="welcomeRestore" class="muted">Had a homelab before? <ActionLink onClick={restore.show}>Restore it from a backup</ActionLink></p>}
    </>
  );
}

type Restore = NonNullable<WelcomeProps['restore']>;

// The backups' folder and their passphrase, on one small card; what went wrong stays under it, everything typed kept.
function Restoring({ r, reason }: { r: Restore; reason?: string }) {
  const ready = !!r.from && (r.restored || !!r.passphrase);
  return (
    <>
      <div class="header">{mark}<h1>Restore from a backup</h1></div>
      <form id="restoreForm" class="boxes" onSubmit={(e) => { e.preventDefault(); if (ready) r.run(); }}>
        <Box>
          <BoxRow name={<strong>Backup folder</strong>} sub={<span id="restoreFrom" title={r.from}>{r.from || 'On your backup drive, or in your cloud drive'}</span>}
            end={<button type="button" id="restoreChoose" class="small" onClick={r.choose}>{r.from ? 'Change…' : 'Choose…'}</button>} />
          {!r.restored && <BoxRow name={<label for="restorePass"><strong>Secrets passphrase</strong></label>} sub="On your recovery kit, or in Vaultwarden"
            end={<input id="restorePass" type="password" autocomplete="off" value={r.passphrase} onInput={(e) => r.type(e.currentTarget.value)} />} />}
        </Box>
        <MissingFolders folders={r.missing} choose={r.folder} />
        {reason && <p id="restoreReason" role="alert">{reason}</p>}
        <div class="actions">
          <button type="submit" id="restoreStart" class="primary" disabled={!ready}>{r.restored ? 'Carry on' : 'Restore'}</button>
          <ActionLink id="restoreBack" onClick={r.back}>Back</ActionLink>
        </div>
      </form>
    </>
  );
}

export const mountWelcome = (el: Element, props: WelcomeProps) => render(<Welcome {...props} />, el);
