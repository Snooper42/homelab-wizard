// Carry on: what the owner is partway through, films, shows, audiobooks and podcasts on one shelf. Each opens where it
// was left, in its app. Read only. Nothing started, or no app to ask: no card.
import { useEffect, useState } from 'preact/hooks';
import type { TidyActions } from './types';
import { arrive } from '../finances/ui/steady';
import { lastSeen, seen } from '../parts/lastSeen';
import { Card, CardHead } from '../parts/Card';
import { LibIcon } from './shared';
import { lasts } from './Tonight';

export function CarryOn({ act }: { act: TidyActions }) {
  const [got, setGot] = useState(() => lastSeen<library.TidyCarry[]>('carryOn', []));
  useEffect(() => { let on = true; act.carryOn?.list().then((l) => { seen('carryOn', l); if (on) arrive(document.getElementById('tidyRoot'), () => setGot(l)); }); return () => { on = false; }; }, []);
  if (!got.length) return null;
  return (
    <Card kind="tidycarry" id="tidyCarry">
      <CardHead title="Carry on" />
      <ul>
        {got.map((c) => (
          <li key={c.app + c.path}>
            <button type="button" title={[c.title, c.sub].filter(Boolean).join(' · ')} onClick={() => act.carryOn!.open(c.app, c.path)}>
              <span class={'tidycarryart ' + c.kind}>
                {c.art ? <img src={c.art} alt="" /> : <span class="tidycarrynone" aria-hidden="true"><LibIcon kind={c.kind} /></span>}
                {!!c.percent && <span class="tidycarrybar" aria-hidden="true"><i style={{ width: `${Math.max(3, Math.min(100, c.percent))}%` }} /></span>}
              </span>
              <strong>{c.title}</strong>
              <span class="muted">{c.kind === 'tv' ? c.sub : c.left ? `${lasts(c.left)} left` : c.sub}</span>
            </button>
          </li>
        ))}
      </ul>
    </Card>
  );
}
