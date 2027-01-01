// Decypharr's page: how its link files stand (homelab links), in four rows that are always there, the same in every
// state, a fifth while links keep protection off, and the homelab’s own player once it can be had: how many play, how many TorBox dropped, what's on its way, and when the homelab last checked. Details on hover.
import { useState } from 'preact/hooks';
import { isMac } from '../core';
import { ago } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';

const n = (x: number) => x.toLocaleString('en-US');

function Count({ value, warn, tip }: { value: number; warn?: boolean; tip?: string }) {
  const word = <span class={'linksword' + (warn ? ' warn' : '')}>{n(value)}</span>;
  return tip ? <Hover label={word} tip={tip} /> : word;
}

export interface LinksProps {
  links: app.LinksView | null | 'reading';
  /** Looks at every link again now, and fetches again what TorBox dropped. */
  check?: () => Promise<void>;
  /** Turns the homelab's own player on or off. Only at the homelab's computer. */
  play?: (on: boolean) => Promise<void>;
}

/** Play without Decypharr: the homelab's own player, once it can be turned on. Elsewhere the row only says. */
function Player({ player: p, play }: { player?: links.Player | null; play?: LinksProps['play'] }) {
  const [to, setTo] = useState<boolean | null>(null);
  if (!p || !(p.on || p.able)) return null;
  const down = p.on && !p.running, turn = (on: boolean) => { setTo(on); void play!(on).finally(() => setTo(null)); };
  const sub = to !== null ? (to ? 'Turning on…' : 'Turning off…') : down ? 'Not answering'
    : p.on ? (p.links ? `${n(p.links)} ${p.links === 1 ? 'link' : 'links'}` : 'No links yet') : play && isMac ? 'macOS may show a notice' : undefined;
  return (
    <Row title={<>Play without Decypharr <Hover label="i" cls="helptip" tip={p.on && p.links ? 'The homelab plays these links itself. The rest play through Decypharr.'
      : 'The homelab plays TorBox’s files itself. Turning it on moves no link: Decypharr goes on playing them all.'} /></>}
      sub={sub} subTone={down && to === null ? 'warn' : undefined}
      end={play ? <input type="checkbox" class="switch" role="switch" aria-label="Play without Decypharr" checked={to ?? p.on} disabled={to !== null} onChange={(e) => turn(e.currentTarget.checked)} />
        : <span class="linksword">{p.on ? 'On' : 'Off'}</span>} />
  );
}

export function Links({ links: v, check, play }: LinksProps) {
  const [busy, setBusy] = useState(false);
  const act = (label: string, doing: string) => check && <button class="small" disabled={busy}
    onClick={() => { setBusy(true); void check().finally(() => setBusy(false)); }}>{busy ? doing : label}</button>;
  const st = v && v !== 'reading' ? v.links : null;
  const player = <Player player={v && v !== 'reading' ? v.player : null} play={play} />;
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
    </Card>
  );
}
