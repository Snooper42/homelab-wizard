// An app's log on its page: its lines, read again or more of it, Dozzle, and Explain with the AI on this machine.
import { useEffect, useRef, useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { Icon } from '../Icon';
import { Card, CardHead } from '../parts/Card';
import { redact } from '../parts/redact';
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

/** How many of the last lines the card reads, and Copy takes: enough to show someone what went wrong. */
const shown = 250;

/** Copies the end of the log as it is on the page: asking for it again first would lose the tap, and with it an iPad's
 * leave to copy. Passwords, tokens and keys are left out. A tick for a moment once it has. */
function CopyLog({ text }: { text: string }) {
  const [done, setDone] = useState<'' | 'yes' | 'no'>('');
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const all = text.replace(/\s+$/, '').split('\n'), end = all.slice(-shown);
  const copy = async () => {
    const t = redact(end.join('\n')) + '\n';
    try {
      if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(t); else await navigator.clipboard.writeText(t);
      setDone('yes');
    } catch { setDone('no'); }
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setDone(''), 1800);
  };
  const label = done === 'yes' ? 'Copied' : done === 'no' ? "Couldn't copy" : end.length > 1 ? `Copy the last ${end.length} lines` : 'Copy the last line';
  return <button class={'iconbtn' + (done === 'yes' ? ' copied' : '')} id="logCopy" title={label} aria-label={label} onClick={copy}><Icon name={done === 'yes' ? 'check' : 'copy'} /></button>;
}

/** The log card: the end of its log, more of it, Copy, and Explain this. */
export function Log({ explainer, machine, dozzle, on }: { explainer: string; machine: string; dozzle: string; on: AppPageActions }) {
  const [lines, setLines] = useState(shown);
  const [text, setText] = useState<string | null>(null);
  const [has, setHas] = useState(false); // lines of its own, not that it is empty or why it can't be read
  const [answer, setAnswer] = useState('');
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState('');
  const read = (n: number) => {
    setLines(n);
    on.logs(n).then((t) => { setText(t.trim() ? t : '(the log is empty)'); setHas(!!t.trim()); }, (e) => { setText(String(e?.message || e)); setHas(false); });
  };
  // The page is drawn afresh for each app (see mountAppPage), so this runs once per app.
  useEffect(() => { read(shown); }, []);
  const ask = async () => {
    setAsking(true);
    setProblem('');
    try { setAnswer(await on.explain()); } catch (e: any) { setProblem(String(e?.message || e)); } finally { setAsking(false); }
  };
  return (
    <Card kind="alerts pagecard" id="appLog">
      <CardHead title="Log">
        <span class="actions">
          {lines < 2000 && <ActionLink onClick={() => read(2000)}>Expand</ActionLink>}
          {dozzle && <ActionLink title="Follow every log live in Dozzle" onClick={() => on.open(dozzle)}>Dozzle</ActionLink>}
          {has && text !== null && <CopyLog text={text} />}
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
