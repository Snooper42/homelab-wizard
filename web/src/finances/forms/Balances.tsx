import { useLayoutEffect, useRef, useState } from 'preact/hooks';
import { AcctMark } from '../Mark';
import { currencyCode, currencySign, money, moneyIn, owed, parseAmount, signOf, todayISO } from '../money';
import { groups, rateOf } from '../model';
import { Dot } from '../ui/Legend';
import { Actions, type EditProps, cents, held, input, useSaving } from './shared';

export function BalancesForm(props: EditProps) {
  const { plan, start } = props;
  // Update on one account asks for that one, and only its day moves: the others keep saying how old they are.
  const one = (plan.accounts || []).find((a) => a.id === props.id);
  const accounts = one ? [one] : plan.accounts || [];
  // What each is expected to hold (what a card or loan owes, less a card's pending), and its pending: in
  // its own currency, as it is typed (the view's figures are the plan's, at the account's rate).
  const now = (a: finance.Account) => (start?.[a.id] !== undefined ? Math.round((start[a.id] / rateOf(plan, a)) * 100) / 100 : undefined);
  const est = (a: finance.Account) => (owed(a.kind) ? Math.max(0, Math.round(((now(a) ?? a.balance + (a.pending || 0)) - (a.pending || 0)) * 100) / 100) : now(a) ?? a.balance);
  const [typed, setTyped] = useState<Record<string, string>>(() => ({ cushion: String(plan.cushion || 0), ...Object.fromEntries(accounts.flatMap((a) => [[a.id, cents(est(a))], ...(a.kind === 'card' ? [[a.id + ':p', cents(a.pending || 0)]] : [])])) }));
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  const first = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => { first.current?.focus(); first.current?.select(); }, []);
  // The first box shown takes the cursor: the first account of the first group with any.
  // A loan read from its papers is worked out, not typed: no box for it.
  const papered = (a: finance.Account) => a.kind === 'loan' && !!a.firstDue && (a.original || 0) > 0;
  const firstShown = groups.flatMap((g) => accounts.filter((a) => g.kinds.includes(a.kind) && !papered(a)))[0]?.id;
  const read = (key: string, was: number) => { const n = parseAmount(typed[key] ?? ''); return typed[key]?.trim() && !isNaN(n) ? n : was; };
  const submit = (e: Event) => {
    e.preventDefault();
    const bad = accounts.find((a) => (owed(a.kind) || held(a.kind)) && read(a.id, est(a)) < 0);
    const wrong = bad ? `${bad.name}: type it without a minus.` : '';
    setProblem(wrong);
    if (wrong) return;
    const today = todayISO();
    if (one) { keep({ ...plan, accounts: (plan.accounts || []).map((a) => (a.id === one.id ? { ...a, balance: read(a.id, est(a)), pending: a.kind === 'card' ? read(a.id + ':p', a.pending || 0) : a.pending, updated: today } : a)) }); return; }
    keep({ ...plan, updated: today, cushion: Math.max(0, read('cushion', plan.cushion || 0)), accounts: accounts.map((a) => ({ ...a, balance: read(a.id, est(a)), pending: a.kind === 'card' ? read(a.id + ':p', a.pending || 0) : a.pending, updated: today })) });
  };
  const type = (key: string) => (e: Event) => setTyped({ ...typed, [key]: (e.target as HTMLInputElement).value });
  // From an app on the homelab (Firefly III, Ghostfolio): each account found by its name (the same, or one in the other) and its currency, its box filled.
  const [pulled, setPulled] = useState<{ busy?: string; said?: string; problem?: string }>({});
  const fromApp = async (app: { name: string; read: () => Promise<{ name: string; balance: number; currency?: string }[]> }) => {
    setPulled({ busy: app.name });
    try {
      const found = await app.read();
      const name = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
      const next = { ...typed };
      const filled: string[] = [], left: string[] = [];
      for (const f of found) {
        const n = name(f.name);
        const a = accounts.find((q) => name(q.name) === n) || accounts.find((q) => n && (name(q.name).includes(n) || n.includes(name(q.name))));
        const code = (a?.currency || currencyCode()).toUpperCase();
        if (a && (!f.currency || f.currency === code)) { next[a.id] = cents(f.balance); filled.push(a.name); } else left.push(f.name);
      }
      setTyped(next);
      setPulled({ said: `${filled.length ? `Filled from ${app.name}: ${filled.join(', ')}.` : `Nothing in ${app.name} matched these accounts.`}${left.length ? ` Not matched: ${left.join(', ')}.` : ''} Check them, then Save.` });
    } catch (e) { setPulled({ problem: String((e as Error)?.message || e) }); }
  };
  return (
    <form class="finform finbalances" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{one ? `Update ${one.name}` : 'Update balances'}</h2></div>
      <p class="formsub muted">Type what your bank shows.</p>
      {!one && !!props.fromApps?.length && <div class="fromapp">
        {props.fromApps.map((app) => <button key={app.name} type="button" class="small" disabled={!!pulled.busy} onClick={() => fromApp(app)}>{pulled.busy === app.name ? `Reading ${app.name}…` : `From ${app.name}`}</button>)}
        {pulled.said && <span class="muted" role="status">{pulled.said}</span>}
        {pulled.problem && <span class="formerr bad" role="alert">{pulled.problem}</span>}
      </div>}
      {/* Under each group's heading, in its colour (Cash, Credit cards, Investments, Home & car, Loans), as the sidebar has them. */}
      {groups.map((g) => ({ g, list: accounts.filter((a) => g.kinds.includes(a.kind)) })).filter((x) => x.list.length).map(({ g, list }) => (
      <section key={g.key} class="balgroup" aria-labelledby={'balg-' + g.key}>
      <h3 id={'balg-' + g.key} class="balgrouphead"><Dot color={g.color} />{g.name}</h3>
      <ul class={'balancelist' + (accounts.some((a) => a.kind === 'card') ? ' cards' : '')}>
        {list.map((a) => {
          const d = read(a.id, est(a)) - est(a);
          const i = a.id === firstShown ? 0 : 1;
          return (
            <li key={a.id}>
              <AcctMark a={a} size="sm" />
              <label class="grow" for={papered(a) ? undefined : 'bal-' + a.id}><strong>{a.name}</strong>
                <small>{owed(a.kind) ? 'owed' : held(a.kind) ? 'worth' : 'today'} · expected {moneyIn(est(a), a.currency)}{Math.abs(d) >= 0.005 && <>, <span class={d < 0 === !owed(a.kind) ? 'bad' : 'ok'}>{(d < 0 ? '−' : '+') + moneyIn(Math.abs(d), a.currency)}</span></>}</small>
              </label>
              {papered(a) ? <span class="balpapers muted">From its papers</span>
                : <span class="moneyfield"><span aria-hidden="true">{signOf(a.currency)}</span><input id={'bal-' + a.id} ref={i === 0 ? first : undefined} inputmode="decimal" value={typed[a.id]} onInput={type(a.id)} /></span>}
              {a.kind === 'card' && <label class="pendingfield"><span class="moneyfield"><span aria-hidden="true">{signOf(a.currency)}</span><input aria-label={`${a.name} pending`} inputmode="decimal" value={typed[a.id + ':p']} onInput={type(a.id + ':p')} /></span><small aria-hidden="true">pending</small></label>}
            </li>
          );
        })}
      </ul>
      </section>))}
      {!accounts.length && <p class="muted">No accounts yet: add one first.</p>}
      {(() => {
        // What Save changes in all: how many differ from what was expected, and net worth by how much (in the plan's currency;
        // a card owes its balance and its pending together).
        const off = accounts.map((a) => {
          const d = read(a.id, est(a)) - est(a), p = a.kind === 'card' ? read(a.id + ':p', a.pending || 0) - (a.pending || 0) : 0;
          return { moved: Math.abs(d) >= 0.005 || Math.abs(p) >= 0.005, worth: (owed(a.kind) ? -(d + p) : d) * rateOf(plan, a) };
        }).filter((x) => x.moved);
        if (!off.length) return null;
        const worth = off.reduce((t, x) => t + x.worth, 0);
        return <p class="muted balsum" role="status">{off.length === 1 ? '1 balance differs' : `${off.length} balances differ`} from what was expected{Math.abs(worth) >= 0.005 ? <>: net worth <span class={worth < 0 ? 'bad' : 'ok'}>{(worth < 0 ? '−' : '+') + money(Math.abs(worth))}</span></> : ', net worth the same'}.</p>;
      })()}
      {!one && <label class="field cushion">Flag checking under <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input inputmode="decimal" value={typed.cushion} onInput={type('cushion')} /></span></label>}
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
