import { useEffect, useState } from 'preact/hooks';
import type { ComponentChildren } from 'preact';
import { render } from '../parts/guard';
import { ago, never } from '../format';
import { CardHead } from '../parts/Card';
import { CardBody } from '../settings/Box';
import { BrandIcon } from '../parts/BrandIcon';
import { Row, Rows } from '../parts/Row';
import { brandOf, Mark } from './Mark';
import { type SyncBank, SyncButton } from './widgets/Sync';

/** Another service Finances reads from, as it stands. */
export interface Service {
  id: string;
  name: string;
  /** Its logo: an app of the homelab's, or a brand. */
  app?: string;
  brand?: string;
  /** What comes from it, in a few words. */
  what: string;
  /** When it was last read; none where it never was, or isn't known. */
  last?: string;
  /** The word on its button, and what that does. */
  label: string;
  open: () => void;
}

export interface ConnectionsProps {
  /** How the banks stand, from what the homelab kept: asks no bank. */
  banks: () => Promise<banksync.BankState>;
  sync: SyncBank;
  /** Opens Connect a bank (forms/Connect.tsx). */
  connect: () => void;
  services: Service[];
  /** Counts up as the bank's sheet closes: asked again then. */
  seen: number;
}

/** Settings › Connections: every service Finances reads from, when it last did, and the way to connect or fix it. */
export function Connections({ banks, sync, connect, services, seen }: ConnectionsProps) {
  const [st, setSt] = useState<banksync.BankState | null>(null), [q, setQ] = useState<banksync.Quick | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => { setFailed(false); banks().then(setSt, () => setFailed(true)); sync(false).then(setQ, () => {}); }, [seen]);
  const read = q?.last && !never(q.last) ? `Read ${ago(q.last)}` : 'Not read yet';
  const bank = (id: string, lead: ComponentChildren, name: string, again: boolean) => (
    <Row key={id} lead={lead} title={name} sub={again ? 'Sign in again' : read} subTone={again ? 'warn' : undefined}
      end={<button type="button" class="small" aria-label={`${again ? 'Reconnect' : 'Manage'} ${name}`} onClick={connect}>{again ? 'Reconnect' : 'Manage'}</button>} />);
  const any = !!st && (st.simplefin || !!st.banks?.length);
  return (
    <>
      <CardHead title="Banks">{any && <span class="connhead"><SyncButton key={seen} sync={sync} quiet /><button type="button" class="small" onClick={connect}>Add a bank</button></span>}</CardHead>
      <CardBody>
        <Rows kind="connections">
          {st?.simplefin && bank('simplefin', <Mark kind="checking" type="checking" name="SimpleFIN" stock />, 'SimpleFIN', !!st.refused)}
          {(st?.banks || []).map((b) => bank(b.id, <BrandIcon brand={brandOf('', b.name, 'checking')} name={b.name} />, b.name, !!b.again))}
          {st && !any && <Row lead={<Mark kind="checking" type="checking" name="Bank" stock />} title="Your banks" sub="Off" end={<button type="button" class="small" onClick={connect}>Connect a bank</button>} />}
          {failed && <Row title="Couldn't check your banks" subTone="warn" />}
        </Rows>
      </CardBody>
      {!!services.length && <>
        <CardHead title="Apps"><span /></CardHead>
        <CardBody>
          <Rows kind="connections">
            {services.map((s) => <Row key={s.id} lead={<BrandIcon app={s.app} brand={s.brand} name={s.name} />} title={s.name} sub={s.last && !never(s.last) ? `${s.what} · read ${ago(s.last)}` : s.what}
              end={<button type="button" class="small" aria-label={`${s.label}: ${s.name}`} onClick={s.open}>{s.label}</button>} />)}
          </Rows>
        </CardBody>
      </>}
    </>
  );
}

export const mountConnections = (el: Element, props: ConnectionsProps | null) => render(props && <Connections {...props} />, el);
