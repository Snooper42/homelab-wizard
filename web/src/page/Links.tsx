// Decypharr's page: how its link files stand (homelab links), in four rows that are always there, the same in every
// state: how many play, how many TorBox dropped, what's on its way, and when Decypharr last checked. Details on hover.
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
}

export function Links({ links: v }: LinksProps) {
  const st = v && v !== 'reading' ? v.links : null;
  return (
    <Card kind="alerts pagecard" id="appLinks">
      <CardHead title="Links">
        <Hover label="i" cls="helptip" tip="Each film or episode is a small link file that plays from TorBox. Decypharr checks them each week, and has Sonarr or Radarr fetch again one TorBox no longer has." />
      </CardHead>
      {st && st.reached ? (
        <Rows kind="linksrows">
          <Row title="Playing" end={<Count value={st.playing} tip={st.unchecked ? `${n(st.unchecked)} not checked yet` : undefined} />} />
          <Row title="Broken" end={<Count value={st.broken} warn={st.broken > 0}
            tip={st.broken || st.refetching ? `TorBox no longer has ${st.broken === 1 ? 'it' : 'them'}.${st.refetching ? ` ${n(st.refetching)} being fetched again.` : ''}` : undefined} />} />
          <Row title="On their way" end={<Count value={st.fetching + st.refetching} warn={st.failed > 0}
            tip={st.failed ? `${n(st.failed)} TorBox couldn't get` : undefined} />} />
          <Row title="Last checked" end={st.checkOn
            ? <Hover label={<span class="linksword">{st.checkedAt ? ago(st.checkedAt) : 'Not yet'}</span>} tip={st.nextCheck ? `Next: ${new Date(st.nextCheck).toLocaleString('en-US', { weekday: 'short', hour: 'numeric', minute: '2-digit' })}` : ''} />
            : <Hover label={<span class="linksword warn">Off</span>} tip="Connect apps turns the weekly check on." />} />
        </Rows>
      ) : (
        // The same four rows while reading or when Decypharr can't be asked: the card keeps its size, and the first says why.
        <Rows kind="linksrows">
          <Row title="Playing" end={v === 'reading' ? <span class="linksword muted">Reading…</span>
            : st ? <Hover label={<span class="linksword warn">{st.words}</span>} tip={st.problem || ''} />
            : <span class="linksword warn" id="linksError">Can't read</span>} />
          {['Broken', 'On their way', 'Last checked'].map((t) => <Row key={t} title={t} end={<span class="linksword muted">—</span>} />)}
        </Rows>
      )}
    </Card>
  );
}
