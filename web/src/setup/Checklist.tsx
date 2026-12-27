import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { Icon } from '../Icon';

/** A step as a phone or another computer hears it: `forYou` for one it may have the homelab do. */
export type Step = setup.Step & { forYou?: boolean };
/** The steps that wait for one switch: turned on right here, not looked for in Settings. */
const switchOf = (s: Step) => (s.settings?.length === 1 && s.settings[0] === 'KEEP_AWAKE' ? s.settings[0] : '');

/** Whether its button can do it from here. */
export const doable = (s: Step) => !!s.run?.length || !!s.forYou;

/** A step's name: what to do while it is still to do, how things are once it's done. */
export const nameOf = (s: setup.Step) => (s.state !== 'done' && s.do) || s.title;

/** Its button's words: Start beside Start the homelab, not the name again. */
export const runWords = (s: setup.Step) => (s.runLabel && s.runLabel === nameOf(s) ? s.runLabel.split(' ')[0] : s.runLabel || 'Run');

/** What the steps' buttons do; app.ts runs each. */
export interface ChecklistActions {
  fill: (keys: string[]) => void;
  /** Turns on the one switch a step waits for. */
  turnOn: (key: string) => void;
  /** Runs the step, or the choice at its index. */
  run: (s: setup.Step, choice?: number) => void;
  open: (url: string) => void;
  closeSignups: () => void;
  /** Lists the passwords still to save, each with Copy and a tick. */
  save: (s: setup.Step) => void;
  markDone: (s: setup.Step, done: boolean) => void;
  /** An optional step marked not needed, or needed after all. */
  skip: (s: setup.Step, skip: boolean) => void;
  toggleDone: () => void;
  toggleLater: () => void;
}

export interface ChecklistProps {
  steps: setup.Step[];
  /** Finished steps shown rather than folded. */
  showDone: boolean;
  /** The steps that can wait shown rather than folded. */
  showLater: boolean;
  /** The step running now: its buttons wait. */
  running: string | null;
  /** Steps whose last run failed: why, and the button that tries again. */
  failed?: Record<string, { why: string; again: string }>;
  on: ChecklistActions;
  /** Not on the computer itself: a step only it can do says so. `change`: whether this device may do any. */
  away?: { change: boolean };
  /** This machine as a stage's name says it, in the system's own word. */
  machine?: string;
}

/** What a failed step says on its row, once the red bar has gone. */
export const failedLine = (f: { why: string; again: string }) =>
  `Did not work: ${f.why.replace(/^✗\s*/, '').replace(/[.\s]+$/, '')}. Once that is put right, press ${f.again} again.`;

function Actions({ s, running, on, away, machine }: { s: Step; running: boolean; on: ChecklistActions; away?: { change: boolean }; machine: string }) {
  if (away && !away.change) return null;
  if (s.skipped) return <div class="actions"><ActionLink cls="notneeded" onClick={() => on.skip(s, false)}>Undo</ActionLink></div>;
  const open = s.state !== 'waiting' && s.state !== 'done';
  // One button to press (the Settings handoff, PR 3): what the step does when it can, its settings then a link.
  const runs = open && doable(s);
  const items = [
    open && switchOf(s) ? <button class="small" disabled={running} onClick={() => on.turnOn(switchOf(s))}>Turn on</button> : open && !!s.settings?.length && (runs
      ? <ActionLink onClick={() => on.fill(s.settings!)}>Settings</ActionLink>
      : <button class="small" onClick={() => on.fill(s.settings!)}>Fill in settings</button>),
    runs && <button class="small" disabled={running} onClick={() => on.run(s)}>{runWords(s)}</button>,
    ...(open ? (s.choices || []).map((c, ci) => <button class="small choice" disabled={running} onClick={() => on.run(s, ci)}>{c.label}</button>) : []),
    open && !!s.keep?.length && <button class="small" onClick={() => on.save(s)}>{s.keep.length === 1 ? 'Save it' : 'Save them'}</button>,
    open && s.open && <ActionLink title={s.open} onClick={() => on.open(s.open!)}>{'Open ' + placeName(s.open)}</ActionLink>,
    away && open && !runs && !switchOf(s) && !s.manual && !s.keep?.length && <span class="small muted onhost">On {machine.replace(/^this /, 'the ')}</span>,
    open && !away && s.id === 'vaultwarden' && <button class="small" onClick={on.closeSignups}>Close sign-ups now</button>,
    s.manual && s.state !== 'waiting' && (
      <label class="small"><input type="checkbox" checked={s.state === 'done'} onChange={(e) => on.markDone(s, e.currentTarget.checked)} /> Done</label>
    ),
    open && stageOf(s) >= 3 && <ActionLink cls="notneeded" onClick={() => on.skip(s, true)}>Not needed</ActionLink>,
  ].filter(Boolean);
  return items.length ? <div class="actions">{items}</div> : null;
}

/** Where a step's link goes, by name (the address is on hover): Tailscale, not login.tailscale.com/admin/dns. */
export function placeName(url: string): string {
  let host = '';
  try { host = new URL(url).hostname; } catch { return url; }
  if (host === 'localhost' || /^[\d.]+$/.test(host)) return 'its page';
  const site = [['tailscale.com', 'Tailscale'], ['cloudflare.com', 'Cloudflare'], ['healthchecks.io', 'Healthchecks']].find(([d]) => host === d || host.endsWith('.' + d));
  return site ? site[1] : host;
}

/** A step's part of Setup: 1 readies this machine, 2 connects the phones, 3 is optional (internal/setup's stages). */
export const stageOf = (s: setup.Step) => s.stage || 1;

/** Steps that can wait (through the first week, or optional, stage 3) and are not done yet: not counted as left to
 * do, and listed after the rest. Setup is done once the first two stages are. */
export const waits = (s: setup.Step) => (!!s.later || stageOf(s) >= 3) && s.state !== 'done';

/** What the progress counts: every step but those that can wait. */
export function progress(steps: setup.Step[]) {
  const counted = steps.filter((s) => !waits(s));
  const done = counted.filter((s) => s.state === 'done').length;
  // An optional step marked not needed is neither left to do nor optional still to do.
  return { done, total: counted.length, left: counted.length - done, wait: steps.filter((s) => waits(s) && !s.skipped).length };
}

/** A group's folded line: its name and count, what is in it, and Show. */
function Fold({ id, cls, title, names, shown, toggle }: { id: string; cls: string; title: string; names?: string; shown: boolean; toggle: () => void }) {
  return (
    <li class={'fold ' + cls}>
      <span class="mark">{cls === 'done' ? <Icon name="check" /> : <Icon name="clock" />}</span>
      <div class="body"><strong class="title">{title}</strong>{!shown && names && <span class="names muted">{' · ' + names}</span>}</div>
      <div class="actions"><button id={id} class="linkbtn small" aria-expanded={shown} onClick={toggle}>{shown ? 'Hide' : 'Show'}</button></div>
    </li>
  );
}

/** How many of the stage at hand's steps show at once (DEV-12: a newcomer sees at most 3). */
const FOCUS = 3;

/** The first two stages' names, as Setup heads them; the third is the Optional fold. */
const stageNames = (machine: string) => ['', `Ready ${machine}`, 'Connect your phone'];

export function Checklist({ steps, showDone, showLater, running, failed = {}, on, away, machine = 'this machine' }: ChecklistProps) {
  // Which steps are open for the rest of what they say.
  const [opened, setOpened] = useState<Record<string, boolean>>({});
  // The stage after the one at hand, opened early by hand.
  const [shownNext, setShownNext] = useState(false);
  // The stage at hand's steps past the first few, opened by hand.
  const [shownRest, setShownRest] = useState(false);
  // The optional steps marked not needed, opened by hand.
  const [shownSkipped, setShownSkipped] = useState(false);
  const toggle = (id: string) => setOpened({ ...opened, [id]: !opened[id] });
  const now = steps.filter((s) => !waits(s) && s.state !== 'done');
  const later = steps.filter((s) => waits(s) && !s.skipped);
  const skipped = steps.filter((s) => waits(s) && s.skipped);
  const done = steps.filter((s) => s.state === 'done');
  const row = (s: setup.Step, n: number) => {
    const open = !!opened[s.id];
    // A name and its button; what it gives you, and what else to know now, a click on the chevron away.
    const more = s.state !== 'done' && !s.skipped && !!(s.why || s.detail);
    return (
      // A row: the step's number, its name, its buttons, and the chevron that opens the rest.
      <li key={s.id} class={(s.skipped ? 'skipped' : s.state) + (open ? ' open' : '')}>
        <span class="mark">{s.state === 'done' ? <Icon name="check" /> : s.skipped ? '–' : String(n)}</span>
        <div class="body">
          <strong class="title">{nameOf(s)}</strong>
          {failed[s.id] && s.state !== 'done' && <div class="sub failed bad">{failedLine(failed[s.id])}</div>}
          {open && more && s.why && <div class="sub muted">{s.why}</div>}
          {open && s.state !== 'done' && s.detail && <div class="sub detail">{s.detail}</div>}
        </div>
        <Actions s={s} running={running === s.id} on={on} away={away} machine={machine} />
        {more && (
          <button class="iconbtn more" aria-expanded={open} aria-label={(open ? 'Less about: ' : 'More about: ') + nameOf(s)} onClick={() => toggle(s.id)}>
            <Icon name="chevron" />
          </button>
        )}
      </li>
    );
  };
  if (!now.length && !later.length && !skipped.length) {
    return (
      <>
        <li class="alldone">
          <span class="mark"><Icon name="check" /></span>
          <div class="body">
            <strong class="title">{`All ${steps.length} steps are done`}</strong>
          </div>
          <div class="actions"><button id="toggleDone" class="linkbtn small" aria-expanded={showDone} onClick={on.toggleDone}>{showDone ? 'Hide' : 'Show'}</button></div>
        </li>
        {showDone && done.map((s, i) => row(s, i + 1))}
      </>
    );
  }
  // The first two stages, the first with something left open and the one after it folded to its name and count until
  // its turn (DEV-12: a newcomer sees one stage at a time); then what is optional, folded.
  const names = stageNames(machine);
  const stages = [1, 2].map((n) => ({ n, left: now.filter((s) => stageOf(s) === n) })).filter((g) => g.left.length);
  const [first, next] = [stages[0], stages[1]];
  return (
    <>
      {!now.length && <li class="alldone setupready">
        <span class="mark"><Icon name="check" /></span>
        <div class="body"><strong class="title">Setup is done</strong></div>
      </li>}
      {first && <li class="grouphead" data-stage={first.n}>{`${names[first.n]} · ${first.left.length}`}</li>}
      {first && first.left.slice(0, FOCUS).map((s, i) => row(s, i + 1))}
      {first && first.left.length > FOCUS && <Fold id="toggleStageRest" cls="later stagefold" title={`${first.left.length - FOCUS} more`} names={first.left.slice(FOCUS).map(nameOf).join(', ')} shown={shownRest} toggle={() => setShownRest(!shownRest)} />}
      {first && shownRest && first.left.slice(FOCUS).map((s, i) => row(s, FOCUS + i + 1))}
      {next && <Fold id="toggleNextStage" cls="later stagefold" title={`${names[next.n]} · ${next.left.length}`} names={next.left.map(nameOf).join(', ')} shown={shownNext} toggle={() => setShownNext(!shownNext)} />}
      {next && shownNext && next.left.map((s, i) => row(s, i + 1))}
      {!!later.length && <Fold id="toggleLater" cls="later" title={`Optional · ${later.length}`} names={later.map(nameOf).join(', ')} shown={showLater} toggle={on.toggleLater} />}
      {showLater && later.map((s, i) => row(s, i + 1))}
      {!!skipped.length && <Fold id="toggleSkipped" cls="later skippedfold" title={`Not needed · ${skipped.length}`} names={skipped.map(nameOf).join(', ')} shown={shownSkipped} toggle={() => setShownSkipped(!shownSkipped)} />}
      {shownSkipped && skipped.map((s, i) => row(s, i + 1))}
      {!!done.length && <Fold id="toggleDone" cls="done" title={`Done · ${done.length}`} shown={showDone} toggle={on.toggleDone} />}
      {showDone && done.map((s, i) => row(s, i + 1))}
    </>
  );
}

export const mountChecklist = (el: Element, props: ChecklistProps) => render(<Checklist {...props} />, el);
