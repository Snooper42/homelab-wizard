// Home's reading: Status and the cards beside it (the watchdog, a crash, the drives, the machine, savings, usage,
// the pages' answers), asked for as one board (StatusBoard) and drawn card by card as each comes in (status:card);
// a computer from before the board is asked for each alone.
import { errorText, go, notOnPhone, onPhone, remote } from '../core';
import { diskBytes } from '../format';
import { drawFoot } from '../screens/setup';
import { applyAnswers, renderTiles, showCrash, showWatchdog } from '../screens/status';
import { showUsage } from './appUsage';
import { drawStatusPart } from './side';
import { state } from './state';

let boardNo = 0; // the latest board asked for
let machineAt = 0; // when the computer last asked for the machine card
let boardFailed = false; // its Status could not be read
export async function readStatus() {
  const want = ['watchdog', 'crash', 'storage'];
  if (remote() || Date.now() - machineAt > 60000) { machineAt = Date.now(); want.push('machine'); }
  if (!state.savingsHistory.length) want.push('savings');
  if (Date.now() - state.usageAt >= 9000) { state.usageAt = Date.now(); want.push('usage'); }
  const n = ++boardNo;
  state.boardStatus = state.boardAnswers = null;
  boardFailed = false;
  try {
    const st = boardServed
      ? await go().StatusBoard(n, want).catch((e) => {
        if (!notOnPhone(e)) throw e;
        boardServed = false;
        return statusAlone(n, want);
      })
      : await statusAlone(n, want);
    if (n === boardNo) state.boardStatus = st;
    return st;
  } catch (e) {
    if (n === boardNo) boardFailed = true;
    // The cards that ask the runtime were not read: due again next time.
    if (want.includes('usage')) state.usageAt = 0;
    throw e;
  }
}

let boardServed = true;
const singly: Record<string, string> = { watchdog: 'Watchdog', savings: 'SavingsHistory' };
async function statusAlone(n: number, want: string[]) {
  const st = await go().Status();
  for (const name of want.filter((w) => singly[w])) {
    (go() as any)[singly[name]]().then((data) => showCard({ board: n, name, data }), (e) => showCard({ board: n, name, data: null, error: errorText(e) }));
  }
  return st;
}

function showCard(c) {
  // While Status cannot be read only a crash shows (it may say why).
  if (c.board === boardNo && boardFailed && c.name !== 'crash') return;
  const err = c.error ? new Error(c.error) : null;
  const data: any = c.data;
  switch (c.name) {
    case 'watchdog': showWatchdog(err ? null : data); break;
    case 'crash': showCrash(err ? null : data); break;
    case 'savings':
      state.savingsHistory = (!err && data) || [];
      if (state.lastStatus) renderTiles(state.lastStatus);
      break;
    case 'storage': state.lastStorage = err ? null : data; if (state.statusHere === 'analytics') drawStatusPart(); break;
    case 'machine':
      state.phoneMachine = err ? null : data;
      // The web page's foot says what the computer's does: its free space and power, with how it is.
      if (onPhone() && state.phoneMachine?.total) {
        const m = state.phoneMachine;
        drawFoot({ machine: { words: `${diskBytes(m.free)} free${m.power === 'battery' ? ' · on battery' : m.power === 'plugged' ? ' · plugged in' : ''}`, tone: m.low ? 'bad' : m.power === 'battery' ? 'warn' : 'ok' } });
      }
      if (state.lastStatus) renderTiles(state.lastStatus);
      break;
    case 'usage': showUsage((!err && data) || []); break;
    case 'answers':
      if (c.board !== boardNo) return;
      state.boardAnswers = data || {};
      if (state.boardStatus) applyAnswers(state.boardStatus, state.boardAnswers);
  }
}

/** Draws each card as it comes in. Set up once, from screens/status.ts, where it was before. */
export function wireBoard() {
  window.runtime?.EventsOn?.('status:card', showCard);
}
