import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { ActionLink } from '../ActionLink';
import { Hover } from '../parts/Hover';
import { Sheet } from '../parts/Sheet';

// Open a homelab (the mockups the owner approved, Dec 3): on a computer without a homelab, the ones found on this
// Wi-Fi (Bonjour) and the tailnet, each to mirror, and This computer to make one here; then the code the Mac shows.

export interface OpenActions {
  /** The homelabs found now (a few seconds). */
  find: () => Promise<app.MirrorFound[]>;
  /** Pairs with one by the code its Settings › Devices shows; the window then opens on it. */
  pair: (f: app.MirrorFound, code: string) => Promise<void>;
  /** This computer: make a homelab here (Setup's Start your homelab). */
  here: () => void;
}

const monitor = (
  <svg class="mirroricon" viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="2" /><line x1="8" y1="20" x2="16" y2="20" /><line x1="12" y1="16" x2="12" y2="20" /></svg>
);

const viaWords = (via: string) => (via === 'tailscale' ? 'Tailscale' : 'Same Wi-Fi');

/** A homelab's address typed in, as a found one. */
function typed(address: string): app.MirrorFound | null {
  let text = address.trim();
  if (!text) return null;
  if (!/^https?:\/\//i.test(text)) text = 'https://' + text;
  try {
    const u = new URL(text);
    return { name: u.hostname, url: u.origin, via: /\.ts\.net$/i.test(u.hostname) || /^100\./.test(u.hostname) ? 'tailscale' : 'wifi' };
  } catch { return null; }
}

export function OpenHomelab({ on, found, looking, look }: { on: OpenActions; found: app.MirrorFound[]; looking: boolean; look: () => void }) {
  const [picked, setPicked] = useState<app.MirrorFound | null>(null);
  const [code, setCode] = useState('');
  const [address, setAddress] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const close = () => {
    const el = document.getElementById('mirrorSheet');
    if (el) el.hidden = true;
    setPicked(null); setCode(''); setAddress(null); setError('');
  };
  const connect = async () => {
    if (!picked) return;
    setBusy(true); setError('');
    try { await on.pair(picked, code); } catch (e) { const why = String((e as Error)?.message ?? e); setError(why.charAt(0).toUpperCase() + why.slice(1)); setBusy(false); }
  };
  const pick = (f: app.MirrorFound) => { setPicked(f); setCode(''); setError(''); };
  const ready = code.trim().length >= 8 && !busy;
  if (picked) {
    return (
      <div class="mirroropen" data-step="code">
        <div class="row sheethead"><h2 id="mirrorTitle">{`Connect to ${picked.name}`}</h2><button type="button" class="btn" onClick={close}>Close</button></div>
        <label class="mirrorsay" for="mirrorCode">Enter the code the other computer shows</label>
        <input id="mirrorCode" class="mirrorcode" maxLength={8} autocomplete="one-time-code" autocapitalize="characters" spellcheck={false} value={code}
          onInput={(e) => setCode(e.currentTarget.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))} onKeyDown={(e) => { if (e.key === 'Enter' && ready) connect(); }} />
        <p class="mirrorwhere">On that computer: Settings › Devices › Pair a phone<Hover label="i" cls="helptip" tip="Tick Can make changes there first, to make changes from here." /></p>
        {error && <p class="bad" id="mirrorError" role="alert">{error}</p>}
        <div class="actions mirroractions">
          <button type="button" class="btn" disabled={busy} onClick={() => { setPicked(null); setError(''); }}>Back</button>
          <button type="button" id="mirrorConnect" class="primary" disabled={!ready} onClick={connect}>{busy ? 'Connecting…' : 'Connect'}</button>
        </div>
      </div>
    );
  }
  const typedOne = address === null ? null : typed(address);
  return (
    <div class="mirroropen" data-step="pick">
      <div class="row sheethead"><h2 id="mirrorTitle">Open a homelab</h2><button type="button" class="btn" onClick={close}>Close</button></div>
      <div class="mirrorrows" id="mirrorFound">
        {found.map((f, i) => (
          <div class="mirrorrow" key={f.url} data-via={f.via}>
            {monitor}
            <span class="mirrorname">{f.name}<span class="mirrorsub">{viaWords(f.via)}</span></span>
            <button type="button" class={i === 0 ? 'primary' : 'btn'} onClick={() => pick(f)}>Connect</button>
          </div>
        ))}
        {!found.length && (
          <div class="mirrorrow" id="mirrorNone">
            {monitor}
            <span class="mirrorname muted">{looking ? 'Looking…' : 'No homelab found'}</span>
            {!looking && <button type="button" class="btn" onClick={look}>Look again</button>}
          </div>
        )}
        <div class="mirrorrow" id="mirrorHere">
          {monitor}
          <span class="mirrorname">This computer<span class="mirrorsub">Make a new homelab here</span></span>
          <button type="button" class="btn" onClick={() => { close(); on.here(); }}>Set up</button>
        </div>
      </div>
      {address === null
        ? <p class="mirrorother"><ActionLink id="mirrorAddress" onClick={() => setAddress('')}>Another address…</ActionLink></p>
        : (
          <div class="inputrow mirrorother">
            <input id="mirrorAddressField" placeholder="homelab.example.com" autocomplete="off" spellcheck={false} value={address}
              onInput={(e) => setAddress(e.currentTarget.value)} onKeyDown={(e) => { if (e.key === 'Enter' && typedOne) pick(typedOne); }} />
            <button type="button" class="btn" disabled={!typedOne} onClick={() => typedOne && pick(typedOne)}>Next</button>
          </div>
        )}
    </div>
  );
}

let shown = false;
let state: { found: app.MirrorFound[]; looking: boolean } = { found: [], looking: false };
let actions: OpenActions | null = null;

function draw() {
  const el = document.getElementById('mirrorOpen');
  if (!el || !actions) return;
  render(<Sheet id="mirrorSheet" titleId="mirrorTitle"><OpenHomelab on={actions} found={state.found} looking={state.looking} look={look} /></Sheet>, el);
}

async function look() {
  if (!actions) return;
  state = { ...state, looking: true };
  draw();
  let found: app.MirrorFound[] = [];
  try { found = (await actions.find()) || []; } catch { /* none */ }
  state = { found, looking: false };
  draw();
}

/** Opens the sheet and looks for homelabs (On another computer…). */
export function openHomelab(on: OpenActions) {
  shown = true;
  actions = on;
  draw();
  const el = document.getElementById('mirrorSheet');
  if (el) el.hidden = false;
  look();
}

/** On a computer without a homelab: looks once, and opens the sheet only when one was found, so setting up a first
 *  homelab is as it was. */
export async function offerHomelab(on: OpenActions) {
  if (shown) return;
  shown = true;
  actions = on;
  let found: app.MirrorFound[] = [];
  try { found = (await on.find()) || []; } catch { /* none */ }
  if (!found.length) return;
  state = { found, looking: false };
  draw();
  const el = document.getElementById('mirrorSheet');
  if (el) el.hidden = false;
}
