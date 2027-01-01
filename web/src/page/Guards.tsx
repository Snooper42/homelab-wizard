// What guards an app, on its page: what CrowdSec stopped (the proxy's and CrowdSec's pages), and whether qBittorrent's downloads are private.
import { ActionLink } from '../ActionLink';
import { ago, clockText } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { attackFrom, attackWords } from '../status/attack';

/** How many of today's groups the card shows; the rest are a click away (the owner, Dec 3). */
export const stoppedShown = 5;

/** A group of today's stops: what it tried, where from, how many, and the last. */
export function StoppedRow({ g }: { g: crowdsec.Group }) {
  const from = attackFrom(g);
  const sub = [from, g.count > 1 ? `${g.count} today` : ''].filter(Boolean).join(' · ');
  const tip = `${g.scenario} from ${g.ips.join(', ')}${g.count > g.ips.length ? '…' : ''}`;
  return <Row dot={g.banned ? 'bad' : ''} title={<span title={tip}>{attackWords(g.scenario)}</span>} sub={sub || undefined}
    end={g.banned && <span class="badge" title="A ban on one of them is still in force">Banned</span>} when={clockText(new Date(g.last))} whenTitle={ago(g.last)} />;
}

/** The proxy's and CrowdSec's pages: what CrowdSec stopped today, each kind from each place once, with how many; the
 *  rest in a sheet; Clear starts the list again from now, on every screen. */
export function Stopped({ stopped, clear }: { stopped: crowdsec.Protection | null | 'reading'; clear?: () => void }) {
  const reading = stopped === 'reading', s = reading ? null : stopped;
  // A computer from before the groups sends today's rows one by one: each its own group.
  const groups: crowdsec.Group[] = s?.todayGroups || (s?.today || []).map((a) => ({ scenario: a.scenario, country: a.country, network: a.network, ips: a.ip ? [a.ip] : [], count: 1, last: a.when, banned: a.banned }));
  const count = groups.reduce((t, g) => t + g.count, 0);
  const more = groups.length - stoppedShown;
  const head = s && count ? `${count} today` + (s.bannedNow ? ` · ${s.bannedNow} banned now` : '') : '';
  const quiet = !s ? '' : s.cleared ? `Nothing new since ${clockText(new Date(s.cleared))}.` : s.week ? `Nothing yet today; ${s.week === 1 ? '1' : s.week} this week${s.recent?.[0] ? `, the last ${ago(s.recent[0].when)}` : ''}.` : 'Nothing today or this week.';
  const sheet = () => { const el = document.getElementById('stoppedSheet'); if (el) el.hidden = !el.hidden; };
  return (
    <Card kind="alerts pagecard" id="appStopped">
      <CardHead title="What CrowdSec stopped today">
        {head && <span class="muted">{head}</span>}
        {clear && groups.length > 0 && <button id="stoppedClear" class="small change" onClick={clear}>Clear</button>}
      </CardHead>
      {reading && <Empty>Asking CrowdSec…</Empty>}
      {!s && !reading && <Empty>CrowdSec can't be read: it and the proxy need to be running.</Empty>}
      {s && !s.enforced && (
        <Rows><Row dot="bad" title="Bans aren't reaching the proxy" sub={`${s.bouncer}. Home › Protection › Fix reconnects them.`} /></Rows>
      )}
      {s && (groups.length ? (
        <Rows>
          {groups.slice(0, stoppedShown).map((g, i) => <StoppedRow key={i} g={g} />)}
        </Rows>
      ) : <Empty>{quiet}</Empty>)}
      {more > 0 && <ActionLink id="stoppedMore" cls="stoppedmore" onClick={sheet}>{`${more} more`}</ActionLink>}
      {more > 0 && (
        <Sheet id="stoppedSheet" titleId="stoppedTitle">
          <div class="row sheethead"><h2 id="stoppedTitle">What CrowdSec stopped today</h2><button type="button" class="btn" onClick={sheet}>Close</button></div>
          <Rows>{groups.map((g, i) => <StoppedRow key={i} g={g} />)}</Rows>
        </Sheet>
      )}
    </Card>
  );
}

/** qBittorrent's page: whether its downloads leave only through the VPN, as Setup checks it. */
export function Private({ privacy, connect, givePassword, busy }: { privacy: wiring.Privacy | null | 'reading'; connect: () => void; givePassword: () => void; busy: boolean }) {
  const reading = privacy === 'reading', v = reading ? null : privacy;
  // Not being able to ask isn't the same as not private.
  const unsure = !!v && !v.private && /^Can't ask/.test(v.said);
  return (
    <Card kind="alerts pagecard" id="appPrivate">
      <CardHead title="Downloads are private">{null}</CardHead>
      {reading && <Empty>Asking qBittorrent and the VPN…</Empty>}
      {!v && !reading && <Empty>Can't check right now.</Empty>}
      {v && (
        <Rows>
          <Row dot={v.private ? 'ok' : unsure ? 'warn' : 'bad'} title={v.private ? 'Yes: only through the VPN' : unsure ? 'Can’t check' : 'Not yet'} sub={v.said}
            end={v.fix === 'wire' ? <button class="small change" disabled={busy} onClick={connect}>Connect apps</button>
              : v.fix === 'qbit-password' && <button class="small change" disabled={busy} title="qBittorrent restarts; downloads stay" onClick={givePassword}>Fix password</button>} />
          {/* Searching (Prowlarr) too: through the VPN when it lives in Gluetun's network (SEARCH_THROUGH_VPN). */}
          {v.search && <Row dot={/through ProtonVPN/.test(v.search) ? 'ok' : 'warn'} title={/through ProtonVPN/.test(v.search) ? 'Searching: through the VPN too' : /^FlareSolverr/.test(v.search) ? 'Searching: partly from your home connection' : 'Searching: from your home connection'} sub={v.search} />}
        </Rows>
      )}
    </Card>
  );
}
