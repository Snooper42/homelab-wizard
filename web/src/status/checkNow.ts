// Check now: every check of the watchdog's at once (homelab watchdog --now), then Home read again, the apps, this
// computer's disks and the agent with them, so a warning fixed since the last run goes in seconds, not 15 minutes.
// One at a time; its icon turns while it runs. Nothing pops up (the owner, Dec 3): all well says nothing, a problem
// found shows where its warning goes, and checks that couldn't run turn the icon yellow, with why on hover.
import { $, errorText, go, remote } from '../core';
import { healthData, hostData, loadHost, measureStorage } from '../screens/setup';
import { loadStatus, showWatchdog } from '../screens/status';

let checkingNow = false;
let checkFailed = ''; // why the last Check now couldn't run, until one does
// When the disks were last read: by Check now, or every 5 minutes while Home shows (watchDisks).
let disksAt = Date.now();
/** Why it couldn't run, '' when it did (Test everything says it; Home's icon turns yellow). */
export async function checkNow(): Promise<string> {
  if (checkingNow) return '';
  checkingNow = true;
  drawChecking();
  try {
    showWatchdog(await go().CheckNow());
    checkFailed = '';
    disksAt = Date.now();
    // The web page reads Home's apps again; the disks and the agent are the computer window's own.
    await Promise.all([loadStatus(), ...(remote() ? [] : [hostData.load(), healthData.load()])]);
    // What takes each disk too (the owner, Dec 20), after: a walk of the drives can take a minute, so the icon doesn't wait.
    if (!remote()) measureStorage().catch(() => {}); // a failed measure keeps the last one
  } catch (err) {
    checkFailed = errorText(err) || 'The checks couldn’t run';
  } finally {
    checkingNow = false;
    drawChecking();
  }
  return checkFailed;
}
function drawChecking() {
  const b = $('checkNow') as HTMLButtonElement;
  b.disabled = checkingNow;
  b.classList.toggle('checking', checkingNow);
  b.classList.toggle('failed', !checkingNow && !!checkFailed);
  b.title = checkingNow ? 'Checking…' : checkFailed ? `Couldn’t check: ${checkFailed}` : 'Check now';
  b.setAttribute('aria-label', b.title);
}
/** Home's Check now button (once, as Home's screen loads). */
export function wireCheckNow() { $('checkNow').onclick = () => checkNow(); }
// The disks again every 5 minutes while Home shows (on the computer): a disk with room again loses its yellow
// "getting full" without a restart or a visit to Settings (it read them only then, before).
export function watchDisks() {
  disksAt = Date.now();
  setInterval(() => {
    if (remote() || !$('status').classList.contains('active') || Date.now() - disksAt < 5 * 60000) return;
    disksAt = Date.now();
    loadHost().catch(() => {}); // a failed read keeps the last one
  }, 60000);
}
