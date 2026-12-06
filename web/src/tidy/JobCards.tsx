// The job cards: the one at hand (JobPanel), Tidy up now's bar, a job another window started, and the slim bar on other tabs.
import { useContext, useEffect, useState } from 'preact/hooks';
import { startedText } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { causeOf, howFar, needsFirst, pausedLine, problems, stateOf, summary } from './jobWords';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { count, jobTitle, mediaTypeOf, names } from './words';
import { Demoted } from './shared';

/** Tidy up now, as one line (a log box took over every tab). While it runs: what it checks, how
 * far, and Stop. When done: a dot (green all filed, amber something waits, red it failed), what it did, Review N
 * waiting, Show details for each download's fate, and the raw log behind Technical log. */
export function InboxBar({ job, stop, done, review, copy }: { job: TidyJob; stop: () => void; done: () => void; review: () => void; copy?: (text: string) => void }) {
  const [open, setOpen] = useState(false);
  const r = job.result || {};
  const filed = Object.entries((r.filed || {}) as Record<string, string[]>).flatMap(([kind, paths]) => (paths || []).map((path) => ({ kind, path })));
  const waiting = ((r.waiting || []) as { path: string; why?: string }[]);
  const failed = ((r.failed || []) as string[]);
  const name = (path: string) => path.split(/[\\/]/).pop() || path;
  const p = job.progress;
  if (!job.ended) {
    return (
      <Card kind="tidyjob tidybar running" id="tidyJob">
        <p class="sr" role="status">{job.stopping ? `${job.title}: stopping` : `${job.title}: started`}</p>
        <span class="tidybarline"><span class="spinner" aria-hidden="true" /><strong>{job.stopping ? 'Stopping…' : `${job.title}…`}</strong>
          {p?.total ? <span class="muted">{p.done} of {p.total}</span> : job.lines.length ? <span class="muted">{count(job.lines.length, 'step')}</span> : null}
          {p?.note && <span class="muted tidybarnow">{p.note}</span>}
          {job.stopping ? <button class="small" disabled>Stopping…</button> : <button class="small" onClick={stop} title="It stops at a safe point; run it again to carry on where it left off">Stop</button>}
        </span>
      </Card>
    );
  }
  const tone = !job.ended.ok || failed.length ? 'bad' : waiting.length ? 'warn' : 'ok';
  const said = job.ended.ok ? `${count(filed.length, 'download')} filed${waiting.length ? `, ${waiting.length} waiting` : ''}` : (job.ended.why || "didn't finish");
  return (
    <Card kind={'tidyjob tidybar ' + tone} id="tidyJob">
      <p class="sr" role="status">{`${job.title}: ${said}`}</p>
      <span class="tidybarline"><span class={'dot ' + tone} aria-hidden="true" /><strong>Checked Downloads</strong><span class="muted">{said}</span>
        {waiting.length > 0 && <button type="button" class="linkbtn" onClick={review}>Review {waiting.length} waiting</button>}
        <button type="button" class="linkbtn tidybartoggle" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Hide details' : 'Show details'}</button>
        <button type="button" class="tidybarclose" aria-label="Close" title="Close" onClick={done}>×</button>
      </span>
      {open && <div class="tidybardetails">
        {filed.length + waiting.length + failed.length ? (
          <Rows kind="tidylines">
            {filed.map((f) => <Row key={'f' + f.path} dot="ok" title={name(f.path)} sub={`Filed in ${names[f.kind as TidyTab] || f.kind}`} />)}
            {waiting.map((w) => <Row key={'w' + w.path} dot="warn" title={name(w.path)} sub={waitWords(w.why)} />)}
            {failed.map((f) => <Row key={'x' + f} dot="bad" title={name(f)} sub="Couldn't be filed: Needs a look says why" />)}
          </Rows>
        ) : <Empty>Nothing new in Downloads.</Empty>}
        <details class="jobdetails"><summary>Technical log</summary>
          {copy && <button class="small" onClick={() => copy(job.log.join('\n'))}>Copy log</button>}
          <pre role="log">{job.log.join('\n')}</pre>
        </details>
      </div>}
    </Card>
  );
}

/** The sweep's reason for waiting, in the household's words. */
function waitWords(why?: string): string {
  if (!why) return 'Waiting';
  if (/^waiting \(/.test(why)) return 'Just arrived: filed once it has stopped changing for a few minutes';
  if (why === 'still downloading') return 'Still downloading';
  return why.charAt(0).toUpperCase() + why.slice(1);
}

/** The job at hand: its step, its bar, what it's on, its notes, and its log. */
/** What a line's dot says, for VoiceOver (the dot alone is a colour). */
const toneWords: Record<string, string> = { ok: 'Done', warn: 'To look at', bad: 'Failed' };

/** A job's bar: done of total, and about how long is left. */
function Bar({ title, p, idle }: { title: string; p?: TidyJob['progress']; idle: string }) {
  const pct = p && p.total ? Math.min(100, Math.round((p.done / p.total) * 100)) : undefined;
  const left = p?.eta ? (p.eta > 3600 ? `~${Math.floor(p.eta / 3600)}h ${Math.round((p.eta % 3600) / 60)}m left` : `~${Math.max(1, Math.round(p.eta / 60))}m left`) : '';
  return (
    <div class="progress">
      <div class="track" role="progressbar" aria-label={title} aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}><span class="fill" style={{ width: `${pct ?? 0}%` }} /></div>
      <p class="step">{p ? `${p.label} ${p.done.toLocaleString()} of ${p.total.toLocaleString()}${pct !== undefined ? ` · ${pct}%` : ''}${left ? ' · ' + left : ''}` : idle}</p>
    </div>
  );
}

/** The job card, in its four states. Running: one row (what, how far, Stop), the bar, and the file
 * in hand. Done: a headline of what changed, its figures as chips, and a panel only for a real problem, with the
 * button it asks for. Didn't finish: the cause, once. Stopped: a calm pause, with Resume. The raw output stays in the
 * technical log, closed on each new run. */
export function JobPanel({ job, stop, done, fix, again, settings, copy: copyText }: { job: TidyJob; stop: (pause?: boolean) => void; done: () => void; fix?: { label: string; run: () => void }; again?: () => void; settings?: (keys?: string[]) => void; copy?: (text: string) => void }) {
  const st = stateOf(job);
  // Files waiting to be organized: Organize N files is the page's one main button, so Resume steps back.
  const demoted = useContext(Demoted);
  const [log, setLog] = useState(false);
  // A new run starts with its log closed, whatever the last one was left at.
  useEffect(() => setLog(false), [job.started]);
  const p = job.progress;
  const cause = st === 'failed' ? causeOf(job) : '';
  // A step it needs first isn't a failure: said calmly, with nothing to try again.
  const calm = !!cause && needsFirst(cause);
  const sum = st === 'done' ? summary(job) : null;
  const trouble = st === 'done' || st === 'failed' ? problems(job) : [];
  const close = <button type="button" class="iconbtn jobclose" aria-label="Close" title="Close" onClick={done}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg></button>;
  const icon = (k: 'ok' | 'bad' | 'pause') => <span class={'jobicon ' + k} aria-hidden="true"><svg viewBox="0 0 24 24"><path d={k === 'ok' ? 'M20 6 9 17l-5-5' : k === 'bad' ? 'M12 8v5M12 16.5v.5' : 'M9 6v12M15 6v12'} /></svg></span>;
  const said = st === 'done' ? sum!.headline : st === 'failed' ? `${job.title}: ${calm ? 'nothing to compare with yet' : "didn't finish"}` : st === 'paused' ? pausedLine(job) : st === 'stopping' ? `${job.title}: stopping` : `${job.title}${p ? ': ' + howFar(p) : ''}`;
  return (
    <Card kind={'tidyjob jobcard ' + st + (calm ? ' calm' : '')} id="tidyJob">
      <p class="sr" role="status">{said}</p>
      <div class="jobtop">
        {st === 'done' ? <>{icon('ok')}<h2 class="jobhead">{sum!.headline}</h2></>
          : st === 'failed' ? (calm ? <>{icon('pause')}<h2 class="jobhead">{job.title}: nothing to compare with yet</h2></> : <>{icon('bad')}<h2 class="jobhead">{job.title}: didn't finish</h2></>)
          : st === 'paused' ? <>{icon('pause')}<h2 class="jobhead">{pausedLine(job)}</h2></>
          : <><h2 class="jobhead">{st === 'stopping' ? `${job.title}: stopping` : job.title}</h2>{p && <span class="jobfar">{howFar(p)}</span>}</>}
        <span class="jobacts">
          {st === 'running' && <>
            <button type="button" class="small" onClick={() => stop(true)} title="It stops at a safe point and waits here, ready to resume">Pause</button>
            <button type="button" class="small" onClick={() => stop(false)} title="It stops at a safe point, and picks up from there next time">Stop</button></>}
          {st === 'stopping' && <button type="button" class="small" disabled title="It stops at its next safe point, so nothing is left half done">Stopping…</button>}
          {st === 'paused' && again && <button type="button" class={'small' + (demoted ? '' : ' primary')} onClick={again}>Resume</button>}
          {st === 'failed' && !calm && again && !fix && <button type="button" class="small" onClick={again}>Try again</button>}
          {(st === 'done' || st === 'failed' || st === 'paused') && close}
        </span>
      </div>
      {(st === 'running' || st === 'stopping') && <>
        <div class="track jobtrack" role="progressbar" aria-label={job.title} aria-valuemin={0} aria-valuemax={100} aria-valuenow={p && p.total ? Math.floor((p.done / p.total) * 100) : undefined}>
          <span class="fill" style={{ width: `${p && p.total ? Math.min(100, (p.done / p.total) * 100) : 0}%` }} /></div>
        <p class="muted jobnow">{st === 'stopping' ? 'Stopping at the next safe point.' : [
          // A step only when there's more than one (never Step 1 of 1), the file in hand, and about how long is left.
          job.step && job.step.total > 1 ? `Step ${job.step.n} of ${job.step.total} · ${job.step.text}` : '',
          p?.note ? `Now: ${p.note}` : '',
          p?.eta ? (p.eta > 3600 ? `~${Math.floor(p.eta / 3600)}h ${Math.round((p.eta % 3600) / 60)}m left` : `~${Math.max(1, Math.round(p.eta / 60))}m left`) : '',
        ].filter(Boolean).join(' · ') || 'Starting…'}</p>
      </>}
      {st === 'failed' && <p class={'jobcause' + (calm ? ' muted' : '')}>{cause}{calm ? ' It checks the new library against the backup the swap makes, so it runs after Swap in and before the old library is freed.' : ''}</p>}
      {sum && sum.chips.length > 0 && <ul class="jobchips" aria-label="What it counted">{sum.chips.map((c) => <li key={c.words} title={c.title}><strong>{c.n.toLocaleString('en-US')}</strong> {c.words}</li>)}</ul>}
      {(trouble.length > 0 || (fix && st !== 'paused')) && <div class={'jobproblems ' + (trouble.some((t) => t.tone === 'bad') || st === 'failed' ? 'bad' : 'warn')}>
        {trouble.map((t) => (
          <p key={t.text}><span>{t.text}</span>
            {t.retry && again && <button type="button" class="small" onClick={again}>Retry {t.retry.toLocaleString('en-US')}</button>}
            {t.settings && settings && <button type="button" class="linkbtn" onClick={() => settings(t.settings!.keys)}>Open {t.settings.name} settings →</button>}</p>
        ))}
        {fix && st !== 'paused' && <p><span>Then it carries on by itself.</span><button type="button" class="small primary" onClick={fix.run}>{fix.label}</button></p>}
      </div>}
      <details class="jobdetails joblog" open={log} onToggle={(e) => setLog((e.currentTarget as HTMLDetailsElement).open)}>
        <summary>{log ? 'Hide technical log' : 'Show technical log'}</summary>
        {log && <>
          {copyText && <button type="button" class="linkbtn jobcopy" onClick={() => copyText(job.log.join('\n'))}>Copy log</button>}
          {!!job.lines.length && <Rows kind="tidylines">{job.lines.map((l, i) => <Row key={i} dot={l.tone} title={<>{toneWords[l.tone] && <span class="sr">{toneWords[l.tone]}: </span>}{l.text}</>} />)}</Rows>}
          <pre role="log">{job.log.join('\n')}</pre>
        </>}
      </details>
    </Card>
  );
}

/** A job this window didn't start (the agent's, a terminal's): what it is, since when, and where it has got to. */
export function RunningCard({ lock, now, stop, stopping }: { lock: library.TidyUp['lock'] & {}; now?: library.TidyRunning['now']; stop?: () => void; stopping?: boolean }) {
  const title = jobTitle(lock.kind, lock.action, lock.flags || []);
  const p = now?.progress && now.progress.total ? { done: now.progress.done || 0, total: now.progress.total, label: now.progress.label || '', note: now.progress.note, eta: now.progress.eta } : undefined;
  return (
    <Card kind="tidyjob" id="tidyRunning">
      <p class="sr" role="status">{title}: {stopping ? 'stopping' : now?.step ? `step ${now.step.n} of ${now.step.total}, ${now.step.text}` : 'running'}</p>
      <CardHead title={stopping ? `${title}: stopping` : title}>
        {stopping ? <button class="small" disabled title="It stops at its next safe point, so nothing is left half done">Stopping…</button>
          : stop && <button class="small" onClick={stop} title="It stops at a safe point; run it again to carry on where it left off">Stop</button>}
      </CardHead>
      {now?.step && <p class="tidystep">Step {now.step.n} of {now.step.total} · {now.step.text}</p>}
      <Bar title={title} p={p} idle="Working…" />
      {stopping ? <p class="muted tidynow">Stopping at the next safe point.</p>
        : p?.note && <p class="muted tidynow">Now: {p.note}</p>}
      <p class="muted">Started {startedText(lock.start)}, outside this window, and carries on with it closed. The buttons below wait until it's done.</p>
    </Card>
  );
}

export function staleFlags(s: { kind: string; action: string; flags?: string[] | null }): string[] | undefined {
  if (s.flags) return s.flags;
  const what = `${s.kind} ${s.action}`;
  if (what === 'tdarr setup' || what === 'inbox scan') return ['--apply'];
  return what === 'music lyrics' ? undefined : [];
}

/** A job that stopped part-way, and how to carry it on: as it is (with its flags), after asking again, or from where its choices were made. */
export function carryOn(s: { kind: string; action: string; flags?: string[] | null }, d: library.TidyUp, act: TidyActions, pick: (t: TidyTab) => void): { label: string; run: () => void } | { say: string } {
  const flags = staleFlags(s);
  const title = jobTitle(s.kind, s.action, flags), what = `${s.kind} ${s.action}`;
  // A lock that can't say how its job ran: start it again from its page, as it was meant.
  if (!flags) return { say: 'Start Add lyrics or Tidy lyrics again from Music: it picks up where it left off.' };
  // Which books were left alone isn't kept with the job: Apply again from the review, where they're chosen.
  if (what === 'books apply') return { label: 'Open the review', run: () => pick('books') };
  // Which run to put back isn't kept either: its Undo is still in Recently done.
  if (what === 'trash restore') return { say: "Press Undo beside it in Recently done again: what's back stays back." };
  // A step that asks first asks again, then carries on with that OK.
  const asks: Record<string, string> = {
    'music finalize': 'Navidrome is paused again while the swap finishes.',
    'music undo': 'Navidrome is paused again while the old library goes back.',
    'music free-space': `What is left of the old library goes to ${d.trash}.`,
    'books undo': "Calibre-Web is paused again while Calibre's database is put back.",
    'movies dedupe': `The extra copies left go to ${d.trash}, each checked again first.`,
    'tv dedupe': `The extra copies left go to ${d.trash}, each checked again first.`,
  };
  if (asks[what]) {
    return { label: 'Carry on…', run: () => act.ask({ title: `Carry on: ${title.charAt(0).toLowerCase() + title.slice(1)}?`, action: 'Carry on', lead: `It stopped part-way. It picks up where it left off. ${asks[what]}`, go: () => act.run(s.kind, s.action, [], true) }) };
  }
  return { label: 'Carry on', run: () => act.run(s.kind, s.action, flags) };
}

/** A films', TV's, or audiobooks' job stopped for want of ffmpeg, where the app can fetch it: Install, then the job again. */
export function installFix(job: TidyJob, d: library.TidyUp | null | undefined, act: TidyActions) {
  const ff = d?.checks.find((c) => c.id === 'ffmpeg' && !c.ok && c.install);
  if (!job.ended || job.ended.ok || !ff || !['movies', 'tv', 'audiobooks'].includes(job.kind)) return undefined;
  return { label: 'Install ffmpeg', run: () => act.install({ kind: job.kind, action: job.action }) };
}

/** A job running while another tab shows: one slim bar at the bottom, with Pause, Stop and the way to its tab. */
export function JobBar({ job, stop, open }: { job: TidyJob; stop: (pause?: boolean) => void; open: () => void }) {
  const far = howFar(job.progress);
  return (
    <div class="jobbar" role="status" aria-label={`${job.title}${far ? ': ' + far : ''}`}>
      <span class="jobbarname">{job.title}</span>
      {far && <span class="jobfar">{far}</span>}
      <span class="jobacts">
        {job.stopping ? <button type="button" class="small" disabled>Stopping…</button> : <>
          <button type="button" class="small" onClick={() => stop(true)}>Pause</button>
          <button type="button" class="small" onClick={() => stop(false)}>Stop</button></>}
        <button type="button" class="linkbtn" onClick={open}>Open {names[mediaTypeOf(job)] === 'Downloads' ? 'Inbox' : names[mediaTypeOf(job)]} →</button>
      </span>
    </div>
  );
}
