import { veil } from '../ui/veil';
import { useState } from 'preact/hooks';
import { Empty } from '../../parts/Empty';
import { Row, Rows } from '../../parts/Row';
import { Who } from '../Mark';
import { amountsHidden, dayShort, type Lookup, dotted } from '../money';
import { bandOf, kindName, type ScoreLine, scoreLines, scoreSteps } from '../scores';
import { AreaChart } from '../ui/charts';
import { Widget } from '../ui/Widget';

type Edit = (what: 'score', id?: string, kind?: string) => void;

const last = (l: ScoreLine) => l.list[l.list.length - 1];

/** Its move since the one before: up is good. Nothing while amounts are hidden. */
function Moved({ l }: { l: ScoreLine }) {
  const was = l.list[l.list.length - 2], d = was ? last(l).score - was.score : 0;
  if (!was) return <>{dayShort(last(l).on)}</>;
  if (!d) return <>Same as {dayShort(was.on)}</>;
  return <><span class={d > 0 ? 'fx-in' : 'fx-out'}><span aria-hidden="true">{d > 0 ? '↑ ' : '↓ '}</span><span class="sr">{d > 0 ? 'Up ' : 'Down '}</span>{Math.abs(d)}</span> since {dayShort(was.on)}</>;
}

function ScoreTile({ l, n, edit }: { l: ScoreLine; n: number; edit?: Edit }) {
  const [all, setAll] = useState(false);
  const now = last(l), hidden = amountsHidden();
  const { values, from, marks } = scoreSteps(l.list);
  return (
    <div class="fx-score">
      <div class="fx-scorehead">
        <Who name={l.name} n={n} size="sm" />
        <span class="grow"><strong>{l.name}</strong>{l.kind && <span class="fx-sub">{kindName(l.kind)}</span>}</span>
        {edit && <button type="button" class="small" aria-label={`Add a score for ${l.name}${l.kind ? `, ${kindName(l.kind)}` : ''}`} onClick={() => edit('score', undefined, l.who)}>Add</button>}
      </div>
      <div class="fx-scorenow"><strong class="fx-scorefig">{hidden ? '•••' : now.score}</strong>
        <span>{veil(() => <span>{bandOf(now.score, l.kind)}</span>)}{veil(() => <span class="fx-sub">{Moved({ l })}</span>)}</span></div>
      {/* Its line says which way it went: hidden, its room only (the plot, and the dates under it). */}
      {hidden ? l.list.length > 1 && <div class="fx-chartroom" /> : l.list.length > 1 && <AreaChart values={values} zero={false} least={60} height={120} format={(x) => dotted(String(Math.round(x)))}
        label={`${l.name}'s credit score${l.kind ? `, ${kindName(l.kind)}` : ''}: ${l.list.map((s) => `${dayShort(s.on)} ${s.score}`).join(', ')}.`}
        marks={marks.map((i) => ({ i, tone: 'in' as const }))}
        xLabels={[{ i: 0, label: dayShort(l.list[0].on) }, { i: values.length - 1, label: dayShort(now.on) }]}
        tip={(i) => <><div class="fx-caption">{dayShort(from[i].on)}</div><strong>{from[i].score}</strong> {bandOf(from[i].score, l.kind)}</>} />}
      {veil(() => l.list.length > 1 && <button type="button" class="small fx-scoreall" aria-expanded={all} onClick={() => setAll(!all)}>{all ? 'Hide' : `All ${l.list.length}`}</button>)}
      {all && <Rows kind="fx-rows">{[...l.list].reverse().map((s) => (
        <Row key={s.id} title={dotted(String(s.score))} sub={veil(() => bandOf(s.score, l.kind)) as any} when={dayShort(s.on)} whenPlain onOpen={edit ? () => edit('score', s.id) : undefined} openLabel="edit" />
      ))}</Rows>}
    </div>
  );
}

/** Each person's credit score as they typed it in, and how it has gone. */
export function ScoresWidget({ v, L, edit }: { v: finance.View; L: Lookup; edit?: Edit }) {
  const lines = scoreLines(v.plan, L);
  if (!lines.length && !edit) return null;
  const whose = [...new Set(lines.map((l) => l.who))];
  return (
    <Widget title="Credit scores" span="all" kind="fx-scores" actions={edit && <button type="button" class="small" onClick={() => edit('score')}>Add a score</button>}>
      {lines.length ? <div class="fx-scoretiles">{lines.map((l) => <ScoreTile key={l.key} l={l} n={whose.indexOf(l.who)} edit={edit} />)}</div> : <Empty>None typed in yet.</Empty>}
    </Widget>
  );
}

/** The Dashboard's: where each stands. Nothing until one is typed in. */
export function ScoresNow({ v, L, open }: { v: finance.View; L: Lookup; open?: () => void }) {
  const lines = scoreLines(v.plan, L);
  if (!lines.length) return null;
  const whose = [...new Set(lines.map((l) => l.who))];
  return (
    <Widget title="Credit scores" kind="fx-scoresnow" open={open} openLabel="Open Credit scores">
      <Rows kind="fx-rows">{lines.map((l) => (
        <Row key={l.key} lead={<Who name={l.name} n={whose.indexOf(l.who)} size="sm" />} title={l.name} sub={<>{l.kind ? `${kindName(l.kind)} · ` : ''}{veil(() => <span>{Moved({ l })}</span>)}</> as any}
          when={amountsHidden() ? '•••' : String(last(l).score)} whenPlain />
      ))}</Rows>
    </Widget>
  );
}
