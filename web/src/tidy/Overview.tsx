// Library's front page, as Settings draws its pages (the owner's pick from Gemini's brief, Dec 20): one slim line for the
// work under way, then boxes of rows: what needs you, the libraries, what came in today, and what can be undone. It fits
// a 1280×800 window; no figures, charts or tints.
import type { TidyActions, TidyJob, TidyTab } from './types';
import { about, count, factsOf, hiddenOf, lib, names, shown, standing, things } from './words';
import { LibIcon } from './shared';
import { needsFor, todosFor } from './todos';
import { DoneWidget } from './widgets';
import { InboxWidget, NeedsLookWidget, TodayWidget } from './Inbox';
import { PlacesWidget } from './Places';
import { Box, BoxRow } from '../settings/Box';

export function Overview({ d, job, act, review, pick, placing, folders }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void; placing?: boolean; folders?: boolean }) {
  // The first time (no library anywhere, and no drive Tidy Up waits for), or when asked: where the libraries live, first.
  const first = d.libraries.every((l) => !l.found) && !d.checks.some((c) => c.id === 'drive' && !c.ok);
  if (first || placing) return <div class="fx-board"><PlacesWidget d={d} job={job} act={act} first={first && !placing} /></div>;
  return (
    <div class="tidyfront">
      {folders && <div class="fx-board"><InboxWidget d={d} job={job} act={act} /></div>}
      <Shrinking d={d} pick={pick} />
      <NeedsLookWidget d={d} job={job} act={act} todos={needsFor(d, act, review, pick)} />
      <Libraries d={d} act={act} review={review} pick={pick} />
      <TodayWidget d={d} job={job} act={act} boxed />
      <DoneWidget d={d} job={job} act={act} only="undo" boxed />
    </div>
  );
}

/** What Tdarr is shrinking now, in one line: the film or episode, how far, how long, how many after it. */
function Shrinking({ d, pick }: { d: library.TidyUp; pick: (t: TidyTab) => void }) {
  const l = d.libraries.find((x) => x.shrinking?.on.length && !x.hidden);
  if (!l?.shrinking) return null;
  const on = l.shrinking.on[0], now = Date.now() / 1000;
  const after = l.shrinking.left - 1;
  return (
    <div class="tidystrip" role="status">
      <LibIcon kind={l.kind} />
      <span class="grow"><strong>Shrinking {on.name}</strong><span class="muted"> · {on.percent}%{on.doneAt ? ` · ${about(on.doneAt - now)}` : ''}{after > 0 ? ` · ${after} after it` : ''}</span></span>
      <button type="button" class="small" onClick={() => pick(l.kind as TidyTab)}>{names[l.kind]}</button>
    </div>
  );
}

/** Music's clean-up in two words: how many of its five steps are done, until the old library is freed. */
const STAGE_DONE: Record<string, number> = { scanned: 1, built: 2, swapped: 3, verified: 4 };

/** The libraries, one row each: what it holds, a word on where it stands, how many things wait there, and ›. */
function Libraries({ d, act, review, pick }: { d: library.TidyUp; act: TidyActions; review: library.TidyBook[] | null; pick: (t: TidyTab) => void }) {
  return (
    <>
      <Box head="Libraries" id="tidyLibraries">
        {shown(d).map((k) => {
          const away = standing(d, k);
          const l = k === 'games' ? undefined : lib(d, k);
          const what = away ? '' : k === 'games' ? (d.games?.games ? things('games', d.games.games) : '') : (factsOf(l!).split(' · ')[0] || '').replace(/\u00a0/g, ' ');
          const word = away ? '' : l?.kind === 'music' && STAGE_DONE[l.stage] ? `Swap ${STAGE_DONE[l.stage]}/5`
            : l?.shrinking ? `${l.shrinking.left} shrinking` : '';
          const waiting = l && !away ? todosFor(l, d, act, review, pick).filter((t) => t.go && !t.away).length : 0;
          return (
            <BoxRow key={k} lead={<LibIcon kind={k} />} name={names[k]} onOpen={() => pick(k)}
              end={<>
                {what && <span class="tidywhat">{what}</span>}
                {word && <span class="tidyword">{word}</span>}
                {away && <span class={away === 'Not set up' ? 'tidyword' : 'warn'}>{away === 'Folder not found' ? 'Folder missing' : away}</span>}
                <span class="tidywaiting" aria-label={waiting ? `${count(waiting, 'thing')} waiting` : undefined}>{waiting || ''}</span>
              </>} />
          );
        })}
      </Box>
      {!!hiddenOf(d).length && <p class="muted tidyhidden">Hidden: {hiddenOf(d).map((k) => <button key={k} type="button" class="small" title={`Show ${names[k]} in Library again`} onClick={() => act.hide(k, false)}>Show {names[k]}</button>)}</p>}
    </>
  );
}

/** The front page's first line: how many libraries, and how many things need you. */
export function frontLead(d: library.TidyUp, waiting: number) {
  return `${count(shown(d).length, 'library', 'libraries')} · ${waiting ? `${waiting} need you` : 'Nothing needs you'}`;
}
