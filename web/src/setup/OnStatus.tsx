import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { Icon } from '../Icon';
import { Card, CardHead } from '../parts/Card';
import { HomeMark } from '../status/HomeMark';
import { nameOf, progress, waits } from './Checklist';

export function SetupOnStatus({ steps, open }: { steps: setup.Step[]; open: () => void }) {
  const p = progress(steps);
  if (!p.left) return null;
  const next = steps.filter((s) => s.state !== 'done' && !waits(s)).slice(0, 3);
  return (
    <Card kind="setuponstatus" id="setupOnStatusCard">
      <CardHead title={<><HomeMark of="setup" />Finish setting up <span class="n">{p.left} left</span></>}>{/* Plain: Home's one main button is the Apps card's, for an app that is down. */}<button type="button" class="small" onClick={open}>Continue</button></CardHead>
      <ul class="setupnext">{next.map((s) => <li key={s.id}>{nameOf(s)}</li>)}</ul>
    </Card>
  );
}

/** Draws the card into el, or nothing (none left, or no steps: a wall screen, a member's phone). */
export const mountSetupOnStatus = (el: Element, props: { steps: setup.Step[] | null; open: () => void }) =>
  render(props.steps?.length ? <SetupOnStatus steps={props.steps} open={props.open} /> : null, el);

/** Home's optional card once Setup is done (DEV-12): what is worth doing still (the alerts, the password manager, a
 * backup not done after the first week), each opening Setup, or the list of passwords to save; × hides it until something new joins it. */
const hiddenKey = 'homelab.worthDoingHidden';
export function WorthDoing({ steps, open, save }: { steps: setup.Step[]; open: (id: string) => void; save: (s: setup.Step) => void }) {
  const items = steps.filter((s) => s.home && s.state !== 'done' && !s.skipped);
  const ids = items.map((s) => s.id).sort().join(',');
  const [hidden, setHidden] = useState(() => { try { return localStorage.getItem(hiddenKey) || ''; } catch { return ''; } });
  if (progress(steps).left || !items.length || hidden === ids) return null;
  const hide = () => { setHidden(ids); try { localStorage.setItem(hiddenKey, ids); } catch { /* for now only */ } };
  return (
    <Card kind="worthdoing" id="worthDoingCard">
      <CardHead title="Worth doing"><button type="button" class="iconbtn" aria-label="Hide" title="Hide until something new" onClick={hide}><Icon name="x" /></button></CardHead>
      <ul class="worthlist">{items.map((s) => (
        <li key={s.id} data-step={s.id}><span class="worthname">{nameOf(s)}</span>
          <button type="button" class="small" onClick={() => (s.keep?.length ? save(s) : open(s.id))}>{!s.keep?.length ? 'Set up' : s.keep.length === 1 ? 'Save it' : 'Save them'}</button></li>
      ))}</ul>
    </Card>
  );
}

/** Draws Worth doing into el, or nothing. */
export const mountWorthDoing = (el: Element, props: { steps: setup.Step[] | null; open: (id: string) => void; save: (s: setup.Step) => void }) =>
  render(props.steps?.length ? <WorthDoing steps={props.steps} open={props.open} save={props.save} /> : null, el);
