// Home's second column, on a wide window (the owner's pick, Dec 27): what needs you, what runs now, and the last day's
// news. A card with nothing in it isn't there, and with no card the apps take the whole width, as in a narrower window,
// where the column never shows and nothing is read for it.
import type { ComponentChildren } from 'preact';
import { render } from '../parts/guard';
import { Card } from '../parts/Card';
import { $, go, mayChange } from '../core';
import { navigate } from '../app';
import { backupsData } from '../screens/backups';
import { statusData } from '../screens/status';
import { jobTitle } from '../tidy/words';
import { chip, homeNeeds, HomeRows, homeRows, wireNumbers } from './clearNumbers';
import { updateFlow } from './commandSheet';
import { onHealthCount } from './healthCount';
import { updateView } from './UpdateRows';

type Line = { at: number; text: string; more?: string };
const DAY = 864e5, MINUTE = 6e4;
/** How often it asks: often while something runs, for its bar. */
const BUSY = 1e4;
/** The apps' registries are asked for updates at most this often. */
const UPDATES = 6 * 60 * MINUTE;
const LINES = 5;

let lately: library.Lately | null = null;
let askedAt = 0, asking = false;

// Whether it had anything last time, so that Home opens in the shape it will have and nothing moves once it is read.
const HAD = 'homelab.homecolumn', NEWS = 'homelab.homeupdates';
const kept = (key: string) => { try { return localStorage.getItem(key); } catch { return null; } };
const keep = (key: string, value: string) => { try { localStorage.setItem(key, value); } catch { /* this window only */ } };

/** How many apps have an update, as last asked, and when. */
let updates: { at: number; n: number } = (() => { try { return JSON.parse(kept(NEWS) || '') || { at: 0, n: 0 }; } catch { return { at: 0, n: 0 }; } })();
let askingUpdates = false;

const box = () => document.getElementById('homeColumn');
/** Room for it on the screen that shows: its place is there in a wide window alone (the styles say when). */
const room = () => !!box()?.checkVisibility() && getComputedStyle(box()!).display !== 'none';

/** The time today, else Yesterday: nothing here is older than a day. */
function when(at: number): string {
  const d = new Date(at);
  return d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }) : 'Yesterday';
}

/** Last night's backup, from the Backups card's own reading. */
function backupLine(): Line[] {
  const o = backupsData.value, at = o?.lastRun ? new Date(o.lastRun).getTime() : 0;
  if (!o || !(Date.now() - at < DAY)) return [];
  const all = (o.copies || []).filter((c) => c.state !== 'paused'), fresh = all.filter((c) => c.state === 'fresh').length;
  return [{ at, text: fresh === all.length ? 'Backup finished' : `Backed up ${fresh} of ${all.length}` }];
}
const news = (): Line[] => [...(lately?.done || []).map((x) => ({ at: new Date(x.at).getTime(), text: x.text, more: x.more })), ...backupLine()]
  .filter((x) => Date.now() - x.at < DAY).sort((a, b) => b.at - a.at).slice(0, LINES);

interface Now { key: string; text: string; more?: string; percent?: number }
function going(): Now[] {
  const l = lately?.running.lock, p = lately?.running.now?.progress;
  return [
    ...(l ? [{ key: 'job', text: jobTitle(l.kind, l.action), more: p?.label ? String(p.label) : undefined, percent: p?.total ? Math.min(100, Math.round((100 * Number(p.done || 0)) / Number(p.total))) : undefined }] : []),
    ...(lately?.shrinking || []).map((v, i) => ({ key: `shrink${i}`, text: v.kind === 'tv' ? 'Shrinking an episode' : 'Shrinking a film', more: v.name, percent: v.percent })),
  ];
}

const Part = ({ id, title, children }: { id: string; title: string; children: ComponentChildren }) => (
  <Card kind="homepart" id={id}><h2>{title}</h2><ul>{children}</ul></Card>
);

function Column() {
  const needs = homeRows(), ready = mayChange() ? updates.n : 0, now = going(), done = news();
  return (
    <>
      {(needs.length > 0 || ready > 0) && (
        <Part id="homeNeeds" title="Needs you">
          <HomeRows rows={needs} />
          {ready > 0 && <li class="quiet"><span class="fixname"><strong>{ready} app update{ready === 1 ? '' : 's'}</strong></span>
            <span class="fixdo"><button type="button" class="btn small" aria-label="Show the app updates" onClick={() => updateFlow()}>Show</button></span></li>}
        </Part>
      )}
      {now.length > 0 && (
        <Part id="homeNow" title="Happening now">
          {now.map((x) => (
            <li key={x.key} title={x.more}>
              <button type="button" class="linkbtn" onClick={() => navigate('tidy')}>{x.text}</button>
              <span class={'homebar' + (x.percent === undefined ? ' working' : '')} aria-hidden="true"><i style={x.percent === undefined ? undefined : { width: `${x.percent}%` }} /></span>
              {x.percent !== undefined && <span class="muted">{x.percent}%</span>}
            </li>
          ))}
        </Part>
      )}
      {done.length > 0 && (
        <Part id="homeLately" title="Lately">
          {done.map((x) => <li key={x.text} title={x.more || undefined}><strong>{x.text}</strong><span class="muted">{when(x.at)}</span></li>)}
        </Part>
      )}
    </>
  );
}

function draw() {
  const el = box();
  if (!el) return;
  render(<Column />, el);
  const some = el.childElementCount > 0;
  // Until it has been read, the shape Home had last time.
  el.parentElement!.classList.toggle('two', some || (!lately && kept(HAD) === 'yes'));
  if (lately) keep(HAD, some ? 'yes' : 'no');
  chip();
}

/** Reads it again when it is due, and only while it shows. */
async function read() {
  if (asking || document.hidden || !statusData.value || !room()) return;
  if (Date.now() - askedAt < (going().length ? BUSY : MINUTE)) return;
  asking = true;
  askedAt = Date.now();
  // An older computer, or a device not let see it: the rest of the column stands.
  try { lately = await go().Lately(); } catch { lately = { running: { now: {} }, shrinking: [], done: [] } as unknown as library.Lately; }
  asking = false;
  draw();
  void readUpdates();
}
/** Asked of the registries now and then, and again once apps were updated since. */
async function readUpdates() {
  const since = Math.max(0, ...(lately?.done || []).filter((x) => x.text.startsWith('Updated ')).map((x) => new Date(x.at).getTime()));
  if (askingUpdates || !mayChange() || (Date.now() - updates.at < UPDATES && since < updates.at)) return;
  askingUpdates = true;
  try { updates = { at: Date.now(), n: updateView(await go().UpdatePlan()).rows.length }; } catch { updates = { at: Date.now(), n: updates.n }; }
  askingUpdates = false;
  keep(NEWS, JSON.stringify(updates));
  draw();
}

/** Once, from app.ts. */
export function wireHomeColumn() {
  wireNumbers(); // the corner's chips, which say what the column doesn't
  const el = box();
  if (!el) return;
  homeNeeds.told = draw;
  homeNeeds.shows = room;
  onHealthCount(draw);
  backupsData.watch(draw);
  statusData.watch(() => { draw(); void read(); });
  // The window made wider, or Home shown again.
  new ResizeObserver(() => { chip(); void read(); }).observe($('status'));
  setInterval(() => void read(), BUSY);
  draw();
}
