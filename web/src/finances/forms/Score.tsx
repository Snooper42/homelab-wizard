import { useState } from 'preact/hooks';
import { Segmented } from '../../parts/Segmented';
import { whoName } from '../scores';
import { todayISO } from '../money';
import { Actions, type EditProps, Field, input, useSaving } from './shared';

const someoneElse = '\u0000else';

/** A credit score, typed in as it was read: whose, how much, whose kind, and the day. */
export function ScoreForm(props: EditProps) {
  const { plan, id, kind: forWho } = props;
  const s = (plan.scores || []).find((q) => q.id === id);
  const names: Record<string, { name: string }> = Object.fromEntries((plan.people || []).map((p) => [p.id, p]));
  const known = [...new Set([...(plan.people || []).map((p) => p.id), ...(plan.scores || []).map((q) => q.who)])];
  // Another for someone starts as their last one was: the same kind.
  const last = (who: string) => [...(plan.scores || [])].sort((a, b) => b.on.localeCompare(a.on)).find((q) => q.who === who);
  const first = s?.who || forWho || known[0] || someoneElse;
  const [who, setWho] = useState(first);
  const [name, setName] = useState('');
  const [score, setScore] = useState(s ? String(s.score) : '');
  const [kind, setKind] = useState(s ? s.kind || '' : last(first)?.kind ?? 'fico');
  const today = todayISO();
  const [on, setOn] = useState(s?.on || today);
  const [problem, setProblem] = useState('');
  const { busy, keep, touched, watch } = useSaving(props);
  const pickWho = (w: string) => { setWho(w); if (!s && last(w)) setKind(last(w)!.kind || ''); };
  const submit = (e: Event) => {
    e.preventDefault();
    const n = Number(score.trim());
    const typed = name.trim();
    const whose = who === someoneElse ? known.find((k) => (names[k]?.name || k).toLowerCase() === typed.toLowerCase()) || typed : who;
    const wrong = !whose ? 'Whose is it?' : !Number.isInteger(n) || n < 250 || n > 900 ? 'A score is from 250 to 900.' : !on || on > today ? 'Pick the day it was checked.' : '';
    setProblem(wrong);
    if (wrong) return;
    const rest = (plan.scores || []).filter((q) => q.id !== s?.id && !(q.who === whose && (q.kind || '') === kind && q.on === on));
    keep({ ...plan, scores: [...rest, { id: s?.id || '', who: whose, on, score: n, kind: kind || undefined }] });
  };
  const remove = () => keep({ ...plan, scores: (plan.scores || []).filter((q) => q.id !== s?.id) });
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{s ? 'Credit score' : 'Add a credit score'}</h2></div>
      {!!known.length && <div class="fx-goalstarts" role="group" aria-label="Whose">
        {known.map((k) => <button key={k} type="button" class="small" aria-pressed={who === k} onClick={() => pickWho(k)}>{whoName(k, { person: names } as any)}</button>)}
        <button type="button" class="small" aria-pressed={who === someoneElse} onClick={() => pickWho(someoneElse)}>Someone else</button>
      </div>}
      <div class="formgrid">
        {who === someoneElse && <Field label="Name"><input value={name} onInput={input(setName)} /></Field>}
        <Field label="Score"><input inputmode="numeric" value={score} placeholder="742" onInput={input(setScore)} /></Field>
        <Field label="Checked on"><input type="date" value={on} max={today} onInput={input(setOn)} /></Field>
      </div>
      <div class="fx-scorekind"><Segmented label="Kind of score" value={kind} pick={setKind} options={[['fico', 'FICO'], ['vantage', 'VantageScore'], ['', 'Not sure']]} /></div>
      <Actions busy={busy} exists={!!s} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
