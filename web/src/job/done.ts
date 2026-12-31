/** A job's panel: Done (or Close) waits until it has ended. The bar and title say how it went. */
export function jobStarted(done: HTMLElement) { done.hidden = true; }
export function jobFinished(done: HTMLElement) { done.hidden = false; }
