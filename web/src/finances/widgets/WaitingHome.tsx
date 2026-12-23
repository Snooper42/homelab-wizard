import { Row, Rows } from '../../parts/Row';
import { TxMark } from '../Transactions';
import { dayShort, todayISO } from '../money';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import type { Held } from '../waiting';

/** Added on this phone while home didn't answer: each saves by itself once it does. add, the one thing to do where Finances themselves can't be read. */
export function WaitingHome({ items, accounts, categories, open, add }: { items: Held['items']; accounts: finance.Account[]; categories?: finance.Category[]; open: (id: string) => void; add?: () => void }) {
  if (!items.length && !add) return null;
  const name = (id?: string) => accounts.find((a) => a.id === id)?.name || id || '';
  return (
    <Widget title={add ? 'Away from home' : 'Waiting for home'} kind="fx-waiting">
      {!!items.length && <Rows kind="fx-rows">
        {[...items].reverse().map(({ t, why }) => <Row key={t.id} lead={<TxMark t={t} categories={categories} />} title={t.payee || (t.to ? `To ${name(t.to)}` : 'No name')}
          sub={why ? <span class="bad">Not saved: {why}</span> : `${t.date === todayISO() ? 'Today' : dayShort(t.date)} · ${t.to ? `${name(t.account)} → ${name(t.to)}` : name(t.account)}`}
          when={<Amount value={t.amount} sign={t.amount > 0} tone={t.amount > 0 && !t.to ? 'in' : ''} form="full" currency={accounts.find((a) => a.id === t.account)?.currency} />} whenPlain
          onOpen={() => open(t.id)} openLabel="edit" />)}
      </Rows>}
      <p class="muted fx-waitingnote">{items.some((i) => !i.why) ? 'Saves by itself when you’re back.' : add ? 'You can still add a transaction.' : 'Tap one to fix it.'}</p>
      {add && <button type="button" class="primary" onClick={add}>Add a transaction</button>}
    </Widget>
  );
}
