// The Downloads side of Overview: the watched folders, what needs a look, and what was filed today.
import type { ComponentChildren } from 'preact';
import { useContext, useState } from 'preact/hooks';
import { osName } from '../core';
import { hostOnlyJob, hostOnlyWords } from '../mirror';
import { Address } from '../parts/Address';
import { Empty } from '../parts/Empty';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Widget } from '../finances/ui/Widget';
import { Stat } from '../finances/ui/Amount';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { busy, count, names, SECTIONS, shown, size } from './words';
import { Elsewhere, Go, LibIcon, OnHost } from './shared';
import { Fold, FoldGroup, FoldRow } from './Fold';
import type { Todo } from './todos';
import { needsYou } from './needsYou';

/** When Tidy Up files what's in the watched folders (TIDY_INBOX_WHEN). */
const WHENS: [string, string][] = [['arrive', 'As things arrive'], ['daily', 'Once a day, 3 AM'], ['manual', 'Only when I press it']];

/** A folder's own name, the last part of its path. */
const folderName = (p: string) => p.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || p;

export function InboxWidget({ d, job, act }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions }) {
  const ib = d.inbox;
  const folders = ib.folders || [];
  const gone = new Set(ib.gone || []);
  const when = ib.when || 'arrive';
  const add = async () => {
    const p = await act.pickFolder?.();
    if (p && !folders.includes(p)) act.inbox([...folders, p], when);
  };
  // While a job runs (here or elsewhere), the card's controls wait, as every button on the screen does.
  const other = useContext(Elsewhere);
  const waits = busy(job) || !!other;
  const state = (f: string) => gone.has(f) ? "Not there now: plug in its drive" : !ib.watching ? "Not watched: the homelab's background work is off in Settings" : when === 'manual' ? 'Tidied when you press Tidy up now' : when === 'daily' ? 'Tidied once a day, after 3 AM' : 'Watched: tidied as things arrive';
  return (
    <Widget title="Drop anything here" span="all" kind="tidyinbox">
      <fieldset class="tidyinboxset" disabled={waits}>
      <Rows kind="fx-rows tidytodo">
        {folders.map((f) => (
          <Row key={f} lead={<LibIcon kind="folder" />} title={folderName(f)} sub={`${f} · ${state(f)}`} subTone={gone.has(f) ? 'warn' : undefined}
            end={folders.length > 1 && <button class="small" aria-label={`Remove ${folderName(f)}`} onClick={() => act.inbox(folders.filter((x) => x !== f), when)}>Remove</button>} />
        ))}
        <Row lead={<LibIcon kind="inbox" />} title="Add a folder…" sub="Another folder, or a folder on a drive, to watch" end={act.pickFolder ? <button class="small" onClick={add}>Add…</button> : <OnHost />} />
      </Rows>
      <div class="tidyinboxwhen">
        <span class="muted">Tidy up</span>
        <Segmented label="When what's in these folders is filed" value={when} pick={(v) => act.inbox(folders, v)} options={WHENS} />
      </div>
      </fieldset>
      <div class="tidyinboxgo"><button class="small" onClick={() => act.settings()}>More in Settings…</button></div>
      <p class="tidyinboxwhere muted">Your libraries live in {d.mediaRoot}. <button type="button" class="linkbtn" disabled={waits} title={waits ? "Waits for the job to finish" : undefined} onClick={() => act.places(true)}>Change where your libraries live…</button></p>
    </Widget>
  );
}

/** A time of day as the clock reads it: 9:41 AM. */
const clock = (at: string) => new Date(at).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });

/** The file manager's name, for its button. */
export const showIn = osName === 'mac' ? 'Show in Finder' : osName === 'windows' ? 'Show in Explorer' : 'Show the folder';

/** Needs a look: the downloads Tidy Up couldn't place (or Undo put back), each with why, and what the person can
 * say: it's a film, it's an episode, or leave it. Nothing else waits on them. */
export function NeedsLookWidget({ d, job, act, wide, todos, pick }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; wide?: boolean;
  /** Library's front page: what couldn't be placed, then these chores, in one box of rows (five, then Show all). */
  todos?: Todo[];
  /** A chore's name opens its library (its button still does the thing, and opens nothing). */
  pick?: (t: TidyTab) => void }) {
  const needs = d.needs || [];
  if (!needs.length && !todos?.length) return null;
  const opt = (v: string) => v ? [v] : [];
  // What Look it up found, as the choice's id: the name and year it files under.
  const titleChoices = (kind: 'movie' | 'show') => (v: Record<string, string>) => act.titles(kind, kind === 'movie' ? v.title : v.show).then((list) => list.map((t) => ({
    id: JSON.stringify([t.name, t.year || 0]), title: t.name, sub: [t.year ? String(t.year) : '', 'from ' + t.from].filter(Boolean).join(' · '),
  })));
  const picked = (v: Record<string, string>): [string, string] | null => {
    try { const [n, y] = JSON.parse(v.picked || ''); return [String(n), y ? String(y) : '']; } catch { return null; }
  };
  const film = (x: media.Need) => act.ask({
    title: `Which film is ${x.name}?`, lead: "Its title, and its year if you know it, or Look it up and pick it: it's renamed to that and filed in Movies.", action: 'File it',
    fields: [{ key: 'title', label: 'Film' }, { key: 'year', label: 'Year', number: true, optional: true }],
    find: { label: 'Look it up', what: 'Films found', needs: 'title', optional: true, run: titleChoices('movie'),
      none: 'Nothing by that name. Check the spelling, or file it as typed.' },
    go: (v) => { const p = picked(v); act.run('inbox', 'name', [x.path, 'movie', ...(p ? [p[0], ...opt(p[1])] : [v.title, ...opt(v.year)])]); },
  });
  // Songs with no names: the artist and album, looked up on MusicBrainz, and the one they are picked.
  const album = (x: media.Need) => act.ask({
    title: `Which album is ${x.name}?`, action: 'File them',
    lead: "Its name, and the artist if you know it. It's looked up on MusicBrainz: pick the one these songs are, and they get the album's names and are filed in Music.",
    fields: [{ key: 'artist', label: 'Artist', optional: true }, { key: 'album', label: 'Album' }],
    find: {
      label: 'Look it up', what: 'Albums found',
      run: (v) => act.albums(v.artist, v.album).then((list) => list.map((a) => ({
        id: a.id, title: a.title, sub: [a.artist, a.year, count(a.songs, 'song'), [a.format, a.country].filter(Boolean).join(', ')].filter(Boolean).join(' · '),
      }))),
      none: 'MusicBrainz has no album by that name. Check the spelling, or leave the artist out.',
    },
    go: (v) => act.run('inbox', 'name', [x.path, 'album', v.picked]),
  });
  const episode = (x: media.Need) => act.ask({
    title: `Which show is ${x.name}?`, lead: "The show and the season, and the episode if it's one: it's renamed to that and filed in TV. A folder of episodes keeps each one's own number.", action: 'File it',
    fields: [{ key: 'show', label: 'Show' }, { key: 'season', label: 'Season', number: true }, { key: 'episode', label: 'Episode', number: true, optional: true }],
    find: { label: 'Look it up', what: 'Shows found', needs: 'show', optional: true, run: titleChoices('show'),
      none: 'Nothing by that name. Check the spelling, or file it as typed.' },
    go: (v) => act.run('inbox', 'name', [x.path, 'episode', picked(v)?.[0] || v.show, v.season, ...opt(v.episode)]),
  });
  // Songs the library has already (music_tidy's DUPE): Keep both, or Trash it, rather than naming them.
  const dupe = (x: media.Need) => /^(Still couldn't file it: )?Already in your library/.test(x.why);
  const buttons = (x: media.Need) => <>
    {x.kind === 'music' && (dupe(x) ? <>
      <Go label="Keep both" job={job} title={`File ${x.name} beside the copy you have`} onClick={() => act.run('inbox', 'keep', [x.path])} />
      {!hostOnlyJob('inbox', 'discard') && <Go label="Trash it" job={job} title={`${x.name} goes to the Trash: the copy in your library stays`} onClick={() => act.run('inbox', 'discard', [x.path])} />}
    </> : <Go label="Name these songs…" job={job} onClick={() => album(x)} />)}
    {(x.kind === 'movies' || x.kind === 'tv') && <>
      <Go label="It's a film…" job={job} onClick={() => film(x)} />
      <Go label="It's an episode…" job={job} onClick={() => episode(x)} />
    </>}
  </>;
  if (todos) return <NeedsYou d={d} job={job} act={act} todos={todos} pick={pick} blocked={(x) => !dupe(x) && /couldn't file/i.test(x.why)} buttons={buttons} />;
  return (
    <Widget title="Needs a look" span={wide ? 'all' : 1} kind="tidyneedslook" actions={<span class="tidycount" title={count(needs.length, 'thing')}>{needs.length}</span>}>
      <p class="muted tidyneedslead">{needs.length === 1 ? "It couldn't be placed; nothing else waits on it." : "These couldn't be placed; nothing else waits on them."}</p>
      <Rows kind="fx-rows tidytodo">
        {needs.map((x) => (
          <Row key={x.path} lead={<LibIcon kind={x.kind || 'inbox'} />} title={x.name} sub={x.why} subTone="warn"
            end={act.doing?.[x.path] ? <span class="muted tidyneedsgo" role="status">{act.doing[x.path]}</span> : <span class="tidyneedsgo">
              {x.kind === 'music' && (dupe(x) ? <>
                <Go label="Keep both" job={job} title={`File ${x.name} beside the copy you have`} onClick={() => act.run('inbox', 'keep', [x.path])} />
                {!hostOnlyJob('inbox', 'discard') && <Go label="Trash it" job={job} title={`${x.name} goes to the Trash: the copy in your library stays`} onClick={() => act.run('inbox', 'discard', [x.path])} />}
              </> : <Go label="Name these songs…" job={job} onClick={() => album(x)} />)}
              {(x.kind === 'movies' || x.kind === 'tv') && <>
                <Go label="It's a film…" job={job} onClick={() => film(x)} />
                <Go label="It's an episode…" job={job} onClick={() => episode(x)} />
              </>}
              {act.reveal && <button class="small" onClick={() => act.reveal!(x.path)}>{showIn}</button>}
              <Go label="Leave it" job={job} title={`Leave ${x.name} where it is: it won't be filed`} onClick={() => act.run('inbox', 'leave', [x.path])} />
            </span>} />
        ))}
      </Rows>
    </Widget>
  );
}

/** What Needs you's rows are, in the order to see to them: nothing goes on until the first are, the second only you can say. */
const RANKS = ['Blocked', 'Needs a look', 'Can be tidier', hostOnlyWords, 'Waiting'];
/** This many downloads waiting for one reason are one line. */
const ALIKE = 3;

/** A reason said of one, said of many. */
const ofMany = (why: string) => why.replace('what it is', 'what they are').replace('which film it is from its name', 'which films they are from their names').replace("Couldn't file it", "Couldn't file them").replace('or leave it', 'or leave them').replace('You put it back. Say what it is', 'You put them back. Say what they are').replace(/^You put it back/, 'You put them back');

/** Downloads waiting for the same reason: how many and why, Leave all, and Show for each by name. */
function Alike({ xs, job, act, end }: { xs: media.Need[]; job: TidyJob | null; act: TidyActions; end: (x: media.Need) => ComponentChildren }) {
  const [open, setOpen] = useState(false);
  const many = count(xs.length, 'download'), going = xs.every((x) => act.doing?.[x.path]);
  const leaveAll = () => act.ask({ title: `Leave ${many}?`, lead: 'They stay where they are, and Library stops asking.', action: 'Leave all', go: () => act.run('inbox', 'leave', xs.map((x) => x.path)) });
  return <>
    <FoldRow lead={<LibIcon kind="inbox" />} name={many} sub={<span class={xs[0].waiting ? undefined : 'warn'}>{ofMany(xs[0].why)}</span>}
      end={<span class="tidyneedsgo">{going ? <span class="muted" role="status">Leaving…</span> : <Go label="Leave all" job={job} title="They stay where they are, and Library stops asking" onClick={leaveAll} />}
        <button type="button" class="small" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Hide' : 'Show'}</button></span>} />
    {open && xs.map((x) => <li key={x.path} class="tidyalike"><strong title={x.name}>{x.name}</strong>{end(x)}</li>)}
  </>;
}

/** Library's front page: everything waiting on you in one fold, by what's most pressing, for every kind of media or one. */
function NeedsYou({ d, job, act, todos, pick, blocked, buttons }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; todos: Todo[]; pick?: (t: TidyTab) => void;
  blocked: (x: media.Need) => boolean; buttons: (x: media.Need) => ComponentChildren }) {
  const [type, setType] = useState('all');
  const needs = d.needs || [], types = shown(d) as string[];
  const only = types.includes(type) ? type : 'all';
  // What throws things away comes after the rest; the first chore to do then has the main button.
  const chores = [...todos.filter((t) => !t.go?.risky), ...todos.filter((t) => t.go?.risky)].map((t, i) => ({ t, i, rank: t.warn ? 0 : t.look ? 1 : 2 })).sort((x, y) => x.rank - y.rank || x.i - y.i);
  const main = chores.find(({ t }) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost)?.t;
  const leave = (x: media.Need) => <Go label="Leave it" job={job} title={`Leave ${x.name} where it is: it won't be filed`} onClick={() => act.run('inbox', 'leave', [x.path])} />;
  const end = (x: media.Need) => act.doing?.[x.path] ? <span class="muted tidyneedsgo" role="status">{act.doing[x.path]}</span>
    : <span class="tidyneedsgo">{buttons(x)}{act.reveal && <button class="small" onClick={() => act.reveal!(x.path)}>{showIn}</button>}{leave(x)}</span>;
  // Downloads waiting for the same reason are one line, with one button for them all: the reason isn't said on each.
  const alike = new Map<string, media.Need[]>();
  for (const x of needs) { const k = [x.waiting ? 1 : 0, x.kind || '', x.why].join('|'); alike.set(k, [...(alike.get(k) || []), x]); }
  const place = (x: media.Need) => (x.waiting ? 4 : blocked(x) ? 0 : 1);
  const all = [
    ...[...alike].flatMap(([k, xs]) => xs.length >= ALIKE
      ? [{ rank: place(xs[0]), kind: xs[0].kind, row: <Alike key={'alike' + k} xs={xs} job={job} act={act} end={end} /> }]
      : xs.map((x) => ({ rank: place(x), kind: x.kind, row: <FoldRow key={x.path} lead={<LibIcon kind="inbox" />} name={x.name} sub={<span class={x.waiting ? undefined : 'warn'}>{x.why}</span>} end={end(x)} /> }))),
    // What only the Mac can do is under a heading that says so once, not on each row.
    ...chores.map(({ t, i, rank }) => ({ rank: rank === 2 && t.go?.onHost ? 3 : rank, kind: t.kind === 'lyrics' ? 'music' : t.kind, row: <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} open={pick && (SECTIONS as readonly string[]).includes(t.kind) ? { label: `Open ${names[t.kind]}`, go: () => pick(t.kind as TidyTab) } : undefined}
      name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
      sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.away ? <Address text={t.sub} /> : t.sub}</span> : undefined}
      end={<>{!!t.gain && <span class="tidygain">{size(t.gain)}</span>}{t.go && (t.go.onHost ? rank !== 2 && <OnHost /> : <Go label={t.go.label} free={t.go.free} primary={t === main} job={job} onClick={t.go.run} />)}</>} /> })),
  ];
  // The computer's own (its drive away, a tool missing) holds up every kind, so it shows with each.
  const list = all.filter((x) => only === 'all' || x.kind === only || x.kind === 'machine');
  const waiting = needs.filter((x) => !x.waiting).length + todos.filter((t) => t.go && !t.away).length;
  // What the sidebar's number counts, then the rest: the two say the same number.
  const mine = needsYou(d).length;
  // Opened, the whole list: the fold is the one step (a second Show all inside it was one too many).
  return (
    <Fold id="tidyNeeds" kind="tidyneeds tidyneedslook" head="Needs you" sub={mine && mine < waiting ? `${mine} waiting, ${waiting - mine} to tidy` : waiting ? count(waiting, 'thing') : todos[0]?.title}
      tools={<Segmented label="Kind of media" value={only} pick={setType} options={[['all', 'All'], ...types.map((k): [string, string] => [k, names[k]])]} />}>
      {RANKS.flatMap((name, r) => { const rows = list.filter((x) => x.rank === r).map((x) => x.row); return rows.length ? [<FoldGroup key={name} name={name} />, ...rows] : []; })}
      {!list.length && <li class="tidynone muted">Nothing for {names[only]}</li>}
    </Fold>
  );
}

/** Today's one line: how many downloads were filed and the libraries they went to, or how many were put back. */
function todaySaid(today: media.Filed[]): string {
  const filed = today.filter((f) => !f.undone);
  if (!filed.length) return `${today.length} put back`;
  return `${filed.length} filed · ${[...new Set(filed.map((f) => names[f.kind] || names.inbox))].join(', ')}`;
}

export function TodayWidget({ d, job, act, wide, boxed }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; wide?: boolean;
  /** Library's front page: a box of rows, as Settings has, each with Undo. */
  boxed?: boolean }) {
  const today = d.today || [];
  if (boxed) {
    if (!today.length) return null;
    return (
      <Fold id="tidyToday" kind="tidytoday" head="Today" sub={todaySaid(today)}>
        {today.map((f) => <FoldRow key={f.id} lead={<LibIcon kind={f.kind} />} name={f.title} sub={f.undone ? 'Put back where it came from' : f.where}
          end={act.doing?.[f.id] ? <span class="muted" role="status">{act.doing[f.id]}</span> : <>{clock(f.at)}{f.undo && !f.undone && !hostOnlyJob('inbox', 'undo') && <Go label="Undo" job={job} title={`Put ${f.title} back where it came from`} onClick={() => act.run('inbox', 'undo', [f.id])} />}</>} />)}
      </Fold>
    );
  }
  return (
    <Widget title="What I did today" span={wide ? 'all' : 1} kind="tidytoday">
      {!!today.length && <Stat value={<span class="fx-amount">{today.filter((f) => !f.undone).length}<small> {today.filter((f) => !f.undone).length === 1 ? 'download' : 'downloads'} filed</small></span>} caption="Since midnight" />}
      {today.length ? (
        <Rows kind="fx-rows tidytoday">
          {today.map((f) => (
            <Row key={f.id} lead={<LibIcon kind={f.kind} />} title={f.title}
              sub={f.undone ? 'Put back where it came from' : `${f.where} · ${(f.did || []).join(' · ')}`}
              end={act.doing?.[f.id] ? <span class="muted" role="status">{act.doing[f.id]}</span> : <>{f.undo && !f.undone && !hostOnlyJob('inbox', 'undo') && <Go label="Undo" job={job} title={`Put ${f.title} back where it came from`} onClick={() => act.run('inbox', 'undo', [f.id])} />}<span class="muted tidywhen">{clock(f.at)}</span></>} />
          ))}
        </Rows>
      ) : <Empty>Nothing yet today.</Empty>}
    </Widget>
  );
}
