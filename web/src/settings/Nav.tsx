import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { Icon } from '../Icon';
import { arrange, useSideKept } from '../parts/sideOrder';
import { Crumbs } from '../parts/Crumbs';
import { Box, BoxRow } from './Box';

/** A folded set of pages: a category of apps, or the apps not installed. */
export interface NavFold { label: string; pages: string[] }

/** A group: its pages and folds, in order. */
export interface NavGroup { head: string; items: (string | NavFold)[] }

export interface NavProps {
  groups: NavGroup[];
  /** The page shown; none while searching. */
  active: string;
  /** While searching: the matches on each page. */
  counts: Record<string, number> | null;
  pick: (page: string) => void;
  /** The apps' own pages, under Apps: Apps is lit while one shows, and holds their matches while searching. */
  apps?: string[];
}

/** Feather's icons (feathericons.com, MIT) for Settings' own pages, as every screen's menu in the sidebar has; an app's
 * page, in its fold, has none. This machine's page is the last one ("This Mac", "This PC", …). */
const pageIcons: Record<string, string> = {
  General: 'M3 3h7v7H3zM14 3h7v7h-7zM14 14h7v7h-7zM3 14h7v7H3z',
  People: 'M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2M9 3a4 4 0 1 0 0 8 4 4 0 1 0 0-8zM23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75',
  Devices: 'M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM12 18h.01',
  Connections: 'M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71',
  'Automatic care': 'M23 4v6h-6M1 20v-6h6M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15',
  Alerts: 'M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9M13.73 21a2 2 0 0 1-3.46 0',
  Access: 'M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20zM2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z',
  Storage: 'M22 12H2M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11zM6 16h.01M10 16h.01',
  Appearance: 'M12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42M12 7a5 5 0 1 0 0 10 5 5 0 1 0 0-10z',
  Library: 'M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2zM22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z', // an open book (the owner, Nov 29)
  Setup: 'M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1zM4 22v-7',
  Apps: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
};
const machineIcon = 'M2 3h20v14H2zM8 21h8M12 17v4';
/** Each page's square, in a Mac's own colours (style.css --tint-*), as System Settings' list has (the owner's pick, Dec 3). */
const pageTints: Record<string, string> = {
  Setup: 'green', General: 'grey', People: 'blue', Devices: 'green', Connections: 'indigo', 'Automatic care': 'orange', Alerts: 'red',
  Access: 'blue', Apps: 'blue', Storage: 'grey', Appearance: 'indigo', Library: 'purple',
};

/** A page's matches while searching; Apps holds its apps' pages' matches. */
const matchesOf = (name: string, counts: Record<string, number> | null, apps: string[] = []) =>
  !counts ? 0 : name === appsPage ? apps.reduce((sum, p) => sum + (counts[p] || 0), 0) : counts[name] || 0;

/** The one row in the list for every app's settings. */
export const appsPage = 'Apps';

export const iconOf = (name: string) => pageIcons[name] || (/^This /.test(name) ? machineIcon : '');

function PageButton({ name, active, counts, pick, inFold, apps }: { name: string; active: string; counts: Record<string, number> | null; pick: (p: string) => void; inFold?: boolean; apps?: string[] }) {
  const icon = inFold ? '' : iconOf(name);
  const lit = name === active || (name === appsPage && !!apps?.includes(active));
  const n = matchesOf(name, counts, apps);
  return (
    <button key={name} class={'pagebtn' + (inFold ? ' infold' : '') + (!counts && lit ? ' active' : '') + (counts && !n ? ' nomatch' : '')} data-page={name} onClick={() => pick(name)}>
      <span class="pagename">{icon && <span class={'sq ' + (pageTints[name] || 'dark')} aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={icon} /></svg></span>}<span>{name}</span></span><span class="n">{n ? String(n) : ''}</span>
    </button>
  );
}

/** The same pages as one drop-down, for a screen too narrow for the list
 * (big text in a small window): each group and fold its own heading. */
function PagePicker({ groups, active, counts, pick, apps }: NavProps) {
  const option = (name: string) => { const n = matchesOf(name, counts, apps); return <option key={name} value={name}>{n ? `${name} (${n})` : name}</option>; };
  // Its page's square before it, and a box as Home's drop-down has: the system's own pop-up still opens.
  const here = apps?.includes(active) ? appsPage : active;
  return (
    <label class="pagepick">
      <span class="sr">Page</span>
      {!counts && iconOf(here) && <span class={'sq ' + (pageTints[here] || 'dark')} aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={iconOf(here)} /></svg></span>}
      <select value={counts ? '' : here} onChange={(e) => pick(e.currentTarget.value)}>
        {counts && <option value="" disabled>Matches on…</option>}
        {groups.filter((g) => g.items.length).flatMap((g) => {
          const pages = g.items.filter((i): i is string => typeof i === 'string');
          const folds = g.items.filter((i): i is NavFold => typeof i !== 'string');
          return [
            ...(pages.length ? [<optgroup key={'h:' + g.head} label={g.head || 'Settings'}>{pages.map(option)}</optgroup>] : []),
            ...folds.map((f) => <optgroup key={'f:' + f.label} label={pages.length ? f.label : `${g.head} › ${f.label}`}>{f.pages.map(option)}</optgroup>),
          ];
        })}
      </select>
      <svg class="icon chev" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
    </label>
  );
}

export function Nav({ groups: all, active, counts, pick, apps }: NavProps) {
  useSideKept();
  // As this computer keeps them; a search shows the hidden pages too, with their matches. Apps, a group of one, is last.
  const groups = all.map((g, i) => ({ ...g, items: arrange('settings', g.head || (i ? 'Apps' : ''), g.items, (it) => { const name = typeof it === 'string' ? it : it.label; return { key: name, label: name, icon: iconOf(name), keep: name === 'General' || name === appsPage }; }, !!counts) }));
  // The folds opened or closed by hand; the others follow the page shown.
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const matches = (f: NavFold) => !!counts && f.pages.some((p) => counts[p]);
  const isOpen = (f: NavFold) => (counts ? matches(f) : picked[f.label] ?? f.pages.includes(active));
  return (
    <>
      <PagePicker groups={groups} active={active} counts={counts} pick={pick} apps={apps} />
      {groups.filter((g) => g.items.length).map((g) => [
        g.head && <div class="navhead" key={'h:' + g.head}>{g.head}</div>,
        ...g.items.map((item) => {
          if (typeof item === 'string') return <PageButton key={item} name={item} active={active} counts={counts} pick={pick} apps={apps} />;
          const f = item, open = isOpen(f);
          const n = counts ? f.pages.reduce((sum, p) => sum + (counts[p] || 0), 0) : f.pages.length;
          return [
            <button key={'f:' + f.label} class={'navfold' + (open ? ' open' : '') + (counts && !n ? ' nomatch' : '')} aria-expanded={open}
              onClick={() => setPicked({ ...picked, [f.label]: !open })}>
              <span><Icon name="chevron" />{f.label}</span><span class="n">{n ? String(n) : ''}</span>
            </button>,
            ...(open ? f.pages.map((name) => <PageButton key={name} name={name} active={active} counts={counts} pick={pick} inFold />) : []),
          ];
        }),
      ])}
    </>
  );
}

/** A phone's Settings: its front, every page as a row in boxes, as the iPhone's Settings has; a page, only its way back
 * (an app's own has ‹ Apps already: AppsList.tsx). */
interface FrontProps extends NavProps { front: boolean; searching: boolean; app: boolean; home: string; open: (page: string) => void }
function Front({ groups, front, searching, app, home, open, counts, apps }: FrontProps) {
  if (!front) return app ? null : <Crumbs trail={[{ label: home, go: () => open(home) }]} here="" />;
  // While searching, only the pages with matches: the settings found are under them.
  const rows = (g: NavGroup) => g.items.filter((n): n is string => typeof n === 'string' && (!searching || matchesOf(n, counts, apps) > 0));
  return <div class="frontlist">{groups.filter((g) => rows(g).length).map((g, i) => (
    <Box key={g.head || i} head={g.head || undefined}>{rows(g).map((name) => (
      <BoxRow key={name} id={name} name={name} onOpen={() => open(name)} end={searching ? matchesOf(name, counts, apps) : undefined}
        lead={<span class={'sq ' + (pageTints[name] || 'dark')} aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={iconOf(name)} /></svg></span>} />
    ))}</Box>
  ))}</div>;
}
export function mountFront(el: Element, props: FrontProps) { render(<Front {...props} />, el); }

export function mountNav(el: Element, props: NavProps) { render(<Nav {...props} />, el); }
/** The drop-down alone, over the page, for the computer whose list is in the sidebar: a small window's rail has no room for it. */
export function mountPagePicker(el: Element, props: NavProps) { render(<PagePicker {...props} />, el); }
