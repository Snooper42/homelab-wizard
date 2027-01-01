import { useEffect, useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { ago, bytes, listWords, never } from '../format';
import { Card, CardHead } from '../parts/Card';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { errorText } from '../core';

export interface SecondCopyActions {
  set(drive: string, folders: string[]): Promise<unknown>;
  off(): Promise<unknown>;
  make(letGo: boolean): Promise<unknown>;
  stop(): Promise<unknown>;
}
export interface SecondCopyProps { v: secondcopy.View; machine: string; act?: SecondCopyActions }

const named: Record<string, string> = { tv: 'TV', movies: 'Movies', music: 'Music', books: 'Books', comics: 'Comics', audiobooks: 'Audiobooks', podcasts: 'Podcasts', games: 'Games', photos: 'Photos' };
/** A folder as the household says it: one it made keeps the name it gave it. */
export const folderName = (f: string) => named[f.toLowerCase()] || f;
const files = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'file' : 'files'}`;
const driveWords = (d: secondcopy.Drive, machine: string) => (d.internal ? machine : d.name);

/** The library's copy on another drive: what the nightly backup is too small for. */
export function SecondCopy({ v, machine, act }: SecondCopyProps) {
  const [open, setOpen] = useState(false);
  const [asked, setAsked] = useState(false);
  const [why, setWhy] = useState('');
  const [busy, setBusy] = useState(false);
  const run = async (what: () => Promise<unknown>) => {
    setBusy(true); setWhy('');
    try { await what(); } catch (e) { setWhy(errorText(e)); } finally { setBusy(false); }
  };
  if (!v.on && (!act || !v.choices.length)) return null;
  const on = v.drive || machine, last = v.last, d = v.running ? v.doing : null;
  const held = last?.held || [], skipped = last?.skipped || [];
  const far = d?.total ? Math.min(100, Math.floor(100 * d.done / d.total)) : 0;
  const state = () => {
    if (d) return d.stop ? 'Stopping…' : d.total ? `${bytes(d.done)} of ${bytes(d.total)}${d.folder ? ` · ${folderName(d.folder)}` : ''}` : 'Comparing your files…';
    if (v.kind === 'room') return `${on} is too full`;
    if (!v.connected) return `${on} isn’t connected${last ? ` · Last copied ${ago(last.at)}` : ''}`;
    if (v.kind === 'away') return 'Your library’s drive isn’t connected';
    if (v.kind === 'stopped') return 'Stopped. It carries on tonight';
    if (v.problem) return 'The last copy didn’t finish';
    return last && !never(last.at) ? `Copied ${ago(last.at)} · ${files(last.files)}, ${bytes(last.size)}` : 'First copy tonight';
  };
  const bad = !d && (v.kind === 'room' || v.kind === 'other'), warn = !d && (!v.connected || !!held.length || !!last?.failed || v.kind === 'away');
  return (
    <>
      <Card id="secondCopy" kind="alerts">
        <CardHead title="Second copy">
          {/* Copy now answers only once the copy is made, hours later: Stop never waits for it. */}
          {act && v.on && <div class="toolbar">
            {d ? <button type="button" class="small" disabled={d.stop} onClick={() => run(act.stop)}>Stop</button>
              : <button type="button" class="small" disabled={busy || !v.connected || !v.library} onClick={() => run(() => act.make(false))}>Copy now</button>}
            <button type="button" class="small" onClick={() => { setWhy(''); setOpen(true); }}>Change…</button>
          </div>}
        </CardHead>
        <Rows>
          {!v.on ? <Row title="Your library has no copy" sub={listWords(v.choices.map((c) => folderName(c.name)))}
            end={<button type="button" class="small" onClick={() => { setWhy(''); setOpen(true); }}>Set up…</button>} />
            : <Row dot={bad ? 'bad' : warn ? 'warn' : 'ok'} title={`${listWords(v.folders.map(folderName))} on ${on}`} sub={state()}>
              {d && !!d.total && <div class="progress copybar"><div class="track" role="progressbar" aria-label="Copying" aria-valuemin={0} aria-valuemax={100} aria-valuenow={far}><span class="fill" style={{ width: `${far}%` }} /></div></div>}
            </Row>}
          {!d && held.map((g) => <Row key={g.folder} dot="warn" title={`${files(g.files)} are gone from ${folderName(g.folder)}`} sub="The copy still has them"
            end={act && <button type="button" class="small" disabled={busy} onClick={() => { setWhy(''); setAsked(true); }}>Remove from copy…</button>} />)}
          {!d && skipped.map((f) => <Row key={f} dot="warn" title={`${folderName(f)} is empty in your library`} sub="Its copy was left as it was" />)}
          {!d && !!last?.failed && <Row dot="warn" title={`${files(last.failed)} couldn’t be copied`} sub={last.named?.length ? <span title={last.named.map((f) => `${f.path}: ${f.why}`).join('\n')}>{`${last.named[0].path}: ${last.named[0].why}`}</span> : undefined} />}
        </Rows>
        {why && !open && !asked && <p class="bad" role="alert">{why}</p>}
      </Card>
      {act && <Setup v={v} machine={machine} act={act} open={open} close={() => setOpen(false)} />}
      {act && <Ask open={asked} held={held} close={() => setAsked(false)} go={async () => { setAsked(false); await run(() => act.make(true)); }} />}
    </>
  );
}

function Ask({ open, held, close, go }: { open: boolean; held: secondcopy.Gone[]; close: () => void; go: () => void }) {
  useEffect(() => { const el = document.getElementById('copyGoneSheet'); if (el) el.hidden = !open; }, [open]);
  return (
    <Sheet id="copyGoneSheet" titleId="copyGoneTitle">
      <h2 id="copyGoneTitle">Remove them from the copy too?</h2>
      <p class="lead">{`${listWords(held.map((g) => `${files(g.files)} of ${folderName(g.folder)}`))}. They stay on the drive for 30 days.`}</p>
      <div class="actions"><button type="button" class="small" onClick={close}>Cancel</button><button type="button" class="btn danger" id="copyGoneGo" onClick={go}>Remove</button></div>
    </Sheet>
  );
}

function Setup({ v, machine, act, open, close }: { v: secondcopy.View; machine: string; act: SecondCopyActions; open: boolean; close: () => void }) {
  const [drive, setDrive] = useState('');
  const [picked, setPicked] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState('');
  useEffect(() => { const el = document.getElementById('copySheet'); if (el) el.hidden = !open; }, [open]);
  useEffect(() => {
    if (!open) return;
    setWhy('');
    const now = v.on && v.drives.find((d) => (d.internal ? '' : d.name) === (v.drive || ''));
    const best = now || v.drives.find((d) => d.has) || [...v.drives].filter((d) => !d.internal).sort((a, b) => b.free - a.free)[0] || v.drives[0];
    setDrive(best?.path || '');
    setPicked(v.on ? v.folders : v.choices.map((c) => c.name));
  }, [open]);
  const go = async (what: () => Promise<unknown>) => {
    setBusy(true); setWhy('');
    try { await what(); close(); } catch (e) { setWhy(errorText(e)); } finally { setBusy(false); }
  };
  const need = v.choices.filter((c) => picked.includes(c.name)).reduce((t, c) => t + c.size, 0);
  const to = v.drives.find((d) => d.path === drive);
  // What's copied already needs no room again, so only a first copy can be told it won't fit.
  // The drive keeps 1 GB free (secondcopy.go).
  const tight = !!to && !to.has && need + 2 ** 30 > to.free;
  return (
    <Sheet id="copySheet" titleId="copySheetTitle">
      <h2 id="copySheetTitle">Second copy</h2>
      <p class="lead">A copy of your library on another drive, made every night. It isn’t encrypted.</p>
      {!v.drives.length ? <p class="copynone">{v.library || v.choices.length ? 'Connect another drive first.' : 'Connect your library’s drive first.'}</p> : <>
        <div class="setgroup"><div class="setbox" role="radiogroup" aria-label="Copy to">
          {v.drives.map((d) => <label key={d.path} class="copypick"><input type="radio" name="copyDrive" checked={d.path === drive} onChange={() => setDrive(d.path)} />
            <span>{driveWords(d, machine)}</span><span class="muted">{`${bytes(d.free)} free`}</span></label>)}
        </div></div>
        <div class="setgroup"><div class="setbox" role="group" aria-label="What to copy">
          {v.choices.map((c) => <label key={c.name} class="copypick"><input type="checkbox" value={c.name} checked={picked.includes(c.name)}
            onChange={(e) => setPicked(e.currentTarget.checked ? [...picked, c.name] : picked.filter((x) => x !== c.name))} />
          <span>{folderName(c.name)}</span>{!!c.size && <span class="muted">{bytes(c.size)}</span>}</label>)}
        </div></div>
      </>}
      {tight && <p class="bad" id="copyTight">{`${bytes(need)} won’t fit on ${driveWords(to!, machine)}.`}</p>}
      {why && <p class="bad" role="alert">{why}</p>}
      <div class="actions">
        {v.on && <button type="button" class="small copyoff" disabled={busy} title="What was copied stays on the drive" onClick={() => go(act.off)}>Turn off</button>}
        <button type="button" class="small" disabled={busy} onClick={close}>Cancel</button>
        <button type="button" class="small primary" id="copyGo" disabled={busy || !drive || !picked.length || tight} onClick={() => go(() => act.set(drive, picked))}>{v.on ? 'Save' : 'Turn on'}</button>
      </div>
    </Sheet>
  );
}

export const mountSecondCopy = (el: Element, props: SecondCopyProps | null) => render(props && <SecondCopy {...props} />, el);
