import { render } from '../parts/guard';
import { $, showError } from '../core';
import { jobsWaiting, watchJobs } from './queue';

interface Bg {
  title: string;
  state: 'running' | 'done' | 'failed';
  /** How far, 0 to 100; 0 is "working" without a measure. */
  pct: number;
  step: string;
}

let bg: Bg | null = null;
let hidden = false;
let show: () => void = () => {};

/** A command starts in the command sheet; open shows that sheet again. */
export function bgStart(title: string, open: () => void) {
  bg = { title, state: 'running', pct: 0, step: '' };
  hidden = false;
  show = open;
  draw();
}

/** The command's sheet was hidden while it runs: the chip shows it. */
export function bgHide() { if (bg) { hidden = true; draw(); } }

/** The bar and step, as the sheet shows them. */
export function bgProgress(pct: number, step: string) {
  if (!bg || bg.state !== 'running') return;
  bg.pct = pct;
  bg.step = step;
  if (hidden) draw();
}

/** The command ended: the chip says how, if its sheet is hidden. */
export function bgEnd(failed: boolean) {
  if (!bg) return;
  if (!hidden) { bg = null; return; }
  bg.state = failed ? 'failed' : 'done';
  draw();
}

/** A command runs with its sheet open or hidden: its title, else "". */
export const bgRunning = () => (bg?.state === 'running' ? bg.title : '');

/** Another job waits while one runs, saying so: it would take the running
 *  one's bar and log (jobs.ts has one of each). True when it must wait. */
export function waitForBg() {
  const running = bgRunning();
  if (running) showError(`Wait for “${running}” to finish: it is still running`);
  return !!running;
}

/** Something of its own that goes on beside the command (a backup from Needs you): a chip under the command's, which
 * keeps no other job waiting. null takes it away. */
let aside: { b: Bg; open: () => void; drop: () => void } | null = null;
export function bgAside(a: typeof aside) { aside = a; draw(); }

function open() {
  hidden = false;
  if (bg && bg.state !== 'running') bg = null;
  draw();
  show();
}

function dismiss() { bg = null; hidden = false; draw(); }

function Chip({ b, open, dismiss, next = [] }: { b: Bg; open: () => void; dismiss: () => void; next?: string[] }) {
  const words = b.state === 'running' ? b.step || 'Working…' : b.step && b === aside?.b ? b.step : b.state === 'done' ? 'Done' : 'Stopped with a problem';
  return (
    <div class={'bgjob ' + b.state}>
      <button class="bgopen" onClick={open} aria-label={`Show ${b.title}`}>
        <span class="bgtitle">{b.title}</span>
        <span class={'bgtrack' + (b.state === 'running' && !b.pct ? ' working' : '')} aria-hidden="true">
          <span class="bgfill" style={{ width: `${b.state === 'running' ? b.pct : 100}%` }}></span>
        </span>
        <span class="bgstep" role="status" aria-live="polite">{words}</span>
        {!!next.length && <span class="bgnext">Then: {next[0]}{next.length > 1 ? ` (+${next.length - 1})` : ''}</span>}
      </button>
      {b.state !== 'running' && <button class="bgdismiss" onClick={dismiss} aria-label={`Dismiss ${b.title}`}>×</button>}
    </div>
  );
}

// What waits after it shows on the chip as it changes.
watchJobs(() => { if (hidden && bg) draw(); });

function draw() {
  const el = $('bgJob');
  if (el) render(<>
    {hidden && bg && <Chip b={bg} open={open} dismiss={dismiss} next={jobsWaiting()} />}
    {aside && <Chip b={aside.b} open={aside.open} dismiss={aside.drop} />}
  </>, el);
}
