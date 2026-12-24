// A small calculator over whichever page is open, out of the way until its button is pressed (beside Settings in the
// sidebar; in Finances' heading on a phone), = with nothing being typed, or Calculator in ⌘K. It keeps its sum while the
// window is open, moves by its top edge, and its answer is copied with a click.
import { useEffect, useRef, useState } from 'preact/hooks';
import { render } from './guard';
import { isMac } from '../core';
import { mirrored } from '../mirror';
import { workOut } from './sum';
import { toFront } from './topLayer';

const keys = ['C', '⌫', '%', '÷', '7', '8', '9', '×', '4', '5', '6', '−', '1', '2', '3', '+', '0', '.', '='];
const said: Record<string, string> = { C: 'Clear', '⌫': 'Delete', '%': 'Percent', '÷': 'Divide', '×': 'Times', '−': 'Minus', '+': 'Plus', '.': 'Point', '=': 'Equals' };
const typed: Record<string, string> = { '*': '×', x: '×', X: '×', '/': '÷', '-': '−', Enter: '=', Backspace: '⌫', Delete: 'C', c: 'C', ',': '.' };
const sign = /[+−×÷]$/;

/** The answer with its thousands marked, as the rest of the app writes figures. */
const write = (n: number) => (Math.abs(n) >= 1e15 || (n !== 0 && Math.abs(n) < 1e-6) ? n.toExponential(6) : n.toLocaleString('en-US', { maximumFractionDigits: 10 }));
/** The answer as the start of the next sum. */
const plain = (n: number) => n.toLocaleString('en-US', { useGrouping: false, maximumFractionDigits: 12 }).replace('-', '−');

/** The sum after a key: what is shown, and whether it is an answer (a digit then starts afresh, a sign carries on). */
export function press(at: { sum: string; done: boolean }, key: string): { sum: string; done: boolean } {
  const { sum, done } = at;
  if (key === 'C') return { sum: '', done: false };
  if (key === '⌫') return { sum: done ? '' : sum.slice(0, -1), done: false };
  if (key === '=') { const n = workOut(sum.replace(/[+−×÷]+$/, '')); return Number.isNaN(n) ? at : { sum: plain(n), done: true }; }
  if (/[+×÷]/.test(key)) return !sum || sum === '−' ? at : { sum: sum.replace(/[+−×÷]+$/, '') + key, done: false };
  // A minus after × or ÷ is the next number's own.
  if (key === '−') return { sum: /[×÷]$/.test(sum) ? sum + key : sum.replace(/[+−]$/, '') + key, done: false };
  if (key === '%') return !sum || sign.test(sum) || sum.endsWith('%') ? at : { sum: sum + key, done: false };
  if (done) return { sum: key === '.' ? '0.' : key, done: false };
  if (key === '.') { const last = sum.split(/[+−×÷]/).pop()!; return last.includes('.') || last.endsWith('%') ? at : { sum: sum + (last ? '.' : '0.'), done: false }; }
  return sum.endsWith('%') || sum.length >= 60 ? at : { sum: sum + key, done: false };
}

let kept = { sum: '', done: false };
let place: { x: number; y: number } | null = null;

function Calculator({ close }: { close: () => void }) {
  const [at, setAt] = useState(kept);
  const [copied, setCopied] = useState(false);
  const [moved, setMoved] = useState(place);
  const box = useRef<HTMLDivElement>(null);
  const tap = (key: string) => { kept = press(kept, key); setAt(kept); setCopied(false); };
  useEffect(() => { if (box.current) { toFront(box.current); box.current.focus(); } }, []);
  const n = workOut(at.sum.replace(/[+−×÷]+$/, ''));
  const answer = at.sum && !Number.isNaN(n) ? write(n) : '';
  const copy = () => {
    if (!answer) return;
    Promise.resolve(window.runtime?.ClipboardSetText ? window.runtime.ClipboardSetText(String(n)) : navigator.clipboard.writeText(String(n))).then(() => setCopied(true), () => {});
  };
  // Moved by its top edge, always whole in the window.
  const grab = (e: PointerEvent) => {
    if ((e.target as Element).closest('button')) return;
    const el = box.current!, r = el.getBoundingClientRect(), dx = e.clientX - r.left, dy = e.clientY - r.top, zoom = r.width / el.offsetWidth || 1;
    const go = (m: PointerEvent) => {
      place = { x: Math.max(0, Math.min(innerWidth - r.width, m.clientX - dx)) / zoom, y: Math.max(0, Math.min(innerHeight - r.height, m.clientY - dy)) / zoom };
      setMoved(place);
    };
    const end = () => { removeEventListener('pointermove', go); removeEventListener('pointerup', end); removeEventListener('pointercancel', end); };
    addEventListener('pointermove', go); addEventListener('pointerup', end); addEventListener('pointercancel', end);
    e.preventDefault();
  };
  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape') { e.stopPropagation(); e.preventDefault(); close(); return; }
    if ((isMac ? e.metaKey : e.ctrlKey) && e.key.toLowerCase() === 'c') { if (!String(getSelection())) { e.preventDefault(); copy(); } return; }
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    // Return on a key pressed with Tab is that key's own press.
    if (e.key === 'Enter' && (e.target as Element).closest('button')) return;
    const key = typed[e.key] || e.key;
    if (keys.includes(key)) { e.preventDefault(); e.stopPropagation(); tap(key); }
  };
  return (
    <div class="calc" role="dialog" aria-label="Calculator" tabIndex={-1} ref={box} onKeyDown={onKey}
      style={moved ? { left: `${moved.x}px`, top: `${moved.y}px`, right: 'auto', bottom: 'auto' } : undefined}>
      <div class="calctop" onPointerDown={grab}><button type="button" class="askopen calcask" aria-label="Ask" onClick={() => { close(); ask(); }}><Spark /></button><span aria-hidden="true" /><button type="button" class="calcclose" aria-label="Close the calculator" onClick={close}>×</button></div>
      <div class="calcsum" aria-hidden="true">{at.done ? '' : at.sum}</div>
      <button type="button" class="calcanswer" title={answer ? 'Copy' : undefined} aria-live="polite" aria-label={answer ? `${answer}, copy` : 'Nothing yet'} onClick={copy}>{answer || '0'}</button>
      <span class="calccopied" role="status">{copied ? 'Copied' : ''}</span>
      <div class="calckeys">
        {keys.map((k) => <button key={k} type="button" class={/\d|\./.test(k) ? '' : k === '=' ? 'eq' : 'op'} aria-label={said[k] || k} onClick={() => tap(k)}>{k}</button>)}
      </div>
    </div>
  );
}

let from: HTMLElement | null = null;
/** Opens the calculator, or closes it when it's open. */
export function toggleCalculator() {
  const el = document.getElementById('calcBox');
  if (!el) return;
  const open = !!el.firstElementChild;
  if (!open) from = document.activeElement as HTMLElement | null;
  const close = () => { render(<></>, el); for (const b of document.querySelectorAll('.calcopen')) b.setAttribute('aria-expanded', 'false'); if (from?.isConnected) from.focus(); };
  if (open) { close(); return; }
  render(<Calculator close={close} />, el);
  for (const b of document.querySelectorAll('.calcopen')) b.setAttribute('aria-expanded', 'true');
}

const ask = () => dispatchEvent(new Event('homelab:ask'));
const Spark = () => <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M11 4.5l1.7 4.8 4.8 1.7-4.8 1.7L11 17.5l-1.7-4.8L4.5 11l4.8-1.7zM18.5 15.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z" /></svg>;

/** Its button: quiet, beside Settings with Drop's (drop/Drop.tsx) and Ask's (ask/Ask.tsx) before it, or alone in a heading (a phone's has room for
    one: Ask is a tap away, in the calculator's corner). */
export function CalcButton({ cls }: { cls?: string }) {
  return (<>
    {cls === undefined && !mirrored() && <button type="button" class="dropopen" aria-label="Add files" title="Add files to your apps" aria-haspopup="dialog" aria-expanded="false" onClick={() => dispatchEvent(new Event('homelab:drop'))}>
      <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4v10M8 10.5l4 4 4-4M4.5 15v3a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-3" /></svg>
    </button>}
    {cls === undefined && <button type="button" class="askopen" aria-label="Ask" title="Ask about your money" aria-haspopup="dialog" aria-expanded="false" onClick={ask}><Spark /></button>}
    <button type="button" class={'calcopen ' + (cls || '')} aria-label="Calculator" title="Calculator (=)" aria-haspopup="dialog" aria-expanded="false" onClick={toggleCalculator}>
      <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="3" width="14" height="18" rx="2.5" /><path d="M8.5 7h7M8.5 12h.01M12 12h.01M15.5 12h.01M8.5 16h.01M12 16h.01M15.5 16h.01" /></svg>
    </button>
  </>);
}

export function mountCalcButton(el: HTMLElement) {
  render(<CalcButton />, el);
  // Settings' row is 28px tall in the Mac app and up to 40px on an iPad: its middle, measured, is the button's.
  const row = el.parentElement?.querySelector<HTMLElement>(':scope > button[data-screen="settings"]');
  if (!row) return;
  const place = () => { if (el.offsetParent && row.offsetHeight) el.style.setProperty('--up', `${el.offsetTop - row.offsetTop - row.offsetHeight / 2}px`); };
  const seen = new ResizeObserver(place);
  seen.observe(row); seen.observe(el);
}
