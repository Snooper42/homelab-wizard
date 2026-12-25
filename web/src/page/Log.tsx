// What goes wrong with an app, on its page, in plain words; Copy for help; Explain with the AI on this machine; and its log
// in a sheet: its lines, read again or more of them, Copy, and Dozzle.
import type { ComponentChildren } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { Icon } from '../Icon';
import { Card, CardHead } from '../parts/Card';
import { hostOnlyWords } from '../mirror';
import { redact } from '../parts/redact';
import { Sheet } from '../parts/Sheet';
import { clockText, never } from '../format';
import { AppPageActions } from './types';

/** A log's lines, a warning or an error tinted. */
export function LogLines({ text }: { text: string }) {
  const lines = text.replace(/\s+$/, '').split('\n');
  // What happened last is what one opens a log for: at its end before it's drawn, never its beginning for a moment.
  const box = useRef<HTMLPreElement>(null);
  useLayoutEffect(() => { if (box.current) box.current.scrollTop = box.current.scrollHeight; }, [text]);
  return (
    <pre ref={box} class="applog selectable" role="log" tabIndex={0} aria-label="Its log">
      {lines.map((l, i) => {
        const tone = /\b(ERROR|FATAL|PANIC|CRIT(ICAL)?)\b|level=(error|fatal)/i.test(l) ? 'bad' : /\bWARN(ING)?\b|level=warn/i.test(l) ? 'warn' : '';
        return <span key={i} class={tone ? 'line ' + tone : 'line'}>{l + '\n'}</span>;
      })}
    </pre>
  );
}

/** How many of the last lines the card reads, and Copy takes: enough to show someone what went wrong. */
const shown = 250;

/** Copies what goes wrong with the end of the log, for whoever helps (homelab problems: no password, token or address in
 * it), or, from a computer that can't say, the end of the log as it is on the page. What is at hand already: asking for it
 * first would lose the tap, and with it an iPad's leave to copy. A tick for a moment once it has. */
function CopyLog({ text, help }: { text: string; help?: string }) {
  const [done, setDone] = useState<'' | 'yes' | 'no'>('');
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const all = text.replace(/\s+$/, '').split('\n'), end = all.slice(-shown);
  const copy = async () => {
    const t = help || redact(end.join('\n')) + '\n';
    try {
      if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(t); else await navigator.clipboard.writeText(t);
      setDone('yes');
    } catch { setDone('no'); }
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setDone(''), 1800);
  };
  const label = done === 'yes' ? 'Copied' : done === 'no' ? "Couldn't copy" : help ? 'Copy for help' : end.length > 1 ? `Copy the last ${end.length} lines` : 'Copy the last line';
  const title = done || !help ? label : `${label}: what went wrong and the last ${shown} lines, without passwords or your addresses`;
  return <button class={'iconbtn' + (done === 'yes' ? ' copied' : '')} id={help ? 'helpCopy' : 'logCopy'} title={title} aria-label={label} onClick={copy}><Icon name={done === 'yes' ? 'check' : 'copy'} /></button>;
}

const clock = (t: string) => { const d = new Date(t); return (d.toDateString() === new Date().toDateString() ? '' : 'yesterday, ') + clockText(d); };
/** "24 times, last 1:46 AM". */
const often = (p: logwatch.Problem) => {
  const last = never(p.last) ? '' : clock(p.last!);
  if (p.count > 1) return `${p.count} times${last && `, last ${last}`}`;
  return last ? last[0].toUpperCase() + last.slice(1) : 'Once';
};

// Each kind of problem has a mark in a colour of its own, as Home's cards and Settings' pages have. Feather's icons (MIT).
const key = 'M21 2l-2 2m-7.6 7.6a5.5 5.5 0 1 1-7.8 7.8 5.5 5.5 0 0 1 7.8-7.8zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4';
const store = 'M12 2c5 0 9 1.3 9 3s-4 3-9 3-9-1.3-9-3 4-3 9-3zM21 12c0 1.7-4 3-9 3s-9-1.3-9-3M3 5v14c0 1.7 4 3 9 3s9-1.3 9-3V5';
const marks: Record<string, [string, string]> = {
  'cloudflare-token': ['orange', key], 'app-key': ['orange', key], 'vpn-login': ['orange', key], 'database-password': ['orange', key],
  'certificate-renewal': ['red', 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z'],
  'database-away': ['blue', store], 'database-broken': ['red', store], 'database-busy': ['blue', store],
  'disk-full': ['red', 'M22 12H2M5.5 5.1L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.500-6.900A2 2 0 0 0 16.800 4H7.200a2 2 0 0 0-1.700 1.100zM6 16h.01M10 16h.01'],
  memory: ['purple', 'M4 4h16v16H4zM9 9h6v6H9zM9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3'],
  names: ['blue', 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zM2 12h20M12 2a15.300 15.300 0 0 1 4 10 15.300 15.300 0 0 1-4 10 15.300 15.300 0 0 1-4-10 15.300 15.300 0 0 1 4-10z'],
};
const other: [string, string] = ['gray', 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zM12 8v4M12 16h.01'];
const fine: [string, string] = ['green', 'M20 6L9 17l-5-5'];
const Mark = ({ of: [tint, d] }: { of: [string, string] }) =>
  <span class={'problemmark ' + tint} aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={d} /></svg></span>;

function Row({ mark, title, says, tip, children }: { mark: [string, string]; title: string; says?: string; tip?: string; children?: ComponentChildren }) {
  return <li title={tip}><Mark of={mark} /><span class="problemwords"><strong>{title}</strong>{says && <span class="muted">{says}</span>}</span>{children}</li>;
}

/** What goes wrong with the app, as rows in plain words, never the log's own lines (the owner, Dec 24: "No log UI"): the
 * ones the homelab knows by name, each with the way to its fix; the same error over and over; then the odd one in a row. */
function Problems({ list, fix, show }: { list: logwatch.Problem[]; fix: AppPageActions['fix']; show: () => void }) {
  const known = list.filter((p) => p.known), again = list.filter((p) => !p.known && p.repeating), odd = list.filter((p) => !p.known && !p.repeating);
  return (
    <ul class="problems">
      {known.map((p) => {
        const go = p.fix ? fix(p.fix.go) : undefined;
        return <Row key={p.known} mark={marks[p.known!] || other} title={p.title!} says={often(p)}>{go === 'host' ? <span class="muted hostonly">{hostOnlyWords}</span> : go && <button type="button" class="small" onClick={go}>{p.fix!.label}</button>}</Row>;
      })}
      {again.map((p) => <Row key={p.text} mark={other} title="A repeating error" says={often(p)} tip={p.text}><button type="button" class="small" onClick={show}>Show</button></Row>)}
      {odd.length > 0 && <Row mark={other} title={odd.length === 1 ? 'One other error' : `${odd.length} other errors`} says="None that keeps coming back" tip={odd.map((p) => p.text).join('\n')}><button type="button" class="small" onClick={show}>Show</button></Row>}
    </ul>
  );
}

/** Which app's log to open as soon as its page is there: Logs in a row's menu, and in an alert. */
export const logAsked = { id: '', open: () => {} };

/** The Problems card: what goes wrong with the app, Copy for help, Explain this, and its log in a sheet. */
export function Log({ id, name, explainer, machine, dozzle, on }: { id: string; name: string; explainer: string; machine: string; dozzle: string; on: AppPageActions }) {
  const [lines, setLines] = useState(shown);
  const [text, setText] = useState<string | null>(null);
  const [has, setHas] = useState(false); // lines of its own, not that it is empty or why it can't be read
  const [answer, setAnswer] = useState('');
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState('');
  const [report, setReport] = useState<api.LogReport | null | 'reading'>('reading');
  const [open, setOpen] = useState(false);
  const read = (n: number) => {
    setLines(n);
    on.logs(n).then((t) => { setText(t.trim() ? t : '(the log is empty)'); setHas(!!t.trim()); }, (e) => { setText(String(e?.message || e)); setHas(false); });
  };
  const look = () => on.problems().then(setReport, () => setReport(null));
  const show = () => { read(shown); setOpen(true); const el = document.getElementById('logSheet'); if (el) el.hidden = false; };
  // The page is drawn afresh for each app (see mountAppPage), so this runs once per app.
  useEffect(() => {
    look();
    const wanted = () => { if (logAsked.id === id) { logAsked.id = ''; show(); } };
    logAsked.open = wanted;
    wanted();
    return () => { if (logAsked.open === wanted) logAsked.open = () => {}; };
  }, []);
  const ask = async () => {
    setAsking(true);
    setProblem('');
    try { setAnswer(await on.explain()); } catch (e: any) { setProblem(String(e?.message || e)); } finally { setAsking(false); }
  };
  const found = report === 'reading' ? null : report, wrong = found?.problems || [];
  return (
    <Card kind="alerts pagecard" id="appLog">
      <CardHead title="Problems">
        <span class="actions">
          <ActionLink onClick={show}>Show log</ActionLink>
          {wrong.length > 0 && found!.help && <CopyLog text="" help={found!.help} />}
          {explainer && <button class="small tint" disabled={asking} onClick={ask}>{asking ? 'Reading the log…' : 'Explain this'}</button>}
        </span>
      </CardHead>
      {report === 'reading' ? <p class="muted">Looking…</p>
        : !report ? <p class="muted">Couldn't look</p>
          : wrong.length ? <Problems list={wrong} fix={on.fix} show={show} />
            : <ul class="problems"><Row mark={fine} title="No problems today" /></ul>}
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
      <Sheet id="logSheet" titleId="logTitle" onClose={() => setOpen(false)}>
        <CardHead title={`${name} log`} id="logTitle">
          <span class="actions">
            {lines < 2000 && <ActionLink onClick={() => read(2000)}>Expand</ActionLink>}
            {dozzle && <ActionLink title="Follow every log live in Dozzle" onClick={() => on.open(dozzle)}>Dozzle</ActionLink>}
            {has && text !== null && <CopyLog text={text} />}
            <button class="iconbtn" title="Read it again" aria-label="Read it again" onClick={() => { read(lines); look(); }}><Icon name="restart" /></button>
          </span>
        </CardHead>
        {!open ? null : text === null ? <p class="muted">Reading its log…</p> : <LogLines text={text} />}
        <div class="logfoot"><button type="button" class="primary small" data-closes onClick={() => { const el = document.getElementById('logSheet'); if (el) el.hidden = true; }}>Done</button></div>
      </Sheet>
    </Card>
  );
}
