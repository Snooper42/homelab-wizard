import { demoDoor } from '../sections';
import { financesHere, sectionOn } from '../core';
import { render } from '../parts/guard';
import { Hover } from '../parts/Hover';
import { Box, BoxRow } from './Box';

export interface GeneralProps {
  /** The .env settings as last read, by key. */
  values: Record<string, string | undefined>;
  /** A device that only looks (the web page paired without changes): every control locked. */
  readOnly?: boolean;
  /** Whether Appearance is a page here: the computer's own window's, not the web page's. */
  appearance?: boolean;
  /** Whether the menu bar item (the tray icon) starts at login; null where there is none (the web page). */
  atLogin: boolean | null;
  /** "login", or Windows' "sign-in". */
  signIn: string;
  /** "menu bar item" on a Mac, "tray icon" elsewhere. */
  tray: string;
  /** What the tray needs on this system (GNOME's AppIndicator, Windows' hidden icons), when anything. */
  trayNote?: string;
  /** A mirror on another computer (mirror.ts): the Mac it shows, and Disconnect, which opens this computer's own. */
  mirror?: { host: string; forget: () => void } | null;
  /** Opens a page of Settings by its name. */
  open: (page: string) => void;
  /** Saves one setting at once. */
  set: (key: string, value: string) => void;
  setAtLogin: (on: boolean) => void;
  /** Homelab Wizard is switched off in the Mac's Login Items: opens them, and moves over. */
  loginItem?: () => Promise<void>;
  /** Library and Finances on or off, for every device (sections.ts). */
  section: (which: 'library' | 'finances', on: boolean) => void;
}

/** Every time zone the system knows, the one set first if it doesn't know it ("America/New_York" shown "America/New York"). */
export function zones(current: string): string[] {
  const known = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') || [];
  return current && !known.includes(current) ? [current, ...known] : known;
}
export const zoneName = (z: string) => z.replace(/_/g, ' ');

/** A row's name with its ⓘ: how it works on hover or a tap, not under it (the owner, Dec 2). */
const Named = ({ name, tip }: { name: string; tip: string }) => <>{name}<Hover label="i" cls="helptip" tip={tip} /></>;

/** Settings › General: the app-wide basics only (the owner, Dec 19: People, Devices, Automatic care, Alerts and Access
 * each keep their own page, and General repeats none of them). */
export function General(p: GeneralProps) {
  const tz = (p.values.TZ || '').trim();
  const loginWord = `Start at ${p.signIn}`;
  return (
    <div class="genboard">
      {p.mirror && <Box head="This computer" id="genMirror">
        <BoxRow name={p.mirror.host} sub="Mirrored here" end={<button type="button" id="mirrorForget" class="small" onClick={p.mirror.forget}>Disconnect</button>} />
      </Box>}
      <Box id="genBasics">
        <BoxRow name={<Named name="Time zone" tip="The apps' clocks, the nightly jobs and the quiet hours. Apps pick it up when they next start." />}
          end={<select id="genTimeZone" aria-label="Time zone" value={tz} disabled={p.readOnly} onChange={(e) => p.set('TZ', e.currentTarget.value)}>
            {!tz && <option value="">Not set</option>}
            {zones(tz).map((z) => <option key={z} value={z}>{zoneName(z)}</option>)}
          </select>} />
        {p.atLogin !== null && <BoxRow name={<Named name={loginWord} tip={`Opens the ${p.tray} at ${p.signIn}, with alerts and the homelab's state, before the window is.${p.trayNote ? ' ' + p.trayNote : ''}`} />}
          end={<input id="trayAtLogin" type="checkbox" class="switch" role="switch" aria-label={loginWord} checked={p.atLogin} disabled={p.readOnly} onChange={(e) => p.setAtLogin(e.currentTarget.checked)} />} />}
        {/* The owner, Dec 26, on Login Items' black "homelab": "shouldn't the extra ones have dropped off?" */}
        {p.loginItem && <BoxRow name={<Named name="Login Items" tip="Switch Homelab Wizard on in the list that opens. The black “homelab” then leaves it." />}
          sub="Homelab Wizard is off" end={<button type="button" id="loginItemOn" class="small" onClick={p.loginItem}>Turn on…</button>} />}
        {p.appearance !== false && <BoxRow name="Appearance" onOpen={() => p.open('Appearance')} />}
      </Box>
      <Box id="genSections">
        {([['library', 'Library', 'SHOW_LIBRARY', 'Your music, films, shows, books and games, sorted and tidied.'], ['finances', 'Finances', 'SHOW_FINANCES', 'Your bills, budgets and paychecks.']] as const).map(([id, name, key, what]) => (
          <BoxRow key={id} name={<span id={`setting-${key}`}><Named name={name} tip={`${what} Off hides it on every device and rests its work. Nothing in it is deleted.`} /></span>}
            end={<input id={`show-${id}`} type="checkbox" class="switch" role="switch" aria-label={name} checked={sectionOn(id === 'library' ? 'tidy' : id)} disabled={p.readOnly} onChange={(e) => p.section(id, e.currentTarget.checked)} />} />
        ))}
        {/* The owner, Dec 25: "where is the demo data". It was only in the menu beside Finances' Add. */}
        {sectionOn('finances') && financesHere() && !p.readOnly && <BoxRow name={<Named name="Finances demo" tip="A made-up household to look around in. Your own numbers aren't touched." />}
          end={<button type="button" id="tryDemo" class="small" onClick={() => demoDoor.open()}>Try it</button>} />}
      </Box>
    </div>
  );
}

export const mountGeneral = (el: Element, props: GeneralProps | null) => render(props && <General {...props} />, el);
