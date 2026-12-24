// What came to the libraries lately, as covers in one row: newest first, each opening its own page. The
// row slides when there are more than fit. Nothing new, no row.
import { useEffect, useState } from 'preact/hooks';
import type { TidyActions } from './types';
import { arrive } from '../finances/ui/steady';
import { lastSeen, seen } from '../parts/lastSeen';
import { names } from './words';
import { dayText } from '../format';
import { Card, CardHead } from '../parts/Card';

export function Newest({ act, at }: { act: TidyActions; /** Changes when it's worth asking again (a job over). */ at: number }) {
  const [got, setGot] = useState(() => lastSeen<library.TidyNew[]>('newest', []));
  useEffect(() => {
    if (!act.newest || !at) return;
    let on = true;
    act.newest().then((r) => { seen('newest', r); if (on) arrive(document.getElementById('tidyRoot'), () => setGot(r)); });
    return () => { on = false; };
  }, [at]);
  if (!got.length) return null;
  return (
    <Card kind="tidynew" id="tidyNew">
      <CardHead title="New" />
      <ul>
        {got.map(({ kind, item, art }) => (
          <li key={kind + '/' + item.id} class={kind}>
            <button type="button" title={`${names[kind]} · ${[item.sub, dayText(new Date(item.added * 1000), { day: 'numeric', month: 'short' })].filter(Boolean).join(' · ')}`} onClick={() => act.openItem?.(kind, item)}>
              <img src={art} alt="" /><span>{item.title}</span>
            </button>
          </li>
        ))}
      </ul>
    </Card>
  );
}
