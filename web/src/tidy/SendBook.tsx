// Send a book (Library › Books): one file from this phone or computer to Calibre-Web, for one person's Kindle or the library
// only. It goes in pieces, and the row says where it is until Calibre-Web has it. Not there until Calibre-Web can take one.
import { useEffect, useRef, useState } from 'preact/hooks';
import { errorText } from '../core';
import { lastSeen, seen } from '../parts/lastSeen';
import { BoxRow } from '../settings/Box';
import type { TidyActions } from './types';
import { LibIcon } from './shared';
import { size } from './words';

const PIECE = 2 << 20;
const MOST = 200 << 20;
const kinds = ['.epub', '.azw3', '.mobi', '.pdf'];
const lastTo = 'homelab.sendBookTo';
/** Books could be sent the last time this device asked: its row keeps its place until the answer is in. */
const couldSend = 'homelab.sendBook';
const could = (now?: boolean) => { try { if (now !== undefined) localStorage.setItem(couldSend, now ? '1' : ''); return localStorage.getItem(couldSend) === '1'; } catch { return false; } };
/** The library only: no person's name, which can't be empty. */
const nobody = '';

const base64 = (f: Blob) => new Promise<string>((ok, no) => {
  const r = new FileReader();
  r.onload = () => ok(String(r.result).split(',')[1] || '');
  r.onerror = () => no(new Error("That file couldn't be read"));
  r.readAsDataURL(f);
});
/** Who a book goes to first: whoever the last one did, if they can still take one. */
const firstFor = (r: library.Reader[]) => {
  const ready = r.filter((p) => p.ready);
  let was: string | null = null;
  try { was = localStorage.getItem(lastTo); } catch { /* none */ }
  return was === nobody || ready.some((p) => p.name === was) ? was! : ready[0]?.name || nobody;
};
const newId = () => [...crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, '0')).join('');

export function SendBook({ send }: { send: NonNullable<TidyActions['sendBook']> }) {
  const [people, setPeople] = useState(() => lastSeen<library.Reader[] | null>('readers', null));
  const [to, setTo] = useState(() => (people ? firstFor(people) : nobody));
  const [file, setFile] = useState<File | null>(null);
  const [far, setFar] = useState<number | null>(null);
  const [sent, setSent] = useState<library.SentBook | null>(null);
  const [why, setWhy] = useState('');
  const [not, setNot] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const here = useRef(true);
  useEffect(() => () => { here.current = false; }, []);
  useEffect(() => {
    // An error is Calibre-Web not set up for this: no row, rather than one that can't work.
    send.readers().then((r) => {
      seen('readers', r); could(true);
      if (!here.current) return;
      // Someone picked meanwhile stays picked, unless they can't take one any more.
      setTo((now) => (people && (now === nobody || r.some((p) => p.ready && p.name === now)) ? now : firstFor(r)));
      setPeople(r);
    }, () => { seen('readers', null); could(false); if (here.current) { setPeople(null); setNot(true); } });
  }, []);
  // Until Calibre-Web has taken it, asked every few seconds while this page shows.
  useEffect(() => {
    if (sent?.state !== 'waiting') return;
    const t = window.setTimeout(() => { send.state(sent.file, sent.at).then((s) => { if (here.current) setSent(s); }, () => { if (here.current) setSent({ ...sent } as library.SentBook); }); }, 4000);
    return () => window.clearTimeout(t);
  }, [sent]);
  if (!people) return not || !could() ? null : (
    <section class="setgroup" id="tidySendBook" aria-label="Send a book" aria-busy="true"><div class="setbox">
      <BoxRow lead={<LibIcon kind="books" />} name={<strong>Send a book</strong>} end={<button type="button" class="small" disabled>Choose…</button>} />
    </div></section>
  );
  const pick = () => input.current?.click();
  const chosen = (f?: File) => {
    if (!f) return;
    setSent(null); setFar(null);
    const ok = kinds.some((k) => f.name.toLowerCase().endsWith(k));
    setWhy(!ok ? 'Only EPUB, AZW3, MOBI or PDF' : f.size > MOST ? '200 MB at most' : !f.size ? 'That file is empty' : '');
    setFile(ok && f.size && f.size <= MOST ? f : null);
  };
  const go = async () => {
    if (!file) return;
    const id = newId();
    setWhy(''); setFar(0);
    try { localStorage.setItem(lastTo, to); } catch { /* none */ }
    try {
      let got: library.SentBook | null = null;
      for (let at = 0; at < file.size; at += PIECE) {
        const piece = await base64(file.slice(at, at + PIECE));
        // A piece lost on the way (the phone changed networks) is sent once more: the same bytes in the same place.
        try { got = await send.piece(id, file.name, to, at, file.size, piece); } catch (e) {
          if (at === 0 || at + PIECE >= file.size) throw e;
          got = await send.piece(id, file.name, to, at, file.size, piece);
        }
        if (here.current) setFar(Math.min(1, (at + PIECE) / file.size));
      }
      if (here.current) { setSent(got); setFile(null); setFar(null); }
    } catch (e) {
      if (here.current) { setFar(null); setWhy(errorText(e)); }
    }
  };
  const sending = far !== null;
  const pct = Math.round((far || 0) * 100);
  const book = (name: string) => name.replace(/\.[^.]+$/, '');
  const said = sent && (sent.state === 'waiting' ? 'Waiting for Calibre-Web' : sent.state === 'failed' ? <span class="warn">Calibre-Web couldn't add it</span> : to ? `In Calibre-Web, for ${to}` : 'In Calibre-Web');
  return (
    <section class="setgroup" id="tidySendBook" aria-label="Send a book">
      <input ref={input} type="file" hidden accept={kinds.join(',')} aria-label="Choose a book" onChange={(e) => { chosen(e.currentTarget.files?.[0]); e.currentTarget.value = ''; }} />
      <div class="setbox" aria-live="polite">
        <BoxRow lead={<LibIcon kind="books" />}
          name={<strong>{file ? book(file.name) : sent ? book(sent.name) : 'Send a book'}</strong>}
          sub={why ? <span class="warn" role="alert">{why}</span> : sending ? `Sending · ${pct}%` : file ? size(file.size) : said || undefined}
          end={sending
            ? <span class="track tidysendtrack" role="progressbar" aria-label="Sending" aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}><span class="fill" style={{ width: `${pct}%` }} /></span>
            : file ? <>
              <select aria-label="Send to" value={to} onChange={(e) => setTo(e.currentTarget.value)}>
                {people.map((p) => <option key={p.name} value={p.name} disabled={!p.ready}>{p.ready ? `To ${p.name}` : `${p.name} · no Kindle`}</option>)}
                <option value={nobody}>Library only</option>
              </select>
              <button type="button" class="small" onClick={() => { setFile(null); setWhy(''); }}>Cancel</button>
              <button type="button" class="small primary" onClick={go}>Send</button>
            </> : <button type="button" class="small" onClick={pick}>{sent ? 'Send another…' : 'Choose…'}</button>} />
      </div>
    </section>
  );
}
