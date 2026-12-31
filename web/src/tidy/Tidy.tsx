// The Library screen: its header, tabs, the job cards, and Overview or a library's tab; its mounts for screens/tidy.ts.
import { arrange as startArranging } from '../finances/Arrange';
import { compact, onPhone } from '../core';
import { holdStill } from '../finances/ui/steady';
import { hostOnlyJob } from '../mirror';
import { render } from '../parts/guard';
import { useEffect, useState } from 'preact/hooks';
import { thisMachine } from '../core';
import { never, startedText } from '../format';
import { Card } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { SideDropdown, sideIcons } from '../parts/SideMenu';
import { causeSetting, stateOf } from './jobWords';
import type { TidyActions, TidyConfirm, TidyJob, TidyProps, TidyTab } from './types';
import { busy, count, jobTitle, lib, mediaTypeOf, names, ORGANIZED, shown, size, standing, tabNow, things } from './words';
import { Demoted, Elsewhere, Go, looks } from './shared';
import { carryOn, InboxBar, installFix, JobBar, JobPanel, RunningBar, RunningCard, staleFlags } from './JobCards';
import { ConfirmSheet } from './ConfirmSheet';
import { ItemPage } from './ItemPage';
import { todosFor } from './todos';
import { openFold } from './Fold';
import { needsYou } from './needsYou';
import { isPutAway } from '../status/putAway';
import { frontLead, History, Overview } from './Overview';
import { LibraryTab } from './LibraryTab';
import { MoreMenu } from './Music';
import { videoLead } from './Video';
import { GamesTab } from './Games';
import { gamesNow } from './gamesFiling';
import { Waiting } from './Waiting';
import { RequestsPage } from './Requests';
import { PodcastsTab, podcastsLead } from './Podcasts';
import { arrange, useSideKept } from '../parts/sideOrder';

/** Leaves History, from the sidebar's Overview as from the clock. */
export let shutHistory = () => {};

const kindName = (k: string) => (k === 'auto' ? 'Each where it belongs' : names[k] || k);

/** What was dropped on Library (or chosen), waiting: each with its size and × , the library it goes to, and
 * Organize N files, the page's one main button while it shows. Dropped on another library's tab, it says so with
 * Switch to <Type>. */
function StagingCard({ staged, tab, act, job }: { staged: app.TidyStaged[]; tab: TidyTab; act: TidyActions; job: TidyJob | null }) {
  const counts = new Map<string, number>();
  for (const f of staged) if (f.kind) counts.set(f.kind, (counts.get(f.kind) || 0) + 1);
  const looks = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  const guess = looks.length === 1 ? looks[0][0] : looks.length ? 'auto' : '';
  const onLib = ORGANIZED.includes(tab);
  const [lib, setLib] = useState(onLib ? tab : guess || 'auto');
  // A new tab, or other files, start from where they look like they go.
  useEffect(() => { setLib(onLib ? tab : guess || 'auto'); }, [tab, guess]);
  const odd = onLib && lib === tab && guess && guess !== 'auto' && guess !== tab;
  const n = staged.length;
  return (
    <Card kind="tidystaging" id="tidyStaging">
      <div class="jobtop"><h2 class="jobhead">{count(n, 'file')} to organize</h2>
        <span class="jobacts">{act.choose && <button type="button" class="small" onClick={act.choose}>Choose files…</button>}</span></div>
      <ul class="stagelist">{staged.map((f) => (
        <li key={f.id}>
          <span class="stagename" title={f.name}>{f.name}</span>
          <span class="muted stagesize">{f.size ? size(f.size) : ''}{f.kind ? ` · ${names[f.kind]}` : ' · not media'}</span>
          {act.unstage && <button type="button" class="iconbtn jobclose" aria-label={`Take ${f.name} off`} title="Take it off" onClick={() => act.unstage!(f.id)}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg></button>}
        </li>
      ))}</ul>
      {odd && <p class="stagenudge">{n === 1 ? 'It looks like' : 'They look like'} {names[guess].toLowerCase()}, not {names[tab].toLowerCase()}. <button type="button" class="small" onClick={() => setLib(guess)}>Switch to {names[guess]}</button></p>}
      <div class="stagego">
        <label>Into <select value={lib} onChange={(e) => setLib((e.target as HTMLSelectElement).value)}>
          {[...ORGANIZED, 'auto'].map((k) => <option key={k} value={k}>{kindName(k)}</option>)}</select></label>
        <button type="button" class="primary small" disabled={busy(job) || !act.organize} onClick={() => act.organize!(lib, staged.map((f) => f.id))}>Organize {count(n, 'file')}</button>
      </div>
      <p class="muted stagehow">Moved into the library, renamed and tagged as a download is, with Undo in History.</p>
    </Card>
  );
}

/** Under a library's name, what it holds (13,932 songs · 520 GB, 1,342 games), as Overview lists it; nothing for one
 * that's away or not set up (its card says so), and never the whole Library's count of what needs your OK. */
function pageLead(d: library.TidyUp, tab: TidyTab): string {
  if (tab === 'games') return d.games?.found && d.games.games ? things('games', d.games.games) : '';
  if (tab === 'podcasts') return podcastsLead(d);
  const l = lib(d, tab);
  return l?.found ? videoLead(l) : '';
}

export function TidyScreen(p: TidyProps) {
  const { d, job, act } = p;
  const [folders, setFolders] = useState(false);
  const [past, setPast] = useState(false);
  shutHistory = () => setPast(false);
  const asked = tabNow(p.tab);
  // A section hidden (or one this Mac doesn't send) opens Overview.
  const tab: TidyTab = asked === 'overview' || !d || asked === 'requests' || shown(d).includes(asked) ? asked : 'overview';
  const history = past && tab === 'overview' && !!d;
  useEffect(() => { if (tab !== 'overview') setPast(false); }, [tab]);
  // A job this window didn't start holds the lock: followed as it goes (screens/tidy.ts asks every few seconds).
  const other = job && !job.ended ? null : (p.running ? p.running.lock : d?.lock) || null;
  const staged = p.staged || [];
  // One main button on the page: Organize N files while files wait, else the tab's next step.
  // Tidy up now, the screen's standing action, is a secondary button beside Folders and when….
  const organizing = staged.length > 0;
  const jobHere = !!job && (tab === 'overview' || tab === mediaTypeOf(job));
  const otherHere = !!other && (tab === 'overview' || tab === mediaTypeOf(other));
  // Its card scrolled out of sight (its button was further down): the line at the foot says it instead.
  const [cardOff, setCardOff] = useState(false);
  useEffect(() => {
    const card = jobHere ? document.getElementById('tidyJob') : otherHere ? document.getElementById('tidyRunning') : null;
    if (!card) { setCardOff(false); return; }
    const see = new IntersectionObserver((es) => {
      // Its edge alone is out of sight too; while any of its words show, the line would say them twice.
      const e = es[es.length - 1];
      setCardOff(e.intersectionRect.height < Math.min(16, e.boundingClientRect.height));
    }, { root: card.closest('main'), threshold: [0, .1, .25, .5, .75, 1] });
    see.observe(card);
    return () => see.disconnect();
  }, [jobHere, job?.started, otherHere, other?.start]);
  return (
    <>
      <div class="row header">
        {/* A section from the sidebar is titled with its name alone, as Home's pages are: no trail (parts/Crumbs.tsx). */}
        <div><h1 class={!history && tab !== 'overview' ? 'tidysectname' : undefined}>{history ? 'History' : tab === 'overview' ? 'Library' : names[tab]}</h1>{d && tab === 'overview' && frontLead(d) && <p class="lead">{frontLead(d)}</p>}{d && tab !== 'overview' && pageLead(d, tab) && <p class="lead">{pageLead(d, tab)}</p>}</div>
        <div class="toolbar tidytools" hidden={tab === 'requests'}>
          {d && tab !== 'requests' && tab !== 'overview' && tab !== 'games' && tab !== 'podcasts' && lib(d, tab)?.found && <MoreMenu l={lib(d, tab)} job={job} act={act} />}
          {d && tab === 'games' && d.games?.found && <MoreMenu l={{ kind: 'games', folder: d.games.folder }} romm={d.games.romm === 'off' || d.games.romm === 'again'} job={job} act={act} />}
          {d && tab === 'podcasts' && d.podcastsFolder?.found && <MoreMenu l={{ kind: 'podcasts', folder: d.podcastsFolder.folder }} check={!!d.podcasts} job={job} act={act} />}
          {act.choose && tab !== 'requests' && !organizing && !history && <button type="button" class="btn" title="Or drop files on Library" onClick={act.choose}>Choose files…</button>}
          {!history && tab !== 'requests' && <button type="button" class={'btn tidyfoldersbtn' + (folders ? ' on' : '')} aria-expanded={folders} title="The folders watched, and when they're tidied" onClick={() => setFolders(!folders)}><span>Folders<span class="tidyandwhen"> and when…</span></span></button>}
          {d && !history && tab !== 'requests' && !hostOnlyJob('inbox', 'scan') && <Elsewhere.Provider value={other ? jobTitle(other.kind, other.action, other.flags || []) : ''}><Go label="Tidy up now" job={job} onClick={() => act.run('inbox', 'scan', ['--apply'])} /></Elsewhere.Provider>}
          {history && <button type="button" class="btn tidypastdone" title="Back to Library" onClick={() => setPast(false)}>Done</button>}
          {d && tab === 'overview' && !history && <button type="button" class="iconbtn tidypastbtn" aria-label="History" title="What was done, with Undo" onClick={() => { setFolders(false); setPast(true); }}>
            <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5M12 7.5V12l3 2" /></svg></button>}
          {d && tab === 'overview' && !history && !compact() && <button type="button" class="iconbtn fx-arrangebtn" aria-label="Arrange Library" title="Move or hide its cards" onClick={() => startArranging('library')}>
            <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M14 4v4M8 10v4M16 16v4" /></svg></button>}
        </div>
      </div>
      {/* On a phone the sidebar's menu is one dropdown, as Home's is: each section with its icon and what waits there. */}
      <div class="tidytabs">{(d || p.waiting || p.error) && <SideDropdown label="Library's sections" here={tab} pick={(k) => { p.pick(k as TidyTab); setPast(false); if (k === 'overview' && needsCount(d)) openFold('tidyNeeds'); }}
        items={[{ key: 'overview', label: 'Overview', icon: sideIcons.overview, count: needsCount(d) },
          { key: 'requests', label: 'Requests', icon: looks.requests.icon },
          ...shown(d).map((k) => ({ key: k as string, label: names[k], icon: looks[k].icon, total: d ? waitingIn(d, k, act, p.review, p.pick) : 0 }))]} />}</div>
      {other && otherHere && <RunningCard lock={other} now={p.running?.lock ? p.running.now : undefined} stop={() => p.act.stopElsewhere(other)} stopping={p.stoppingElsewhere === other.start} />}
      {d?.stale && !other && !job && (() => {
        const c = carryOn(d.stale, d, act, p.pick);
        return <Card kind="notice" id="tidyStale"><strong>{jobTitle(d.stale.kind, d.stale.action, staleFlags(d.stale))}: stopped part-way</strong><span class="muted">{!never(d.stale.start) && <>Started {startedText(d.stale.start)}. </>}{'say' in c ? c.say : <>It can pick up where it left off. <button class="small" onClick={c.run}>{c.label}</button></>}</span></Card>;
      })()}
      {job && job.kind === 'inbox' && job.action === 'scan' && tab === 'overview' && <InboxBar job={job} stop={act.stop} done={p.closeJob}
        review={() => document.querySelector('#tidy .tidyneedslook')?.scrollIntoView({ block: 'start', behavior: 'smooth' })} />}
      {organizing && <StagingCard staged={staged} tab={tab} act={act} job={job} />}
      {job && !(job.kind === 'inbox' && job.action === 'scan') && jobHere && <Demoted.Provider value={organizing}><JobPanel job={job} stop={act.stop} done={p.closeJob} fix={installFix(job, p.d, act)} settings={act.settings} comicKey={act.comicKey}
        // A job that asked first (a swap, an apply) is tried again from its own button, which asks again.
        again={job.yes ? undefined : () => act.run(job.kind, job.action, job.args || [])} /></Demoted.Provider>}
      {p.error && !d && <Card kind="notice" id="tidyError" role="alert"><strong>Library's record couldn't be read</strong><span class="muted">{p.error}. Nothing in your libraries changed. <button class="small" onClick={p.reload}>Try again</button></span></Card>}
      {!d ? (p.waiting ? <Waiting drive={p.waiting} /> : !p.error && <Empty>Reading…</Empty>) : (
        <Elsewhere.Provider value={other ? jobTitle(other.kind, other.action, other.flags || []) : ''}>
          <Demoted.Provider value={organizing || (!!job && (stateOf(job) === 'paused' || (stateOf(job) === 'failed' && jobHere && !!causeSetting(job) && (!onPhone() || (!!act.comicKey && causeSetting(job)!.name === 'Comic Vine')))))}><div class="finbody tidybody tidydrop">
            {tab === 'requests' && act.requests ? <RequestsPage act={act.requests} /> : tab === 'games' ? <GamesTab d={d} job={job} act={act} /> : tab === 'podcasts' ? <PodcastsTab d={d} job={job} act={act} /> : history ? <History d={d} job={job} act={act} /> : tab === 'overview' || !lib(d, tab) ? <Overview d={d} job={job} act={act} review={p.review} pick={p.pick} placing={p.placing} folders={folders} phone={compact()} />
              : <LibraryTab kind={tab} d={d} job={job} act={act} review={p.review} reviewError={p.reviewError} reloadReview={p.reloadReview} skip={p.skip} toggle={p.toggle} pick={p.pick} reviewing={p.reviewing} />}
          </div></Demoted.Provider>
        </Elsewhere.Provider>
      )}
      {job && jobHere && cardOff && <JobBar job={job} stop={act.stop} done={p.closeJob} open={() => document.getElementById('tidyJob')?.scrollIntoView({ block: 'center', behavior: 'smooth' })} />}
      {/* One started elsewhere (in Terminal, by the homelab) has the same line at the foot, by the same rule. */}
      {other && (!otherHere || cardOff) && <RunningBar lock={other} now={p.running?.lock ? p.running.now : undefined} stop={() => p.act.stopElsewhere(other)} stopping={p.stoppingElsewhere === other.start}
        here={otherHere} open={() => (otherHere ? document.getElementById('tidyRunning')?.scrollIntoView({ block: 'center', behavior: 'smooth' }) : p.pick(mediaTypeOf(other) === 'inbox' ? 'overview' : mediaTypeOf(other) as TidyTab))} />}
      {job && !job.ended && !jobHere && <JobBar job={job} stop={act.stop} open={() => p.pick(mediaTypeOf(job) === 'inbox' ? 'overview' : mediaTypeOf(job) as TidyTab)} />}
    </>
  );
}

type MenuProps = { tab: TidyTab; pick: (t: TidyTab) => void; d: library.TidyUp | null; act?: TidyActions; review?: library.TidyBook[] | null };

/** How many things wait on you in a library: its rows with a button, as Overview counts them. */
const waitingIn = (d: library.TidyUp, k: string, act: TidyActions, review: library.TidyBook[] | null, pick: (t: TidyTab) => void) => {
  if (k === 'games') return d.games?.found && (gamesNow(d)?.to_file || gamesNow(d)?.cut_off) ? 1 : 0;
  const l = lib(d, k);
  return l ? todosFor(l, d, act, review, pick).filter((t) => t.go && !t.away).length : 0;
};

const overviewIcon = 'M3 3h7v7H3zM14 3h7v7h-7zM14 14h7v7h-7zM3 14h7v7H3z';

/** Overview's number: the same as Library's own, and put away with it. */
const needsCount = (d: library.TidyUp | null) => { const all = needsYou(d); return isPutAway('tidy', all.map((x) => x.key)) ? 0 : all.length; };

function TidyMenu({ tab, pick, d, act, review }: MenuProps) {
  useSideKept();
  const here = tabNow(tab);
  const dr = d?.drive;
  const item = (key: TidyTab, label: string, icon: string, n?: number, away?: string) => (
    <li key={key}>
      <button type="button" class={'finmenuitem tidymenuitem' + (here === key ? ' on' : '') + (away ? ' away' : '')} data-tab={key} aria-current={here === key ? 'page' : undefined} title={away || undefined} onClick={(e) => {
        pick(key);
        if (key === 'overview') shutHistory();
        // What the number counts is folded to a line: it opens. Overview's row does it anywhere, a library's on its number.
        if (key === 'overview' ? n : (e.target as Element).closest('.total')) openFold(key === 'overview' ? 'tidyNeeds' : 'tidyTodo');
      }}>
        <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={icon} /></svg><span>{label}</span>
        {!!n && <span class={key === 'overview' ? 'count' : 'total'} aria-label={`${count(n, 'thing')} waiting`} title="See what">{n}</span>}
        {away && <span class="sr">, {away.toLowerCase()}</span>}
      </button>
    </li>
  );
  return (
    <>
      <ul class="finmenu tidymenu" aria-label="Library">
        {arrange('library', '', ['overview', 'requests', ...shown(d)] as TidyTab[], (k) => (k === 'overview' ? { key: k, label: 'Overview', icon: overviewIcon, keep: true } : { key: k, label: names[k], icon: looks[k].icon })).map((k) => k === 'overview' ? item(k, 'Overview', overviewIcon, needsCount(d) || undefined) : item(k, names[k], looks[k].icon, d && act ? waitingIn(d, k, act, review || null, pick) || undefined : undefined, d ? standing(d, k) || undefined : undefined))}
      </ul>
      {dr && <div class="tidynavdrives">
        <p class="fx-caption">Drives</p>
        <div class="tidydriveline" title={`${size(dr.free)} free of ${size(dr.total)}`}>
          <span class="tidydrivename"><span>{dr.name || thisMachine}</span><span class="muted">{size(dr.free)} free</span></span>
          <span class="tidydrivebar" aria-hidden="true"><span style={{ width: `${dr.total ? Math.round((1 - dr.free / dr.total) * 100) : 0}%` }} /></span>
        </div>
      </div>}
    </>
  );
}

/** Tidy Up's menu, into the sidebar (index.html's #tidyMenu); the sidebar shows it only while Tidy Up does. */
export function mountTidyMenu(el: Element, props: MenuProps) { render(<TidyMenu {...props} />, el); }

/** Draws the screen into its box. */
export function mountTidy(el: HTMLElement, props: TidyProps) { holdStill(el); render(<TidyScreen {...props} />, el); }
/** Draws the question sheet and an item's page (each closed until asked). */
export function mountTidySheet(el: Element, c: TidyConfirm | null, close: () => void, page: Parameters<typeof ItemPage>[0]) { render(<><ConfirmSheet c={c} close={close} /><ItemPage {...page} /></>, el); }
