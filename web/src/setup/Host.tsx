import { type ComponentChildren } from 'preact';
import { render } from '../parts/guard';
import { useEffect, useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { CardHead } from '../parts/Card';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { dateTimeText } from '../format';

/** What the update check says beside the version; error when it could not check. */
export interface UpgradeLine {
  error?: string;
  behind: number;
  /** The last update got its files, but stopped before the apps started on them. */
  unfinished?: boolean;
  appCommit?: string;
  previous?: upgrade.Point | null;
}

export interface HostActions {
  background: () => Promise<app.BackgroundJob[]>;
  /** Where the system lists the background jobs, in its own words. */
  whereBackground: () => string;
  jobsOff: () => void;
  setTrayAtLogin: (on: boolean) => Promise<void>;
  setMenuEntry: (on: boolean) => Promise<void>;
  chooseRoot: () => void;
  /** homelab upgrade --back. */
  goBack: () => Promise<void>;
}

export interface HostProps {
  i: app.HostInfo;
  /** Whether the menu bar item starts at login; null where there is none. */
  atLogin: boolean | null;
  menu: app.MenuEntry | null;
  upgrade: UpgradeLine | null;
  on: HostActions;
  /** Read from another device (the web page): what only the computer's own window does (its jobs, Change… the folder) is left out. */
  remote?: boolean;
}

/** One fact about the machine: what it is, and its value. */
function Fact({ k, children }: { k: string; children: ComponentChildren }) {
  return <div><dt>{k}</dt><dd>{children}</dd></div>;
}

/** The scheduled jobs: how many run, in two or three words; each one, and turning them off, a click away (Show). */
function Background({ on }: { on: HostActions }) {
  const [jobs, setJobs] = useState<app.BackgroundJob[] | null>(null);
  const [open, setOpen] = useState(false);
  useEffect(() => { on.background().then(setJobs, () => setJobs([])); }, []);
  const n = (jobs || []).filter((j) => j.installed && j.label !== 'tray').length;
  const tip = `They start the apps after a restart, back them up at night, and check on them. ${on.whereBackground()}`;
  return (
    <>
      <span id="bgState" class={jobs && !n ? 'warn' : ''}>{!jobs ? '…' : n ? `Running · ${n} ${n === 1 ? 'job' : 'jobs'}` : 'Off'}</span>
      <Hover label="i" cls="helptip" tip={tip} />
      {!!jobs?.length && <>{' '}<ActionLink id="bgToggle" cls="small" onClick={() => setOpen(!open)}>{open ? 'Hide' : 'Show'}</ActionLink></>}
      <div id="bgList" class="bglist" hidden={!open}>
        {open && jobs && <>
          <Rows>
            {jobs.map((j) => <Row key={j.label} dot={j.installed ? 'ok' : ''} title={j.name} sub={j.what} when={j.installed ? j.when : 'not installed'} whenTitle={j.label} />)}
          </Rows>
          {n > 0 && (
            <button id="bgOff" class="small" title="The apps keep running, but nothing starts them after a restart, backs them up at night, or watches them. Setup offers to put the jobs back." onClick={on.jobsOff}>Turn the scheduled jobs off</button>
          )}
        </>}
      </div>
    </>
  );
}

/** A setting with a button that flips it: what it is now, and the change. */
function Flip({ id, on, yes, no, turnOn, turnOff, set }: { id: string; on: boolean; yes: string; no: string; turnOn: string; turnOff: string; set: (on: boolean) => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  return (
    <>
      {on ? <span class="muted">{yes}</span> : <span class="muted">{no}</span>}{' '}
      <button class="small" id={id} disabled={busy} onClick={async () => { setBusy(true); await set(!on); setBusy(false); }}>{on ? turnOff : turnOn}</button>
    </>
  );
}

/** Roll back: the homelab files as they were before the last update. The first click asks, the second goes. */
function RollBack({ p, go }: { p: upgrade.Point; go: () => Promise<void> }) {
  const [sure, setSure] = useState(false);
  const click = () => { if (!sure) { setSure(true); return; } setSure(false); go(); };
  return (
    <>
      {sure && <button type="button" class="small" onClick={() => setSure(false)}>Cancel</button>}
      <button type="button" id="upgradeBack" class={'small' + (sure ? ' danger' : '')} onClick={click}>{sure ? `Roll back to ${p.version}` : 'Roll back…'}</button>
    </>
  );
}

export interface VersionProps {
  i: app.HostInfo;
  upgrade: UpgradeLine | null;
  goBack: () => Promise<void>;
  /** The web page's: an update waiting, and Update (none on a device that only looks, or when it asks for a password there). */
  update?: { version: string; busy: boolean; drive?: string; go?: () => void };
  /** What the last update brought; none before the first. */
  news?: { version: string; open: () => void };
}

/** Settings › This Mac › Updates, its first rows, as Software Update has them: the app with its icon, the version it has
 * or the one that's ready, and Update; then Roll back. The build is on hover. */
export function Version({ i, upgrade: u, goBack, update: w, news }: VersionProps) {
  const state = !u ? null : u.error ? <span title={u.error}>Couldn’t check</span>
    : u.behind ? `${u.behind} new change${u.behind === 1 ? '' : 's'}`
      : u.unfinished ? <span class="warn">Not finished</span> : 'Up to date';
  const p = u?.previous, number = <span id="versionNumber">{i.version}</span>;
  return (
    <Rows>
      <Row lead={<img class="wizardmark" src="icon-180.png" alt="" width="44" height="44" />}
        title={<>Homelab Wizard{u?.appCommit && <Hover label="i" cls="helptip" tip={`Build ${u.appCommit.slice(0, 7)}`} />}</>}
        sub={<span id="versionInfo">{w
          ? <><span id="upgradeState" class="wizardnew">{w.busy ? 'Updating…' : w.version ? `${w.version} is ready` : 'Update ready'}</span><span class="wizardhas">You have {number}</span></>
          : <>Version {number}{state && <span id="upgradeState"> · {state}</span>}</>}</span>}
        end={w?.go && <button type="button" class="primary small" id="updateWizard" disabled={w.busy} onClick={w.go}>Update</button>} />
      {/* Pressed from away, its drive waits for someone at the Mac, and Library with it. */}
      {w?.go && w.drive && <Row>{<span class="muted">{`Then click Allow on your Mac, for the ${w.drive} drive`}</span>}</Row>}
      {news && <Row title="What’s new" end={<button type="button" id="showWhatsNew" class="small" onClick={news.open}>Show</button>} />}
      {p && <Row title={<>Roll back<Hover label="i" cls="helptip" tip={`To ${p.version} (${p.commit.slice(0, 7)}): the homelab files as they were before the update of ${dateTimeText(new Date(p.when))}. Settings and data stay.`} /></>}
        end={<RollBack p={p} go={goBack} />} />}
    </Rows>
  );
}

/** The machine card. */
export function Host({ i, menu, on, remote }: HostProps) {
  return (
    <>
      <Fact k="Machine">
        {i.supported ? (i.osVersion || i.os) : `${i.osVersion || i.os} (not supported)`}
        {(i.model || i.machine) && <span class="muted">{' · ' + (i.model || i.machine)}</span>}
      </Fact>
      <Fact k="Container runtime">
        {i.runtimeOK ? <><span class="dot ok" />{i.runtimeFound || i.runtime}</> : <span class="bad">{`${i.runtime} is not ready: ${i.runtimeHint}`}</span>}
      </Fact>
      {!remote && <Fact k="Background jobs"><Background on={on} /></Fact>}
      {menu?.available && (
        <Fact k="App menu">
          <Flip id="menuEntry" on={menu.added} yes="in the app menu" no="opened from its file" turnOn="Add to the app menu" turnOff="Remove" set={on.setMenuEntry} />
        </Fact>
      )}
      {/* A phone or browser isn't told the folder: no row, not an empty one. */}
      {!(remote && i.rootOK && !i.root) && <Fact k="Homelab folder">
        {i.rootOK ? i.root : <span class="bad">{i.kit ? 'not set up yet' : 'not found'}</span>}{' '}
        {!remote && <ActionLink cls="small" title="Choose the folder with compose.yaml" onClick={on.chooseRoot}>{i.rootOK ? 'Change…' : 'Choose…'}</ActionLink>}
      </Fact>}
    </>
  );
}

export interface RuntimeProps {
  i: app.HostInfo;
  start: () => void;
  open: (url: string) => void;
  /** Installs the runtime with one click, where the machine can (a Mac with Homebrew: i.brew). */
  install?: () => Promise<void>;
}

/** When an account starts its session, in the system's own word: Windows signs in, the others log in. */
export const signIn = (os: string) => (os.startsWith('Windows') ? 'sign-in' : 'login');

/** The container runtime, walked through: download it, open it, and this screen notices on its own once it answers. */
export function Runtime({ i, start, open, install }: RuntimeProps) {
  const [installing, setInstalling] = useState(false);
  const oneClick = async () => { setInstalling(true); try { await install!(); } finally { setInstalling(false); } };
  // On Linux the engine is a system service: started, not opened, and
  // installed from the system's packages rather than downloaded.
  const service = (i.os || '').startsWith('Linux');
  // SteamOS's own folders take no install: the homelab sets Docker up in
  // the home folder itself (Set up Docker for me, a step of the checklist).
  const steamos = i.os === 'SteamOS';
  const moves = 'Moves on by itself.';
  return (
    <>
      <CardHead title={i.runtimeInstalled ? `Start ${i.runtime}` : `Install ${i.runtime}`} />
      {i.runtimeInstalled ? <>
        <p>{service ? `Starts now and at every boot. Asks for your password once.`
          : `Accept what it asks, then turn on starting at ${signIn(i.os)} in its settings.`}</p>
        <div class="actions"><button id="startRuntime" class="primary" onClick={start}>{`${service ? 'Start' : 'Open'} ${i.runtime}`}</button><span class="muted">{moves}</span></div>
      </> : steamos ? <>
        <p>{`SteamOS's own folders take no install, so the homelab sets up ${i.runtime} in your home folder, run as you, and it stays across SteamOS updates.`}</p>
        <ol><li>Start your homelab below.</li><li>Then press <strong>Set up Docker for me</strong> in the steps that follow; it asks for your password once.</li></ol>
        <div class="actions"><span class="muted">{moves}</span></div>
      </> : service ? <>
        <ol><li>{`Install ${i.runtime} and its compose plugin from your system's packages (the guide has the commands).`}</li><li>Add yourself to the docker group, then log out and back in.</li></ol>
        <div class="actions">{i.runtimeDownload && <button id="getRuntime" class="primary" onClick={() => open(i.runtimeDownload!)}>Open the install guide</button>}<span class="muted">{moves}</span></div>
      </> : i.brew && install ? <>
        <p>{`The engine every app runs in. Installs with Homebrew.`}</p>
        <div class="actions">
          <button id="installRuntime" class="primary" disabled={installing} onClick={oneClick}>{installing ? 'Installing…' : `Install ${i.runtime}`}</button>
          {i.runtimeDownload && <ActionLink id="getRuntime" onClick={() => open(i.runtimeDownload!)}>Download instead</ActionLink>}
        </div>
      </> : <>
        <ol><li>{`Download ${i.runtime}, the engine every app runs in.`}</li><li>{(i.os || '').startsWith('macOS') ? 'Open the downloaded file and drag it to Applications.' : 'Run the downloaded installer.'}</li><li>Open it once and accept what it asks.</li></ol>
        <div class="actions">{i.runtimeDownload && <button id="getRuntime" class="primary" onClick={() => open(i.runtimeDownload!)}>{`Download ${i.runtime}`}</button>}<span class="muted">{/* The web page isn't told the command (app/host.go). */}{i.runtimeHint ? `Or in Terminal: ${i.runtimeHint}. ${moves}` : moves}</span></div>
      </>}
    </>
  );
}

/** No homelab folder yet: a build that carries the homelab files makes one. */
export function NewHomelab({ i, create, choose, other }: { i: app.HostInfo; create: () => Promise<void>; choose: () => void; other?: () => void }) {
  const [busy, setBusy] = useState(false);
  const go = async () => { setBusy(true); try { await create(); } catch { setBusy(false); } };
  return (
    <>
      <CardHead title="Start your homelab" />
      <p>{`Homelab Wizard makes the folder everything lives in, at ${i.newRoot}, with the apps' settings and guides. Your photos, media, and backups can live elsewhere; Settings says where.`}</p>
      <div class="actions">
        <button id="createHomelab" class="primary" disabled={busy} onClick={go}>{busy ? 'Setting it up…' : 'Set it up for me'}</button>
        <span class="muted">Already have one? <ActionLink onClick={choose}>Choose it</ActionLink>{other && <> · <ActionLink id="openMirror" onClick={other}>On another computer…</ActionLink></>}</span>
      </div>
    </>
  );
}

export const mountHost = (el: Element, props: HostProps) => render(<Host {...props} />, el);
export const mountVersion = (el: Element, props: VersionProps | null) => render(props && <Version {...props} />, el);
export const mountRuntime = (el: Element, props: RuntimeProps) => render(<Runtime {...props} />, el);
export const mountNewHomelab = (el: Element, props: { i: app.HostInfo; create: () => Promise<void>; choose: () => void; other?: () => void }) => render(<NewHomelab {...props} />, el);
