import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { BrandIcon } from '../parts/BrandIcon';
import { Crumbs } from '../parts/Crumbs';
import { Segmented } from '../parts/Segmented';
import { appsPage, iconOf } from './Nav';
import { Box, BoxRow } from './Box';

// Settings › Apps (the Settings handoff, PR 1): one row in the sidebar for every app's settings, in place of a tree of
// categories and the apps not installed. Its page lists the installed apps, a filter over them, and what to show beside it, as on All apps.

/** An app's settings page, as the list shows it. */
export interface AppsListPage {
  /** The page's name: the app's (or the app's and its helpers'), or Other apps. */
  name: string;
  /** Its catalog ID, for its logo; none for Other apps. */
  id?: string;
  installed: boolean;
}

export interface AppsListProps {
  pages: AppsListPage[];
  pick: (page: string) => void;
  /** An app's own page showing: its logo and name over its settings, in place of the list. */
  app?: AppsListPage | null;
}

/** An app by its logo; the settings no app owns by the Apps page's own icon, not letters. */
function Lead({ page, size }: { page: AppsListPage; size: 'sm' | 'md' }) {
  if (page.name !== 'Other apps') return <BrandIcon name={page.name} app={page.id} size={size} />;
  return <span class={'othersq ' + size} aria-hidden="true"><svg class="icon" viewBox="0 0 24 24"><path d={iconOf(appsPage)} /></svg></span>;
}

export function AppsList({ pages, pick, app }: AppsListProps) {
  // Reached from Apps: the shell's bar goes back to it (‹ Apps), as any page reached from another.
  if (app) return <h2 class="appspagehead"><Crumbs trail={[{ label: appsPage, go: () => pick(appsPage) }]} here={app.name} /><Lead page={app} size="md" /><span>{app.name}</span></h2>;
  return <List pages={pages} pick={pick} />;
}

function List({ pages, pick }: AppsListProps) {
  const [query, setQuery] = useState('');
  const [picked, setShow] = useState('here');
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const absent = pages.filter((p) => !p.installed).length;
  const show = absent ? picked : 'here';
  const shown = pages.filter((p) => (show === 'all' || p.installed === (show === 'here')) && words.every((w) => p.name.toLowerCase().includes(w)));
  return (
    <>
      <div class="appslisttools">
        <input type="search" class="search compact" aria-label="Filter apps" placeholder="Filter apps" autocomplete="off" spellcheck={false}
          value={query} onInput={(e) => setQuery(e.currentTarget.value)} />
        {absent > 0 && <Segmented label="Show" value={show} pick={setShow} options={[['all', 'All'], ['here', 'Installed'], ['add', 'Not installed']]} />}
      </div>
      <Box>
        {shown.map((p) => (
          <BoxRow key={p.name} lead={<Lead page={p} size="sm" />} name={p.name}
            end={p.installed || show !== 'all' ? undefined : <span class="muted">Not installed</span>} onOpen={() => pick(p.name)} />
        ))}
        {!shown.length && <BoxRow name={<span class="muted">{words.length ? 'No app matches' : 'No apps installed'}</span>}
          end={words.length && show !== 'all' && absent ? <button type="button" class="linkbtn" onClick={() => setShow('all')}>Look in all</button> : undefined} />}
      </Box>
    </>
  );
}

export const mountAppsList = (el: Element, props: AppsListProps) => render(<AppsList {...props} />, el);
