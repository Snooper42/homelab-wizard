// Opening an app that is asleep (internal/asleep) wakes it first: a small sheet says so, then its page opens. A phone
// or a browser opens a page only at a tap, so there the sheet ends with Open.
import { h } from 'preact';
import { $, errorText, onPhone } from '../core';
import { inTurn } from '../job/queue';
import { loadStatus } from '../screens/status';
import { Buttons, mountSheet, type SheetButton } from '../sheets/Sheet';
import { state } from './state';

/** The app asleep whose page url is: under its own address, or this computer's. */
export function asleepAt(url: string, apps: api.AppStatus[]): api.AppStatus | undefined {
  const under = (base?: string) => !!base && (url === base || url.startsWith(base.replace(/\/$/, '') + '/'));
  return apps.find((a) => a.asleep && (under(a.address && 'https://' + a.address) || under(a.url)));
}

let turn = 0;
async function wake(a: api.AppStatus, url: string, open: (url: string) => unknown) {
  const box = $('wakePanel'), mine = ++turn;
  const close = () => { box.hidden = true; if (turn === mine) turn++; };
  const draw = (title: string, said: string, buttons: SheetButton[]) => {
    $('wakeTitle').textContent = title;
    $('wakeSaid').textContent = said;
    $('wakeSaid').hidden = !said;
    mountSheet($('wakeActions'), h(Buttons, { buttons, key: title }));
  };
  draw(`Waking ${a.name}…`, 'It opens in a moment', [{ label: 'Cancel', onClick: close }]);
  box.hidden = false;
  let failed = '';
  try { await inTurn(`Waking ${a.name}`, () => window.go.main.App.AppAction(a.id, 'wake')); } catch (e) { failed = errorText(e); }
  void loadStatus();
  if (turn !== mine) return; // closed, or another one opened: it is awake all the same
  if (failed) return draw(`${a.name} didn’t wake`, failed, [{ label: 'Close', onClick: close }, { label: 'Try again', primary: true, onClick: () => { void wake(a, url, open); } }]);
  if (!onPhone()) { close(); await open(url); return; }
  draw(`${a.name} is awake`, '', [{ label: 'Close', onClick: close }, { label: 'Open', primary: true, onClick: () => { close(); open(url); } }]);
}

/** Every Open in the app goes through here. */
export function wireWake() {
  const app = window.go?.main?.App, open = app?.Open;
  if (!open) return;
  app.Open = async (url: string) => {
    const a = asleepAt(url, state.lastStatus?.apps || []);
    if (a) await wake(a, url, open); else await open(url);
  };
}
