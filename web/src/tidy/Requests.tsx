// Requests: one page to ask for a film or a show, and to see where everything asked for stands. The search is over it,
// always; under it a list being asked for, what's on its way, what arrived, what's waited for and when it's looked for
// next, episodes shows lack, what airs or comes out soon, and what isn't out.
import type { ComponentChildren } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { clockText, never } from '../format';
import { errorText, go } from '../core';
import { BoxRow } from '../settings/Box';
import { whyWords } from './BestSheet';
import { AddList, Lists } from './RequestLists';
import { type Needs, MissingPart } from './RequestMissing';
import { Poster } from './RequestPoster';
import { UpcomingPart } from './RequestUpcoming';
import { day, inside, lookWords } from './requestDays';
import { changeRequests, readRequests, useRequests } from './requestsLive';
import { LibIcon } from './shared';

type Asked = requests.Row;
const keyOf = (r: { kind: string; id: number }) => `${r.kind}-${r.id}`;

/** What Seerr needs, from here: started, or its page opened. */
export interface RequestActs { start?: () => void; open: () => void; add?: () => void; needs?: Needs }

/** What its row says at the right. */
function end(r: Asked): string {
  switch (r.state) {
    case 'sending': return 'Requested';
    case 'approval': return 'Needs approval';
    case 'coming': return r.percent ? `${r.percent}%` : 'Ready soon';
    case 'arrived': return never(r.done) ? '' : day(r.done!);
    case 'soon': return never(r.out) ? 'No date yet' : day(r.out!);
    case 'again': return r.look ? 'Looking' : 'Trying again';
    case 'refused': return 'Not taken';
    case 'nothing': return 'Nothing to request';
  }
  return lookWords(r.next, r.look);
}
const note = (r: Asked) => (r.state === 'looking' ? whyWords[r.why || ''] : '');
/** What happened so far, for a row pressed open. */
function steps(r: Asked): string[] {
  const out: string[] = [];
  if (!never(r.asked)) out.push(`Requested ${inside(day(r.asked!))} at ${clockText(new Date(r.asked!))}${r.by && r.by !== 'this computer' ? `, ${r.by}` : ''}`);
  if (r.state === 'refused') out.push('Seerr blocks it, or its limit is reached');
  if (r.state === 'nothing') out.push('Every season is here or requested');
  if (r.state === 'again') out.push('Seerr couldn’t hand it on');
  if (r.state === 'approval') out.push('Approve it in Seerr');
  if (r.state === 'coming') out.push('Found a copy');
  if (r.state === 'arrived' && !never(r.done)) out.push(`Arrived ${inside(day(r.done!))} at ${clockText(new Date(r.done!))}`);
  return out;
}

/** What it's called; while that is looked up, a grey bar as high as the name. */
const nameOf = (r: Asked) => r.title || (r.unknown ? (r.kind === 'tv' ? 'Unknown show' : 'Unknown film') : '');
const Bar = ({ word }: { word?: string }) => <span class={word ? 'reqname' : 'reqname short'} role={word ? 'img' : undefined} aria-label={word} aria-hidden={word ? undefined : true} />;

/** One of them. Pressed, it opens in place: what happened so far, and what can be done about it. */
function Row({ r }: { r: Asked }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState('');
  const more = 'req-' + keyOf(r);
  const act = async (call: () => Promise<requests.List>) => { setBusy(true); setWhy(await changeRequests(call)); setBusy(false); };
  const lookable = r.state === 'looking' || r.state === 'again';
  const removable = !['arrived', 'coming'].includes(r.state);
  const name = nameOf(r);
  const sub = [r.year, note(r)].filter(Boolean).join(' · ') || (name ? '' : <Bar />);
  return (
    <li class={open ? 'reqopen' : undefined}>
      <BoxRow lead={<Poster r={r} />} name={<strong title={name || undefined}>{name || <Bar word="Loading" />}</strong>} sub={sub} end={<span class="muted">{end(r)}</span>} onOpen={() => setOpen(!open)} expanded={open} controls={more} />
      {open && <div class="reqmore" id={more}>
        <ul>{steps(r).map((x) => <li key={x}>{x}</li>)}</ul>
        {why && <p class="bad" role="alert">{why}</p>}
        {(lookable || removable) && <div class="reqacts">
          {lookable && <button type="button" class="small" disabled={busy || r.look} onClick={() => act(() => go().RequestsLook(r.kind, r.id))}>Look now</button>}
          {removable && <button type="button" class="small" disabled={busy} onClick={() => act(() => go().RequestsRemove(r.kind, r.id))}>Remove request</button>}
        </div>}
      </div>}
    </li>
  );
}

function Part({ id, head, rows, first = 6 }: { id: string; head: string; rows: Asked[]; first?: number }) {
  const [all, setAll] = useState(false);
  if (!rows.length) return null;
  return (
    <section class="setgroup reqpart" id={id} aria-labelledby={id + 'H'}>
      <h2 class="boxhead" id={id + 'H'}>{head} <span class="muted">{rows.length.toLocaleString()}</span></h2>
      <div class="setbox"><ul>{rows.slice(0, all ? undefined : first).map((r) => <Row key={keyOf(r)} r={r} />)}</ul></div>
      {!all && rows.length > first && <div class="boxfoot"><button type="button" class="linkbtn" onClick={() => setAll(true)}>Show all {rows.length.toLocaleString()}</button></div>}
    </section>
  );
}

const found: Record<string, string> = { here: 'In Library', blocked: 'Blocked in Seerr', coming: 'On the way', looking: 'Requested', soon: 'Requested', sending: 'Requested', approval: 'Requested', again: 'Requested' };

/** One found. Asked for, it says so once the homelab has it written down, with Undo while it is on the screen. */
function HitRow({ h, row, box }: { h: requests.Hit; row?: Asked; box: { current: HTMLInputElement | null } }) {
  const [mine, setMine] = useState(false);
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState('');
  const act = async (ask: boolean) => {
    setBusy(true);
    const no = await changeRequests(() => (ask ? go().RequestsAsk({ kind: h.kind, id: h.id, title: h.title, year: h.year, poster: h.poster }) : go().RequestsRemove(h.kind, h.id)));
    setWhy(no); setBusy(false);
    if (!no) { setMine(ask); box.current?.focus({ preventScroll: true }); }
  };
  const asked = row && !['arrived', 'refused', 'nothing'].includes(row.state);
  // The list is newer than the search: one removed since can be asked for again.
  const state = asked ? row.state : h.state && ['here', 'part', 'blocked'].includes(h.state) ? h.state : row?.state === 'arrived' ? 'here' : '';
  const kind = h.kind === 'tv' ? 'Show' : 'Film';
  const said = why || (row && ['refused', 'nothing'].includes(row.state) ? steps(row).pop() : '');
  return (
    <li>
      <BoxRow lead={<Poster r={h} />} name={<strong title={h.title}>{h.title}</strong>} sub={[h.year, kind, h.state === 'part' && 'Some seasons here'].filter(Boolean).join(' · ')}
        end={state && state !== 'part' ? <><span class="muted">{found[state]}</span>{mine && asked && state !== 'coming' && <button type="button" class="linkbtn" disabled={busy} aria-label={`Undo ${h.title}`} onClick={() => act(false)}>Undo</button>}</>
          : <button type="button" class="small" disabled={busy} aria-label={`Request ${h.title}${h.year ? `, ${h.year}` : ''}`} onClick={() => act(true)}>{busy ? 'Requesting…' : state === 'part' ? 'Request the rest' : 'Request'}</button>} />
      {said && <p class="bad reqwhy" role="alert">{said}</p>}
    </li>
  );
}

/** Looked up once typing pauses; only the last answer counts, and none is kept. */
function Hits({ q, rows, box }: { q: string; rows: Asked[]; box: { current: HTMLInputElement | null } }) {
  const [got, setGot] = useState<{ q: string; hits: requests.Hit[]; why?: string } | null>(null);
  useEffect(() => {
    let gone = false;
    const t = window.setTimeout(async () => {
      try {
        const f = await go().RequestsFind(q);
        if (!gone) { setGot({ q, hits: f.hits || [], why: f.trouble ? 'Seerr didn’t answer' : '' }); if (f.trouble) void readRequests(); }
      } catch (e) { if (!gone) setGot({ q, hits: [], why: errorText(e) }); }
    }, 350);
    return () => { gone = true; clearTimeout(t); };
  }, [q]);
  // What the last search found stays while the next one runs, so the page doesn't blink with each letter.
  if (!got) return <p class="muted reqsay" role="status">Searching…</p>;
  if (!got.hits.length) return <p class="muted reqsay" role="status">{got.q !== q ? 'Searching…' : got.why || `Nothing called “${q}”`}</p>;
  const by = new Map(rows.map((r) => [keyOf(r), r]));
  return (
    <section class="setgroup reqpart" id="reqFound" aria-label="Found" aria-busy={got.q !== q}><div class="setbox"><ul>
      {got.hits.map((h) => <HitRow key={keyOf(h)} h={h} row={by.get(keyOf(h))} box={box} />)}
    </ul></div></section>
  );
}

const troubles: Record<string, string> = { missing: 'Seerr isn’t installed', stopped: 'Seerr is stopped', setup: 'Seerr isn’t set up', silent: 'Seerr isn’t answering' };

export function RequestsPage({ act }: { act: RequestActs }) {
  const { list, unread } = useRequests();
  const [q, setQ] = useState('');
  const box = useRef<HTMLInputElement>(null);
  if (!list) return <p class="muted reqsay" role="status">{unread ? 'Requests couldn’t be read' : 'Reading…'}</p>;
  const rows = list.rows, trouble = list.trouble || '', word = q.trim();
  const of = (...states: string[]) => rows.filter((r) => states.includes(r.state));
  // Newest first as they come; what's looked for soonest, and what's out soonest, lead theirs.
  const by = (k: 'next' | 'out') => (a: Asked, b: Asked) => (never(a[k]) ? Infinity : Date.parse(a[k]!)) - (never(b[k]) ? Infinity : Date.parse(b[k]!)) || 0;
  const fix: [string, (() => void) | undefined] = trouble === 'stopped' ? ['Start', act.start] : trouble === 'setup' ? ['Set up', act.open] : trouble === 'missing' ? ['Add', act.add] : ['', undefined];
  return (
    <div class="reqpage" id="requests">
      {trouble ? <div class="setbox" id="reqTrouble" role="status"><BoxRow name={<strong>{troubles[trouble] || troubles.silent}</strong>} end={fix[1] && <button type="button" class="small" onClick={fix[1]}>{fix[0]}</button>} /></div>
        : <div class="reqtop">
          <label class="catfind"><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="8" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>
            <input ref={box} type="search" enterkeyhint="search" autocomplete="off" autocorrect="off" spellcheck={false} maxLength={100} placeholder="Search films and shows" aria-label="Search films and shows" value={q} onInput={(e) => setQ(e.currentTarget.value)} onKeyDown={(e) => { if (e.key === 'Escape' && q) { e.stopPropagation(); setQ(''); } }} />
            {q && <button type="button" class="reqclear" aria-label="Clear" onClick={() => { setQ(''); box.current?.focus(); }}><svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg></button>}</label>
          <AddList added={() => setQ('')} />
        </div>}
      <Lists lists={word && !trouble ? [] : list.lists || []} down={!!trouble} />
      {word && !trouble ? <Hits q={word} rows={rows} box={box} /> : <>
        <Part id="reqComing" head="On the way" rows={of('coming')} />
        <Part id="reqArrived" head="Arrived" rows={of('arrived')} first={3} />
        <Part id="reqLooking" head="Waiting for a copy" rows={of('sending', 'approval', 'again', 'looking', 'refused', 'nothing').sort(by('next'))} />
        <MissingPart shows={list.missing || []} running={!!list.lists?.some((b) => b.look)} needs={act.needs} />
        <UpcomingPart list={list.upcoming || []} />
        <Part id="reqSoon" head="Not out yet" rows={of('soon').sort(by('out'))} />
        {!rows.length && !list.lists?.length && !list.missing?.length && !list.upcoming?.length && !trouble && <p class="muted reqsay">Nothing requested yet</p>}
      </>}
    </div>
  );
}

/** Library's front page leads with it: how many are on the way, a press away. */
export function RequestsRow({ open }: { open: () => void }): ComponentChildren {
  const { list } = useRequests(true);
  if (!list || list.trouble === 'missing' && !list.rows.length) return null;
  const n = list.rows.filter((r) => r.state === 'coming').length;
  return <div class="setbox" id="tidyRequests"><BoxRow lead={<LibIcon kind="requests" />} name={<strong>Requests</strong>} onOpen={open} end={!!n && <span class="muted">{n.toLocaleString()} on the way</span>} /></div>;
}
