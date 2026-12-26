import { render } from '../parts/guard';
import { Icon } from '../Icon';
import { Sheet } from '../parts/Sheet';
import { dayText } from '../format';

/** What an update brings: the one that waits, or the last that went in. */
export interface WhatsNewProps {
  version?: string;
  notes: string[];
  news?: selfupdate.News[] | null;
  /** When it went in; none for one that waits. */
  at?: string;
  /** Update now, for one that waits. */
  update?: () => void;
}

/** The CHANGELOG's groups, each with a mark in a colour of its own, as Home's cards have. */
const groups = [['new', 'New', 'star'], ['improved', 'Improved', 'up'], ['fixed', 'Fixed', 'check'], ['', 'Also', 'more']] as const;

const close = () => { const el = document.getElementById('whatsNewSheet'); if (el) el.hidden = true; };

function WhatsNew({ version, notes, news, at, update }: WhatsNewProps) {
  // An update found before the notes were grouped, or read from GitHub's list of changes, is one plain list.
  const all: selfupdate.News[] = news?.length ? news : notes.map((text) => ({ text }));
  const here = groups.map(([kind, name, icon]) => ({ kind, name, icon, items: all.filter((n) => (n.kind || '') === kind) })).filter((g) => g.items.length);
  const when = at && dayText(new Date(at), { day: 'numeric', month: 'long' });
  return (
    <>
      <div class="newshead">
        <img src="icon-180.png" alt="" width="64" height="64" />
        <h2 id="whatsNewTitle">What’s new</h2>
        <p class="muted">{[version && `Version ${version}`, when].filter(Boolean).join(' · ')}</p>
      </div>
      {here.map((g) => (
        <section class={'newsgroup ' + g.kind} key={g.kind}>
          {(here.length > 1 || !!g.kind) && <h3><span class="newsmark" aria-hidden="true"><Icon name={g.icon} /></span>{g.name}</h3>}
          <ul>{g.items.map((n, i) => <li key={i}>{n.title && <strong>{n.title}</strong>}{n.text && <span class={n.title ? 'muted' : ''}>{n.text}</span>}</li>)}</ul>
        </section>
      ))}
      <div class="newsfoot">
        <button type="button" class={update ? 'btn' : 'primary'} onClick={close}>Close</button>
        {update && <button type="button" id="whatsNewUpdate" class="primary" onClick={() => { close(); update(); }}>Update now</button>}
      </div>
    </>
  );
}

/** Opens What's new. */
export function openWhatsNew(p: WhatsNewProps) {
  render(<Sheet id="whatsNewSheet" titleId="whatsNewTitle" x><WhatsNew {...p} /></Sheet>, document.getElementById('whatsNew')!);
  document.getElementById('whatsNewSheet')!.hidden = false;
}
