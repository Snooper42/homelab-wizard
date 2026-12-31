// Home, on a wide window: what needs you and what runs now, across the page over the apps. Beside them it left most of a
// column empty, and a list of what happened isn't wanted (the owner, Dec 31). A card with nothing in it isn't there. In a
// narrower window neither shows, and nothing is read for them.
import type { ComponentChildren } from 'preact';
import { render } from '../parts/guard';
import { AppMark } from '../parts/AppMark';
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

const MINUTE = 6e4;
/** How often it asks: often while something runs, for its bar. */
const BUSY = 1e4;
/** The apps' registries are asked for updates at most this often. */
const UPDATES = 6 * 60 * MINUTE;

let lately: library.Lately | null = null;
let askedAt = 0, asking = false;

const NEWS = 'homelab.homeupdates';
const kept = (key: string) => { try { return localStorage.getItem(key); } catch { return null; } };
const keep = (key: string, value: string) => { try { localStorage.setItem(key, value); } catch { /* this window only */ } };

/** The apps with an update, as last asked, and when. */
let updates: { at: number; n: number; apps?: { id: string; name: string }[] } = (() => { try { return JSON.parse(kept(NEWS) || '') || { at: 0, n: 0 }; } catch { return { at: 0, n: 0 }; } })();
let askingUpdates = false;

const box = () => document.getElementById('homeColumn');
/** Room for it on the screen that shows: its place is there in a wide window alone (the styles say when). */
const room = () => !!box()?.checkVisibility() && getComputedStyle(box()!).display !== 'none';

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
  const needs = homeRows(), ready = mayChange() ? updates.n : 0, now = going(), logos = (updates.apps || []).slice(0, 3);
  return (
    <>
      {(needs.length > 0 || ready > 0) && (
        <Part id="homeNeeds" title="Needs you">
          <HomeRows rows={needs} />
          {ready > 0 && <li class="quiet">{logos.length > 0 && <span class="ovlogos">{logos.map((x) => <AppMark key={x.id} id={x.id} name={x.name} icon="" small quiet />)}</span>}<span class="fixname"><strong>{ready} app update{ready === 1 ? '' : 's'}</strong></span>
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
    </>
  );
}

function draw() {
  const el = box();
  if (!el) return;
  render(<Column />, el);
  chip();
}

/** Reads it again when it is due, and only while it shows. */
async function read() {
  if (asking || document.hidden || !statusData.value || !room()) return;
  if (Date.now() - askedAt < (going().length ? BUSY : MINUTE)) return;
  asking = true;
  askedAt = Date.now();
  // An older computer, or a device not let see it: the rest stands.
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
  try { const rows = updateView(await go().UpdatePlan()).rows; updates = { at: Date.now(), n: rows.length, apps: rows.map((r) => ({ id: r.id, name: r.name })) }; } catch { updates = { ...updates, at: Date.now() }; }
  askingUpdates = false;
  keep(NEWS, JSON.stringify(updates));
  draw();
}

/** Once, from app.ts. */
export function wireHomeColumn() {
  wireNumbers(); // the corner's chips, which say what the cards don't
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
