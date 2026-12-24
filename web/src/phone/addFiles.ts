// Add files on the web page: a photo or a paper picked on this phone or iPad (or dropped on the page), sent to the homelab
// in parts and handed to its app there (internal/cli/servecmd/serve_web_add.go). It answers as app/drop.go does, so the box
// (drop/Drop.tsx) is the same one.
import { go } from '../core';
import { statusById } from '../status/state';

interface Waiting { file: File; row: app.DropFile; id: string; at: number }

const part = 2.5 * 1024 * 1024; // in base64, under what one call may weigh (companion.MaxCall)
let waiting: Waiting[] = [];
let next = 0;
let stopped = false;
let needsKey = false;

/** Hears how far a file is, in hundredths. */
export const progress = { of: (_id: string, _percent: number) => {} };

const box = (): app.DropBox => ({ files: waiting.map((w) => w.row), needsKey, immichUrl: statusById['immich-server']?.url || '' });

/** Whether this page may add files: a device that may make changes, over https. Not a wall screen, nor someone else's own. */
export const mayAdd = () => {
  const has = (c: string) => document.documentElement.classList.contains(c);
  return has('companion') && has('can-change') && !has('kiosk') && !has('member') && window.isSecureContext;
};

/** Takes files picked or dropped here; where each can go is the homelab's answer. */
export async function takeFiles(files: File[]): Promise<app.DropBox> {
  if (!files.length) return box();
  const places = await go().AddPlaces!(files.map((f) => f.name));
  needsKey = places.needsKey;
  files.forEach((file, i) => {
    const p = places.files[i];
    if (waiting.some((w) => w.file.name === file.name && w.file.size === file.size && w.file.lastModified === file.lastModified)) return;
    waiting.push({ file, id: '', at: 0, row: { id: 'p' + ++next, name: file.name, size: file.size, files: 0, to: p?.to || [], wants: p?.wants || '' } });
  });
  return box();
}

const base64 = (b: Blob) => new Promise<string>((ok, no) => {
  const r = new FileReader();
  r.onload = () => ok(String(r.result).split(',')[1] || '');
  r.onerror = () => no(new Error("this file can't be read here"));
  r.readAsDataURL(b);
});

async function send(row: string, to: string): Promise<dropin.Sent> {
  const w = waiting.find((x) => x.row.id === row);
  if (!w) throw new Error('add that file again');
  stopped = false;
  // On from where it got to, when the link was lost on the way.
  while (w.at < w.file.size) {
    if (stopped) throw new Error('stopped');
    const piece = w.file.slice(w.at, w.at + part);
    w.id = await go().AddPart!({ id: w.id, name: w.file.name, size: w.file.size, at: w.at, data: await base64(piece), modified: w.file.lastModified }).catch((e) => {
      // Too long ago: the homelab let go of its half. The next try starts again.
      if (/add it again/.test(String(e?.message))) { w.id = ''; w.at = 0; }
      throw e;
    });
    w.at += piece.size;
    progress.of(row, Math.round((w.at / w.file.size) * 100));
  }
  const sent = await go().AddSend!(w.id, to);
  waiting = waiting.filter((x) => x !== w);
  return sent;
}

/** What the box asks of the homelab's own window, answered from this page. */
export const fromHere = {
  DropBox: async () => box(),
  DropSend: send,
  DropStop: async () => { stopped = true; },
  DropOff: async (id: string) => {
    for (const w of waiting) if ((id === '' || w.row.id === id) && w.id) go().AddOff!(w.id).catch(() => {});
    waiting = id === '' ? [] : waiting.filter((w) => w.row.id !== id);
    return box();
  },
  DropKey: async (pasted: string) => { await go().AddKey!(pasted); needsKey = false; return box(); },
};
