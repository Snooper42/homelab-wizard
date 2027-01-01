// What goes wrong with an app, on its page, in plain words; Copy for help; and Explain with the AI on this
// machine. Never the log itself.
import type { ComponentChildren } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { Icon } from '../Icon';
import { Card, CardHead } from '../parts/Card';
import { hostOnlyWords } from '../mirror';
import { clockText, never } from '../format';
import { AppPageActions } from './types';

/** Copies what goes wrong for whoever helps (homelab problems: no password, token or address in it). What is at hand
 * already: asking for it first would lose the tap, and with it an iPad's leave to copy. A tick for a moment once it has. */
function CopyHelp({ help }: { help: string }) {
  const [done, setDone] = useState<'' | 'yes' | 'no'>('');
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const copy = async () => {
    try {
      if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(help); else await navigator.clipboard.writeText(help);
      setDone('yes');
    } catch { setDone('no'); }
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setDone(''), 1800);
  };
  const label = done === 'yes' ? 'Copied' : done === 'no' ? "Couldn't copy" : 'Copy for help';
  const title = done ? label : 'Copy for help: what went wrong, without passwords or your addresses';
  return <button class={'iconbtn' + (done === 'yes' ? ' copied' : '')} id="helpCopy" title={title} aria-label={label} onClick={copy}><Icon name={done === 'yes' ? 'check' : 'copy'} /></button>;
}

const clock = (t: string) => { const d = new Date(t); return (d.toDateString() === new Date().toDateString() ? '' : 'yesterday, ') + clockText(d); };
/** "24 times, last 1:46 AM". */
const often = (p: Pick<logwatch.Problem, 'count' | 'last'>) => {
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

function Row({ mark, title, says, children }: { mark: [string, string]; title: string; says?: string; children?: ComponentChildren }) {
  return <li><Mark of={mark} /><span class="problemwords"><strong>{title}</strong>{says && <span class="muted">{says}</span>}</span>{children}</li>;
}

/** Those that keep coming back without a name, as one: their times together, and the latest; each one's own on a press.
 * A row each said the same words over and over (the owner's iPad, Dec 31, 2026). What each says is in Copy for help. */
const together = (list: logwatch.Problem[]) => ({
  count: list.reduce((n, p) => n + p.count, 0),
  last: list.map((p) => p.last).filter((t) => !never(t)).sort((x, y) => Date.parse(x!) - Date.parse(y!)).pop(),
});

/** What goes wrong with the app, as rows in plain words, never the log's own lines (the owner, Dec 24: "No log UI"): the
 * ones the homelab knows by name, each with the way to its fix; the others that keep coming back, in one row; then the odd ones. */
function List({ list, fix }: { list: logwatch.Problem[]; fix: AppPageActions['fix'] }) {
  const known = list.filter((p) => p.known), again = list.filter((p) => !p.known && p.repeating), odd = list.filter((p) => !p.known && !p.repeating);
  return (
    <ul class="problems">
      {known.map((p) => {
        const go = p.fix ? fix(p.fix.go) : undefined;
        return <Row key={p.known} mark={marks[p.known!] || other} title={p.title!} says={often(p)}>{go === 'host' ? <span class="muted hostonly">{hostOnlyWords}</span> : go && <button type="button" class="small" onClick={go}>{p.fix!.label}</button>}</Row>;
      })}
      {again.length === 1 && <Row mark={other} title="A repeating error" says={often(again[0])} />}
      {again.length > 1 && (
        <li class="problemfold"><details>
          <summary><Mark of={other} /><span class="problemwords"><strong>{again.length} repeating errors</strong><span class="muted">{often(together(again))}</span></span><Icon name="chevron" /></summary>
          <ul>{again.map((p) => <li key={p.text} class="muted">{often(p)}</li>)}</ul>
        </details></li>
      )}
      {odd.length > 0 && <Row mark={other} title={odd.length === 1 ? 'One other error' : `${odd.length} other errors`} says="None that keeps coming back" />}
    </ul>
  );
}

/** The Problems card: what goes wrong with the app, Copy for help, and Explain this. Never the log (the owner, Dec 31). */
export function Problems({ explainer, machine, on }: { explainer: string; machine: string; on: AppPageActions }) {
  const [answer, setAnswer] = useState('');
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState('');
  const [report, setReport] = useState<api.LogReport | null | 'reading'>('reading');
  // The page is drawn afresh for each app (see mountAppPage), so this runs once per app.
  useEffect(() => { on.problems().then(setReport, () => setReport(null)); }, []);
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
          {wrong.length > 0 && found!.help && <CopyHelp help={found!.help} />}
          {explainer && <button class="small tint" disabled={asking} onClick={ask}>{asking ? 'Looking…' : 'Explain this'}</button>}
        </span>
      </CardHead>
      {report === 'reading' ? <p class="muted">Looking…</p>
        : !report ? <p class="muted">Couldn't look</p>
          : wrong.length ? <List list={wrong} fix={on.fix} />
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
    </Card>
  );
}
