// A two-finger swipe on a trackpad, read from the page's wheel events, as Safari has it: fingers to the right is Back,
// to the left Forward, once per swipe (app.ts feeds it; app/preview/swipe.mjs checks it under Node).
//
// The page sees no gesture phases, only wheel deltas, so a swipe is told apart three ways:
// - It goes nearly straight across, as Safari's does: within about 25° of level, over its first few pixels and all the
//   way (the owner, Dec 21: "If I swipe diagonally it'll go forward or back too"). A hand's slight arc still counts; a
//   diagonal stroke, or a scroll up or down that drifts sideways, never goes Back or Forward.
// - The Mac keeps sending deltas after the fingers lift (momentum), decaying, for a second or more. A new swipe stops
//   them and starts small, then grows: deltas that grow again after falling to a few pixels are a new swipe, so two
//   swipes back in a row go back twice, and a swipe right after a scroll up or down is a swipe. Growing means back to a
//   swipe's speed (newSwipeSpeed), not a pixel or two: momentum wobbles, and a long stroke slows and speeds up again.
//   And a swipe the same way as the one that just went waits out swipePause after it: one long stroke goes Back once
//   (the owner, Dec 21), while a second swipe, which takes longer than that, still goes Back again.
// - Fingers to the right are Back whichever way the Mac scrolls: with natural scrolling off, WebKit's deltas flip
//   (webkitDirectionInvertedFromDevice false), and the fingers, not the deltas, say where to go.

/** Pixels sideways a swipe goes before it goes Back or Forward. */
export const swipeDistance = 150;
/** A pause this long (ms) between events ends a swipe. */
export const swipePause = 300;
/** Up-down travel a swipe may have for each pixel across: tan 25°. Steeper is a diagonal stroke, not a swipe. */
export const swipeSlope = 0.47;
/** Pixels a swipe moves before its direction is decided. */
const decideAfter = 8;
/** A delta this small (pixels) is momentum's tail or fingers just set down: growing from it is a new swipe. */
const restingDelta = 4;
/** A new swipe, growing from rest, reaches this many pixels an event; until then it may be a wobble. */
const newSwipeSpeed = 10;

export type SwipeWay = 'back' | 'forward';

export class Swipe {
  private at = -Infinity;
  private sideways = 0; // sum of |dx| while undecided
  private upDown = 0;
  private axis: 'x' | 'y' | undefined;
  private sum = 0; // fingers' travel to the right (positive) or left
  private across = 0; // the stroke's travel sideways and up or down, all of it
  private along = 0;
  private done = false;
  private last = 0; // the last event's size
  private fired = -Infinity; // when the last swipe went
  private firedWay: SwipeWay | undefined;
  private rise: [number, number][] | undefined; // a new swipe's events while it grows, not yet sure

  private start() {
    this.sideways = 0; this.upDown = 0; this.axis = undefined; this.sum = 0; this.done = false; this.rise = undefined;
    this.across = 0; this.along = 0;
  }

  /**
   * One wheel event: its deltas, its time (ms), and WebKit's webkitDirectionInvertedFromDevice (undefined elsewhere).
   * Returns where to go when this event completes a swipe.
   */
  feed(dx: number, dy: number, now: number, inverted?: boolean): SwipeWay | undefined {
    const size = Math.abs(dx) + Math.abs(dy), before = this.last;
    const paused = now - this.at > swipePause;
    this.at = now;
    this.last = size;
    if (paused) this.start();
    else if (this.done || this.axis === 'y') {
      // What went before (a swipe, or a scroll up or down) is still coming: only a hand that comes to rest and grows
      // back to a swipe's speed starts a new swipe.
      if (!this.rise) {
        if (!(before <= restingDelta && size > before + 1)) return;
        this.rise = [];
      } else if (size <= restingDelta) { this.rise = undefined; return; }
      this.rise.push([dx, dy]);
      if (size < newSwipeSpeed) return;
      const rise = this.rise, way = this.fingers(rise.reduce((t, [x]) => t + x, 0), inverted) > 0 ? 'back' : 'forward';
      // The same way as the swipe that just went, too soon after it: the same long stroke, slowing and speeding up.
      if (this.done && way === this.firedWay && now - this.fired <= swipePause) { this.rise = undefined; return; }
      this.start();
      let went: SwipeWay | undefined;
      for (const [x, y] of rise) went = this.take(x, y, now, inverted) || went;
      return went;
    }
    return this.take(dx, dy, now, inverted);
  }

  /** One event of the swipe under way: its direction once decided, and Back or Forward once it has gone far enough. */
  private take(dx: number, dy: number, now: number, inverted?: boolean): SwipeWay | undefined {
    this.across += Math.abs(dx); this.along += Math.abs(dy);
    if (!this.axis) {
      this.sideways += Math.abs(dx); this.upDown += Math.abs(dy);
      if (this.sideways + this.upDown < decideAfter) { this.sum += this.fingers(dx, inverted); return; }
      this.axis = this.upDown <= this.sideways * swipeSlope ? 'x' : 'y';
      if (this.axis === 'y') return;
    } else if (this.axis === 'y') return;
    if (this.done) return;
    this.sum += this.fingers(dx, inverted);
    if (Math.abs(this.sum) <= swipeDistance) return;
    // Far enough, but the stroke as a whole went diagonal (it turned on the way): a scroll, not a swipe, to its end.
    if (this.along > this.across * swipeSlope) { this.axis = 'y'; return; }
    this.done = true;
    this.fired = now;
    this.firedWay = this.sum > 0 ? 'back' : 'forward';
    return this.firedWay;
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
