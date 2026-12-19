import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { Sheet } from '../parts/Sheet';

/** What New stack (or a stack's Edit) keeps: its name and its apps, the pasted ones added first. */
export interface StackMade {
  name: string;
  apps: string[];
  /** Apps read from a pasted compose file, to add as your own before the stack is kept. */
  add: custom.Spec[];
}

export interface StackSheetProps {
  catalog: api.Catalog;
  icons?: Record<string, string>;
  /** The stack being edited; none for a new one. */
  editing?: api.Preset;
  /** Keeps it (adding the pasted apps first); rejects with what's wrong. */
  save: (s: StackMade, was: string) => Promise<void>;
  /** Reads a pasted compose file as your own apps (ReadCompose), adding nothing. */
  read: (text: string, category: string) => Promise<api.Pasted>;
  /** Takes the stack being edited away, never its apps. */
  remove?: () => Promise<void>;
  close: () => void;
  /** Bumped each time the sheet opens, so it starts from the stack as it is. */
  opened: number;
}

const plain = (s: string) => s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();

function Body({ catalog, icons, editing, save, read, remove, close }: StackSheetProps) {
  const [name, setName] = useState(editing?.name || '');
  const [ticked, setTicked] = useState<string[]>(editing?.apps || []);
  // The list's order is fixed when the sheet opens: what's in the stack first, then by name.
  const [order] = useState(() => catalog.apps.filter((a) => a.kind !== 'helper')
    .sort((x, y) => Number(ticked.includes(y.id)) - Number(ticked.includes(x.id)) || x.name.localeCompare(y.name)));
  const [find, setFind] = useState('');
  const [text, setText] = useState('');
  const [category, setCategory] = useState('cloud');
  const [pasted, setPasted] = useState<api.Pasted | null>(null);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const shown = find ? order.filter((a) => plain(a.name + ' ' + a.description).includes(plain(find))) : order;
  const tick = (id: string, on: boolean) => setTicked((t) => (on ? [...t, id] : t.filter((x) => x !== id)));
  const doRead = async () => {
    setProblem('');
    setBusy(true);
    try { setPasted(await read(text, category)); } catch (e) { setPasted(null); setProblem(String((e as Error)?.message || e)); } finally { setBusy(false); }
  };
  const doSave = async () => {
    setProblem('');
    setBusy(true);
    try { await save({ name: name.trim(), apps: ticked, add: pasted?.apps || [] }, editing?.id || ''); } catch (e) { setProblem(String((e as Error)?.message || e)); } finally { setBusy(false); }
  };
  const doRemove = async () => {
    setBusy(true);
    try { await remove!(); } catch (e) { setProblem(String((e as Error)?.message || e)); } finally { setBusy(false); }
  };
  return (
    <>
      <div class="row sheethead"><h2 id="stackTitle">{editing ? 'Edit stack' : 'New stack'}</h2><button type="button" class="btn" onClick={close}>Close</button></div>
      <label class="field">Name <input id="stackName" value={name} placeholder="Cloud" maxLength={60} onInput={(e) => setName((e.currentTarget as HTMLInputElement).value)} /></label>
      <div class="stackhead"><span>Apps</span><input type="search" class="stackfind" placeholder="Find an app" aria-label="Find an app" value={find} onInput={(e) => setFind((e.currentTarget as HTMLInputElement).value)} /></div>
      <ul class="stackpick" aria-label="Apps">
        {shown.map((a) => (
          <li key={a.id}><label>
            <input type="checkbox" data-app={a.id} checked={ticked.includes(a.id)} onChange={(e) => tick(a.id, (e.currentTarget as HTMLInputElement).checked)} />
            <AppMark id={a.id} name={a.name} icon={icons?.[a.id] || ''} small />
            <span class="stackapp"><strong>{a.name}</strong><span class="muted" title={a.description}>{a.description}</span></span>
          </label></li>
        ))}
        {!shown.length && <li class="muted stacknone">None by that name</li>}
      </ul>
      {!editing && <details class="stackpaste" open={!!pasted || undefined}>
        <summary>Or paste a compose file</summary>
        <textarea id="stackCompose" rows={7} spellcheck={false} aria-label="Compose file" placeholder={'services:\n  app:\n    image: …'} value={text}
          onInput={(e) => { setText((e.currentTarget as HTMLTextAreaElement).value); setPasted(null); }} />
        <div class="stackread">
          <label class="field inline">Category <select id="stackCategory" value={category} onChange={(e) => { setCategory((e.currentTarget as HTMLSelectElement).value); setPasted(null); }}>
            {catalog.categories.map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
          </select></label>
          <button type="button" class="btn" id="stackRead" disabled={busy || !text.trim()} onClick={doRead}>Read</button>
        </div>
        {pasted && <ul class="stackadd" aria-label="To add">
          {pasted.apps.map((s) => <li key={s.id}><AppMark name={s.name} icon="" small /><span class="stackapp"><strong>{s.name}</strong><span class="muted">{s.image}</span></span></li>)}
        </ul>}
        {pasted && pasted.left.length > 0 && <ul class="stackleft muted" aria-label="Left out">{pasted.left.map((l) => <li key={l}>{l}</li>)}</ul>}
      </details>}
      {problem && <p class="bad" role="alert">{problem}</p>}
      <div class="row stackfoot">
        {editing && remove && <button type="button" class="linkbtn bad" id="stackRemove" disabled={busy} onClick={doRemove}>Remove stack</button>}
        <span class="grow" />
        <button type="button" class="btn" onClick={close}>Cancel</button>
        <button type="button" class="primary small" id="stackSave" disabled={busy || !name.trim() || !(ticked.length || pasted?.apps.length)} onClick={doSave}>{editing ? 'Save' : 'Make stack'}</button>
      </div>
    </>
  );
}

export function StackSheet(p: StackSheetProps) {
  return (
    <Sheet id="stackSheet" titleId="stackTitle" onClose={p.close}>
      <Body key={p.opened} {...p} />
    </Sheet>
  );
}

export const mountStackSheet = (el: Element, p: StackSheetProps) => render(<StackSheet {...p} />, el);
