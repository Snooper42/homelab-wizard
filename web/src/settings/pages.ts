// Which page of Settings each setting is on: the general pages by section, each app's own by its name.
import { catalog } from '../screens/choose';
import { sectionOn, thisMachine } from '../core';

const keyPage: Record<string, string> = { ...Object.fromEntries(['UPDATES_PAUSED', 'WATCHTOWER_SCHEDULE', 'AUTO_ROLLBACK', 'AUTO_HEAL', 'UPDATE_CHANNEL', 'UPDATE_COPY_LIMIT', 'UPDATES_HELD',
  // Kept at a version until someone picks a newer one: updates, though .env lists them after the alerts.
  'SOCKET_PROXY_VERSION', 'DUPLICATI_VERSION', 'BESZEL_AGENT_VERSION', 'FRIGATE_VERSION', 'KOPIA_VERSION']
  .map((k) => [k, 'Automatic care'])), TZ: 'General', SHOW_LIBRARY: 'General', SHOW_FINANCES: 'General', HOMELAB_BASELINE: 'This Mac' }; // the time zone is General's (the owner, Dec 19)
// Tidy Up's section is Library's page: the sidebar's name for it (the owner, Nov 28).
const renamedSections: Record<string, string> = { Notifications: 'Alerts', Domain: 'Access', 'Tidy Up': 'Library' };

export function settingsPages(list) {
  const norm = (t) => t.toUpperCase().replace(/[^A-Z0-9]+/g, '_') + '_';
  const apps = (catalog?.apps || []).map((a) => ({ name: a.name, inputs: new Set(a.inputs || []), helper: a.kind === 'helper', stack: a.stack,
    prefixes: [[norm(a.id), 0], [norm(a.name), 2], [norm(a.id.split('-')[0]), 1]] as [string, number][] }));
  // A helper's settings (its database) go on the page of the app it serves.
  const main = (a) => (a && a.helper && a.stack && apps.find((b) => !b.helper && b.stack === a.stack)) || a;
  const appOf = (key) => main(findApp(key));
  const findApp = (key) => {
    const own = apps.find((a) => a.inputs.has(key));
    if (own) return own;
    let best = null, score = 0;
    for (const a of apps) {
      for (const [p, bonus] of a.prefixes) {
        const sc = key.startsWith(p) ? p.length * 10 + bonus + (a.helper ? 0 : 3) : 0;
        if (sc > score) { best = a; score = sc; }
      }
    }
    return best;
  };
  const perApp = (name) => /^App (ports|settings)/.test(name);
  const general = [], byApp = new Map();
  const page = (name, kind) => {
    if (kind === 'general') {
      let p = general.find((g) => g.name === name);
      if (!p) general.push(p = { name, kind, items: [] });
      return p;
    }
    const known = [...byApp.keys()].find((n) => n === name || n.startsWith(name + ' '));
    if (!byApp.has(known || name)) byApp.set(name, { name, kind, items: [] });
    return byApp.get(known || name);
  };
  for (const s of list) {
    if (!perApp(s.section)) {
      const isApp = apps.some((a) => s.section === a.name || s.section.startsWith(a.name + ' '));
      const on = keyPage[s.key] || renamedSections[s.section] || s.section;
      page(on === 'This Mac' ? thisMachine : on, isApp && !keyPage[s.key] ? 'app' : 'general').items.push(s);
      continue;
    }
    const a = appOf(s.key);
    page(a ? a.name : 'Other apps', 'app').items.push(s);
  }
  const appPages = [...byApp.values()].sort((a, b) => Number(a.name === 'Other apps') - Number(b.name === 'Other apps') || a.name.localeCompare(b.name));
  // Library off: its own settings have nothing to set.
  return [...general.filter((g) => g.name !== 'Library' || sectionOn('tidy')), ...appPages];
}
