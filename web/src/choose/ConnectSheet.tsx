// Connect apps, in a sheet of its own (the owner, Dec 18): New stack's shape, with a pinned head and foot. What needs
// you first, one row an app, the cause and the links it blocks under it; then what was connected, one row an app
// with its count, opened for its rules in a few words. What `homelab wire` does is unchanged: this only shows it.
import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { Sheet } from '../parts/Sheet';
import type { WireLink } from './Started';

/** A link as Connect apps answers it (wiring.Link), with what groups it. */
export type ConnectLink = WireLink & { app?: string; label?: string; blocked?: boolean; settings?: string[]; open?: string };

export interface AppGroup {
  /** The app's ID ('' for a link no app starts). */
  app: string;
  links: ConnectLink[];
}

/** What needs you, an app at a time: the first link that failed or is left to do (the cause), the rest under it. */
export interface Trouble extends AppGroup {
  cause: ConnectLink;
  /** Links that failed only because the cause did. */
  blocked: ConnectLink[];
  /** Other links of the app that failed for reasons of their own. */
  others: ConnectLink[];
}

const fine = (l: ConnectLink) => l.state === 'done' || l.state === 'already';
const wrong = (l: ConnectLink) => l.state === 'failed' || l.state === 'manual';

/** The links grouped by app, in the order each app first came. */
export function byApp(links: ConnectLink[]): AppGroup[] {
  const out: AppGroup[] = [];
  for (const l of links) {
    const key = l.app || '';
    const g = out.find((x) => x.app === key && (key || x.links[0].text === l.text));
    if (g) g.links.push(l); else out.push({ app: key, links: [l] });
  }
  return out;
}

/** The apps with something wrong, each with its cause and the links that cause blocks. */
export function troubles(links: ConnectLink[]): Trouble[] {
  return byApp(links.filter(wrong)).map((g) => {
    const cause = g.links.find((l) => !l.blocked) || g.links[0];
    return { ...g, cause, blocked: g.links.filter((l) => l !== cause && l.blocked), others: g.links.filter((l) => l !== cause && !l.blocked) };
  });
}

/** A trouble in two or three words: what went wrong, and what it holds up. */
export function troubleWords(t: Trouble): string {
  const signIn = (t.cause.label || '') === 'Sign-in';
  const what = t.cause.state === 'manual' ? (signIn ? 'Sign-in needed' : 'To do by hand') : signIn ? 'Sign in failed' : 'Failed';
  const n = t.blocked.length;
  return n ? `${what} · ${n} ${n === 1 ? 'link' : 'links'} blocked` : t.others.length ? `${what} · ${t.others.length + 1} links` : what;
}

/** A link's words with each setting named as Settings names it, never by its .env key (DROPPEDNEEDLE_PASSWORD). */
export const plainWords = (text: string, label: (key: string) => string) => text.replace(/\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b/g, (k) => label(k));

/** Words as a sentence starts: the wiring's details are written to follow a name ("its first account…"). */
const sentence = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** A link's one-click fix (wiring.Link.Fix), by its name: the button's words. */
const fixes: Record<string, string> = { 'inbox-arrive': 'File downloads as they arrive', 'qbit-password': 'Give qBittorrent its password' };

export interface ConnectSheetProps {
  links: ConnectLink[];
  /** Connecting now: the links come in as each finishes. */
  running: boolean;
  /** Why nothing was connected ("none of the apps it links is running"), once finished; '' otherwise. */
  note: string;
  name: (id: string) => string;
  icons?: Record<string, string>;
  label: (key: string) => string;
  again: () => void;
  close: () => void;
  /** Opens Settings at these settings, the sheet closed. */
  settings: (keys: string[]) => void;
  open: (url: string) => void;
  fix: (name: string, user?: string, password?: string) => void;
  /** Bumped each time the sheet opens: what was opened in it starts closed. */
  opened: number;
}

function SeerrSignIn({ send }: { send: (user: string, password: string) => void }) {
  const [user, setUser] = useState('');
  const [password, setPassword] = useState('');
  return (
    <form class="connectform" onSubmit={(e) => { e.preventDefault(); if (!user.trim()) return; const p = password; setPassword(''); send(user.trim(), p); }}>
      <input type="text" aria-label="A Jellyfin administrator" placeholder="Jellyfin administrator" autocomplete="username" spellcheck={false} value={user} onInput={(e) => setUser(e.currentTarget.value)} />
      <input type="password" aria-label="Password" placeholder="Password" autocomplete="current-password" value={password} onInput={(e) => setPassword(e.currentTarget.value)} />
      <button type="submit" class="small tint" disabled={!user.trim()} title="Used once to set Seerr up, never saved">Sign Seerr in</button>
    </form>
  );
}

function TroubleRow({ t, p }: { t: Trouble; p: ConnectSheetProps }) {
  const [more, setMore] = useState(false);
  const name = t.app ? p.name(t.app) : t.cause.text;
  const said = sentence(plainWords(t.cause.detail || '', p.label));
  return (
    <li class="connectrow trouble" data-app={t.app}>
      <div class="connectmain">
        {t.app ? <AppMark id={t.app} name={name} icon={p.icons?.[t.app] || ''} small /> : <span class="connectdot" />}
        <span class="connectname"><strong>{name}</strong><span class={t.cause.state === 'failed' ? 'bad' : 'warn'}>{troubleWords(t)}</span></span>
        <span class="connectacts">
          {!!t.cause.settings?.length && <button type="button" class="small" onClick={() => p.settings(t.cause.settings!)}>Open Settings</button>}
          {t.cause.open && t.app && <button type="button" class="small" onClick={() => p.open(t.cause.open!)}>Open {name}</button>}
          {t.cause.fix && fixes[t.cause.fix] && <button type="button" class="small tint" onClick={() => p.fix(t.cause.fix!)}>{fixes[t.cause.fix]}</button>}
          <button type="button" class="iconbtn connectmore" aria-expanded={more} aria-label={(more ? 'Less about ' : 'More about ') + name} onClick={() => setMore(!more)}><Chevron /></button>
        </span>
      </div>
      {t.cause.fix === 'seerr-signin' && <SeerrSignIn send={(u, pw) => p.fix('seerr-signin', u, pw)} />}
      {more && (
        <ul class="connectrules">
          <li><span class="rule">{t.cause.label || t.cause.text}</span>{said && <span class="muted">{said}</span>}</li>
          {[...t.others, ...t.blocked].map((l) => <li key={l.text} class={l.blocked ? 'blocked' : ''}><span class="rule">{l.label || l.text}</span><span class="muted">{l.blocked ? 'Blocked' : sentence(plainWords(l.detail || '', p.label))}</span></li>)}
        </ul>
      )}
    </li>
  );
}

const Chevron = () => <svg class="connectchev" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>;
const Tick = () => <svg class="connecttick" viewBox="0 0 24 24" role="img" aria-label="Connected"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>;

/** One thing connected, as a settings row: "Quality: 1080p" is its name and its value, anything else a tick. */
function Rule({ text }: { text: string }) {
  const at = text.indexOf(': ');
  return <li><span class="rule">{at < 0 ? text : text.slice(0, at)}</span>{at < 0 ? <Tick /> : <span class="ruleval">{sentence(text.slice(at + 2))}</span>}</li>;
}

function ConnectedRow({ g, p }: { g: AppGroup; p: ConnectSheetProps }) {
  const [open, setOpen] = useState(false);
  const name = g.app ? p.name(g.app) : g.links[0].text;
  return (
    <li class="connectrow" data-app={g.app}>
      <button type="button" class="connectmain connectopen" aria-expanded={open} onClick={() => setOpen(!open)}>
        {g.app ? <AppMark id={g.app} name={name} icon={p.icons?.[g.app] || ''} small /> : <span class="connectdot ok" />}
        <span class="connectname"><strong>{name}</strong></span>
        <span class="connectn">{g.links.length}</span><Chevron />
      </button>
      {open && <ul class="connectset">{g.links.map((l) => <Rule key={l.text} text={l.label || l.text} />)}</ul>}
    </li>
  );
}

function Body(p: ConnectSheetProps) {
  const trouble = troubles(p.links);
  const done = byApp(p.links.filter(fine));
  const nDone = p.links.filter(fine).length;
  const [showDone, setShowDone] = useState(false);
  // What needs you owns the top: Connected folds while something does.
  const doneOpen = showDone || !trouble.length;
  const head = p.running ? `${nDone} connected…` : [nDone ? `${nDone} connected` : '', trouble.length ? `${trouble.length} need${trouble.length === 1 ? 's' : ''} attention` : ''].filter(Boolean).join(' · ');
  return (
    <>
      <div class="connecthead">
        <h2 id="connectTitle">Connect apps</h2>
        <span id="connectSummary" class={trouble.length && !p.running ? 'warn' : 'muted'} aria-live="polite">{head}</span>
      </div>
      <div class="connectbody">
        {p.running && !p.links.length && <p class="muted connectwait">Connecting…</p>}
        {!p.running && p.note && <p class="muted">{p.note}</p>}
        {!!trouble.length && (
          <section aria-labelledby="connectNeeds">
            <h3 id="connectNeeds">Needs attention</h3>
            <ul class="connectlist">{trouble.map((t) => <TroubleRow key={t.app + t.cause.text} t={t} p={p} />)}</ul>
          </section>
        )}
        {!!done.length && (
          <section aria-label="Connected">
            {/* Only under what needs you: alone, the list is the sheet, and its title says how many. */}
            {!!trouble.length && <h3 id="connectDone"><button type="button" class="linkbtn connectfold" aria-expanded={doneOpen} onClick={() => setShowDone(!doneOpen)}><Chevron />Connected<span class="connectn">{nDone}</span></button></h3>}
            {doneOpen && <ul class="connectlist">{done.map((g) => <ConnectedRow key={g.app + g.links[0].text} g={g} p={p} />)}</ul>}
          </section>
        )}
      </div>
      <div class="row connectfoot">
        <span class="grow" />
        <button type="button" class="btn" id="connectAgain" disabled={p.running} onClick={p.again}>Connect again</button>
        <button type="button" class="primary small" id="connectDoneBtn" data-closes onClick={p.close}>Done</button>
      </div>
    </>
  );
}

export function ConnectSheet(p: ConnectSheetProps) {
  return (
    <Sheet id="connectSheet" titleId="connectTitle" onClose={p.close}>
      <Body key={p.opened} {...p} />
    </Sheet>
  );
}

export const mountConnectSheet = (el: Element, p: ConnectSheetProps) => render(<ConnectSheet {...p} />, el);
