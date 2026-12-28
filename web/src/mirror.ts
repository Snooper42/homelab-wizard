// The mirror: this app on another computer, showing the homelab's computer (the host) 1:1 (app/mirror.go). Its page
// comes marked html.mirror with the host's name (companion.MirrorPage), so from the first call every one of the
// desktop app's methods goes to the host (MirrorCall), except what this computer does itself and what needs someone
// at the host, which fails at once as "Only on the Mac", or the PC (named HostOnly, which showError leaves to the screen).

const html = document.documentElement;

// The homelab's computer's system, when this page is on another device: the mirror's page and the web page are both
// marked with it (companion.MirrorPage, companion.Page), and both name that computer, never the one in hand.
const away = html.classList.contains('mirror') || html.classList.contains('companion');
const platform = navigator.platform || navigator.userAgent;
/** The system of the homelab's computer: mac, windows, linux, or '' for one the page isn't told. */
export const hostSystem = !away ? (/Mac/.test(platform) ? 'mac' : /Win/.test(platform) ? 'windows' : 'linux')
  : ({ darwin: 'mac', windows: 'windows', linux: 'linux' } as Record<string, string>)[html.dataset.hostOs || ''] || '';
/** That computer in a sentence: the Mac, the PC, or the computer. */
export const theHost = hostSystem === 'mac' ? 'the Mac' : hostSystem === 'windows' ? 'the PC' : 'the computer';

/** Whether this window mirrors another computer's homelab. */
export const mirrored = () => html.classList.contains('mirror');
/** The host's name, as the foot says it ("Mac mini"). */
export const mirrorHost = () => html.dataset.host || theHost;

/** What the host's server says of a method only someone at it may use (companion.HostOnly). */
export const hostOnlyWords = `Only on ${theHost}`;

/** A failure named as the page tells them apart: HostOnly, NotOnPhone (a host too old for it), Away (unreachable). */
function named(e: unknown): Error {
  const text = String((e as Error | null)?.message ?? e);
  const m = /^\[(HostOnly|NotOnPhone|Away)\] ([\s\S]*)$/.exec(text);
  const err = new Error(m ? m[2] : text);
  if (m) err.name = m[1];
  return err;
}

let proxy: unknown = null;
// Library's jobs only someone at the host runs (companion.OnlyOnHostJobs), as "kind action": known once MirrorState answers.
let jobsOnHost: string[] = [];

/** On the mirror or the web page, whether Library's job (TidyRun's kind and action) is only for someone at the host: those that remove
 * media or change many files at once, and every Undo (rule 6; the owner, Dec 22). The screen says Only on the Mac in its place. */
export const hostOnlyJob = (kind: string, action: string) => (mirrored() || html.classList.contains('companion')) && jobsOnHost.includes(`${kind} ${action}`);
// The web page learns them from its computer's /api/me (companion.Computer.HostOnlyJobs), as companion.js reads it.
Promise.resolve((window as any).phoneMe).then((me: any) => { if (me?.computer?.hostOnlyJobs) jobsOnHost = me.computer.hostOnlyJobs; }, () => {});

/** The desktop app's methods as this mirror answers them. */
export function mirrorApp<T extends object>(real: T): T {
  if (proxy) return proxy as T;
  const info: Promise<app.MirrorInfo> = (real as any).MirrorState();
  info.then((i) => { jobsOnHost = i.hostOnlyJobs || []; }, () => {});
  proxy = new Proxy(real as any, {
    get(target, method) {
      if (typeof method !== 'string' || method.startsWith('Mirror')) return target[method];
      return async (...args: unknown[]) => {
        const i = await info;
        if (i.onTheMirror.includes(method)) return target[method](...args);
        if (i.hostOnly.includes(method)) { const err = new Error(hostOnlyWords); err.name = 'HostOnly'; throw err; }
        try { return await target.MirrorCall(method, args); } catch (e) { throw named(e); }
      };
    },
  });
  return proxy as T;
}
