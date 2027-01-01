// Decypharr's page: how its link files stand (homelab links), in four rows that are always there, the same in every
// state, a fifth while links keep protection off, and the homelab’s own player while it is on: how many play, how many TorBox dropped, what's on its way, and when the homelab last checked. Details on hover.
import { useRef, useState } from 'preact/hooks';
import { ago } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { Films, openFilms } from './Films';
import type { FilmsDo } from './types';

const n = (x: number) => x.toLocaleString('en-US');

function Count({ value, warn, tip }: { value: number; warn?: boolean; tip?: string }) {
  const word = <span class={'linksword' + (warn ? ' warn' : '')}>{n(value)}</span>;
  return tip ? <Hover label={word} tip={tip} /> : word;
}

export interface LinksProps {
  links: app.LinksView | null | 'reading';
  /** Looks at every link again now, and fetches again what TorBox dropped. */
  check?: () => Promise<void>;
  /** Turns the homelab's own player off. Only at the homelab's computer. */
  playerOff?: () => Promise<void>;
  /** Gives the player one film, or takes it back. */
  films?: FilmsDo;
}

/** Play without Decypharr: the homelab's own player, while it is on. It is turned on with homelab links stream until it
    has been tried on a real homelab. Elsewhere the row only says. */
function Player({ player: p, off, films }: { player?: links.Player | null; off?: LinksProps['playerOff']; films?: FilmsDo }) {
  const [busy, setBusy] = useState(false);
  if (!p?.on) return null;
  const sub = busy ? 'Turning off…' : !p.running ? 'Not answering' : p.lost ? `${n(p.lost)} don’t play`
    : p.links ? `${n(p.links)} ${p.links === 1 ? 'link' : 'links'}` : 'No links yet';
  return (
    <Row title={<>Play without Decypharr <Hover label="i" cls="helptip" tip={p.links ? 'The homelab plays these links itself. The rest play through Decypharr.'
      : 'The homelab can play TorBox’s files itself. Decypharr still plays every link.'} /></>}
      sub={sub} subTone={!busy && (!p.running || p.lost) ? 'warn' : undefined}
      end={<>{films && <button type="button" class="small" id="filmsOpen" onClick={openFilms}>Try one film</button>}{off ? <input type="checkbox" class="switch" role="switch" aria-label="Play without Decypharr" checked={!busy} disabled={busy} onChange={() => { setBusy(true); void off().finally(() => setBusy(false)); }} />
        : <span class="linksword">On</span>}</>} />
  );
}

export function Links({ links: v, check, playerOff, films }: LinksProps) {
  const [busy, setBusy] = useState(false);
  const act = (label: string, doing: string) => check && <button class="small" disabled={busy}
    onClick={() => { setBusy(true); void check().finally(() => setBusy(false)); }}>{busy ? doing : label}</button>;
  const st = v && v !== 'reading' ? v.links : null;
  // Once the player was on, the sheet stays through a look that fails: it may be open.
  const wasOn = useRef(false);
  if (v && v !== 'reading') wasOn.current = !!v.player?.on;
  const player = <Player player={v && v !== 'reading' ? v.player : null} off={playerOff} films={films} />;
  return (
    <Card kind="alerts pagecard" id="appLinks">
      <CardHead title="Links">
        <Hover label="i" cls="helptip" tip="Each film or episode is a small link file that plays from TorBox. The homelab keeps checking which it still has, and fetches the rest again." />
      </CardHead>
      {st && st.reached ? (
        <Rows kind="linksrows">
          {/* A check held back counted an outage, not the links: no counts from it. */}
          <Row title="Playing" end={st.held ? <span class="linksword muted">—</span> : <Count value={st.playing} />} />
          <Row title="Broken" end={st.held ? <span class="linksword muted">—</span> : <><Count value={st.broken} warn={st.broken > st.refetching}
            tip={st.broken ? `TorBox no longer has ${st.broken === 1 ? 'it' : 'them'}.${st.refetching ? ` ${n(st.refetching)} being fetched again.` : ''}` : undefined} />
            {st.checkOn && st.broken > st.refetching && act('Fix', 'Fixing…')}</>} />
          <Row title="On their way" end={<Count value={st.fetching} warn={st.failed > 0}
            tip={st.failed ? `${n(st.failed)} TorBox couldn't get` : undefined} />} />
          <Row title="Last checked" end={!st.checkOn
            ? <Hover label={<span class="linksword warn">Off</span>} tip="Needs the TorBox key and Decypharr's sign-in token in Sign-in details." />
            : st.held
              ? <><Hover label={<span class="linksword warn">Held</span>} tip={`None fetched again: ${st.held}.`} />{act('Check again', 'Checking…')}</>
              : <Hover label={<span class="linksword">{st.checkedAt ? ago(st.checkedAt) : 'Not yet'}</span>} tip={st.nextCheck ? `Next: ${new Date(st.nextCheck).toLocaleString('en-US', { weekday: 'short', hour: 'numeric', minute: '2-digit' })}` : ''} />} />
          {/* Only while some links keep it off: nothing is broken, so it isn't yellow. */}
          {st.unprotected && <Row title="Link protection" end={<Hover label={<span class="linksword muted">Off</span>} tip={`${st.unprotected} Everything plays as before, and nothing needs doing.`} />} />}
          {player}
        </Rows>
      ) : (
        // The same four rows while reading or when Decypharr can't be asked: the card keeps its size, and the first says why.
        <Rows kind="linksrows">
          <Row title="Playing" end={v === 'reading' ? <span class="linksword muted">Reading…</span>
            : st ? <Hover label={<span class="linksword warn">{st.words}</span>} tip={st.problem || ''} />
            : <span class="linksword warn" id="linksError">Can't read</span>} />
          {['Broken', 'On their way', 'Last checked'].map((t) => <Row key={t} title={t} end={<span class="linksword muted">—</span>} />)}
          {player}
        </Rows>
      )}
      {wasOn.current && films && <Films on={films} />}
    </Card>
  );
}
