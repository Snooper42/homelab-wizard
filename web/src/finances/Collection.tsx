import { Crumbs } from '../parts/Crumbs';
import { Blank } from './ui/Blank';
import { useEffect, useState } from 'preact/hooks';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Amount, Stat } from './ui/Amount';
import { AreaChart } from './ui/charts';
import { Widget } from './ui/Widget';
import { worthOn } from './model';
import { amountsHidden, compact, dayShort, money, tick } from './money';

/** One card's worth now: its price, as many times as it is kept. */
export const cardWorth = (c: finance.Collected) => (c.price || 0) * Math.max(1, c.count || 1);
/** What one card cost in all, when what one cost is typed in. */
const cardPaid = (c: finance.Collected) => (c.paid || 0) * Math.max(1, c.count || 1);
/** Its printing, condition and how many, as one line: "Set A · 4/102 · Near mint · ×2". */
const cardLine = (c: finance.Collected) => [c.set, c.number, c.grade, (c.count || 1) > 1 ? `×${c.count}` : ''].filter(Boolean).join(' · ') || 'A card';

export type CardSort = 'added' | 'value' | 'change' | 'paid' | 'name' | 'set';
export const cardSorts: [CardSort, string][] = [['added', 'As added'], ['value', 'Value'], ['change', 'Change'], ['paid', 'Paid'], ['name', 'Name'], ['set', 'Set and grade']];
const sortKey = 'homelab.finances.cardSort';
const readCardSort = (): CardSort => { try { const k = localStorage.getItem(sortKey); return cardSorts.some(([s]) => s === k) ? k as CardSort : 'added'; } catch { return 'added'; } };
const keepCardSort = (k: CardSort) => { try { localStorage.setItem(sortKey, k); } catch { /* not kept: this visit still sorts */ } };

/** The cards in the order picked (the owner, Dec 19): worth, change and paid biggest first, name and set A to Z; a card
 * with no price or nothing paid after those with one. Read from the plan in memory, never from what the page shows, so
 * hidden amounts ($•••) sort the same. */
export function sortCards(cards: finance.Collected[], by: CardSort): finance.Collected[] {
  if (by === 'added') return cards;
  const words = (a: string, b: string) => a.localeCompare(b, undefined, { sensitivity: 'base', numeric: true });
  const last = (x: number | null, y: number | null) => (x === null ? (y === null ? 0 : 1) : y === null ? -1 : y - x);
  const change = (c: finance.Collected) => (c.paid && c.price ? (cardWorth(c) - cardPaid(c)) / cardPaid(c) : null);
  const cmp: Record<Exclude<CardSort, 'added'>, (a: finance.Collected, b: finance.Collected) => number> = {
    value: (a, b) => last(a.price ? cardWorth(a) : null, b.price ? cardWorth(b) : null),
    change: (a, b) => last(change(a), change(b)),
    paid: (a, b) => last(a.paid ? cardPaid(a) : null, b.paid ? cardPaid(b) : null),
    name: (a, b) => words(a.name, b.name),
    set: (a, b) => (!a.set !== !b.set ? (a.set ? -1 : 1) : words(a.set || '', b.set || '') || words(a.number || '', b.number || '') || words(a.grade || '', b.grade || '')),
  };
  return cards.map((c, i) => ({ c, i })).sort((x, y) => cmp[by](x.c, y.c) || words(x.c.name, y.c.name) || x.i - y.i).map((x) => x.c);
}

const pictures = new Map<string, Promise<string>>();

const pictureOf = (name: string, read: (name: string) => Promise<string>) => {
  if (!pictures.has(name)) pictures.set(name, read(name).catch((e) => { pictures.delete(name); throw e; }));
  return pictures.get(name)!;
};

export function CardPicture({ c, large, read }: { c: finance.Collected; large?: boolean; read?: (name: string) => Promise<string> }) {
  const [url, setUrl] = useState('');
  useEffect(() => {
    setUrl('');
    if (!c.picture || !read) return;
    let live = true;
    pictureOf(c.picture, read).then((u) => { if (live && u.startsWith('data:image/')) setUrl(u); }, () => {});
    return () => { live = false; };
  }, [c.picture, read]);
  if (url) return <img class={'fx-cardpic' + (large ? ' lg' : '')} src={url} alt={large ? c.name : ''} />;
  return (
    <span class={'fx-cardpic' + (large ? ' lg' : '')} role="img" aria-label={`${c.name}: no picture yet`}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="3" width="16" height="18" rx="2" /><circle cx="12" cy="11" r="3.5" /></svg>
      {large && <span>No picture yet</span>}
    </span>
  );
}

/** The gain on what was paid, when anything was: "+$137.40 (+305%)". */
function Gain({ worth, paid }: { worth: number; paid: number }) {
  if (!(paid > 0.005)) return null;
  if (amountsHidden()) return <span class="fx-cardgain"><Amount value={0} /></span>;
  const pct = Math.round(((worth - paid) / paid) * 100);
  return <span class="fx-cardgain"><Amount value={worth - paid} sign tone="auto" form="full" /> <span class={pct < 0 ? 'fx-out' : pct > 0 ? 'fx-in' : ''}>({pct > 0 ? '+' : ''}{pct}%)</span></span>;
}

export interface CollectionProps {
  v: finance.View;
  /** A card's own page. */
  open: (id: string) => void;
  /** Add a card, or change one; none on a phone allowed only to look. */
  edit?: (id?: string) => void;
  read?: (name: string) => Promise<string>;
  /** Update prices from TCGdex; none on a phone allowed only to look. */
  update?: () => Promise<cardprice.Result>;
}

/** What a read of the prices did, in words. */
export function updateWords(r: cardprice.Result): string {
  const list = (names?: string[]) => (names || []).join(', ');
  return [
    r.updated ? `Updated ${r.updated === 1 ? '1 card' : `${r.updated} cards`} from TCGplayer's prices.` : 'No price changed.',
    r.notFound?.length ? `Not found: ${list(r.notFound)} (check its name and number).` : '',
    r.unclear?.length ? `More than one printing: ${list(r.unclear)} (add its set).` : '',
    r.unpriced?.length ? `No TCGplayer price yet: ${list(r.unpriced)}.` : '',
    r.kept ? `${r.kept === 1 ? '1 card keeps' : `${r.kept} cards keep`} your own price.` : '',
  ].filter(Boolean).join(' ');
}

export function CollectionPage({ v, open, edit, read, update }: CollectionProps) {
  const [said, setSaid] = useState('');
  const [busy, setBusy] = useState(false);
  const [order, setOrder] = useState<CardSort>(readCardSort);
  const run = async () => {
    setBusy(true);
    setSaid('Reading prices from TCGdex…');
    try { setSaid(updateWords(await update!())); } catch (e) { setSaid(String((e as Error)?.message || e)); } finally { setBusy(false); }
  };
  const cards = v.plan.collection || [];
  const held = (v.plan.accounts || []).filter((a) => cards.some((c) => c.account === a.id));
  const worth = cards.reduce((t, c) => t + cardWorth(c), 0);
  const paid = cards.reduce((t, c) => t + cardPaid(c), 0);
  const latest = cards.map((c) => c.priceOn || '').sort().at(-1);
  // What the accounts the cards are kept in were worth on each day one was set, oldest first.
  // from the first day all of them have one (before it, the line would be flat, then jump).
  const since = held.map((a) => a.history?.[0]?.date || '').sort().at(-1) || '';
  const days = [...new Set(held.flatMap((a) => (a.history || []).map((p) => p.date)))].filter((d) => d >= since).sort();
  const values = days.map((d) => held.reduce((t, a) => t + worthOn(v, a, d), 0));
  return (
    <div class="fin">
      <div class="fx-board">
        <Widget title={<>Collection{cards.length ? <span class="fx-sub fx-collcount"> <span>{cards.length === 1 ? '1 card' : `${cards.length} cards`}{latest ? ',' : ''}</span>{latest && <span> prices from {dayShort(latest)}</span>}</span> : null}</>} span="all" kind="fx-collection"
          actions={<>
            {update && cards.length > 0 && <button type="button" class="small" disabled={busy} onClick={run}>Update prices</button>}
          </>}>
          {said && <p class="fx-sub fx-pricesaid" role="status">{said}</p>}
          {cards.length ? <>
            <Stat size="lg" value={<Amount value={worth} />} caption="Worth now, counted in your net worth"
              aside={paid > 0.005 ? <div class="fx-right"><Gain worth={cards.filter((c) => c.paid).reduce((t, c) => t + cardWorth(c), 0)} paid={paid} /><div class="fx-sub">on the {money(paid)} you paid</div></div> : undefined} />
            {values.length > 1 && <AreaChart values={values} xLabels={[0, values.length - 1].map((i) => ({ i, label: i === values.length - 1 ? 'Today' : dayShort(days[i]) }))} zero={false} height={160} format={compact}
              label={`The collection's worth on each day a price was set, from ${dayShort(days[0])}: ${money(values[values.length - 1])} now`}
              tip={(i) => <><strong>{dayShort(days[i])}</strong><br />{money(values[i])}</>} />}
          </> : <Blank icon="collection" label="Add a card" go={edit && (() => edit('card'))}>No cards yet</Blank>}
        </Widget>
        {!!cards.length && <Widget title="Cards" span="all" kind="fx-cards"
          actions={cards.length > 1 ? <select class="fx-cardsort" aria-label="Sort cards" value={order} onChange={(e) => { const k = (e.target as HTMLSelectElement).value as CardSort; keepCardSort(k); setOrder(k); }}>
            {cardSorts.map(([k, label]) => <option key={k} value={k}>{label}</option>)}
          </select> : undefined}>
          <Rows kind="fx-rows">
            {sortCards(cards, order).map((c) => (
              <Row key={c.id} lead={<CardPicture c={c} read={read} />} title={c.name} sub={cardLine(c)}
                end={c.paid ? <span class="fx-cardpaid muted">paid {money(cardPaid(c))}</span> : undefined}
                when={<span class="fx-cardworth"><Amount value={cardWorth(c)} form="full" /><Gain worth={cardWorth(c)} paid={cardPaid(c)} /></span>} whenPlain
                onOpen={() => open(c.id)} openLabel="its page" />
            ))}
          </Rows>
          <p class="fx-sub">{update ? 'Update prices reads TCGplayer\'s prices from TCGdex, sending only each card\'s name: never what you paid or how many. A card kept at your own price is never looked up.' : 'Each card is worth the price set for it.'}</p>
        </Widget>}
      </div>
    </div>
  );
}

/** The cards an account holds, on its own page: pictures in a grid, best first; each opens its page. */
export function AccountCards({ v, a, open, all, add, read }: { v: finance.View; a: finance.Account; open: (id: string) => void; all: () => void; add?: () => void; read?: (name: string) => Promise<string> }) {
  const cards = sortCards((v.plan.collection || []).filter((c) => c.account === a.id), readCardSort());
  if (!cards.length && !add) return null;
  return (
    <Widget title={<>Cards{!!cards.length && <span class="fx-sub"> {cards.length}</span>}</>} span="all" kind="fx-acctcards" open={cards.length ? all : undefined} openLabel="Open Collection"
      actions={add ? <button type="button" class="small" onClick={add}>Add a card</button> : undefined}>
      {cards.length ? <ul class="fx-cardgrid">
        {cards.map((c) => <li key={c.id}><button type="button" onClick={() => open(c.id)}>
          <CardPicture c={c} large read={read} />
          <strong>{c.name}</strong>
          <span class="fx-cardworth"><Amount value={cardWorth(c)} form="full" /><Gain worth={cardWorth(c)} paid={cardPaid(c)} /></span>
        </button></li>)}
      </ul> : <Empty>No cards yet.</Empty>}
    </Widget>
  );
}

export interface CardPageProps {
  v: finance.View;
  id: string;
  /** Back to the Collection. */
  done: () => void;
  /** Its form; none on a phone allowed only to look. */
  edit?: () => void;
  read?: (name: string) => Promise<string>;
  /** Each card's prices over time, by its id. */
  prices?: () => Promise<Record<string, finance.Point[]>>;
}

export function CardPage({ v, id, done, edit, read, prices }: CardPageProps) {
  const c = (v.plan.collection || []).find((x) => x.id === id);
  const [points, setPoints] = useState<finance.Point[]>([]);
  useEffect(() => { let live = true; prices?.().then((h) => { if (live) setPoints(h?.[id] || []); }, () => {}); return () => { live = false; }; }, [id, prices, c?.priceOn]);
  if (!c) return <Empty>This card isn't in the collection any more. <button class="small" onClick={done}>Collection</button></Empty>;
  const account = (v.plan.accounts || []).find((a) => a.id === c.account);
  return (
    <div class="fin fx-card">
      <div class="fx-accthead">
        <Crumbs trail={[{ label: 'Collection', go: done }]} here={c.name} />
      </div>
      <div class="fx-cardpage">
        <div class="fx-cardside">
          <CardPicture c={c} large read={read} />
          {edit && <span class="actions"><button class="btn" onClick={edit}>Edit</button></span>}
        </div>
        <div class="fx-cardmain">
          <div><h2>{c.name}</h2><p class="muted">{cardLine(c)}</p></div>
          <div class="fx-board">
            <Widget title="Worth now" span="all" kind="fx-cardnow">
              <Stat size="lg" value={<Amount value={cardWorth(c)} />} caption={c.priceOn ? `${c.typed ? 'Your own price' : 'Its price'}, set ${dayShort(c.priceOn)}` : 'No price set yet'}
                aside={c.paid ? <div class="fx-right"><Gain worth={cardWorth(c)} paid={cardPaid(c)} /><div class="fx-sub">You paid {money(cardPaid(c))}</div></div> : undefined} />
              {points.length > 1 && <AreaChart values={points.map((p) => p.amount)} xLabels={[0, points.length - 1].map((i) => ({ i, label: i === points.length - 1 ? 'Today' : dayShort(points[i].date) }))} zero={false} height={160} format={compact}
                label={`${c.name}'s price on each day it was read, from ${dayShort(points[0].date)}: ${money(points[points.length - 1].amount)} now`}
                tip={(i) => <><strong>{dayShort(points[i].date)}</strong><br />{money(points[i].amount)}</>} />}
            </Widget>
            <Widget title="About it" span="all" kind="fx-cardabout">
              <Rows kind="fx-rows">
                <Row title="How many" when={String(c.count || 1)} whenPlain />
                <Row title="Paid" when={c.paid ? `${money(c.paid)} each${c.paidOn ? `, ${dayShort(c.paidOn)}` : ''}` : 'Not typed in'} whenPlain />
                <Row title="Its price" when={c.typed ? 'Your own: never looked up' : c.ref ? `TCGplayer's, from TCGdex (${c.ref})` : 'Typed in, until Update prices finds it'} whenPlain />
                <Row title="Counted in" when={account ? `Net worth, ${account.name}` : 'Net worth'} whenPlain />
              </Rows>
            </Widget>
          </div>
        </div>
      </div>
    </div>
  );
}
