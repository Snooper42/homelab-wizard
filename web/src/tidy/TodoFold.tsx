// A library's To do: one line until opened, then each thing with its ⓘ, what it wins back, and its button.
// Elsewhere than the Mac, what only the Mac runs comes last, under one heading that says so once.
import type { Todo } from './todos';
import { hostOnlyWords } from '../mirror';
import { Hover } from '../parts/Hover';
import { Fold, FoldGroup, FoldRow } from './Fold';
import { Go, LibIcon } from './shared';
import { count, size } from './words';
import type { TidyJob } from './types';

export function TodoFold({ rows, job, main }: { rows: Todo[]; job: TidyJob | null; main?: Todo }) {
  if (!rows.length) return null;
  const away = rows.filter((t) => t.go?.onHost), here = rows.filter((t) => !t.go?.onHost);
  const row = (t: Todo, i: number) => <FoldRow key={t.kind + t.title + i} lead={<LibIcon kind={t.kind} />} name={t.hint ? <>{t.title}<Hover label="" cls="helptip tidyhint" lazy tip={t.hint} /></> : t.title}
    sub={t.sub ? <span class={t.warn ? 'warn' : undefined}>{t.sub}</span> : undefined}
    end={<>{!!t.gain && <span class="tidygain">{size(t.gain)}</span>}{t.also && <button type="button" class="small" onClick={t.also.run}>{t.also.label}</button>}{t.go && !t.go.onHost && <Go label={t.go.label} free={t.go.free} primary={t === main} job={job} onClick={t.go.run} />}</>} />;
  return (
    <Fold id="tidyTodo" kind="tidyneeds tidytodo" head="To do" sub={count(rows.length, 'thing')}>
      {here.map(row)}
      {!!away.length && <FoldGroup key="away" name={hostOnlyWords} />}
      {away.map((t, i) => row(t, here.length + i))}
    </Fold>
  );
}
