// Best versions (homelab links best), in Connect apps' shape (the owner, Dec 22): a pinned head and foot, what's on its
// way first, a row a title, then what it's still looking for and what arrived, each folded while something is above it.
import { render } from '../parts/guard';
import type { ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { ago, dayText, never, untilText } from '../format';
import { Sheet } from '../parts/Sheet';
import { LibIcon } from './shared';

const kindOf = (app: string) => (app === 'sonarr' ? 'tv' : 'movies');

/** "Season 2", "Specials"; nothing for a film. */
export const seasonWords = (season?: number | null) => (season == null ? '' : season === 0 ? 'Specials' : `Season ${season}`);

/** What keeps one from being there, in a few words. */
export const whyWords: Record<string, string> = {
  none: 'No copy yet', 'not-ready': 'Not on TorBox yet', refused: 'TorBox turned it down', resting: 'A search site is resting', 'no-answer': 'An app didn’t answer',
  'drive-low': 'No link, drive low',
};

/** Whether its next look is due: the homelab looks every minute. */
const soon = (next: string) => Date.parse(next) < Date.now() + 60_000;

/** The day something comes out, with its year when that isn't this one. */
const outText = (d: Date) => dayText(d, { day: 'numeric', month: 'short', ...(d.getFullYear() === new Date().getFullYear() ? {} : { year: 'numeric' }) });

/** A quality as people say it: Bluray-2160p Remux and Remux-2160p are both 4K Remux. */
export function qualityWords(q?: string): string {
  if (!q) return '';
  const res = /2160/.test(q) ? '4K' : /(\d{3,4})p/.exec(q)?.[0] || '';
  const from = /remux/i.test(q) ? 'Remux' : /blu-?ray/i.test(q) ? 'Blu-ray' : /web/i.test(q) ? 'Web' : /hdtv/i.test(q) ? 'TV' : '';
  return [res, from].filter(Boolean).join(' ') || q;
}

/** Its line on Movies' and TV's pages: on or off, and what's on its way there. */
export function BestStrip({ kind, best }: { kind: string; best: { data: wiring.BestData; open: () => void } }) {
  const { on, status } = best.data;
  const mine = (status?.waiting || []).filter((w) => kindOf(w.app) === kind);
  const coming = mine.filter((w) => w.coming).length;
  const word = !on ? 'Off' : coming ? `${coming} on the way` : mine.length ? `Looking for ${mine.length}` : 'On';
  return (
    <div class="tidystrip" id="tidyBest" role="group" aria-label="Best versions">
      <span class="grow"><strong>Best versions</strong><span class="muted"> · {word}</span></span>
      <button type="button" class="small" onClick={best.open}>{on ? 'Show…' : 'Turn on…'}</button>
    </div>
  );
}

export interface BestSheetProps {
  data: wiring.BestData | null;
  busy: boolean;
  /** Why it couldn't be turned on or off; '' otherwise. */
  error: string;
  /** Bumped each time the sheet opens: what was opened in it starts closed. */
  opened: number;
  set: (on: boolean) => void;
  /** Looks for all that is missing now, not at its next time. */
  again: () => void;
  /** Settings at the TorBox key, the sheet closed. */
  settings: () => void;
  close: () => void;
}

const Row = ({ app, name, season, why, end }: { app: string; name: string; season?: number | null; why?: string; end: string }) => (
  <li class="bestrow">
    <LibIcon kind={kindOf(app)} />
    <span class="bestname"><strong title={name}>{name}</strong>{(season != null || why) && <span class="muted">{[seasonWords(season), whyWords[why || '']].filter(Boolean).join(' · ')}</span>}</span>
    <span class="muted bestend">{end}</span>
  </li>
);

function Part({ id, head, n, open: first, children }: { id: string; head: string; n: number; open: boolean; children: ComponentChildren }) {
  const [open, setOpen] = useState<boolean | null>(null);
  const shown = open ?? first;
  if (!n) return null;
  return (
    <section aria-labelledby={id}>
      <h3 id={id}><button type="button" class="linkbtn bestfold" aria-expanded={shown} onClick={() => setOpen(!shown)}>{shown ? '▾' : '▸'} {head}</button><span class="muted"> {n}</span></h3>
      {shown && <ul class="bestlist">{children}</ul>}
    </section>
  );
}

function Body(p: BestSheetProps) {
  const on = !!p.data?.on, key = p.data?.status?.key !== false;
  const waiting = on ? p.data?.status?.waiting || [] : [], done = p.data?.status?.done || [], unreleased = on ? p.data?.status?.unreleased || [] : [];
  const coming = waiting.filter((w) => w.coming), looking = waiting.filter((w) => !w.coming);
  const head = !on ? 'Off' : coming.length ? `${coming.length} on the way` : 'On';
  return (
    <>
      <div class="besthead">
        <h2 id="bestTitle">Best versions</h2>
        <span id="bestSummary" class="muted" aria-live="polite">{head}</span>
      </div>
      <div class="bestbody">
        {p.error && <p class="bad" role="alert">{p.error}</p>}
        {!key && <p class="bestkey"><span>TorBox key needed</span><button type="button" class="small" onClick={p.settings}>Open Settings</button></p>}
        {!on && <p class="muted">Requests, and the links you have, get the best version TorBox has ready. Files on your drive stay as they are.</p>}
        {on && !waiting.length && !done.length && !unreleased.length && <p class="muted">Nothing requested is missing.</p>}
        <Part id="bestComing" head="On the way" n={coming.length} open>{coming.map((w) => <Row key={w.app + w.name + w.season} {...w} end="Minutes away" />)}</Part>
        <Part id="bestLooking" head="Not ready yet" n={looking.length} open={!coming.length}>{looking.map((w) => <Row key={w.app + w.name + w.season} {...w} end={soon(w.next) ? 'Looking…' : `Again ${untilText(w.next)}`} />)}</Part>
        <Part id="bestUnreleased" head="Not out yet" n={unreleased.length} open={!waiting.length}>{unreleased.map((x) => <Row key={x.app + x.name} {...x} end={never(x.out) ? 'No date yet' : outText(new Date(x.out!))} />)}</Part>
        <Part id="bestDone" head="Arrived" n={done.length} open={!waiting.length}>{done.map((x) => <Row key={x.app + x.name + x.season + x.at} {...x} end={[qualityWords(x.quality), ago(x.at)].filter(Boolean).join(' · ')} />)}</Part>
      </div>
      <div class="row bestfoot">
        {on && looking.some((w) => !soon(w.next)) && <button type="button" class="btn" id="bestAgain" disabled={p.busy} onClick={p.again}>Look now</button>}
        <span class="grow" />
        {on ? <>
          <button type="button" class="btn" id="bestOff" disabled={p.busy} onClick={() => p.set(false)}>Turn off</button>
          <button type="button" class="primary small" data-closes onClick={p.close}>Done</button>
        </> : <>
          <button type="button" class="btn" data-closes onClick={p.close}>Not now</button>
          <button type="button" class="primary small" id="bestOn" disabled={p.busy || !key} onClick={() => p.set(true)}>{p.busy ? 'Turning on…' : 'Turn on'}</button>
        </>}
      </div>
    </>
  );
}

export const mountBestSheet = (el: Element, p: BestSheetProps) => render(<Sheet id="bestSheet" titleId="bestTitle" onClose={p.close}><Body key={p.opened} {...p} /></Sheet>, el);
