// A household member's Home: their apps, what their money has left, and what the household shares with them.
import { useState } from 'preact/hooks';
import { navigate } from '../../app';
import { errorText, go, showError } from '../../core';
import { dayShort, lookup, moneyIn } from '../../finances/money';
import { privateState, type Shared } from '../../finances/privacy';
import { safeToSpend } from '../../finances/safe';
import { AppMark } from '../../parts/AppMark';
import { Card, CardHead } from '../../parts/Card';
import { Empty } from '../../parts/Empty';
import { openAt } from '../../status/openAt';
import { openSite } from '../../status/Others';
import { hello, mine, theirApps, words, type Mine } from './data';

export interface MineProps {
  me?: Mine;
  /** Why it couldn't be read, with nothing kept from before. */
  failed?: unknown;
  apps?: api.AppStatus[];
  money?: finance.View;
  shared?: Shared | null;
  /** Whether this phone has Finances, and may change them. */
  finances: boolean;
  edit: () => void;
  again: () => Promise<unknown>;
}

function App({ a, stuck, again }: { a: api.AppStatus; stuck: boolean; again: () => Promise<unknown> }) {
  const [busy, setBusy] = useState(false), [said, setSaid] = useState('');
  const [title, sub] = words(a), off = a.state !== 'running' && a.state !== 'elsewhere' && !a.asleep;
  const restart = async () => {
    setBusy(true); setSaid('');
    try { await mine().RestartMine(a.id); await again(); } catch (e) { setSaid(errorText(e)); }
    setBusy(false);
  };
  const state = busy ? (a.asleep ? 'Waking…' : 'Restarting…') : a.asleep ? 'Asleep' : stuck ? 'Not working' : off ? 'Off' : sub;
  return (
    <li class={'mineapp' + (stuck ? ' stuck' : off ? ' off' : '')} data-app={a.id}>
      <button type="button" class="mineopen" disabled={busy || (off && !stuck)} title={a.name} onClick={() => { if (a.asleep) { void restart(); return; } Promise.resolve(go().Open(openAt(a))).catch(showError); }}>
        <AppMark id={a.id} name={a.name} icon="" />
        <span class="minename">{title}</span>
        <span class={'minesub' + (stuck && !busy ? ' warn' : '')}>{state || '\u00a0'}</span>
      </button>
      {stuck && !busy && <button type="button" class="small" aria-label={'Restart ' + a.name} onClick={restart}>Restart</button>}
      {said && <p class="minesaid bad" role="alert">{said}</p>}
    </li>
  );
}

/** One line: what is safe to spend until the next paycheck, or that it is locked, or not begun. */
function moneyLine(me: Mine, v?: finance.View): [string, string] {
  if (me.lockFirst) return ['Set up', 'Only you can open it'];
  if (privateState() === 'locked') return ['Locked', ''];
  const safe = v && safeToSpend(v, lookup(v.plan));
  if (!v || !safe) return ['Open Finances', ''];
  if (v.plan.hideAmounts) return ['$•••', 'Safe to spend'];
  const until = safe.until ? 'until ' + dayShort(safe.until) : 'safe to spend';
  return safe.short ? [`${moneyIn(safe.short, v.plan.currency)} short`, until] : [`${moneyIn(safe.free, v.plan.currency)} left`, until];
}

function SharedCard({ s }: { s: Shared }) {
  const due = [...(s.bills || [])].sort((a, b) => (a.date || '9').localeCompare(b.date || '9')).slice(0, 3);
  if (!due.length) return null;
  return <Card kind="mineshared">
    <CardHead title="Shared with me" />
    <ul>{due.map((b) => <li><span class="grow">{b.name}</span><span class="muted">{b.date ? dayShort(b.date) : ''}</span><strong>{b.estimate ? '≈ ' : ''}{moneyIn(b.amount, s.currency)}</strong></li>)}</ul>
  </Card>;
}

export function MineHome({ me, failed, apps, money, shared, finances, edit, again }: MineProps) {
  if (!me) return failed ? <div class="mine"><Card kind="minefail"><p>Your Homelab isn’t answering.</p><button type="button" class="small" onClick={() => { void again(); }}>Try again</button></Card></div> : <Empty>One moment…</Empty>;
  const hidden = new Set(me.home.hidden || []), stuck = new Set(me.restart);
  // One not working shows though it was taken off Home: nobody else would tell them.
  const all = theirApps(apps || [], me.home), show = all.filter((a) => !hidden.has(a.id));
  const line = finances && moneyLine(me, money);
  return <div class="mine">
    <div class="minehead"><h1>{hello(new Date().getHours())}, {me.name.split(' ')[0]}</h1><button type="button" class="btn" id="mineEdit" onClick={edit}>Edit</button></div>
    <Card kind="mineapps">
      <CardHead title="My apps" />
      {show.length ? <ul>{show.map((a) => <App key={a.id} a={a} stuck={stuck.has(a.id)} again={again} />)}</ul>
        : <Empty>{!apps ? 'Reading your apps…' : all.length ? 'You took every app off. Edit brings them back.' : 'No apps yet.'}</Empty>}
    </Card>
    {!!me.links?.length && <Card kind="minelinks">
      <CardHead title="Links" />
      <ul>{me.links.map((l) => <li key={l.name}><button type="button" title={l.address} onClick={() => openSite(l.address)}>{l.name}</button></li>)}</ul>
    </Card>}
    {line && <Card kind="minemoney"><button type="button" onClick={() => navigate('finances')}>
      <span class="minelabel">My money</span><strong>{line[0]}</strong><span class="muted">{line[1]}</span>
      <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><polyline points="9 18 15 12 9 6" /></svg>
    </button></Card>}
    {finances && shared && <SharedCard s={shared} />}
  </div>;
}
