import { render } from '../parts/guard';
import { Sheet } from '../parts/Sheet';
import { asApp, hasScreen, isMac, mod, onPhone, sectionOn } from '../core';

/** One line: its keys (pressed together, or each alone where there are more), and what it does. */
type Line = [keys: string[], what: string];

const names: Record<string, string> = {
  choose: 'Find an app', status: 'Home', backups: 'Backups', setup: 'Setup', settings: 'Settings', finances: 'Finances', tidy: 'Library',
};

/** What each screen adds to the shortcuts that work everywhere. */
function here(screen: string): Line[] {
  switch (screen) {
    case 'status':
      return [
        [['a–z'], 'Start typing an app’s name to show only the apps that match; Escape shows them all again'],
        [['↑', '↓'], 'In an app’s or a group’s menu, the item above or below'],
      ];
    case 'settings':
      return [[[mod + 'F'], 'Search the settings']];
    case 'finances':
      return [
        [['←', '→'], 'On the calendar, the day before or after'],
        [['↑', '↓'], 'The week before or after'],
        [['Page Up', 'Page Down'], 'The month before or after'],
        [['Home', 'End'], 'The week’s first or last day'],
        [['T'], 'On the calendar, today'],
        [[mod + 'F'], 'In Transactions, search them'],
        [[mod + 'A'], 'In Transactions, after Select, every transaction shown; Escape stops selecting'],
      ];
    default:
      return [];
  }
}

function everywhere(): Line[] {
  const lines: Line[] = [
    [['?'], 'These shortcuts'],
    [[mod + 'K'], 'The command palette: an app, a screen or a command by name'],
    [['='], 'The calculator'],
    [isMac ? ['⌘[', '⌘]'] : ['Alt+←', 'Alt+→'], 'Back to the screen before, or Forward again; a two-finger swipe right or left on a trackpad does the same'],
    [isMac ? ['⌘R'] : ['Ctrl+R', 'F5'], 'Check the screen again'],
    [[mod + '+', mod + '−', mod + '0'], 'Bigger text, smaller, or the usual size'],
    [[isMac ? '⌘⇧H' : 'Ctrl+Shift+H'], 'Hide every amount, or show them again'],
    [[mod + 'Z'], 'Undo a stop or a delete, while its note shows'],
    [isMac ? ['Shift+F10'] : ['Shift+F10', 'Menu key'], 'The menu of what has the focus: a screen in the sidebar, an app’s row, a group’s heading'],
    [['Escape'], 'Close a menu or a sheet'],
  ];
  if (!isMac) lines.push([['F1'], 'The guide']);
  return lines;
}

/** The screens and their numbers; on the web page, those it has. */
const screens = (): Line[] => ([
  [[mod + '1'], 'Choose apps', 'choose'], [[mod + '2'], 'Home', 'status'], [[mod + '3'], 'Backups', 'backups'], [[mod + '4'], 'Setup', 'setup'],
  [[mod + ','], 'Settings', 'settings'], [[mod + '6'], 'Finances', 'finances'], [[mod + '7'], 'Library', 'tidy'],
] as [string[], string, string][]).filter(([, , id]) => sectionOn(id)).filter(([, , id]) => !onPhone() || hasScreen(id)).map(([keys, what]) => [keys, what]);

function Table({ lines }: { lines: Line[] }) {
  return (
    <table class="keys">
      <tbody>
        {lines.map(([keys, what]) => (
          <tr key={what}>
            <th scope="row">{keys.map((k, i) => <>{i > 0 && ' '}<kbd>{k}</kbd></>)}</th>
            <td>{what}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Shortcuts({ screen }: { screen: string }) {
  const mine = here(screen);
  return (
    <Sheet id="keysSheet" titleId="keysTitle">
      <h2 id="keysTitle">Keyboard shortcuts</h2>
      {mine.length > 0 && <><h3>On {names[screen]}</h3><Table lines={mine} /></>}
      <h3>Everywhere</h3>
      <Table lines={everywhere()} />
      <h3>The screens</h3>
      <Table lines={screens()} />
      <div class="actions"><button class="small" onClick={closeShortcuts}>Close</button></div>
    </Sheet>
  );
}

let el: HTMLElement | null = null;
const sheet = () => el?.querySelector<HTMLElement>('#keysSheet') || null;

/** Opens the sheet for the screen shown; false where it does not open (a phone's width, a wall screen, a sheet or the palette open). */
export function openShortcuts(): boolean {
  const html = document.documentElement.classList;
  if (!asApp() || html.contains('kiosk') || html.contains('sheet-open') || html.contains('palette-open')) return false;
  el ||= document.getElementById('keys');
  if (!el) return false;
  const screen = document.querySelector('.screen.active')?.id || '';
  render(<Shortcuts screen={screen} />, el);
  // An open menu (a row's, a group's) closes, as a press elsewhere closes it.
  document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  sheet()!.hidden = false;
  return true;
}

export function closeShortcuts() {
  const s = sheet();
  if (s) s.hidden = true;
}
