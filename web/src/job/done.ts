
// The log stays folded, running, done or failed: the panel's title and bar say how it went (the owner, Dec 20).
export function jobStarted(details: HTMLDetailsElement | null, done: HTMLElement) {
  if (details) { details.open = false; details.querySelector('summary')!.textContent = 'Show details'; }
  done.hidden = true;
}

export function jobFinished(details: HTMLDetailsElement | null, done: HTMLElement, ok: boolean) {
  if (details && !ok) details.querySelector('summary')!.textContent = 'Show what happened';
  done.hidden = false;
}
