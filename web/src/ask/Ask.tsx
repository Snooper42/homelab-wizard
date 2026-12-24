// Ask: a small box beside the calculator that answers a question about money ("how much on eating out this week?"). A
// company's model, or the Ollama here, reads the question and says what to add up (internal/ask); the adding is done
// here, so no amount leaves the page. The first time takes one paste: whose key it is, is found out by itself.
import { useEffect, useRef, useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { MenuButton } from '../parts/MenuButton';
import { Corner } from '../parts/Corner';
import { errorText, go, mayChange, onPhone } from '../core';
import { dayShort, money, whole } from '../finances/money';
import { isLocked, privateState } from '../finances/privacy';
import { financesData, ledgerData, loadFinances } from '../screens/finances';
import { navigate } from '../app';
import { answer, type Answer } from './sums';

/** Where each company makes a key. */
const pages: [name: string, link: string][] = [
  ['Claude', 'https://platform.claude.com/settings/keys'],
  ['OpenAI', 'https://platform.openai.com/api-keys'],
  ['Google', 'https://aistudio.google.com/apikey'],
];
const limits = [1, 5, 20];

const sees = (st: ask.State) => (st.with === 'ollama' ? 'Stays on the homelab' : `${st.name} sees your question and your categories’ names, never an amount`);

/** What the clipboard holds: '' when it may not be read here, and the box then shows a field to paste in. */
async function pasted(): Promise<string> {
  const rt = window.runtime as { ClipboardGetText?: () => Promise<string> } | undefined;
  try { return (await (rt?.ClipboardGetText ? rt.ClipboardGetText() : navigator.clipboard.readText())).trim(); } catch { return ''; }
}

const openPage = (link: string) => { if (onPhone()) window.open(link, '_blank', 'noopener'); else go().Open(link); };

function Start({ st, use }: { st: ask.State; use: (s: ask.Set) => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  const [bad, setBad] = useState('');
  const [field, setField] = useState(false);
  const give = async (set: ask.Set) => {
    setBusy(true); setBad('');
    try { await use(set); } catch (e) { setBad(errorText(e)); setBusy(false); }
  };
  const paste = async () => { const text = await pasted(); if (text) give({ paste: text }); else setField(true); };
  if (!mayChange()) return <p class="askline muted">{onPhone() ? 'No key yet: add one on the computer' : 'No key yet'}</p>;
  return (
    <div class="askstart" onPaste={(e) => { const text = e.clipboardData?.getData('text').trim(); if (text && !busy) { e.preventDefault(); give({ paste: text }); } }}>
      <p class="askline">Paste a Claude, OpenAI or Google key</p>
      {field && <input type="password" class="askfield" aria-label="Key" placeholder="Paste it here" autocomplete="off" autoFocus disabled={busy} />}
      <div class="askrow">
        {!field && <button type="button" class="btn primary" disabled={busy} onClick={paste}>{busy ? 'Checking…' : 'Paste key'}</button>}
        {field && busy && <span class="muted" role="status">Checking…</span>}
        <MenuButton label="Get a key" menuLabel="Get a key from" disabled={busy} items={pages.map(([name, link]) => ({ label: name, onClick: () => openPage(link) }))} />
      </div>
      {bad && <p class="askline bad" role="alert">{bad[0].toUpperCase() + bad.slice(1)}</p>}
      {st.ollama && <button type="button" class="linkbtn" disabled={busy} onClick={() => give({ ollama: true })}>Or use Ollama here, no key</button>}
    </div>
  );
}

function Said({ a }: { a: Answer }) {
  if (a.none) return <div class="asksaid"><p class="askfig">{a.amount !== undefined ? money(0) : 'Nothing'}</p><p class="askline muted">{a.about}</p></div>;
  const d = a.than?.amount || 0;
  return (
    <div class="asksaid">
      {a.amount !== undefined && <p class="askfig">{money(a.amount)}</p>}
      <p class="askline muted">{a.about}</p>
      {a.than && <p class="askline">{Math.abs(d) < 0.5 ? `The same as ${a.than.name}` : `${whole(Math.abs(d))} ${d < 0 ? 'less' : 'more'} than ${a.than.name}`}</p>}
      {a.lines && <ul class="asklist">{a.lines.map((l, i) => <li key={i} title={l.hint && dayShort(l.hint)}><span>{l.name}</span><b>{money(l.amount)}</b></li>)}</ul>}
    </div>
  );
}

/** Draws an open box again as Finances comes, locks or opens. */
let seen: () => void = () => {};
financesData.watch(() => seen());
ledgerData.watch(() => seen());

let last: { q: string; a: Answer | null } | null = null;

function Asking({ st, change, after }: { st: ask.State; change: (s: ask.Set) => void; after: () => void }) {
  const [said, setSaid] = useState(last);
  const [busy, setBusy] = useState(false);
  const [bad, setBad] = useState('');
  const field = useRef<HTMLInputElement>(null);
  const [, redraw] = useState(0);
  useEffect(() => {
    seen = () => redraw((n) => n + 1);
    if (!ledgerData.value) loadFinances();
    return () => { seen = () => {}; };
  }, []);
  const ready = !!financesData.value && !!ledgerData.value;
  useEffect(() => { field.current?.focus(); }, [ready]);
  const locked = privateState() === 'locked' || isLocked(financesData.error);
  // Nothing of an answer outlives the lock.
  if (locked) last = null;
  useEffect(() => { if (locked) setSaid(null); }, [locked]);
  if (locked) return <div class="askstart"><p class="askline">Finances are locked</p><div class="askrow"><button type="button" class="btn primary" onClick={() => navigate('finances')}>Unlock</button></div></div>;
  const v = financesData.value, txs = ledgerData.value?.transactions;
  if (!v || !txs) return financesData.error || ledgerData.error ? <p class="askline bad" role="alert">Couldn’t read Finances</p> : <p class="askline muted" role="status">One moment…</p>;
  if (!txs.length) return <p class="askline muted">No transactions yet</p>;
  const cats = v.categories || [];
  const put = async (text: string) => {
    const q = text.trim();
    if (!q || busy) return;
    if (field.current) field.current.value = q;
    setBusy(true); setBad('');
    try {
      const got = await go().Ask(q, cats.map((c) => c.name));
      last = { q, a: answer(got, txs, cats, v.today) };
      setSaid(last);
    } catch (e) { const t = errorText(e); setBad(t[0].toUpperCase() + t.slice(1)); }
    setBusy(false);
    after();
    field.current?.select();
  };
  const top = cats.find((c) => /eating|restaurant|dining/i.test(c.name)) || cats.find((c) => !c.income && !c.parent);
  const tries = [top && `${top.name} this week`, 'Biggest this month', 'More than last month?'].filter(Boolean) as string[];
  return (
    <>
      <form class="askform" onSubmit={(e) => { e.preventDefault(); put(field.current!.value); }}>
        <input ref={field} type="text" class="askfield" aria-label="Ask about your money" placeholder="Ask about your money" maxLength={500} enterkeyhint="send" autocomplete="off" defaultValue={said?.q} />
      </form>
      <div class="askout" aria-live="polite" aria-busy={busy}>
        {busy ? <p class="askline muted">Reading…</p>
          : bad ? <p class="askline bad">{bad}</p>
            : said ? (said.a ? <Said a={said.a} /> : <p class="askline muted">Only what you spent or earned, for now</p>)
              : <div class="asktries">{tries.map((t) => <button key={t} type="button" onClick={() => put(t)}>{t}</button>)}</div>}
      </div>
      <div class="askfoot">
        {mayChange() && !document.documentElement.classList.contains('member')
          ? <MenuButton cls="askwho" label={st.name} title={sees(st)} menuLabel="Who answers"
            foot={`${st.asked} asked this month${st.with === 'ollama' ? '' : `, about $${st.dollars.toFixed(2)}`}`}
            items={[...(st.with === 'ollama' ? [] : limits.map((n) => ({ label: `${n === st.limit ? '✓ ' : ''}Stop at $${n} a month`, onClick: () => change({ limit: n }) }))),
              { label: st.with === 'ollama' ? 'Use a key instead' : 'Remove the key', onClick: () => change({ forget: true }) }]} />
          : <span class="askwho" title={sees(st)}>{st.name}</span>}
      </div>
    </>
  );
}

function Ask({ close }: { close: () => void }) {
  const [st, setSt] = useState<ask.State | null>(null);
  const [bad, setBad] = useState('');
  const read = () => go().AskState().then(setSt, (e: unknown) => setBad(errorText(e)));
  useEffect(() => { read(); }, []);
  const use = async (s: ask.Set) => { setSt(await go().SetAsk(s)); };
  return (
    <Corner cls="askbox" name="Ask" close={close}>
      {bad ? <p class="askline bad" role="alert">{bad}</p> : !st ? <p class="askline muted" role="status">One moment…</p>
        : st.with ? <Asking st={st} after={read} change={(s) => { if (s.forget) last = null; use(s).catch((e) => setBad(errorText(e))); }} />
          : <Start st={st} use={use} />}
    </Corner>
  );
}

let from: HTMLElement | null = null;
/** Opens the box, or closes it when it's open. */
export function toggleAsk() {
  const el = document.getElementById('askBox');
  if (!el) return;
  const mark = (open: boolean) => { for (const b of document.querySelectorAll('.askopen')) b.setAttribute('aria-expanded', String(open)); };
  const close = () => { render(<></>, el); mark(false); if (from?.isConnected) from.focus(); };
  if (el.firstElementChild) { close(); return; }
  from = document.activeElement as HTMLElement | null;
  render(<Ask close={close} />, el);
  mark(true);
}
// Its button (parts/Calculator.tsx) is in Finances too, which this reads: it asks by an event, not by an import.
addEventListener('homelab:ask', toggleAsk);
