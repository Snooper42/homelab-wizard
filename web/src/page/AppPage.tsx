import { AppMark } from '../parts/AppMark';
import { Crumbs } from '../parts/Crumbs';
import { type ComponentChildren } from 'preact';
import { render } from '../parts/guard';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { ago, dayText, never } from '../format';
import { Icon } from '../Icon';
import { GearButton } from '../status/AppList';
import { Address } from '../parts/Address';
import { Card, CardHead } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { MenuButton } from '../parts/MenuButton';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Sheet } from '../parts/Sheet';
import { Tile, whyOf } from '../status/Tiles';
import { stopChoices, keepsYouIn } from '../status/stopFor';
import { dismiss, isDismissed, reason } from '../status/dismissed';
import { AdBlocking } from './AdBlocking';
import { DevicesDNS } from './DevicesDNS';
import { Links } from './Links';
import { Notes } from './Notes';
import { Private, Stopped } from './Guards';
import { Problems } from './Problems';
import { AppPageActions, AppPageProps, Day } from './types';
import { dayTone, doneRows, doneSub, memory, uptime, versionOf, weekShare, weekWords, weekdaysText, when } from './words';
import { CopyIcon, Switch } from './controls';
import { thisMachine } from '../core';
import { onlyThere, openAt } from '../status/openAt';
const doing: Record<string, string> = { start: 'Starting…', stop: 'Stopping…', restart: 'Restarting…', update: 'Updating…', rollback: 'Rolling back…', undo: 'Undoing…' };

/** A day's bar in words: up, or how many checks it missed and, for the day it was last down, why. */
export function dayWords(d: Day, why = ''): string {
  if (!d.all) return `${d.name}: not checked`;
  if (d.ok === d.all) return `${d.name}: up`;
  return `${d.name}: missed ${d.all - d.ok} of ${d.all} checks` + (why ? ` · ${why}` : '');
}

/** The week's bars; what a day missed, and why, on its own bar's hover (the owner, Dec 18: no line of it under them). */
function Week({ days, outages }: { days: Day[]; outages?: health.Outage[] }) {
  const last = outages?.length ? outages.reduce((x, y) => (new Date(y.from) > new Date(x.from) ? y : x)) : undefined;
  const lastDay = last ? new Date(last.from).toDateString() : '';
  const said = days.map((d) => dayWords(d, d.date && d.date.toDateString() === lastDay ? last!.problem : ''));
  return (
    <div class="weekbars" role="img" aria-label={said.join('; ')}>
      {days.map((d, i) => (
        <span key={d.name} class={'day' + (d.today ? ' today' : '')} title={said[i]}>
          <span class={'bar ' + dayTone(d)} />{d.letter}
        </span>
      ))}
    </div>
  );
}

function Header({ p }: { p: AppPageProps }) {
  const { a, entry, pending, busy, on } = p;
  // New settings waiting: Apply (a restart, which now applies them) and × to close it until something new goes
  // wrong (the owner, Dec 1: the pill named a Fix this page didn't have, and outlived a restart).
  const newSettings = a.state === 'running' && !pending && reason(a) === 'settings';
  const [closed, setClosed] = useState(() => isDismissed(a));
  const [tone, words] = pending && !pending.failed ? ['warn', pending.note || doing[pending.action] || 'Working…']
    : newSettings ? (closed ? ['ok', 'Running'] : ['warn', 'New settings']) : p.state;
  const up = tone === 'ok' && a.state === 'running' && !pending ? uptime(a.since) : '';
  const url = openAt(a);
  const run = (action: string, label: string, title: string, danger = false) => (
    <button class={'btn change' + (danger ? ' danger' : '')} title={title} disabled={busy} onClick={() => on.act(action)}>{label}</button>
  );
  const container = entry?.kind !== 'native' && a.state !== 'missing' && a.state !== 'elsewhere';
  const [sure, setSure] = useState(false);
  const [cut, setCut] = useState(false); // Restart, asked once more while somebody plays from it
  useEffect(() => {
    if (!sure) return;
    const t = setTimeout(() => setSure(false), 5000);
    return () => clearTimeout(t);
  }, [sure]);
  useEffect(() => {
    if (!cut) return;
    const t = setTimeout(() => setCut(false), 5000);
    return () => clearTimeout(t);
  }, [cut]);
  const restart = !p.playing ? run('restart', 'Restart', 'Restart it') : (
    <button class={'btn change twice' + (cut ? ' danger confirm' : '')} data-or={cut ? 'Restart' : 'Sure?'} aria-label={cut ? `Click again to restart ${a.name}` : undefined} title="Restart it: what plays now stops" disabled={busy}
      onBlur={() => setCut(false)} onClick={() => { if (!cut) { setCut(true); return; } setCut(false); on.act('restart'); }}>{cut ? 'Sure?' : 'Restart'}</button>
  );
  const stop = (
    <button class={'btn change twice' + (sure ? ' danger confirm' : '')} data-or={sure ? 'Stop' : 'Sure?'} aria-label={sure ? `Click again to stop ${a.name}` : undefined} title="Stop it; its data is kept, and nothing starts it again by itself until you do" disabled={busy}
      onBlur={() => setSure(false)} onClick={() => { if (!sure) { setSure(true); return; } setSure(false); on.act('stop'); }}>
      {/* As wide asked again as before: wider, it sent the key to a second row and the page moved (the owner, Jan 1). */}
      {sure ? 'Sure?' : 'Stop'}
    </button>
  );
  return (
    <div class="pagehead">
      <div class="who">
        <AppMark id={a.id} name={a.name} icon={p.icon} />
        <div>
          <div class="titlerow">
            <h1>{a.name}</h1>
            {/* New settings waiting: the yellow is the button (the owner, Dec 1: "a call to action"), × beside it. */}
            {newSettings && !closed ? (
              <span class="pill warn">
                <button type="button" class="pillact" disabled={busy} title="Restart it with its new settings" onClick={() => on.act('restart')}>Apply new settings</button>
                <button type="button" class="pillx" aria-label="Hide this warning" title="Hide this warning until something new goes wrong" onClick={() => { dismiss([a]); setClosed(true); }}><Icon name="x" /></button>
              </span>
            ) : <span class={'pill ' + tone} title={words === 'Not answering' ? whyOf(a) : undefined}><span class={'dot ' + tone} />{words}{p.playing && tone === 'ok' && !pending ? ` · ${p.playing} playing` : up && ` · ${up}`}</span>}
          </div>
          {p.next?.[0] && !pending && (
            <p class="stopnext" role="note">{p.next[0]}{a.halfPutBack ? <span> {p.companion ? 'Undo the roll back on the computer.' : p.next[1]}</span> : p.next[1] && <span class="change"> {p.next[1]}</span>}
              {!a.halfPutBack && p.next[1] && <span class="lookonly"> Start it from the computer: this phone can only look.</span>}</p>
          )}
          {pending?.failed && <p class="rowerr" role="status">Could not {pending.action === 'rollback' ? 'roll back' : pending.action === 'undo' ? 'undo the roll back' : pending.action}: {pending.failed}</p>}
        </div>
      </div>
      <div class="toolbar">
        {container && (a.state === 'running'
          ? <>
            {/* Stop's own ▾ holds Stop for a while (the owner, Dec 18: a clock alone said nothing of what it did). */}
            <span class="btngroup" role="group" aria-label="Run">{restart}{!keepsYouIn(a.id) && stop}
              <MenuButton label={<span class="sr">Stop for a while</span>} title="Stop for a while" menuLabel={`Stop ${a.name} for a while`} disabled={busy}
                cls="btn change caret" items={stopChoices().map((c) => ({ label: c.label, onClick: () => on.stopFor(c.until) }))} foot={p.playing ? `${p.playing} playing now: that stops. It starts again by itself then.` : 'It starts again by itself then.'} />
            </span>
          </>
          : a.halfPutBack ? !p.companion && <button class="primary small" title="Put back what it held before the roll back, and start it" disabled={busy} onClick={() => on.act('undo')}>Undo the roll back</button>
          : !(a.asleep && url) && run('start', 'Start', 'Start it'))}
        {a.state === 'elsewhere' && <button class="btn change" title="Run it in the homelab, with its data" disabled={busy} onClick={on.moveIn}>Move in</button>}
        {a.state === 'running' && a.address && <button class="btn openphone iconish" title="Open on a phone" disabled={busy} onClick={on.phone}><Icon name="phone" /><span class="sr">Open on a phone</span></button>}
        {(a.state === 'running' || a.asleep) && url && <button class="primary small" onClick={() => on.open(url)}>Open</button>}
        {/* A key, not a gear: it opens the sign-in details, and Settings is the card of that name below. */}
        <GearButton name={a.name} unsaved={p.unkept || 0} open={on.signIn} icon="key" />
      </div>
    </div>
  );
}

/** An address and its copy sign, side by side. Of two lines, a link is as wide as its room, not its words, and the
 * sign stood far from them (the owner, Jan 1): it's given the width of its longest line. */
function AddressLine({ url, on }: { url: string; on: AppPageActions }) {
  const line = useRef<HTMLSpanElement>(null), link = useRef<HTMLAnchorElement>(null);
  const text = url.replace(/^https?:\/\//, '');
  useLayoutEffect(() => {
    const a = link.current, room = line.current;
    if (!a || !room) return;
    const fit = () => {
      a.style.width = '';
      const box = a.getBoundingClientRect(), words = document.createRange();
      if (!box.width) return;
      words.selectNodeContents(a);
      const lines = [...words.getClientRects()], longest = Math.max(...lines.map((r) => r.right)) - Math.min(...lines.map((r) => r.left));
      // In the page's own pixels, whatever its text size; a pixel over, so that no line breaks anew.
      if (longest < box.width - 2) a.style.width = `${Math.ceil(longest * a.offsetWidth / box.width) + 1}px`;
    };
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(room);
    return () => watch.disconnect();
  }, [text]);
  return <span class="addrline" ref={line}><a ref={link} href={url} onClick={(e) => { e.preventDefault(); on.open(url); }}><Address text={text} /></a><CopyIcon text={url} what="Copy address" copy={on.copy} /></span>;
}

/** The phone companion's id: a part of Homelab Wizard, with no container of its own. */
const companionID = 'homelab-companion';

function Facts({ p }: { p: AppPageProps }) {
  const { a, entry, usage, disk, days, backup: o, on } = p;
  const url = openAt({ ...a, start: '' }), there = onlyThere(a);
  const seen = { watching: p.watching, stopped: a.state === 'stopped' };
  const [weekValue, weekWhy] = weekWords(days, p.outages, Date.now(), seen);
  // Its backup, one time in one place (the owner, Dec 18: the strip said 11:32 PM, Settings 11:26 PM): its own
  // database's copy when it has one, the newest that holds it; else the night's run, which copies its folder.
  // The companion is the homelab's own: its phones, Finances and the rest of data/ go with each nightly backup.
  const own = a.id === companionID, native = entry?.kind === 'native' && !own;
  const nightly = !native && a.state !== 'missing' && a.state !== 'elsewhere';
  const ids = [a.id, ...(entry?.dependsOn || [])];
  const copy = o?.copies?.find((c) => ids.includes(c.id) && !c.volume && !never(c.newest));
  const last = copy ? copy.newest : o?.lastRun || '';
  const late = !!o && !never(last) && Date.now() - new Date(last).getTime() > (o.staleAfterHours || 30) * 36e5;
  return (
    <div class="tiles facts">
      <Tile label="Address" value={url ? <AddressLine url={url} on={on} /> : <span class="muted">{there ? `Only on the ${thisMachine.replace('This ', '')}` : 'None'}</span>}
        sub={there || url ? '' : 'No web page'} />
      {/* One without a container is never measured: nothing said of it. */}
      {entry?.kind !== 'native' && <Tile label="Memory" value={a.state !== 'running' ? <span class="muted">—</span> : usage ? memory(usage.mem) : <span class="muted">{usage === null ? 'Not measured' : '…'}</span>}
        sub={a.state === 'elsewhere' ? 'Not measured' : a.state !== 'running' ? 'Not running' : ''} />}
      <Tile label="This week" value={days.some((d) => d.all) ? weekValue : <span class="muted">{weekValue}</span>} tone={weekShare(days) < 0.99 ? 'warn' : ''} title={weekWhy || undefined} sub={<Week days={days} outages={p.outages} />} />
      <Tile label="Last backup" tone={late ? 'warn' : ''} id="appBackup"
        value={!nightly ? <span class="muted">{a.state === 'missing' ? 'None' : native ? 'Not in the nightly one' : 'Outside the homelab'}</span> : !o ? <span class="muted">…</span> : never(last) ? <span class="muted">Not yet</span> : when(last)}
        sub={<>{a.state === 'missing' ? 'Not installed' : !nightly ? '' : o && !never(o.restoreTest?.lastTest) ? `Tested ${dayText(new Date(o.restoreTest.lastTest), { day: 'numeric', month: 'short' })}` : o ? 'Not tested yet' : ''}<ActionLink onClick={on.openBackups}>Backups ›</ActionLink></>} />
    </div>
  );
}

/** Its updates in one place (the owner, Dec 18): the version it runs, when they come (every night, on its days only, or
 * off), Check for an update, and Roll back. */
function Updates({ p }: { p: AppPageProps }) {
  const { a, entry, busy, switching, on } = p;
  const container = entry?.kind !== 'native' && a.state !== 'missing' && a.state !== 'elsewhere';
  const updates = switching.updates ?? !a.held;
  const days = a.updateDays || [], ownDays = switching.sundays ?? days.length > 0;
  const daysText = switching.sundays || !days.length ? 'Sundays' : weekdaysText(days);
  const when = !updates ? 'off' : ownDays ? 'days' : 'nightly';
  const pick = (v: string) => {
    if (v === when) return;
    if (v === 'off') { on.setting('updates', false); return; }
    if (!updates) on.setting('updates', true);
    if ((v === 'days') !== ownDays) on.setting('sundays', v === 'days');
  };
  const [version, image] = versionOf(a.image, a.imageId);
  const rows: ComponentChildren[] = [];
  if (version) rows.push(<Row key="version" title="Version" end={<span class="version" title={image}>{version}</span>} />);
  if (container) {
    rows.push(<Row key="when" title="Schedule" end={
      <span class={'updwhen' + (busy || 'updates' in switching || 'sundays' in switching ? ' busy' : '')}>
        <Segmented label="When it updates" value={when} pick={pick} options={[['nightly', 'Nightly'], ['days', `${daysText} only`], ['off', 'Off']]} />
      </span>} />);
  }
  if (a.updatedAt && !a.halfPutBack) {
    rows.push(<Row key="now" title="Last update" sub={ago(a.updatedAt)}
      end={<button class="small change" disabled={busy} title="Go back to the version it ran before, and hold its updates" onClick={() => on.act('rollback')}>Roll back</button>} />);
  }
  if (entry?.kind === 'native') {
    return (
      <Card kind="alerts pagecard" id="appUpdates">
        <CardHead title="Updates">{null}</CardHead>
        <Empty>{a.id === companionID ? 'It updates with Homelab Wizard.' : `${a.name} updates in its own app.`}</Empty>
      </Card>
    );
  }
  return (
    <Card kind="alerts pagecard" id="appUpdates">
      <CardHead title="Updates">
        {a.state === 'running' && <button class="small change" disabled={busy} title="Shows what it brings first: its newer releases' notes" onClick={on.update}>Check for an update</button>}
      </CardHead>
      {rows.length ? <Rows>{rows}</Rows> : <Empty>None since it started.</Empty>}
    </Card>
  );
}

/** What was done to this app (internal/history): its newest few, in as few rows as say it, and
 * everything that was done, searchable, in a sheet. */
function Done({ app, on }: { app: string; on: AppPageActions }) {
  const [rows, setRows] = useState<history.Entry[] | null>(null);
  const [problem, setProblem] = useState('');
  const [all, setAll] = useState<history.Entry[] | null>(null);
  const [q, setQ] = useState('');
  // The page is drawn afresh for each app (see mountAppPage), so this runs once per app.
  useEffect(() => { on.done().then(setRows, (e) => setProblem(String(e?.message || e))); }, []);
  useEffect(() => {
    if (all === null) return;
    const t = setTimeout(() => on.allDone(q).then(setAll, (e) => setProblem(String(e?.message || e))), 200);
    return () => clearTimeout(t);
  }, [q]);
  const open = () => {
    on.allDone(q).then(setAll, (e) => setProblem(String(e?.message || e)));
    const s = document.getElementById('doneSheet');
    if (s) s.hidden = false;
  };
  const close = () => { const s = document.getElementById('doneSheet'); if (s) s.hidden = true; };
  const shown = doneRows(rows || [], app).slice(0, 6);
  return (
    <Card kind="alerts pagecard" id="appDone">
      <CardHead title="Activity">
        <button class="small change" onClick={open}>All activity…</button>
      </CardHead>
      {problem ? <Empty>{problem}</Empty>
        : rows === null ? <Empty>Reading…</Empty>
          : shown.length ? <Rows>{shown.map((e) => <Row key={e.id} title={e.text} sub={e.sub} />)}</Rows>
            : <Empty>Nothing yet.</Empty>}
      <Sheet id="doneSheet" titleId="doneTitle">
        <h2 id="doneTitle">All activity</h2>
        <input type="search" class="search donesearch" value={q} onInput={(e) => setQ((e.target as HTMLInputElement).value)} placeholder="Search: an app, a phone, restarted…" aria-label="Search what was done" autocomplete="off" spellcheck={false} />
        {all === null ? <Empty>Reading…</Empty>
          : all.length ? <Rows>{all.map((e) => <Row key={e.id} title={e.text} sub={doneSub(e)} />)}</Rows>
            : <Empty>{q.trim() ? `Nothing done matches “${q.trim()}”.` : "Nothing done yet that's kept here."}</Empty>}
        <div class="finactions"><span class="grow" /><button class="small" onClick={close}>Close</button></div>
      </Sheet>
    </Card>
  );
}

function People({ p }: { p: AppPageProps }) {
  const { entry, people, on } = p;
  if (!people && !entry?.login?.length && !(on.wayIn && p.a.state === 'running')) return null;
  return (
    <Card kind="alerts pagecard" id="appPeople">
      <CardHead title={people ? 'Who uses it' : 'Signing in'}>
        {on.wayIn && p.a.state === 'running' && <button class="small" title="With no passkey yet, or none that works" onClick={on.wayIn}>No passkey?</button>}
        {!!entry?.login?.length && <button class="small" onClick={() => on.signIn()}><Icon name="key" />Sign-in details</button>}
        {people && <button class="small change" title="Settings › People" onClick={on.openPeople}>Add…</button>}
      </CardHead>
      {people && (people.length
        ? <Rows>{people.map((x) => <Row key={x.username} lead={<span class="initial" aria-hidden="true">{(x.name || x.username).slice(0, 1)}</span>} title={x.name || x.username} sub={x.email} />)}</Rows>
        : <Empty>Nobody yet.</Empty>)}
    </Card>
  );
}

function Settings({ p }: { p: AppPageProps }) {
  const { a, busy, switching, on } = p;
  const alerts = switching.alerts ?? !a.quiet;
  // Reach shows only for an app that can be published, once the domain has the tunnel.
  const away = switching.away ?? a.reach === 'away';
  return (
    <Card kind="alerts pagecard" id="appSettings">
      <CardHead title="Settings">{null}</CardHead>
      <Rows>
        <Switch label="Tell me if it stops" disabled={busy || 'alerts' in switching} on={alerts} set={(v) => on.setting('alerts', v)}
          sub={alerts ? undefined : 'Shown on Home only'} />
        {a.maySleep && <Switch label="Sleep when not used" sub="Gives its memory back; opening it wakes it" disabled={busy || 'sleep' in switching} on={switching.sleep ?? !!a.sleeps} set={(v) => on.setting('sleep', v)} />}
        {a.reach && <Switch label="Reach it away from home" disabled={busy || 'away' in switching} on={away} set={(v) => on.setting('away', v)}
          sub={away ? 'Through Cloudflare, which can see what passes' : 'Home Wi-Fi only'} />}
      </Rows>
    </Card>
  );
}

function More({ p }: { p: AppPageProps }) {
  const container = p.entry?.kind !== 'native' && p.a.state !== 'missing' && p.a.state !== 'elsewhere';
  return (
    <Card kind="alerts pagecard" id="appMore">
      <CardHead title="More">{null}</CardHead>
      <div class="actions">
        <button class="small change" disabled={p.busy} title="Dumps every database and copies the settings now, as the nightly backup does" onClick={p.on.backupNow}>Back up now</button>
        {container && <button class="small danger change" disabled={p.busy} title="Backs it up first; its container goes, its data stays in the homelab folder" onClick={p.on.remove}>Remove {p.a.name}…</button>}
      </div>
    </Card>
  );
}

/** Whether the page's cards stand in two columns, as the styles have it at this width (.pagecols), and its ref. */
function useTwoColumns() {
  const cols = useRef<HTMLDivElement>(null);
  const [two, setTwo] = useState(true);
  useLayoutEffect(() => {
    const el = cols.current;
    if (!el) return;
    // Hidden, it has no tracks to count: what was last seen stands.
    const read = () => { if (el.offsetWidth) setTwo(getComputedStyle(el).gridTemplateColumns.split(' ').length > 1); };
    read();
    const watch = new ResizeObserver(read);
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  return [cols, two] as const;
}

export function AppPage(p: AppPageProps) {
  // Beside each other, Updates is under Settings, so that neither side stands empty; in one column it keeps its place.
  const [cols, two] = useTwoColumns();
  return (
    <div class="apppage">
      <Crumbs trail={p.on.from ? [{ label: 'Home', go: p.on.overview || p.on.back }, p.on.from] : [{ label: 'Home', go: p.on.back }]} here={p.a.name} />
      <Header p={p} />
      <Facts p={p} />
      <div class="pagecols" ref={cols}>
        <div class="pagecol">
          {p.ads !== undefined && <AdBlocking ads={p.ads} on={p.on} />}
          {p.dns !== undefined && <DevicesDNS dns={p.dns} machine={p.machine} on={p.on} switching={p.relaySwitching || ''} />}
          {p.notes !== undefined && <Notes app={p.a.id} notes={p.notes} on={p.on} />}
          {p.links !== undefined && <Links links={p.links} check={p.on.checkLinks} playerOff={p.on.playerOff} films={p.on.films} />}
          {p.entry?.kind !== 'native' && p.a.state !== 'missing' && p.a.state !== 'elsewhere' && <Problems explainer={p.explainer} machine={p.machine} on={p.on} />}
          {p.stopped !== undefined && <Stopped stopped={p.stopped} clear={p.on.clearStopped} />}
          {p.privacy !== undefined && <Private privacy={p.privacy} connect={p.on.connect} givePassword={p.on.givePassword} busy={p.busy} />}
          {!two && <Updates p={p} />}
          <Done app={p.a.name} on={p.on} />
        </div>
        <div class="pagecol">
          <Settings p={p} />
          {two && <Updates p={p} />}
          <People p={p} />
          <More p={p} />
        </div>
      </div>
    </div>
  );
}

export function mountAppPage(el: Element, props: AppPageProps | null) { render(props ? <AppPage key={props.a.id} {...props} /> : null, el); }
