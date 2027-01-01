// Fix all (homelab media fix): one card at the top of Library, and its sheet in Connect apps' shape: what was found, how far
// it is, then what it did with an Undo for each. What only a person can say comes first.
import { useEffect, useState } from 'preact/hooks';
import { render } from '../parts/guard';
import type { ComponentChildren } from 'preact';
import { ago } from '../format';
import { mayChange } from '../core';
import { hostOnlyJob, hostOnlyWords } from '../mirror';
import { Card } from '../parts/Card';
import { Sheet } from '../parts/Sheet';
import { Icon } from '../Icon';
import { LibIcon } from './shared';
import type { TidyJob } from './types';
import { count } from './words';

const words: Record<string, string> = {
  'films-twice': 'Extra film copies', 'films-names': 'Film names', 'episodes-twice': 'Extra episode copies', 'episodes-names': 'Episode names',
  'music-names': 'Song names', 'music-twice': 'Music copies', 'music-loose': 'Songs out of place', albums: 'Album names', books: 'Book details',
  'film-series': 'Film series', narrators: 'Narrator names', pictures: 'Author pictures', series: 'Audiobook series', collections: 'Audiobook collections',
  artists: 'Artists with two names', 'books-held': 'Books that look misfiled',
};
const fieldNames: Record<string, string> = { title: 'Title', author: 'Author', authors: 'Author', series: 'Series', series_index: 'Number', publisher: 'Publisher', tags: 'Genre', cover: 'Cover' };

/** try: one thing of a part, chosen by homelab from its list; untry puts it back. */
export type FixAction = 'look' | 'all' | 'undo' | 'try' | 'untry';
export interface FixProps {
  fix: library.FixAll;
  /** This window's own Fix all, look or Undo; null when it runs none. */
  job: TidyJob | null;
  /** Another Library job of this window's is running: nothing starts beside it. */
  busy: boolean;
  /** This window has looked: Fix all is offered even if a library couldn't be read. */
  looked: boolean;
  /** Why the last one didn't finish; '' otherwise. */
  error: string;
  run: (action: FixAction, part?: string) => void;
  stop: () => void;
  /** What one part would change, thing by thing. */
  rows: (part: string) => Promise<library.FixRow[]>;
  /** The artist names to pick from. */
  answer: (id: string) => void;
  open: () => void;
  close: () => void;
}

/** Something here was never looked at, so what Fix all would do there isn't listed yet: Check comes first. */
const first = (p: FixProps) => !!p.fix.unlooked && !p.looked;
const running = (p: FixProps) => !!(p.job && !p.job.ended) || !!p.fix.now;
const at = (p: FixProps) => Object.entries(p.job?.parts || {}).find(([, x]) => x.state === 'running' || x.state === 'waiting' || x.state === 'looking' || x.state === 'checking')?.[0] || p.fix.now || '';
const fixed = (r?: library.FixRun | null) => (r?.parts || []).reduce((n, x) => n + (x.undone ? 0 : x.done), 0);
const needs = (f: library.FixAll) => f.needs.reduce((n, x) => n + x.n, 0);
/** Whether it's still looking, which changes nothing: a Fix all looks at every library first. */
const looks = (p: FixProps) => p.job?.action === 'look' || p.job?.parts?.[at(p)]?.state === 'looking';
/** Whether it's at one part only, asked for by its own button. */
const single = (p: FixProps) => p.job?.action === 'try' || p.job?.action === 'untry';
const back = (p: FixProps) => p.job?.action === 'undo' || p.job?.action === 'untry';
const checking = (p: FixProps) => p.job?.parts?.[at(p)]?.state === 'checking';
const doing = (p: FixProps) => (back(p) ? 'Putting it back' : checking(p) ? 'Checking it worked' : p.job?.action === 'try' ? 'Trying one' : looks(p) ? 'Checking your libraries' : p.job?.action === 'new' ? 'Tidying what’s new' : 'Tidying up');

/** What the card says, and its one button. */
function standing(p: FixProps): { mark: string; tone: string; title: string; sub: string; go: { label: string; run: () => void; main?: boolean } | null } {
  const f = p.fix, done = fixed(f.last), left = needs(f);
  const show = { label: 'Show…', run: p.open };
  if (running(p)) return { mark: '✦', tone: '', title: doing(p), sub: words[at(p)] || 'Starting', go: show };
  if (f.count) return { mark: '✦', tone: '', title: `${count(f.count, 'thing')} to tidy`, sub: f.cut ? 'Cut off part-way' : 'Names, pictures and doubles', go: mayChange() ? { label: 'Fix all…', run: p.open, main: true } : show };
  if (f.unlooked) return { mark: '✦', tone: '', title: 'Names, pictures and doubles', sub: 'Not checked yet', go: mayChange() ? { label: 'Check', run: () => p.run('look') } : null };
  const stuck = (f.stuck || []).length;
  const sub = [done ? `${done.toLocaleString()} fixed` : '', left ? `${left.toLocaleString()} ${left === 1 ? 'needs' : 'need'} you` : ''].filter(Boolean).join(' · ');
  if (stuck) return { mark: '!', tone: ' warn', title: `${stuck.toLocaleString()} couldn’t be fixed`, sub: sub || 'Everything else is tidy', go: show };
  return { mark: '✓', tone: ' ok', title: 'Library is tidy', sub: sub || 'Nothing to fix', go: f.last || left ? show : null };
}

/** past: History's, which says what the last one did. The front page's goes once nothing is left for it to say. */
export function FixCard(p: FixProps & { past?: boolean }) {
  const s = standing(p);
  if (p.past) {
    const done = fixed(p.fix.last);
    if (!done || running(p)) return null;
    return (
      <Card kind="fixcard" id="tidyFixed">
        <span class="fixmark ok" aria-hidden="true">✓</span>
        <span class="fixwords"><strong>{done.toLocaleString()} fixed</strong><span class="muted">Fix all, {ago(p.fix.last!.at)}</span></span>
        <button type="button" class="small" onClick={p.open}>Show…</button>
      </Card>
    );
  }
  // Tidy, and nothing asked of anyone: only the one that just finished here says so.
  if (s.tone === ' ok' && !p.job?.ended && !needs(p.fix)) return null;
  return (
    <Card kind="fixcard" id="tidyFix">
      <span class={'fixmark' + s.tone} aria-hidden="true">{s.mark}</span>
      <span class="fixwords"><strong>{s.title}</strong><span class="muted">{s.sub}</span></span>
      {s.go && <button type="button" class={s.go.main ? 'primary small' : 'small'} disabled={p.busy && !running(p)} onClick={s.go.run}>{s.go.label}</button>}
    </Card>
  );
}

const Row = ({ kind, name, sub, faded, children }: { kind: string; name: string; sub?: string; faded?: boolean; children?: ComponentChildren }) => (
  <li class={'fixrow' + (faded ? ' faded' : '')}><LibIcon kind={kind} /><span class="fixname"><strong>{name}</strong>{sub && <span class="muted">{sub}</span>}</span><span class="muted fixend">{children}</span></li>
);

const Tick = ({ label = 'Done' }: { label?: string }) => <span class="fixtick" role="img" aria-label={label}>✓</span>;

const rowsShown = 40;
/** One thing it would set right: its name, whose or where it is, and each change, old to new. */
const Change = ({ r }: { r: library.FixRow }) => (
  <li><strong>{r.name}</strong>{r.sub && <span class="muted">{r.sub}</span>}
    {(r.changes || []).map((c, i) => <span key={i} class="fixchange">
      {c.field === 'kept' ? <><span class="muted">Kept</span> {c.new}</> : <>{fieldNames[c.field] && <span class="muted">{fieldNames[c.field]}</span>} {c.old && <><s>{c.old}</s><span class="muted" aria-label="becomes"> → </span></>}{c.new || <span class="muted">None</span>}</>}
    </span>)}</li>
);

/** A part and how many: pressed, it opens what would change (nothing is changed by looking). */
function Part({ x, sub, rows, tryOne }: { x: library.FixFound; sub?: string; rows: FixProps['rows']; tryOne?: { run: () => void; busy: boolean } }) {
  const [open, setOpen] = useState(false), [list, setList] = useState<library.FixRow[] | null>(null), [bad, setBad] = useState(false), [all, setAll] = useState(false);
  useEffect(() => {
    if (!open) return;
    let here = true;
    setBad(false);
    rows(x.id).then((l) => { if (here) setList(l || []); }).catch(() => { if (here) setBad(true); });
    return () => { here = false; };
  }, [open, x.n]);
  const shown = all ? list || [] : (list || []).slice(0, rowsShown), more = x.n - shown.length;
  return (
    <li class={'fixpart' + (open ? ' open' : '')}>
      <button type="button" class="fixrow fixopen" aria-expanded={open} data-part={x.id} onClick={() => setOpen(!open)}>
        <LibIcon kind={x.kind} /><span class="fixname"><strong>{words[x.id] || x.id}</strong>{sub && <span class="muted">{sub}</span>}</span>
        <span class="muted fixend">{x.n.toLocaleString()}<Icon name="chevron" /></span>
      </button>
      {open && (bad ? <p class="muted fixsay">Couldn’t read the list.</p> : !list ? <p class="muted fixsay">Reading…</p> : !list.length ? <p class="muted fixsay">Listed after the next check</p> : <>
        {tryOne && !!list.length && <button type="button" class="small fixtry" disabled={tryOne.busy} title="Changes the first one, then checks it" onClick={tryOne.run}>Try one</button>}
        <ul class="fixchanges">
        {shown.map((r, i) => <Change key={i} r={r} />)}
        {more > 0 && <li>{!all && list.length > rowsShown ? <button type="button" class="linkbtn" onClick={() => setAll(true)}>Show more</button> : <span class="muted">{`and ${more.toLocaleString()} more`}</span>}</li>}
      </ul></>)}
    </li>
  );
}

/** What Try one did, each with what changed, whether the library has it so, and its Undo. */
function Tried(p: FixProps) {
  const tried = p.fix.tried || [];
  if (!tried.length) return null;
  return <section aria-labelledby="fixTried"><h3 id="fixTried">Tried</h3><ul class="fixlist">{tried.map((x) => (
    <li key={x.id} class="fixrow fixtried" data-tried={x.id}><LibIcon kind={x.kind} />
      <span class="fixname">{x.row && <ul class="fixchanges"><Change r={x.row} /></ul>}
        {x.checked ? <span class="muted"><span class="fixtick" aria-hidden="true">✓</span> Checked</span> : <span class="warn">{x.why || 'Couldn’t be checked'}</span>}</span>
      <span class="muted fixend">{x.undo && mayChange() && <button type="button" class="linkbtn" aria-label={`Undo ${words[x.id]}, the one tried`} disabled={p.busy} onClick={() => p.run('untry', x.id)}>Undo</button>}</span>
    </li>))}</ul></section>;
}

function Needs(p: FixProps) {
  if (!p.fix.needs.length) return null;
  return <section aria-labelledby="fixNeeds"><h3 id="fixNeeds">Needs you</h3><ul class="fixlist">{p.fix.needs.map((x) => (x.id === 'books-held'
    ? <Part key={x.id} x={x} sub="Left as they are" rows={p.rows} />
    : <Row key={x.id} kind={x.kind} name={words[x.id]} sub="Pick the name to keep">
      {x.n.toLocaleString()}{hostOnlyJob('music', 'cleanup') ? <span class="hostonly">{hostOnlyWords}</span> : <button type="button" class="small" onClick={() => p.answer(x.id)}>Choose…</button>}
    </Row>))}</ul></section>;
}

/** The rows while it runs: what was there to set right (or put back), each with how far it is. */
function Going(p: FixProps) {
  const parts = p.job?.parts || {}, on = at(p), undoing = back(p);
  const listed = (single(p) ? [] : undoing ? (p.fix.last?.parts || []).filter((x) => x.undo || parts[x.id]).map((x) => ({ id: x.id, kind: x.kind, n: x.done })) : p.fix.found);
  const more = Object.keys(parts).filter((id) => !listed.some((x) => x.id === id)).map((id) => ({ id, kind: kindOf(id), n: single(p) ? 1 : 0 }));
  return <ul class="fixlist">{[...listed, ...more].map((x) => {
    const s = parts[x.id];
    const end = s?.state === 'done' ? <>{(undoing ? x.n : s.done).toLocaleString()} <Tick /></> : s?.state === 'failed' ? <span class="warn">Not done</span>
      : s?.state === 'looked' && !x.n ? <Tick label="Checked" />
      : x.id === on ? <>{s?.state === 'waiting' ? 'Waiting' : s?.of && s.done < s.of ? `${s.done.toLocaleString()} of ${s.of.toLocaleString()}` : ''} <span class="spinner" aria-hidden="true" /></> : x.n ? x.n.toLocaleString() : '';
    return <Row key={x.id} kind={x.kind} name={words[x.id] || x.id} sub={s?.state === 'failed' ? s.why : x.id === on ? s?.doing : undefined} faded={!s && x.id !== on}>{end}</Row>;
  })}</ul>;
}

const kindOf = (id: string) => (id.startsWith('films') ? 'movies' : id.startsWith('episodes') ? 'tv' : id === 'books' ? 'books' : id === 'film-series' ? 'movies' : ['narrators', 'pictures', 'series', 'collections'].includes(id) ? 'audiobooks' : 'music');

/** How much of it is done, 0 to 100: each part by how many it has, the one at hand by how far it is. */
export function share(p: FixProps): number {
  const parts = p.job?.parts || {};
  let all = 0, done = 0;
  const listed = p.job?.action === 'undo' ? (p.fix.last?.parts || []).filter((x) => x.undo || parts[x.id]).map((x) => ({ id: x.id, n: x.done })) : p.fix.found;
  for (const x of listed) {
    const s = parts[x.id];
    all += x.n;
    done += s?.state === 'done' || s?.state === 'failed' ? x.n : s?.of ? x.n * Math.min(1, s.done / s.of) : 0;
  }
  return all ? Math.floor((done / all) * 100) : 0;
}

const stuckShown = 12;
/** What it couldn't set right, each with why, and all of them copied with one press for whoever helps. */
function Stuck({ rows, more, again }: { rows: library.FixStuck[]; more: library.FixDone[]; again?: ComponentChildren }) {
  const [all, setAll] = useState(false), [said, setSaid] = useState('Copy for help');
  if (!rows.length && !more.length) return null;
  const copy = async () => {
    const text = [...more.map((x) => `${words[x.id] || x.id}: ${x.why || 'left as they were'}`), ...rows.map((x) => `${words[x.part] || x.part}: ${x.name}: ${x.why}`)].join('\n');
    try { if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(text); else await navigator.clipboard.writeText(text); setSaid('Copied'); } catch { setSaid('Not copied'); }
  };
  return <section aria-labelledby="fixNot"><h3 id="fixNot" class="fixnot">Not fixed<span><button type="button" class="linkbtn" onClick={copy}>{said}</button>{again}</span></h3><ul class="fixlist">
    {more.map((x) => <Row key={x.id} kind={x.kind} name={words[x.id] || x.id} sub={x.why || 'Left as they were'} />)}
    {(all ? rows : rows.slice(0, stuckShown)).map((x) => <Row key={x.part + x.id} kind={x.kind} name={x.name || words[x.part]} sub={x.why.charAt(0).toUpperCase() + x.why.slice(1)} />)}
    {!all && rows.length > stuckShown && <li class="fixrow"><button type="button" class="linkbtn" onClick={() => setAll(true)}>{`Show ${(rows.length - stuckShown).toLocaleString()} more`}</button></li>}
  </ul></section>;
}

function Body(p: FixProps) {
  const f = p.fix, going = running(p), last = f.last, mine = !!p.job && !p.job.ended, change = mayChange();
  // What came of the last one: a part that fixed nothing is said apart, with why, never under Fixed.
  const ended = (last?.parts || []).filter((x) => x.done), stuck = f.stuck || [];
  // One whose things are listed below, each with its own why, isn't said twice.
  const not = (last?.parts || []).filter((x) => x.why || !x.done && x.failed && !stuck.some((k) => k.part === x.id));
  const looking = mine && (looks(p) || single(p));
  const summary = going ? (looking ? '' : mine ? `${share(p)}%` : 'Under way') : f.count ? `${f.count.toLocaleString()} to fix` : last ? [fixed(last) ? `${fixed(last).toLocaleString()} fixed` : '', ago(last.at)].filter(Boolean).join(' · ') : '';
  return (
    <>
      <div class="fixhead"><h2 id="fixTitle">{going ? doing(p) : 'Tidy up'}</h2><span id="fixSummary" class="muted" aria-live="polite">{summary}</span></div>
      {going && !looking && mine && <div class="progress fixbar"><div class="track" role="progressbar" aria-label={doing(p)} aria-valuemin={0} aria-valuemax={100} aria-valuenow={share(p)}><span class="fill" style={{ width: `${share(p)}%` }} /></div></div>}
      <div class="fixbody">
        {p.error && !going && <p class="bad" role="alert">{p.error}</p>}
        {going ? <Going {...p} /> : <>
          <Tried {...p} />
          <Needs {...p} />
          {!!f.count && <section aria-labelledby="fixFound"><h3 id="fixFound">Found</h3><ul class="fixlist">{f.found.map((x) => <Part key={x.id} x={x} rows={p.rows} tryOne={change ? { run: () => p.run('try', x.id), busy: p.busy } : undefined} />)}</ul></section>}
          <Stuck rows={stuck} more={not} again={!f.count && change && <button type="button" class="linkbtn" id="fixAgain" disabled={p.busy} onClick={() => p.run('all')}>Try again</button>} />
          {!!ended.length && <section aria-labelledby="fixDone"><h3 id="fixDone" class="fixnot">{last!.stopped ? 'Fixed before it stopped' : 'Fixed'}{!f.count && change && ended.filter((x) => x.undo).length > 1 && <button type="button" class="linkbtn" id="fixUndoAll" disabled={p.busy} onClick={() => p.run('undo')}>Undo all</button>}</h3><ul class="fixlist">{ended.map((x) => (
            <Row key={x.id} kind={x.kind} name={words[x.id] || x.id}>
              <span>{x.done.toLocaleString()}{x.checked && <> <Tick label="Checked" /></>}</span>
              {x.undone ? 'Put back' : x.undo && change ? <button type="button" class="linkbtn" aria-label={`Undo ${words[x.id]}`} disabled={p.busy} onClick={() => p.run('undo', x.id)}>Undo</button> : null}
            </Row>))}</ul></section>}
          {!f.count && !ended.length && !f.tried?.length && !not.length && !f.needs.length && !stuck.length && <p class="muted">Nothing to fix.</p>}
        </>}
      </div>
      <div class="row fixfoot">
        <span class="muted fixnote">{going ? 'Carries on if you close this' : f.count && first(p) ? 'Not everything is checked yet' : f.count ? 'Nothing is deleted. Undo any of it.' : ''}</span>
        <span class="grow" />
        {going ? <>
          {mine && <button type="button" class="btn" disabled={p.job!.stopping} onClick={p.stop}>{p.job!.stopping ? 'Stopping…' : 'Stop'}</button>}
          <button type="button" class="btn" data-closes onClick={p.close}>Hide</button>
        </> : f.count && change ? <>
          <button type="button" class="btn" data-closes onClick={p.close}>Not now</button>
          <button type="button" class="primary small" id={first(p) ? 'fixCheck' : 'fixAll'} disabled={p.busy} onClick={() => p.run(first(p) ? 'look' : 'all')}>{first(p) ? 'Check' : 'Fix all'}</button>
        </> : <>
          <button type="button" class="primary small" data-closes onClick={p.close}>Done</button>
        </>}
      </div>
    </>
  );
}

export const mountFixSheet = (el: Element, p: FixProps | null) => render(<Sheet id="fixSheet" titleId="fixTitle" onClose={() => p?.close()}>{p ? <Body {...p} /> : null}</Sheet>, el);
