// Send a report (Home's More… menu, on the web page): a diagnostics report to share (Mail, Messages) with a helper. It
// takes a minute or more, so a button beside the menu says how long it has taken; and Safari opens its share sheet only straight from a tap: made, the button is Share the report, for the next
// tap (the owner, Dec 23: it stayed on Making the report…).
import { $, go, showError } from '../core';

const words = 'My homelab needs a look. The report has every password and token removed.';
const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;

interface Made { file: File; helper: string }
let made: Made | null = null;

/** The button beside the menu: there while one is made or waits to be shared, gone when text is ''. */
function shows(text: string, ready = false, busy = false) {
  const btn = $('phoneReport');
  btn.hidden = !text;
  $('sendReport').disabled = !!text;
  btn.textContent = text;
  btn.disabled = busy;
  btn.classList.toggle('tint', ready);
}

function save({ file, helper }: Made) {
  const a = $('reportDownload');
  a.href = URL.createObjectURL(file);
  a.download = file.name;
  a.click();
  if (helper) location.href = `mailto:${encodeURIComponent(helper)}?subject=${encodeURIComponent('Homelab report')}&body=${encodeURIComponent(words + ' The file is attached.')}`;
}

async function share(m: Made) {
  try {
    if (navigator.canShare?.({ files: [m.file] })) await navigator.share({ files: [m.file], title: 'Homelab report', text: words });
    else save(m);
  } catch (e) {
    // Closed without sharing: it's still there to share.
    if ((e as Error)?.name === 'AbortError') return;
    save(m);
  }
  made = null;
  shows('');
}

export async function makeReport() {
  const since = Date.now();
  const tick = () => shows(`Making the report… ${clock(Math.floor((Date.now() - since) / 1000))}`, false, true);
  tick();
  const timer = setInterval(tick, 1000);
  try {
    const r = await go().ReportLive();
    made = { file: new File([r.text], 'homelab-report.txt', { type: 'text/plain' }), helper: r.helper };
  } catch (e) { showError(e); }
  clearInterval(timer);
  shows(made ? 'Share the report' : '', !!made);
}

export function wireReport() {
  $('sendReport').onclick = () => { void makeReport(); };
  $('phoneReport').onclick = () => { if (made) void share(made); };
}
