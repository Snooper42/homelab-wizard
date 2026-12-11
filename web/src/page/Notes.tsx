// Syncthing's and CouchDB's page: the Obsidian vaults that sync through it (homelab notes status), each a word in the
// card, details on hover; this computer's device ID or address a click away; Accept for a device that asked.
import { useState } from 'preact/hooks';
import { ago } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Hover } from '../parts/Hover';
import { Row, Rows } from '../parts/Row';
import { CopyButton } from './controls';
import { AppPageActions } from './types';

/** The apps a vault syncs through, by app id. */
export const notesVia: Record<string, string> = { syncthing: 'syncthing', couchdb: 'livesync' };

const unnamed = (name: string) => name || 'A device';

/** A vault's state in two or three words, as homelab notes status says it. */
export function stateWords(v: notes.Vault): string {
  switch (v.state) {
    case 'not_running': return 'Not running';
    case 'conflicts': return v.conflicts === 1 ? '1 conflict' : `${v.conflicts} conflicts`;
    case 'syncing': return 'Syncing';
    case 'device_offline': {
      const off = v.devices.filter((d) => !d.connected);
      return off.length === 1 ? `${unnamed(off[0].name)} offline` : `${off.length} devices offline`;
    }
  }
  return 'Up to date';
}

/** Up to date and Syncing are well; anything else is a word in yellow. */
export const stateTone = (v: notes.Vault) => (v.two_syncs || !['up_to_date', 'syncing'].includes(v.state) ? 'warn' : 'ok');

function details(v: notes.Vault) {
  return (
    <span class="notestip">
      {v.devices.length === 0 && <span>No device shares it yet.</span>}
      {v.devices.map((d) => (
        <span key={d.id}>{unnamed(d.name)}: {d.connected ? 'connected' : d.last_seen ? `last seen ${ago(d.last_seen)}` : 'not seen yet'}</span>
      ))}
      {v.conflicts > 0 && <span>{v.conflicts === 1 ? 'A file' : `${v.conflicts} files`} named *.sync-conflict-*: open both, keep one.</span>}
      {v.two_syncs && <span>It syncs through both Syncthing and LiveSync. Keep one, or edits can be lost.</span>}
    </span>
  );
}

export interface NotesProps {
  app: string;
  notes: app.NotesView | null | 'reading';
  on: AppPageActions;
}

export function Notes({ app: id, notes: n, on }: NotesProps) {
  const [showID, setShowID] = useState(false);
  const [accepting, setAccepting] = useState('');
  const reading = n === 'reading', st = reading || !n ? null : n.status;
  const via = notesVia[id];
  const vaults = st ? st.vaults.filter((v) => v.via === via) : [];
  const pending = st && via === 'syncthing' ? st.pending_devices : [];
  const address = vaults.find((v) => v.address)?.address || '';
  return (
    <Card kind="alerts pagecard" id="appNotes">
      <CardHead title="Notes">
        <Hover label="i" cls="helptip" tip={via === 'syncthing'
          ? 'Obsidian vaults this computer keeps in sync with Syncthing: homelab notes add "Vault" --via syncthing'
          : 'Obsidian vaults the LiveSync plugin keeps in sync here: homelab notes add "Vault" --via livesync, then homelab notes setup-uri "Vault" in Terminal'} />
      </CardHead>
      {reading && <Empty>Reading…</Empty>}
      {!reading && !st && <Empty id="notesError">Can't read the vaults right now</Empty>}
      {st && vaults.length === 0 && pending.length === 0 && <Empty id="notesEmpty">No vaults</Empty>}
      {st && vaults.length > 0 && (
        <Rows kind="notesvaults">
          {vaults.map((v) => (
            <Row key={v.name} dot={stateTone(v)} title={v.name}
              end={<Hover label={<span class={'notesword ' + stateTone(v)}>{v.two_syncs && v.state === 'up_to_date' ? 'Two syncs' : stateWords(v)}</span>} tip={details(v)} />} />
          ))}
        </Rows>
      )}
      {pending.length > 0 && (
        <Rows kind="notespending">
          {pending.map((p) => (
            <Row key={p.id} dot="warn" title={`${unnamed(p.name)} wants to join`} sub={<Hover label={p.id.slice(0, 7)} tip={p.id} />}
              end={on.acceptNotes && (
                <button class="small primary" disabled={!!accepting} onClick={() => { setAccepting(p.id); void on.acceptNotes!(p.id).finally(() => setAccepting('')); }}>
                  {accepting === p.id ? 'Accepting…' : 'Accept'}
                </button>
              )} />
          ))}
        </Rows>
      )}
      {st && via === 'syncthing' && st.device_id && (
        <Rows kind="notesid">
          <Row title="This computer's ID" end={<button class="small" aria-expanded={showID} onClick={() => setShowID(!showID)}>{showID ? 'Hide' : 'Show'}</button>} />
          {showID && (
            <div class="notesqr">
              {n && n !== 'reading' && n.deviceQR && <img src={n.deviceQR} alt="QR code of this computer's Syncthing ID" width={160} height={160} />}
              <code class="notesdevice">{st.device_id}</code>
              <CopyButton text={st.device_id} copy={on.copy} />
            </div>
          )}
        </Rows>
      )}
      {st && via === 'livesync' && address && (
        <Rows kind="notesaddr">
          <Row title="Address" sub={<span class="notesdevice">{address}</span>} end={<CopyButton text={address} copy={on.copy} />} />
        </Rows>
      )}
    </Card>
  );
}
