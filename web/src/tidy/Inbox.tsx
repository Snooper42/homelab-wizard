// The Downloads side of Overview: the watched folders, what needs a look, and what was filed today.
import type { ComponentChildren } from 'preact';
import { useContext, useState } from 'preact/hooks';
import { osName } from '../core';
import { hostOnlyJob, hostOnlyWords } from '../mirror';
import { Address } from '../parts/Address';
import { Hover } from '../parts/Hover';
import { MenuButton, type MenuItem } from '../parts/MenuButton';
import { Row, Rows } from '../parts/Row';
import { Segmented } from '../parts/Segmented';
import { Widget } from '../finances/ui/Widget';
import type { TidyActions, TidyJob, TidyTab } from './types';
import { busy, count, names, SECTIONS, size } from './words';
import { Elsewhere, Go, LibIcon, OnHost } from './shared';
import { Fold, FoldGroup, FoldRow } from './Fold';
import type { Todo } from './todos';

/** When Tidy Up files what's in the watched folders (TIDY_INBOX_WHEN). */
const WHENS: [string, string][] = [['arrive', 'On arrival'], ['daily', 'At 3 AM'], ['manual', 'By hand']];

/** A folder's own name, the last part of its path. */
const folderName = (p: string) => p.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || p;

/** A folder as people say it: "Hobbies", "Hobbies › Media", "Home › Movies". Its whole path is its tooltip. */
const placeOf = (p: string) => {
  const parts = p.split(/[\\/]+/).filter(Boolean);
  if (parts[0] === 'Volumes' && parts.length > 1) parts.shift();
  else if ((parts[0] === 'Users' || parts[0] === 'home') && parts.length > 1) parts.splice(0, 2, 'Home');
  return parts.join(' › ') || p;
};
/** Where a watched folder is: the folder it is in. */
const place = (f: string) => placeOf(f.replace(/[\\/]+$/, '').replace(/[\\/][^\\/]*$/, ''));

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
  // Said only where something is off: when they are tidied stands once, below.
  const off = (f: string) => (gone.has(f) ? 'Not there now: plug in its drive' : !ib.watching ? 'Not watched: background work is off in Settings' : '');
  return (
    <Widget title="Folders" span="all" kind="tidyinbox" actions={<button type="button" class="linkbtn" onClick={() => act.settings()}>Settings</button>}>
      <fieldset class="tidyinboxset" disabled={waits}>
      <Rows kind="fx-rows tidytodo">
        {folders.map((f) => (
          <Row key={f} lead={<LibIcon kind="folder" />} title={folderName(f)} sub={<span title={f}>{off(f) || place(f)}</span>} subTone={off(f) ? 'warn' : undefined}
            end={folders.length > 1 && <button class="small" aria-label={`Remove ${folderName(f)}`} onClick={() => act.inbox(folders.filter((x) => x !== f), when)}>Remove</button>} />
        ))}
        {/* Only where a folder can be picked: a phone has no button for it, and no line saying so. */}
        {act.pickFolder && <Row lead={<LibIcon kind="inbox" />} title="Another folder" sub="On this computer or a drive" end={<button class="small" onClick={add}>Add…</button>} />}
        <Row lead={<LibIcon kind="movies" />} title="Your libraries" sub={<span title={d.mediaRoot}>{placeOf(d.mediaRoot)}</span>}
          end={<button type="button" class="small" aria-label="Change where your libraries live" disabled={waits} title={waits ? 'Waits for the job to finish' : undefined} onClick={() => act.places(true)}>Change…</button>} />
      </Rows>
      <div class="tidyinboxwhen">
        <span>Tidy up</span>
        <Segmented label="When what's in these folders is filed" value={when} pick={(v) => act.inbox(folders, v)} options={WHENS} />
      </div>
      </fieldset>
    </Widget>
  );
}

/** A time of day as the clock reads it: 9:41 AM. */
const clock = (at: string) => new Date(at).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });

/** The file manager's name, for its button. */
export const showIn = osName === 'mac' ? 'Show in Finder' : osName === 'windows' ? 'Show in Explorer' : 'Show the folder';

/** Needs a look: the downloads Tidy Up couldn't place (or Undo put back), each with why, and what the person can
 * say: it's a film, it's an episode, or leave it. Nothing else waits on them. */
export function NeedsLookWidget({ d, job, act, todos, waiting, pick }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions;
  /** Beside what couldn't be placed, what else needs you, in one box of rows. */
  todos: Todo[];
  /** History's: only what is still downloading or shared, which sorts itself. The front page never lists it. */
  waiting?: boolean;
  /** A chore's name opens its library (its button still does the thing, and opens nothing). */
  pick?: (t: TidyTab) => void }) {
  const needs = (d.needs || []).filter((x) => !!x.waiting === !!waiting);
  if (!needs.length && !todos.length) return null;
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
  // Songs with no names: the artist and album their folder says, looked up on MusicBrainz at once, and the one they are
  // picked. The albums with as many songs come first, and one that fits is picked already.
  const album = (x: media.Need) => {
    let fits = '';
    act.ask({
      title: 'Which album is this?', action: 'File them', lead: x.name,
      fields: [{ key: 'artist', label: 'Artist', optional: true }, { key: 'album', label: 'Album' }],
      start: x.album ? { artist: x.artist || '', album: x.album } : undefined,
      find: {
        label: 'Look it up', what: 'Albums found', best: () => fits,
        run: (v) => act.albums(v.artist, v.album).then((list) => {
          const off = (a: media.Album) => (x.songs ? Math.abs(a.songs - x.songs) : 0);
          // With no artist typed, the two may be one name ("Paper Lanterns Harbour Lights"): an album that is just that comes
          // first, and the rest stay the closest first, for some only share a word.
          const key = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ''), whole = (a: media.Album) => key(a.artist + a.title) === key(v.album) || key(a.title) === key(v.album);
          const by = [...list].sort((a, b) => v.artist.trim() ? off(a) - off(b) : Number(whole(b)) - Number(whole(a)) || (whole(a) ? off(a) - off(b) : 0));
          fits = x.songs && by[0]?.songs === x.songs && (v.artist.trim() || whole(by[0])) ? by[0].id : '';
          return by.map((a) => ({ id: a.id, title: a.title, sub: [a.artist, a.year, count(a.songs, 'song'), [a.format, a.country].filter(Boolean).join(', ')].filter(Boolean).join(' · ') }));
        }),
        none: 'No album by that name. Check the spelling, or leave the artist out.',
      },
      go: (v) => act.run('inbox', 'name', [x.path, 'album', v.picked]),
    });
  };
  const episode = (x: media.Need) => act.ask({
    title: `Which show is ${x.name}?`, lead: "The show and the season, and the episode if it's one: it's renamed to that and filed in TV. A folder of episodes keeps each one's own number.", action: 'File it',
    fields: [{ key: 'show', label: 'Show' }, { key: 'season', label: 'Season', number: true }, { key: 'episode', label: 'Episode', number: true, optional: true }],
    find: { label: 'Look it up', what: 'Shows found', needs: 'show', optional: true, run: titleChoices('show'),
      none: 'Nothing by that name. Check the spelling, or file it as typed.' },
    go: (v) => act.run('inbox', 'name', [x.path, 'episode', picked(v)?.[0] || v.show, v.season, ...opt(v.episode)]),
  });
  // Songs the library has already, or part of or another edition of an album in it (music_tidy_file's words): Keep both, or Trash it, rather than naming them.
  const dupe = (x: media.Need) => /^(Still couldn't file it: )?(Already in your library|You have another edition|Part of an album you have)/.test(x.why);
  const buttons = (x: media.Need) => <>
    {x.kind === 'music' && (dupe(x) ? <>
      <Go label="Keep both" job={job} title={`File ${x.name} beside the copy you have`} onClick={() => act.run('inbox', 'keep', [x.path])} />
    </> : <Go label="Choose album…" job={job} onClick={() => album(x)} />)}
    {x.tomusic && <Go label="Move to Music" job={job} title="Its songs come back from the Trash and are filed as the album" onClick={() => act.run('inbox', 'music', [x.path])} />}
    {(x.kind === 'movies' || x.kind === 'tv') && <>
      <Go label="It's a film…" job={job} onClick={() => film(x)} />
      <Go label="It's an episode…" job={job} onClick={() => episode(x)} />
    </>}
  </>;
  // What is still downloading or shared isn't thrown away from here. The only copy is asked about first.
  const trash = (x: media.Need): MenuItem | null => x.waiting || hostOnlyJob('inbox', 'discard') ? null : dupe(x)
    ? { label: 'Trash it', onClick: () => act.run('inbox', 'discard', [x.path]) }
    : { label: 'Trash it…', onClick: () => act.ask({ title: 'Move it to the Trash?', lead: x.name, action: 'Move to Trash', go: () => act.run('inbox', 'discard', [x.path]) }) };
  return <NeedsYou d={d} needs={needs} job={job} act={act} todos={todos} pick={pick} dupe={dupe} blocked={(x) => !dupe(x) && /couldn't file/i.test(x.why)} buttons={buttons} trash={trash} />;
}

/** What Needs you's rows are, in the order to see to them: nothing goes on until the first are, the second only you can say. */
const RANKS = ['Blocked', 'Needs a look', 'Can be tidier', hostOnlyWords, 'Waiting'];
/** This many downloads waiting for one reason are one line. */
const ALIKE = 3;

/** A reason as an earlier version wrote it, without the buttons it named: they stand beside it, where they can be pressed. */
const plainWhy = (why: string) => why.replace(/\s*Keep both,? or Trash it\.?/, '');
/** A reason said of one, said of many. */
const ofMany = (why: string) => why.replace('what it is', 'what they are').replace('which film it is from its name', 'which films they are from their names').replace("Couldn't file it", "Couldn't file them").replace('or leave it', 'or leave them').replace('You put it back. Say what it is', 'You put them back. Say what they are').replace(/^You put it back/, 'You put them back');

/** Downloads waiting for the same reason: how many and why, Leave all, and Show for each by name. */
function Alike({ xs, job, act, end }: { xs: media.Need[]; job: TidyJob | null; act: TidyActions; end: (x: media.Need) => ComponentChildren }) {
  const [open, setOpen] = useState(false);
  const many = count(xs.length, 'download'), going = xs.every((x) => act.doing?.[x.path]);
  const leaveAll = () => act.ask({ title: `Leave ${many}?`, lead: 'They stay where they are, and Library stops asking.', action: 'Leave all', go: () => act.run('inbox', 'leave', xs.map((x) => x.path)) });
  return <>
    <FoldRow lead={<LibIcon kind="inbox" />} name={many} sub={<span class={xs[0].waiting ? undefined : 'warn'}>{ofMany(plainWhy(xs[0].why))}</span>}
      end={<span class="tidyneedsgo">{going ? <span class="muted" role="status">Leaving…</span> : <Go label="Leave all" job={job} title="They stay where they are, and Library stops asking" onClick={leaveAll} />}
        <button type="button" class="small" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? 'Hide' : 'Show'}</button></span>} />
    {open && xs.map((x) => <li key={x.path} class="tidyalike"><strong title={x.name}>{x.name}</strong>{end(x)}</li>)}
  </>;
}

/** Library's front page: everything waiting on you in one fold, by what's most pressing, for every kind of media or one. */
function NeedsYou({ d, needs, job, act, todos, pick, dupe, blocked, buttons, trash }: { d: library.TidyUp; needs: media.Need[]; job: TidyJob | null; act: TidyActions; todos: Todo[]; pick?: (t: TidyTab) => void;
  dupe: (x: media.Need) => boolean; blocked: (x: media.Need) => boolean; buttons: (x: media.Need) => ComponentChildren; trash: (x: media.Need) => MenuItem | null }) {
  // What throws things away comes after the rest; the first chore to do then has the main button.
  const chores = [...todos.filter((t) => !t.go?.risky), ...todos.filter((t) => t.go?.risky)].map((t, i) => ({ t, i, rank: t.warn ? 0 : t.look ? 1 : 2 })).sort((x, y) => x.rank - y.rank || x.i - y.i);
  const main = chores.find(({ t }) => t.go && !t.go.quiet && !t.go.risky && !t.go.onHost)?.t;
  const leave = (x: media.Need) => <Go label="Leave it" job={job} title={`Leave ${x.name} where it is: it won't be filed`} onClick={() => act.run('inbox', 'leave', [x.path])} />;
  // What it is stands on the row; what else can be done with it is one More, or its one button where there's only one.
  const other = useContext(Elsewhere);
  const rest = (x: media.Need) => {
    const named = x.kind === 'music' || x.kind === 'movies' || x.kind === 'tv' || !!x.tomusic, bin = trash(x);
    const out = !!bin && dupe(x);
    const more: MenuItem[] = [...(act.reveal ? [{ label: showIn, onClick: () => act.reveal!(x.path) }] : []),
      ...(named ? [{ label: 'Leave it', onClick: () => act.run('inbox', 'leave', [x.path]) }] : []), ...(bin && !out ? [bin] : [])];
    return <>
      {out && <Go label={bin!.label} job={job} onClick={bin!.onClick} />}
      {(!named || more.length === 1 && !act.reveal) && leave(x)}
      {more.length > (named && !act.reveal ? 1 : 0) && <MenuButton label="More" cls="small" menuLabel={`More for ${x.name}`} disabled={busy(job) || !!other} items={more} />}
    </>;
  };
  const end = (x: media.Need) => act.doing?.[x.path] ? <span class="muted tidyneedsgo" role="status">{act.doing[x.path]}</span>
    : <span class="tidyneedsgo">{buttons(x)}{rest(x)}</span>;
  // Downloads waiting for the same reason are one line, with one button for them all: the reason isn't said on each.
  const alike = new Map<string, media.Need[]>();
  for (const x of needs) { const k = [x.waiting ? 1 : 0, x.kind || '', x.why].join('|'); alike.set(k, [...(alike.get(k) || []), x]); }
  const place = (x: media.Need) => (x.waiting ? 4 : blocked(x) ? 0 : 1);
  const all = [
    ...[...alike].flatMap(([k, xs]) => xs.length >= ALIKE
      ? [{ rank: place(xs[0]), kind: xs[0].kind, row: <Alike key={'alike' + k} xs={xs} job={job} act={act} end={end} /> }]
      : xs.map((x) => ({ rank: place(x), kind: x.kind, row: <FoldRow key={x.path} lead={<LibIcon kind="inbox" />} name={x.name} sub={<span class={x.waiting ? undefined : 'warn'}>{plainWhy(x.why)}</span>} end={end(x)} /> }))),
    // What only the Mac can do is under a heading that says so once, not on each row.
    ...chores.map(({ t, i, rank }) => ({ rank: rank === 2 && t.go?.onHost ? 3 : rank, kind: t.kind === 'lyrics' ? 'music' : t.kind, row: <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} open={pick && (SECTIONS as readonly string[]).includes(t.kind) ? { label: `Open ${names[t.kind]}`, go: () => pick(t.kind as TidyTab) } : undefined}
      name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
      sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.away ? <Address text={t.sub} /> : t.sub}</span> : undefined}
      end={<>{!!t.gain && <span class="tidygain">{size(t.gain)}</span>}{t.go && (t.go.onHost ? rank !== 2 && <OnHost /> : <Go label={t.go.label} free={t.go.free} primary={t === main} job={job} onClick={t.go.run} />)}</>} /> })),
  ];
  const waits = needs.length > 0 && needs.every((x) => x.waiting), ranks = new Set(all.map((x) => x.rank));
  return (
    <Fold id={waits ? 'tidyWaits' : 'tidyNeeds'} kind="tidyneeds tidyneedslook" head={waits ? 'Waiting' : 'Needs you'} sub={all.length === 1 && todos[0] ? todos[0].title : count(needs.length + todos.length, 'thing')} peek={all.length === 1} still={waits}>
      {/* What kind of thing they are, only where there are two. */}
      {RANKS.flatMap((name, r) => { const rows = all.filter((x) => x.rank === r).map((x) => x.row); return rows.length ? [...(ranks.size > 1 ? [<FoldGroup key={name} name={name} />] : []), ...rows] : []; })}
    </Fold>
  );
}

/** What was filed today, a box of rows, each with Undo. */
export function TodayWidget({ d, job, act }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions }) {
  const today = d.today || [];
  if (!today.length) return null;
  return (
    <Fold id="tidyToday" kind="tidytoday" head="Filed today" still>
      {today.map((f) => <FoldRow key={f.id} lead={<LibIcon kind={f.kind} />} name={f.title} sub={f.undone ? 'Put back where it came from' : f.where}
        end={act.doing?.[f.id] ? <span class="muted" role="status">{act.doing[f.id]}</span> : <>{clock(f.at)}{f.undo && !f.undone && !hostOnlyJob('inbox', 'undo') && <Go label="Undo" job={job} title={`Put ${f.title} back where it came from`} onClick={() => act.run('inbox', 'undo', [f.id])} />}</>} />)}
    </Fold>
  );
}
