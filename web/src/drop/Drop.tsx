// Drop anything: a file dropped on the window (or chosen here) shows the app that keeps its kind, and one press adds a
// copy: a document to Paperless-ngx, a photo to Immich, music, films and books to Library (app/drop.go). The file stays
// where it was. On Library's own page a drop goes straight to its list (tidy/Tidy.tsx). On the web page the files are this
// phone's or iPad's: the same box sends them from here (phone/addFiles.ts), photos and papers only.
import { useEffect, useReducer, useRef } from 'preact/hooks';
import { render } from '../parts/guard';
import { Corner } from '../parts/Corner';
import { PasteKey } from '../parts/PasteKey';
import { errorText, go, onPhone, remote, showError } from '../core';
import { bytes } from '../format';
import { hostOnlyWords } from '../mirror';
import { navigate } from '../app';
import { fromHere, mayAdd, progress, takeFiles } from '../phone/addFiles';

/** What answers the box: the homelab's own window, or this page for the files on this device. */
const host = () => (onPhone() ? fromHere : go());

const names: Record<string, string> = { paperless: 'Paperless-ngx', 'immich-server': 'Immich', library: 'Library' };

interface Row {
  file: app.DropFile;
  to: string;
  /** What became of it: nothing yet, on its way, or done. */
  now: '' | 'going' | 'done';
  said?: string;
  bad?: string;
}

let rows: Row[] = [];
let box: app.DropBox | null = null;
let adding = false;
let stopped = false;
let draw: () => void = () => {};

/** Takes in what waits now, keeping where each was sent to and what was said of it. */
function take(b: app.DropBox) {
  box = b;
  for (const f of b.files || []) if (!rows.some((r) => r.file.id === f.id)) rows.push({ file: f, to: f.to[0] || '', now: '' });
  rows = rows.filter((r) => r.now === 'done' || (b.files || []).some((f) => f.id === r.file.id));
  draw();
}

const s = (n: number, one: string) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`;

function told(r: Row, sent: dropin.Sent): string {
  if (r.to === 'library') return 'Waiting in Library';
  if (!r.file.files) return sent.had ? 'Already there' : 'Added';
  return [sent.added && `${sent.added.toLocaleString()} added`, sent.had && `${sent.had.toLocaleString()} already there`, sent.skipped && `${sent.skipped.toLocaleString()} left out`].filter(Boolean).join(', ') || 'Nothing to add';
}

async function add() {
  adding = true; stopped = false;
  for (const r of rows) {
    if (stopped) break;
    if (r.now || !r.to) continue;
    r.now = 'going'; r.bad = undefined; r.said = undefined; draw();
    try {
      r.said = told(r, await host().DropSend(r.file.id, r.to));
      r.now = 'done';
    } catch (e) {
      r.now = '';
      const why = errorText(e);
      r.bad = why[0].toUpperCase() + why.slice(1);
      // Its key was taken back in Immich: the box asks for a new one, and the rest wait for it.
      if (/its key/.test(why)) { if (box) box.needsKey = true; r.bad = undefined; break; }
    }
    draw();
  }
  adding = false; draw();
}

function Line({ r }: { r: Row }) {
  const f = r.file, place = names[r.to];
  return (
    <li>
      <span class="dropname" title={f.name}>{f.name}</span>
      <span class="dropsize muted">{f.files ? `${s(f.files, 'file')} · ${bytes(f.size)}` : bytes(f.size)}</span>
      {r.now === 'done' ? <span class="dropto ok" role="status">{r.said}</span>
        : r.now === 'going' ? <span class="dropto muted" role="status">{r.said || 'Adding…'}</span>
          : !r.to ? <span class="dropto muted" title={!f.wants ? undefined : f.wants === names.library ? 'Library’s files are added on the computer' : `${f.wants} keeps these: it’s in the Store`}>{!f.wants ? 'No app for it' : f.wants === names.library ? hostOnlyWords : `Needs ${f.wants}`}</span>
            : f.to.length > 1 ? <select class="dropto" aria-label={`Where ${f.name} goes`} disabled={adding} value={r.to} onChange={(e) => { r.to = e.currentTarget.value; r.bad = undefined; draw(); }}>
              {f.to.map((id) => <option key={id} value={id}>{names[id]}</option>)}</select>
              : <span class="dropto muted">{place}</span>}
      {!r.now && !adding && <button type="button" class="calcclose dropoff" aria-label={`Take ${f.name} off`} title="Take it off" onClick={() => { rows = rows.filter((x) => x !== r); host().DropOff(f.id).then(take, () => {}); draw(); }}>×</button>}
      {r.bad && <span class="dropbad bad" role="alert">{r.bad}</span>}
    </li>
  );
}

function Drop({ close }: { close: () => void }) {
  const [, redraw] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    draw = () => redraw(0);
    host().DropBox().then(take, () => {});
    return () => { draw = () => {}; };
  }, []);
  const picker = useRef<HTMLInputElement>(null);
  const choose = () => { if (onPhone()) picker.current?.click(); else go().DropChoose().then(take, () => {}); };
  // image/heic keeps an iPhone's photo as it is, instead of a copy made for the page.
  const pick = onPhone() && <input ref={picker} type="file" multiple hidden accept="image/*,image/heic,image/heif,video/*,application/pdf,text/plain,text/csv,image/tiff" aria-label="Choose files"
    onChange={(e) => { const el = e.currentTarget; fromPage([...(el.files || [])]); el.value = ''; }} />;
  const waiting = rows.filter((r) => !r.now && r.to);
  const key = !adding && !!box?.needsKey && waiting.some((r) => r.to === 'immich-server');
  const files = waiting.reduce((n, r) => n + (r.file.files || 1), 0);
  if (!rows.length) return (
    <Corner cls="dropbox" name="Add files" close={close}>
      <div class="askstart">
        {onPhone() ? <p class="askline">Photos, videos and papers</p> : <>
          <p class="askline">Drop files anywhere in this window</p>
          <p class="askline muted">Photos, papers, music, films or books</p>
        </>}
        <button type="button" class="btn" onClick={choose}>Choose files…</button>
        {pick}
      </div>
    </Corner>
  );
  return (
    <Corner cls="dropbox" name="Add files" close={close}>
      <ul class="droplist">{rows.map((r) => <Line key={r.file.id} r={r} />)}</ul>
      {key ? <PasteKey line="Immich needs a key, once" pages={[['Immich', `${(box!.immichUrl || '').replace(/\/$/, '')}/user-settings?isOpen=api-keys`]]} give={async (k) => { take(await host().DropKey(k)); add(); }} />
        : <div class="dropgo">
          {adding ? <button type="button" class="btn" onClick={() => { stopped = true; host().DropStop(); }}>Stop</button>
            : <>
              <button type="button" class="linkbtn" onClick={choose}>Choose files…</button>
              {waiting.length ? <button type="button" class="btn primary" onClick={add}>{`Add ${s(files, 'file')}`}</button>
                : rows.some((r) => r.now === 'done' && r.to === 'library') ? <button type="button" class="btn primary" onClick={() => { close(); navigate('tidy'); }}>Open Library</button>
                  : <button type="button" class="btn" onClick={close}>Done</button>}
            </>}
        </div>}
      {pick}
    </Corner>
  );
}

let from: HTMLElement | null = null;
const mark = (open: boolean) => { for (const b of document.querySelectorAll('.dropopen')) b.setAttribute('aria-expanded', String(open)); };
const put = () => document.getElementById('dropBox');

function close() {
  const el = put();
  if (!el) return;
  render(<></>, el); mark(false);
  // Closed, nothing waits: what was dropped is still where it was. What is being added goes on.
  if (!adding) { rows = []; box = null; host().DropOff('').catch(() => {}); }
  if (from?.isConnected) from.focus();
}

function open() {
  const el = put();
  if (!el || el.firstElementChild) return;
  from = document.activeElement as HTMLElement | null;
  render(<Drop close={close} />, el); mark(true);
}

/** Opens the box, or closes it when it's open. */
export function toggleDrop() { if (put()?.firstElementChild) close(); else open(); }
addEventListener('homelab:drop', toggleDrop);

/** Files of this device, picked or dropped on the web page. */
function fromPage(files: File[]) {
  takeFiles(files).then((b) => { take(b); if (rows.length) open(); }, (e) => showError(e));
}

/** The web page: a file dragged onto it from Files or the desktop, unless what it's dropped on takes it itself. */
function hearPageDrops() {
  const files = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files') && mayAdd();
  addEventListener('dragover', (e) => { if (files(e)) e.preventDefault(); });
  addEventListener('drop', (e) => {
    if (e.defaultPrevented || !files(e)) return;
    e.preventDefault();
    // A folder can't be read here: its files are chosen instead.
    fromPage([...e.dataTransfer!.items].filter((i) => !i.webkitGetAsEntry?.()?.isDirectory).map((i) => i.getAsFile()).filter((f): f is File => !!f));
  });
  progress.of = (id, percent) => {
    const r = rows.find((x) => x.file.id === id);
    if (r?.now === 'going') { r.said = percent < 100 ? `${percent}%` : 'Adding…'; draw(); }
  };
}

/** Hears what is dropped on this window. Not on the mirror, whose files aren't the homelab's. */
export function hearDrops() {
  hearPageDrops();
  if (remote()) return;
  window.runtime?.EventsOn?.('drop:files', async (b: app.DropBox) => {
    const lib = document.querySelector('.screen.active')?.id === 'tidy';
    for (const f of lib && !adding ? b.files || [] : []) if (f.to.includes('library')) await go().DropSend(f.id, 'library').catch(() => {});
    if (lib) b = await go().DropBox();
    take(b);
    if (rows.length) open();
  });
  window.runtime?.EventsOn?.('drop:step', (at: app.DropStep) => {
    const r = rows.find((x) => x.file.id === at.id);
    if (r?.now === 'going') { r.said = `${at.done.toLocaleString()} of ${r.file.files.toLocaleString()}`; draw(); }
  });
}
