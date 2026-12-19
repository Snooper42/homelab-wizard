import { type ComponentChildren } from 'preact';
import { render } from '../../parts/guard';
import { useState } from 'preact/hooks';
import { Amount, Delta, Stat } from '../ui/Amount';
import { AreaChart } from '../ui/charts';
import { Dot } from '../ui/Legend';
import { Widget } from '../ui/Widget';
import { hideKeys } from '../ui/HideAmounts';
import { Icon } from '../../Icon';
import { grouped, netWorth, worthOf, worthByMonth } from '../model';
import { compact, daysBetween, dayShort, money, tick } from '../money';
import { ago } from '../Worth';
import { useHoverCard } from '../../parts/Hover';
import { AcctMark } from '../Mark';

export function NetWorthWidget({ v, open }: { v: finance.View; open: () => void }) {
  if (!(v.plan.accounts || []).length) return null;
  const now = netWorth(v);
  // Each day kept, ending on today's estimate, after the days worked back before the first (Track from,
  // drawn dashed); and its change over the last month.
  const est = (v.worthEstimated || []).filter((p) => p.date < v.today);
  const kept = [...est, ...(v.worth || []).filter((p) => p.date < v.today)];
  const values = [...kept.map((p) => p.amount), now];
  const month = worthByMonth(v, 1, 0)[0];
  const each = (v.plan.accounts || []).map((a) => worthOf(v, a));
  const owned = each.filter((n) => n > 0).reduce((t, n) => t + n, 0), owes = -each.filter((n) => n < 0).reduce((t, n) => t + n, 0);
  return (
    <Widget title="Net worth" span="all" kind="fx-worthmini" open={open} openLabel="Open Net worth">
      <Stat value={<Amount value={now} />} caption="Today" aside={month && <Delta value={now - month.net} base={month.net} shareOnly />} />
      {values.length > 2 && <AreaChart values={values} zero={false} axis={false} height={92} fill format={tick} behindTo={est.length || undefined}
        xLabels={[{ i: 0, label: dayShort(kept[0]?.date || v.today) }, { i: values.length - 1, label: 'Today' }]}
        label={`Net worth from ${money(values[0])} on ${dayShort(kept[0]?.date || v.today)} to ${money(now)} today.`}
        tip={(i) => <><div class="fx-tiphead"><span>{i === values.length - 1 ? 'Today' : dayShort(kept[i].date)}</span><Amount value={values[i]} form="whole" /></div>
          {i < est.length && <div class="fx-caption">Worked back from your transactions</div>}</>} />}
      <div class="fx-pair">
        <Stat size="sm" value={<Amount value={owned} form="whole" />} caption="Owned" />
        <Stat size="sm" value={<Amount value={owes} form="whole" />} caption="Owed" />
      </div>
    </Widget>
  );
}

/** Where the groups folded away are kept, on this device. */
const foldedKey = 'homelab.finances.foldedGroups';
const readFolded = (): string[] => { try { return JSON.parse(localStorage.getItem(foldedKey) || '[]') || []; } catch { return []; } };

/** Where the sidebar's balances go: a group to Net worth on it, an account to its page, Accounts to the list. */
export interface BalancesGo {
  group: (group: string) => void;
  account: (id: string) => void;
  all: () => void;
}

/** An icon button in the tree's header, its words in a card under it, kept inside the sidebar (no title of the system's,
 * which opens where the pointer is and over the header). */
function HeadButton({ label, cls, pressed, expanded, onClick, children }: { label: string; cls: string; pressed?: boolean; expanded?: boolean; onClick: () => void; children: ComponentChildren }) {
  const { on, card } = useHoverCard<HTMLButtonElement>(label);
  return (
    <>
      <button type="button" class={'iconbtn ' + cls} aria-label={label} aria-pressed={pressed} aria-expanded={expanded} {...on} onClick={onClick}>{children}</button>
      {card}
    </>
  );
}

function Balances({ v, go, toggle }: { v: finance.View; go: BalancesGo; toggle?: () => void }) {
  const open = go.group;
  const [folded, setFolded] = useState(readFolded);
  const list = grouped(v);
  if (!list.length) return null;
  const keep = (next: string[]) => {
    setFolded(next);
    try { localStorage.setItem(foldedKey, JSON.stringify(next)); } catch { /* not kept: open again next time */ }
  };
  const fold = (key: string) => keep(folded.includes(key) ? folded.filter((k) => k !== key) : [...folded, key]);
  // Every group open: the button folds them all; any folded: it opens them all.
  const allOpen = list.every((g) => !folded.includes(g.key));
  const hidden = !!v.plan.hideAmounts;
  return (
    <div class="fx-balances" role="group" aria-label="Balances">
      <div class="fx-balheadrow">
        <button type="button" class="fx-balhead" onClick={go.all}>Accounts</button>
        <span class="fx-balicons">
          <HeadButton label={allOpen ? 'Collapse all' : 'Expand all'} cls="fx-balall" expanded={allOpen} onClick={() => keep(allOpen ? list.map((g) => g.key) : [])}>
            <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={allOpen ? 'M7 14l5-5 5 5M7 20l5-5 5 5' : 'M7 4l5 5 5-5M7 10l5 5 5-5'} /></svg>
          </HeadButton>
          {toggle && <HeadButton label={`${hidden ? 'Show amounts' : 'Hide amounts'} (${hideKeys()})`} cls="fx-eye" pressed={hidden} onClick={toggle}>
            <Icon name={hidden ? 'eye-off' : 'eye'} />
          </HeadButton>}
        </span>
      </div>
      {list.map((g) => {
        const shut = folded.includes(g.key);
        const stale = (a: finance.Account) => { const d = updatedOn(a); return !!d && daysBetween(d, v.today) > staleDays; };
        return (
          <div key={g.key} class="fx-balgroup">
            <div class="fx-balrow">
              <button type="button" class="fx-balfold" aria-expanded={!shut} aria-label={`${g.name}'s accounts`} title={shut ? `Show ${g.name}'s accounts` : `Hide ${g.name}'s accounts`} onClick={() => fold(g.key)}>
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
              </button>
              <Balance v={v} g={g} open={open} />
            </div>
            {!shut && <ul class="fx-balaccts" aria-label={`${g.name}'s accounts`}>
              {g.accounts.map((a) => (
                <li key={a.id}>
                  <button type="button" class="fx-balacct" title={a.name} onClick={() => go.account(a.id)}>
                    <AcctMark a={a} size="sm" />
                    <span class="fx-balname">{stale(a) && <span class="fx-staledot" aria-label="over a month since it was updated" />}<span>{a.name}</span></span>
                    <Amount value={worthOf(v, a)} form="compact" tone={worthOf(v, a) < 0 ? 'out' : ''} />
                  </button>
                </li>
              ))}
            </ul>}
          </div>
        );
      })}
      <div class="fx-balrow fx-baltotal"><span class="fx-balfold" aria-hidden="true" />
        <div class="fx-balance total"><span class="fx-dotspace" aria-hidden="true" /><span class="fx-legendlabel">Net worth</span><span class={'fx-amount' + (hidden ? ' fx-masked' : '')}>{compact(netWorth(v))}</span></div></div>
    </div>
  );
}

/** When an account was last typed in: its own date, else its last kept balance's. */
export const updatedOn = (a: finance.Account): string | undefined => a.updated || (a.history || []).at(-1)?.date;

/** Older than this (days), an account's balance is marked on the hover. */
export const staleDays = 30;

/** A group's accounts on hover: each with its balance and how long since it was updated, a dot on one older than a month. */
export function GroupAccounts({ v, accounts }: { v: finance.View; accounts: finance.Account[] }) {
  const stale = (a: finance.Account) => { const d = updatedOn(a); return !!d && daysBetween(d, v.today) > staleDays; };
  const old = accounts.filter(stale);
  return (
    <>
      <span class="fx-hoveraccts">
        {accounts.map((a) => {
          const d = updatedOn(a), late = stale(a);
          return (
            <span key={a.id} class={'fx-hoveracct' + (late ? ' stale' : '')}>
              <span class="fx-hovername">{late && <span class="fx-staledot" aria-hidden="true" />}{a.name}</span>
              <Amount value={worthOf(v, a)} form="whole" />
              <span class="fx-hoverwhen">{ago(d, v.today)}{late ? ', over a month ago' : ''}</span>
            </span>
          );
        })}
      </span>
      {!!old.length && <span class="outfoot">{old.length === 1 ? 'One is' : `${old.length} are`} over a month old: Update balances on Finances</span>}
    </>
  );
}

/** One group in the sidebar: a click opens Net worth on it; resting on it, or Tab, shows its accounts. */
function Balance({ v, g, open }: { v: finance.View; g: ReturnType<typeof grouped>[number]; open: (group: string) => void }) {
  const { on, card } = useHoverCard<HTMLButtonElement>(<GroupAccounts v={v} accounts={g.accounts} />, { side: 'right' });
  return (
    <>
      <button type="button" class="fx-balance" {...on} onClick={() => open(g.key)}>
        <Dot color={g.color} />
        <span class="fx-legendlabel">{g.name}</span>
        <Amount value={g.total} form="compact" tone={g.total < 0 ? 'out' : ''} />
      </button>
      {card}
    </>
  );
}

export function mountBalances(el: Element, v: finance.View | null, go: BalancesGo, toggle?: () => void) {
  render(v ? <Balances v={v} go={go} toggle={toggle} /> : null, el);
}
