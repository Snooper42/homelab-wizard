import { covered, sentence, veil } from '../ui/veil';
import { type ComponentChildren } from 'preact';
import { Blank } from '../ui/Blank';
import { useRef, useState } from 'preact/hooks';
import { Row, Rows } from '../../parts/Row';
import { showUndo } from '../../status/UndoNote';
import { Amount } from '../ui/Amount';
import { Widget } from '../ui/Widget';
import { Mark } from '../Mark';
import { kindHueOf } from '../hues';
import { month } from '../model';
import { amountsHidden, currencySign, daysBetween, dayShort, type Lookup, money, monthName, parseAmount, plural } from '../money';

/** "Jun 2028" from "2028-06". */
const monthOf = (ym: string) => `${monthName(ym + '-01').slice(0, 3)} ${ym.slice(0, 4)}`;

/** A goal's day with its year, as it is often a year or more away: "Jun 30, 2028". */
const byDay = (d: string) => `${dayShort(d)}, ${d.slice(0, 4)}`;

/** How its accounts' pace stands, for under its bar: "There by May 2027 at this pace". */
export function goalPace(g: finance.GoalNow): string {
  if (g.left <= 0 || !g.paced) return '';
  return g.pace > 0 ? `There by ${monthOf(g.reaches!)} at this pace` : 'Not growing lately';
}

/** What a goal needs, a paycheck first, as this app thinks in paychecks: "$90.16 a paycheck, by Jun 30, 2028". */
export function goalBrief(g: finance.GoalNow): string {
  if (g.left <= 0) return 'Reached';
  if (g.needsPaycheck) return `${money(g.needsPaycheck)} a paycheck, by ${byDay(g.date!)}`;
  if (g.needsMonth) return `${money(g.needsMonth)} a month, by ${byDay(g.date!)}`;
  return g.date ? `Wanted by ${byDay(g.date)}` : g.paced && g.pace > 0 ? `There by ${monthOf(g.reaches!)} at this pace` : 'No day set';
}

/** How many paydays a month, from those read ahead (none read, none). */
export function paydaysAMonth(v: finance.View): number {
  const last = v.paydays.at(-1)?.date;
  const days = last ? daysBetween(v.today, last) : 0;
  return days > 0 ? v.paydays.length / (days / 30.44) : 0;
}

/** The month (YYYY-MM) n months on from a day. */
const monthsOn = (day: string, n: number) => { const d = new Date(+day.slice(0, 4), +day.slice(5, 7) - 1 + n, 1); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`; };

/** A goal's icon, from its name; one with none of these is money put by. */
const goalKinds: [string, RegExp][] = [
  ['insurance', /emergency|rainy|cushion|safety/i], ['trip', /trip|travel|vacation|holiday|flight|cruise|honeymoon/i], ['home', /house|home|down ?payment|condo|roof|kitchen|renovat/i],
  ['car', /\bcar\b|truck|vehicle|\bev\b/i], ['school', /school|college|tuition|529|university/i], ['health', /medical|dental|surgery|health|baby/i],
  ['retirement', /retire/i], ['collectible', /wedding|ring\b/i], ['gaming', /console|gaming|\bpc\b/i], ['software', /laptop|computer|macbook/i], ['trip', /japan|italy|europe|disney|hawaii/i]];
const goalHue = (kind: string) => kindHueOf(kind) || 1;
export const goalKind = (g: finance.GoalNow) => (g.debt ? 'loans' : goalKinds.find(([, re]) => re.test(g.name))?.[0] || 'savings');

function WhatIf({ v, goals }: { v: finance.View; goals: finance.GoalNow[] }) {
  const open = goals.filter((g) => g.left > 0);
  const [id, setId] = useState('');
  const [amount, setAmount] = useState('');
  const [day, setDay] = useState('');
  const g = open.find((x) => x.id === id) || open[0];
  if (!g) return null;
  const per = paydaysAMonth(v);
  const n = parseAmount(amount);
  const months = n > 0 && per > 0 ? Math.ceil(g.left / (n * per)) : 0;
  const reaches = months ? monthsOn(v.today, months) : '';
  const due = g.date?.slice(0, 7);
  const gap = reaches && due ? (+reaches.slice(0, 4) - +due.slice(0, 4)) * 12 + (+reaches.slice(5) - +due.slice(5)) : 0;
  const paychecks = day && day > v.today ? Math.max(1, Math.floor((daysBetween(v.today, day) / 30.44) * per)) : 0;
  return (
    <section class="fx-whatif" aria-label="What if">
      <h3>What if</h3>
      <div class="fx-whatifrow">
        {open.length > 1 && <select aria-label="Which goal" value={g.id} onChange={(e) => setId((e.target as HTMLSelectElement).value)}>{open.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select>}
        {open.length === 1 && <strong>{g.name}</strong>}
        <label>I put by <span class="moneyfield"><span aria-hidden="true">{currencySign()}</span><input inputmode="decimal" aria-label="Put by a paycheck" value={amount} placeholder={g.needsPaycheck ? String(Math.round(g.needsPaycheck)) : '100'} onInput={(e) => setAmount((e.target as HTMLInputElement).value)} /></span> a paycheck</label>
        <label>or want it by <input type="date" aria-label="Want it by" value={day} onInput={(e) => setDay((e.target as HTMLInputElement).value)} /></label>
      </div>
      <p class="fx-sub" role="status">
        {months > 0 && <>At {money(n)} a paycheck (about {money(n * per)} a month), {g.name} gets there by {monthOf(reaches)}{due ? (gap > 0 ? `, ${gap} month${gap === 1 ? '' : 's'} after its day` : gap < 0 ? `, ${-gap} month${gap === -1 ? '' : 's'} before its day` : ', the month of its day') : ''}. </>}
        {paychecks > 0 && <>By {byDay(day)}, it needs {money(g.left / paychecks)} a paycheck ({paychecks} paychecks).</>}
        {!months && !paychecks && 'Nothing is saved'}
      </p>
    </section>
  );
}

/** The payment that reserves for a goal, by its name. */
export const reserveName = (g: { name: string }) => `For ${g.name}`;

/** Where a goal's money put by goes: the first account it counts that isn't checking, or the loan it pays off; none, it can't be reserved. */
export function reserveInto(v: finance.View, g: finance.GoalNow): string | undefined {
  const kind = (id: string) => (v.plan.accounts || []).find((a) => a.id === id)?.kind;
  if (g.debt) return kind(g.debt) === 'loan' ? g.debt : undefined;
  return v.plan.goals?.find((x) => x.id === g.id)?.shares?.map((s) => s.account).find((id) => kind(id) !== 'checking');
}

/** Puts a goal's share by with each paycheck, or stops it, with Undo. */
function Reserve({ v, g, keep }: { v: finance.View; g: finance.GoalNow; keep: (plan: finance.Plan) => Promise<boolean> }) {
  const [busy, setBusy] = useState(false);
  const now = useRef(v.plan);
  now.current = v.plan;
  const list = v.plan.payments || [];
  const save = async (words: string, payments: finance.Payment[]) => {
    const was = list;
    setBusy(true);
    const ok = await keep({ ...v.plan, payments });
    setBusy(false);
    if (ok) showUndo(words, () => { keep({ ...now.current, payments: was }); });
  };
  const had = list.find((x) => x.name === reserveName(g)), to = reserveInto(v, g);
  if (had) return <button type="button" class="small" disabled={busy} aria-label={`Stop reserving for ${g.name}`} onClick={() => save(`Nothing reserved for ${g.name}`, list.filter((x) => x !== had))}>Stop reserving</button>;
  if (!to || !g.needsPaycheck || g.left <= 0) return null;
  return <button type="button" class="small" disabled={busy} title="Counted with the bills, so it isn't spent" aria-label={`Reserve ${money(g.needsPaycheck)} each paycheck for ${g.name}`}
    onClick={() => save(`${money(g.needsPaycheck!)} reserved for ${g.name} each paycheck`, [...list, { id: '', name: reserveName(g), kind: 'savings', amount: g.needsPaycheck!, to, schedule: { every: 'paycheck', start: v.today } }])}>Reserve {money(g.needsPaycheck)}</button>;
}

/** How far a goal is, as a ring round its icon. */
function Ring({ share, tone, label, children }: { share: number; tone: string; label: string; children: ComponentChildren }) {
  const r = 26, round = 2 * Math.PI * r;
  return (
    <span class={'fx-goalring' + (tone ? ' ' + tone : '')} role="img" aria-label={label}>
      <svg viewBox="0 0 60 60" aria-hidden="true"><circle cx="30" cy="30" r={r} /><circle cx="30" cy="30" r={r} class="on" stroke-dasharray={`${(round * share) / 100} ${round}`} /></svg>
      {children}
    </span>
  );
}

/** Each goal a card of its own: how far it is, what it needs, and whether it gets there in time. */
function GoalCards({ v, goals, edit, keep }: { v: finance.View; goals: finance.GoalNow[]; edit?: (what: 'goal', id?: string) => void; keep?: (plan: finance.Plan) => Promise<boolean> }) {
  return (
    <ul class="fx-goalcards">
      {goals.map((g) => {
        const share = g.target > 0 ? Math.max(0, Math.min(100, (g.saved / g.target) * 100)) : 0;
        const tone = g.left <= 0 ? 'done' : g.behind ? 'warn' : '';
        const mark = goalMark(g), kind = goalKind(g), pace = goalPace(g);
        const kept = v.plan.payments?.find((x) => x.name === reserveName(g));
        return (
          <li key={g.id}>
            <div class="fx-goaltop">
              <Ring share={share} tone={tone} label={`${g.name}: ${money(g.saved)} of ${money(g.target)}`}><Mark kind={kind} name={g.name} hue={goalHue(kind)} /></Ring>
              <div class="fx-goalname">
                {edit ? <button type="button" class="rowopen" onClick={() => edit('goal', g.id)}><strong>{g.name}</strong><span class="sr">, edit</span></button> : <strong>{g.name}</strong>}
                <span class="fx-sub fx-goalsaved">{sentence(() => `${money(g.saved)} of ${money(g.target)}${g.debt ? ' paid off' : ''}`)}</span>
              </div>
              {veil(() => mark && <span class={`pill fx-goalpill ${mark[0]}`}>{mark[1]}</span>)}
            </div>
            <div class="fx-goalfig">{amountsHidden() ? <span class="fx-amount fx-masked">{money(g.left)}</span> : <Amount value={g.left <= 0 ? g.target : g.left} />}<span class="fx-sub">{g.left <= 0 ? '' : ' left'}</span><span class="fx-sub fx-goalshare">{covered(() => `${Math.floor(share)}%`)}</span></div>
            <p class={'fx-sub' + (tone === 'warn' ? ' fx-warn' : '')} title={g.needsMonth ? `${money(g.needsMonth)} a month` : undefined}>{sentence(() => goalBrief(g))}</p>
            {pace && pace !== goalBrief(g) && <p class={'fx-sub' + (tone === 'warn' ? ' fx-warn' : '')} title={g.pace > 0 ? `${money(g.pace)} a month lately` : undefined}>{pace}</p>}
            {(kept || keep) && <div class="fx-goalfoot">{kept && <span class="fx-sub">{sentence(() => `${money(kept.amount)} reserved each paycheck`)}</span>}{keep && <Reserve v={v} g={g} keep={keep} />}</div>}
          </li>
        );
      })}
    </ul>
  );
}

/** Reached, Behind, or On track, once it can be said. */
const goalMark = (g: finance.GoalNow): [string, string] | null => (g.left <= 0 ? ['ok', 'Reached'] : g.behind ? ['warn', 'Behind'] : g.date && g.paced ? ['ok', 'On track'] : null);

export function GoalsWidget({ v, L, edit, all, own, keep }: { v: finance.View; L: Lookup; edit?: (what: 'goal', id?: string) => void; all?: () => void;
  /** On Goals' own screen, whose main button adds one: no Add a goal of its own. */
  own?: boolean;
  /** Keeps the plan, for Reserve each paycheck; none on a phone allowed only to look. */
  keep?: (plan: finance.Plan) => Promise<boolean> }) {
  const goals = v.goals || [];
  const [asking, setAsking] = useState(false);
  if (all && !goals.length) return null;
  // What the goals with a day need a month together, against what the plan puts by a month.
  const need = goals.reduce((t, g) => t + (g.needsMonth || 0), 0);
  const saved = goals.length ? month(v, L).saved : 0;
  return (
    <Widget title={own && goals.length ? plural(goals.length, 'goal') : 'Goals'} span="all" kind="fx-goals" open={all} openLabel="Open Goals" actions={<>{!all && edit && goals.some((g) => g.left > 0) && <button type="button" class="small" aria-expanded={asking} title="Another amount, or another day" onClick={() => setAsking(!asking)}>What if</button>}{!all && !own && edit && <button type="button" class="small" onClick={() => edit('goal')}>Add a goal</button>}</>}>
      {!all && need > saved + 0.005 && <p class="fx-goalsshort fx-warn" role="note"><strong>{sentence(() => `${money(need - saved)} a month ${amountsHidden() ? 'apart' : 'short'}`)}</strong> <span class="fx-keep">{sentence(() => `${money(need)} needed, ${money(saved)} put by`)}</span></p>}
      {edit && !all && asking && <WhatIf v={v} goals={goals} />}
      {goals.length && !all ? <GoalCards v={v} goals={goals} edit={edit} keep={keep} /> : goals.length ? <Rows kind="fx-rows">
        {goals.map((g) => {
          const share = g.target > 0 ? Math.min(100, (g.saved / g.target) * 100) : 0;
          const tone = g.left <= 0 ? 'done' : g.behind ? 'warn' : '';
          const mark = goalMark(g);
          const kept = v.plan.payments?.find((x) => x.name === reserveName(g));
          return <Row key={g.id} lead={<Mark kind={goalKind(g)} name={g.name} hue={goalHue(goalKind(g))} />} title={<>{g.name}{veil(() => mark && <span class={`pill fx-goalpill ${mark[0]}${mark[1] === 'On track' ? ' fx-ontrack' : ''}`}>{mark[1]}</span>)}</>} sub={<span class={tone === 'warn' ? 'fx-warn' : ''} title={g.needsMonth ? `${money(g.needsMonth)} a month` : undefined}>{goalBrief(g)}{kept && ` · ${money(kept.amount)} reserved each paycheck`}</span>}
            when={<span class="fx-goalleft">{g.left <= 0 ? <Amount value={g.target} form="full" /> : <><Amount value={g.left} form="full" /> left</>}</span>} whenPlain
            onOpen={edit ? () => edit('goal', g.id) : undefined} openLabel={edit ? 'edit' : undefined}>
            <span class={'fx-budgetbar' + (tone === 'warn' ? ' warn' : '')} role="img" aria-label={`${g.name}: ${money(g.saved)} of ${money(g.target)}`}>
              <span style={{ width: `${Math.max(share, g.saved > 0 ? 1 : 0)}%` }} />
            </span>
            <span class="fx-sub fx-goalsaved">{sentence(() => `${money(g.saved)} of ${money(g.target)}${g.debt ? ' paid off' : ''}`)}</span>
          </Row>;
        })}
      </Rows> : <Blank icon="goals">No goals yet</Blank>}
    </Widget>
  );
}
