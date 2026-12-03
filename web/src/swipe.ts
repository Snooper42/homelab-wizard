// A two-finger swipe on a trackpad, read from the page's wheel events, as Safari has it: fingers to the right is Back,
// to the left Forward, once per swipe (app.ts feeds it; app/preview/swipe.mjs checks it under Node).
//
// The page sees no gesture phases, only wheel deltas, so a swipe is told apart three ways:
// - Its direction is decided from its first few pixels, not each event: a swipe a little diagonal (a hand's natural
//   arc) still counts whole, and a scroll up or down that drifts sideways never goes back.
// - The Mac keeps sending deltas after the fingers lift (momentum), decaying, for a second or more. A new swipe stops
//   them and starts small, then grows: deltas that grow again after falling to a few pixels are a new swipe, so two
//   swipes back in a row go back twice, and a swipe right after a scroll up or down is a swipe.
// - Fingers to the right are Back whichever way the Mac scrolls: with natural scrolling off, WebKit's deltas flip
//   (webkitDirectionInvertedFromDevice false), and the fingers, not the deltas, say where to go.

/** Pixels sideways a swipe goes before it goes Back or Forward. */
export const swipeDistance = 150;
/** A pause this long (ms) between events ends a swipe. */
export const swipePause = 300;
/** Pixels a swipe moves before its direction is decided. */
const decideAfter = 8;
/** A delta this small (pixels) is momentum's tail or fingers just set down: growing from it is a new swipe. */
const restingDelta = 4;

export type SwipeWay = 'back' | 'forward';

export class Swipe {
  private at = -Infinity;
  private sideways = 0; // sum of |dx| while undecided
  private upDown = 0;
  private axis: 'x' | 'y' | undefined;
  private sum = 0; // fingers' travel to the right (positive) or left
  private done = false;
  private last = 0; // the last event's size

  private start() {
    this.sideways = 0; this.upDown = 0; this.axis = undefined; this.sum = 0; this.done = false;
  }

  /**
   * One wheel event: its deltas, its time (ms), and WebKit's webkitDirectionInvertedFromDevice (undefined elsewhere).
   * Returns where to go when this event completes a swipe.
   */
  feed(dx: number, dy: number, now: number, inverted?: boolean): SwipeWay | undefined {
    const size = Math.abs(dx) + Math.abs(dy);
    if (now - this.at > swipePause || ((this.done || this.axis === 'y') && this.last <= restingDelta && size > this.last + 1)) this.start();
    this.at = now;
    this.last = size;
    if (!this.axis) {
      this.sideways += Math.abs(dx); this.upDown += Math.abs(dy);
      if (this.sideways + this.upDown < decideAfter) { this.sum += this.fingers(dx, inverted); return; }
      this.axis = this.sideways > this.upDown ? 'x' : 'y';
      if (this.axis === 'y') return;
    } else if (this.axis === 'y') return;
    if (this.done) return;
    this.sum += this.fingers(dx, inverted);
    if (Math.abs(this.sum) <= swipeDistance) return;
    this.done = true;
    return this.sum > 0 ? 'back' : 'forward';
  }

  /** The fingers' move to the right, from a delta: with natural scrolling (the Mac's default, and every browser but
   * WebKit, which says), the content follows the fingers, so a negative deltaX is fingers to the right. */
  private fingers(dx: number, inverted?: boolean): number {
    return inverted === false ? dx : -dx;
  }

  /** The swipe is over for the page (a scroller under the pointer took this event): nothing more of it counts. */
  taken(dx: number, dy: number, now: number) {
    if (now - this.at > swipePause) this.start();
    this.at = now;
    this.last = Math.abs(dx) + Math.abs(dy);
    this.done = true;
  }
}
