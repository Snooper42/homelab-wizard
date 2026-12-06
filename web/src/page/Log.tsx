// An app's log on its page: its lines, read again or more of it, Dozzle, and Explain with the AI on this machine.
import { useEffect, useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { Icon } from '../Icon';
import { Card, CardHead } from '../parts/Card';
import { AppPageActions } from './types';

/** A log's lines, a warning or an error tinted. */
export function LogLines({ text }: { text: string }) {
  const lines = text.replace(/\s+$/, '').split('\n');
  return (
    <pre class="applog selectable" role="log" tabIndex={0} aria-label="Its log">
      {lines.map((l, i) => {
        const tone = /\b(ERROR|FATAL|PANIC|CRIT(ICAL)?)\b|level=(error|fatal)/i.test(l) ? 'bad' : /\bWARN(ING)?\b|level=warn/i.test(l) ? 'warn' : '';
        return <span key={i} class={tone ? 'line ' + tone : 'line'}>{l + '\n'}</span>;
      })}
    </pre>
  );
}

/** The log card: the end of its log, more of it, and Explain this. */
export function Log({ explainer, machine, dozzle, on }: { explainer: string; machine: string; dozzle: string; on: AppPageActions }) {
  const [lines, setLines] = useState(200);
  const [text, setText] = useState<string | null>(null);
  const [answer, setAnswer] = useState('');
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState('');
  const read = (n: number) => {
    setLines(n);
    on.logs(n).then((t) => setText(t.trim() ? t : '(the log is empty)'), (e) => setText(String(e?.message || e)));
  };
  // The page is drawn afresh for each app (see mountAppPage), so this runs once per app.
  useEffect(() => { read(200); }, []);
  const ask = async () => {
    setAsking(true);
    setProblem('');
    try { setAnswer(await on.explain()); } catch (e: any) { setProblem(String(e?.message || e)); } finally { setAsking(false); }
  };
  return (
    <Card kind="alerts pagecard" id="appLog">
      <CardHead title="Log">
        <span class="actions">
          {lines < 2000 && <ActionLink onClick={() => read(2000)}>Show more of it</ActionLink>}
          {dozzle && <ActionLink title="Follow every log live in Dozzle" onClick={() => on.open(dozzle)}>Dozzle</ActionLink>}
          <button class="iconbtn" title="Read it again" aria-label="Read it again" onClick={() => read(lines)}><Icon name="restart" /></button>
          {explainer && <button class="small tint" disabled={asking} onClick={ask}>{asking ? 'Reading the log…' : 'Explain this'}</button>}
        </span>
      </CardHead>
      {text === null ? <p class="muted">Reading its log…</p> : <LogLines text={text} />}
      {(answer || problem) && !asking && (
        <div class="explained" role="status">
          {answer && <p class="answer">{answer}</p>}
          {problem && <p class="muted">{problem}</p>}
          <div class="row">
            <span class="muted"><Icon name="lock" /> On {machine} · {explainer.replace(/:latest$/, '')}</span>
            <span class="actions"><ActionLink onClick={ask}>Ask again</ActionLink><ActionLink onClick={() => { setAnswer(''); setProblem(''); }}>Hide</ActionLink></span>
          </div>
        </div>
      )}
    </Card>
  );
}
