// The accounts put in the household's own order (the owner, Dec 23): each kind and the accounts in it, dragged from anywhere on it
// (a finger holds it a moment first, so the page still scrolls), or moved a place with its arrows. Shown and saved at once, in the plan, so the sidebar, Net worth and every phone follow.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { AcctMark } from './Mark';
import { groupKey, grouped } from './model';
import { Widget } from './ui/Widget';

const Icon = ({ d }: { d: string }) => <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>;
const grip = 'M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01';
const same = (a: string[], b: string[]) => a.length === b.length && a.every((x, i) => x === b[i]);

export interface ArrangeAccountsProps { v: finance.View; keep: (plan: finance.Plan) => Promise<boolean>; done: () => void }

export function ArrangeAccounts({ v, keep, done }: ArrangeAccountsProps) {
  const [order, setOrder] = useState<string[]>(v.plan.accountOrder || []);
  const [past, setPast] = useState<string[][]>([]);
  const [held, setHeld] = useState('');
  const [said, setSaid] = useState('');
  const box = useRef<HTMLDivElement>(null);
  const refocus = useRef<{ key: string; by: string } | null>(null);
  const letGo = useRef<(() => void) | null>(null);
  const now = useRef(order);
  const latest = useRef({ v, keep });
  latest.current = { v, keep };
  const saving = useRef(false);

  const put = (next: string[]) => { now.current = next; setOrder(next); };
  // One save at a time, always of the newest order; one that fails puts back what is kept.
  const save = async () => {
    if (saving.current) return;
    saving.current = true;
    let sent: string[];
    do {
      sent = now.current;
      const { v: at, keep: put1 } = latest.current;
      if (!await put1({ ...at.plan, accountOrder: sent } as finance.Plan)) { put(latest.current.v.plan.accountOrder || []); setPast([]); break; }
    } while (!same(sent, now.current));
    saving.current = false;
  };
  const list = (at = now.current) => grouped({ ...v, plan: { ...v.plan, accountOrder: at } } as finance.View);
  const flat = (groups: { key: string; ids: string[] }[]) => groups.flatMap((g) => [groupKey(g.key), ...g.ids]);

  /** The order with a kind, or an account within its kind, at a place among its neighbours. */
  const moved = (key: string, group: string | undefined, to: number): string[] => {
    const at = list().map((g) => ({ key: g.key, ids: g.accounts.map((a) => a.id) }));
    const shift = <T,>(all: T[], from: number): T[] => { const rest = all.filter((_, i) => i !== from); rest.splice(Math.max(0, Math.min(rest.length, to)), 0, all[from]); return rest; };
    if (group === undefined) return flat(shift(at, at.findIndex((g) => g.key === key)));
    return flat(at.map((g) => (g.key === group ? { ...g, ids: shift(g.ids, g.ids.indexOf(key)) } : g)));
  };
  const change = (next: string[], from = now.current) => { setPast((p) => [...p, from]); put(next); void save(); };

  useLayoutEffect(() => {
    const at = refocus.current;
    if (!at) return;
    refocus.current = null;
    const line = [...(box.current?.querySelectorAll<HTMLElement>('[data-move]') || [])].find((e) => e.dataset.move === at.key);
    const own = (sel: string) => line?.querySelector<HTMLButtonElement>(sel);
    // At an end its arrow is off: the other one, so the keyboard stays on the row.
    (own(`.${at.by}:not(:disabled)`) || own('.fx-movegrip'))?.focus();
  });
  useEffect(() => () => letGo.current?.(), []);

  const step = (key: string, name: string, group: string | undefined, to: number, count: number, by: string) => {
    if (to < 0 || to >= count) return;
    refocus.current = { key: group === undefined ? groupKey(key) : key, by };
    change(moved(key, group, to));
    setSaid(`${name}, ${to + 1} of ${count}`);
  };
  /** Pressed anywhere but a button: a mouse drags once it moves, a finger once it has held still a moment. */
  const press = (e: PointerEvent, key: string, group?: string) => {
    e.stopPropagation();
    if (e.button !== 0 || letGo.current || (e.target as Element).closest('button, a')) return;
    const el = e.currentTarget as HTMLElement, id = e.pointerId, touch = e.pointerType !== 'mouse', x = e.clientX, y = e.clientY;
    let timer = 0;
    const still = (ev: PointerEvent) => {
      if (ev.pointerId !== id || Math.hypot(ev.clientX - x, ev.clientY - y) < (touch ? 8 : 4)) return;
      off();
      if (!touch) drag(ev, key, group, el);
    };
    const off = () => { clearTimeout(timer); removeEventListener('pointermove', still); removeEventListener('pointerup', off); removeEventListener('pointercancel', off); };
    addEventListener('pointermove', still); addEventListener('pointerup', off); addEventListener('pointercancel', off);
    if (touch) timer = window.setTimeout(() => { off(); drag(e, key, group, el); }, 250);
  };
  const drag = (e: PointerEvent, key: string, group?: string, on = e.currentTarget as HTMLElement) => {
    if (letGo.current) return;
    e.preventDefault();
    getSelection()?.removeAllRanges();
    const own = group === undefined ? groupKey(key) : key;
    const from = now.current, id = e.pointerId;
    const lines = [...on.closest('.fx-movelist')!.children] as HTMLElement[];
    const parent = lines[0].parentElement!, page = parent.closest<HTMLElement>('main');
    setHeld(own);
    let y = e.clientY, frame = 0;
    const place = () => {
      const all = [...parent.children] as HTMLElement[];
      const to = all.filter((l) => l.dataset.move !== own).filter((l) => { const r = l.getBoundingClientRect(); return r.top + r.height / 2 < y; }).length;
      if (all.findIndex((l) => l.dataset.move === own) !== to) put(moved(key, group, to));
    };
    // Near the top or bottom of the page it scrolls on, while the pointer rests there too.
    const tick = () => {
      const r = page?.getBoundingClientRect();
      const by = !r ? 0 : y < r.top + 60 ? -9 : y > Math.min(r.bottom, innerHeight) - 60 ? 9 : 0;
      if (by) { (page!.scrollHeight > page!.clientHeight ? page! : document.scrollingElement!).scrollTop += by; place(); }
      frame = requestAnimationFrame(tick);
    };
    const move = (ev: PointerEvent) => { if (ev.pointerId === id) { y = ev.clientY; place(); } };
    // Held by a finger, the page stays where it is.
    const hold = (ev: TouchEvent) => ev.preventDefault();
    const stop = () => {
      removeEventListener('touchmove', hold);
      removeEventListener('pointermove', move); removeEventListener('pointerup', end); removeEventListener('pointercancel', end); removeEventListener('keydown', esc, true);
      cancelAnimationFrame(frame);
      letGo.current = null;
      setHeld('');
    };
    const end = (ev?: PointerEvent) => {
      if (ev && ev.pointerId !== id) return;
      stop();
      if (!same(from, now.current)) { setPast((p) => [...p, from]); void save(); }
    };
    const esc = (ev: KeyboardEvent) => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); put(from); stop(); } };
    letGo.current = () => end();
    addEventListener('touchmove', hold, { passive: false });
    addEventListener('pointermove', move); addEventListener('pointerup', end); addEventListener('pointercancel', end); addEventListener('keydown', esc, true);
    frame = requestAnimationFrame(tick);
  };
  const tools = (key: string, name: string, group: string | undefined, i: number, count: number) => (
    <span class="fx-movetools">
      <button type="button" class="iconbtn fx-moveup" disabled={i === 0} aria-label={`Move ${name} up`} title="Up" onClick={() => step(key, name, group, i - 1, count, 'fx-moveup')}><Icon d="M6 15l6-6 6 6" /></button>
      <button type="button" class="iconbtn fx-movedown" disabled={i === count - 1} aria-label={`Move ${name} down`} title="Down" onClick={() => step(key, name, group, i + 1, count, 'fx-movedown')}><Icon d="M6 9l6 6 6-6" /></button>
    </span>
  );
  const handle = (key: string, name: string, group: string | undefined, i: number, count: number) => (
    <button type="button" class="iconbtn fx-movegrip" aria-label={`Move ${name}`} title="Drag, or ↑ ↓" onPointerDown={(e) => { e.stopPropagation(); if (e.button === 0) drag(e, key, group); }}
      onKeyDown={(e) => { if (e.key === 'ArrowUp' || e.key === 'ArrowDown') { e.preventDefault(); step(key, name, group, i + (e.key === 'ArrowUp' ? -1 : 1), count, 'fx-movegrip'); } }}><Icon d={grip} /></button>
  );
  const groups = list();
  return (
    <div class="fin fx-accounts">
      <div class="fx-arrange">
        <span class="fx-arrangehint">Drag, or use the arrows.</span>
        <button type="button" class="btn" disabled={!past.length} onClick={() => { const back = past[past.length - 1]; setPast(past.slice(0, -1)); put(back); void save(); }}>Undo</button>
        <button type="button" class="btn" disabled={!order.length} onClick={() => change([])}>Reset to the usual</button>
        <button type="button" class="btn fx-primary" onClick={done}>Done</button>
      </div>
      <div ref={box} class="fx-movelist fx-movegroups" role="group" aria-label="Accounts’ order">
        {groups.map((g, i) => (
          <div key={g.key} data-move={groupKey(g.key)} class={'fx-movegroup' + (held === groupKey(g.key) ? ' held' : '')} onPointerDown={groups.length > 1 ? (e) => press(e, g.key) : undefined}>
            <Widget title={<span class="fx-movename">{groups.length > 1 && handle(g.key, g.name, undefined, i, groups.length)}{g.name}</span>} span="all" kind="fx-movecard"
              actions={groups.length > 1 ? tools(g.key, g.name, undefined, i, groups.length) : undefined}>
              <ul class="fx-movelist" aria-label={g.name}>
                {g.accounts.map((a, n) => (
                  <li key={a.id} data-move={a.id} class={'fx-moverow' + (held === a.id ? ' held' : '')} onPointerDown={(e) => (g.accounts.length > 1 ? press(e, a.id, g.key) : groups.length > 1 && press(e, g.key))}>
                    {g.accounts.length > 1 ? handle(a.id, a.name, g.key, n, g.accounts.length) : <span class="fx-nogrip" aria-hidden="true" />}
                    <AcctMark a={a} size="sm" /><span class="fx-moveacct" title={a.name}>{a.name}</span>
                    {g.accounts.length > 1 && tools(a.id, a.name, g.key, n, g.accounts.length)}
                  </li>
                ))}
              </ul>
            </Widget>
          </div>
        ))}
      </div>
      <span class="sr" role="status">{said}</span>
    </div>
  );
}
