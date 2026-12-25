// People and Devices: the household, the phones paired with this homelab and the tailnet's devices, each read and
// drawn in its own card.
import { inTurn, waitWords } from '../job/queue';
import { mountPeople, type PeopleActions, type PeopleProps } from './People';
import { mountPhones, type PhonesActions } from './Phones';
import { mountTailnetDevices } from './TailnetDevices';
import { catalog, openInstall } from '../screens/choose';
import { renderGeneral } from '../screens/settings';
import { $, go, showError } from '../core';

// Phones: the ones paired with the phone companion (homelab serve), and a
// one-time code with its QR code to pair another.
export async function loadPhones() {
  const card = $('phonesCard');
  let phones: companion.Phone[];
  try { phones = await go().Phones(); } catch { card.hidden = true; return; }
  const list = await Promise.resolve().then(() => go().People()).catch(() => []);
  renderGeneral();
  card.hidden = false;
  mountPhones(card, { phones: phones || [], people: (list || []).filter((p) => !p.removed || p.removed.startsWith('0001')), on: phonesActions });
}
// Devices on your tailnet (Phones' page): Tailscale's own list; hidden
// while Tailscale is not running here.
export async function loadTailnet() {
  const card = $('tailnetCard');
  let devices: tailnet.Device[];
  try { devices = await go().TailnetDevices(); } catch { card.hidden = true; return; }
  card.hidden = !devices?.length;
  mountTailnetDevices(card, { devices: devices || [], open: (url) => { Promise.resolve(go().Open(url)).catch(showError); } });
}


const phonesActions: PhonesActions = {
  setCanChange: async (id, can) => { try { await go().SetPhoneCanChange(id, can); } catch (e) { showError(e); } loadPhones(); },
  setPerson: async (id, username) => { try { await go().SetPhonePerson(id, username); } catch (e) { showError(e); } loadPhones(); },
  remove: async (id) => { try { await go().RemovePhone(id); } catch (e) { showError(e); } loadPhones(); },
  setFinances: async (id, level) => { try { await go().SetPhoneFinances(id, level); } catch (e) { showError(e); } loadPhones(); },
  setUntil: async (id, hours) => { try { await go().SetPhoneUntil(id, hours); } catch (e) { showError(e); } loadPhones(); },
  pair: async (name, can, finances) => { try { return await go().PairPhone(name, can, finances); } catch (e) { showError(e); throw e; } },
  reload: () => loadPhones(),
};

// People: the household, each with a Pocket ID sign-in and a welcome page
// (homelab person). Adding someone needs Pocket ID running.
/** An app the household signs in to and uses (Settings › People, an app's page): one with a page of its own, not the homelab's machinery. */
export const usedByPeople = (a: api.AppStatus, entry?: api.App) => !!(a.address || a.url) && a.id !== 'homepage' && entry?.kind !== 'helper'
  && (!['network', 'system', 'security'].includes(entry?.category || '') || a.id === 'vaultwarden');
let peopleView: PeopleProps | null = null;
let peopleLog = '';
let shown: PeopleProps['shown'];
function renderPeople() {
  if (peopleView) mountPeople($('peopleCard'), { ...peopleView, log: peopleLog, shown });
}
export async function loadPeople() {
  const card = $('peopleCard');
  let list: people.Person[], st: api.Status;
  try { [list, st] = await Promise.all([go().People(), go().Status()]); } catch { card.hidden = true; return; }
  renderGeneral();
  // Who keeps their Finances private: the fact and the day, nothing more (a computer from before: none).
  const privateFinances = await go().PrivateFinances().catch(() => ({}));
  const phones = await Promise.resolve().then(() => go().Phones()).catch(() => []);
  card.hidden = false;
  const catOf = Object.fromEntries((catalog?.apps || []).map((x) => [x.id, x]));
  const personal = st.apps.filter((a) => a.state === 'running' && usedByPeople(a, catOf[a.id]));
  peopleLog = '';
  peopleView = { people: list || [], pocket: st.apps.some((a) => a.id === 'pocket-id' && a.state === 'running'), apps: personal.map((a) => ({ id: a.id, name: a.name })),
    oneSignIn: st.apps.filter((a) => a.oneSignIn).map((a) => ({ id: a.id, name: a.name, on: a.oneSignIn === 'on' })), phones: phones || [], log: '', on: peopleActions, privateFinances };
  renderPeople();
}
const peopleActions: PeopleActions = {
  act: async (action, who, mail = '', apps = []) => {
    peopleLog = '';
    renderPeople();
    let ok = true;
    // In its turn (job/queue.ts): the log says what it waits for meanwhile.
    await inTurn(`${action === 'add' ? 'Adding' : action === 'remove' ? 'Removing' : 'Changing'} ${who}`, async () => {
      peopleLog = '';
      const off = window.runtime.EventsOn('cli:log', (line) => { peopleLog += line + '\n'; renderPeople(); });
      try { await go().PersonAction(action, who, mail, apps); } catch (e) { ok = false; showError(e); } finally { if (typeof off === 'function') off(); }
    }, (behind) => { peopleLog = `${waitWords(behind)}…\n`; renderPeople(); });
    return ok;
  },
  connect: async (ids) => {
    peopleLog = '';
    renderPeople();
    let ok = true;
    await inTurn('One sign-in', async () => {
      peopleLog = '';
      const off = window.runtime.EventsOn('cli:log', (line) => { peopleLog += line + '\n'; renderPeople(); });
      try { await go().Homelab('sso', ids.join(','), true); } catch (e) { ok = false; showError(e); } finally { if (typeof off === 'function') off(); }
    }, (behind) => { peopleLog = `${waitWords(behind)}…\n`; renderPeople(); });
    // What it printed stays: loadPeople starts a clean one.
    const said = peopleLog;
    await loadPeople();
    peopleLog = said;
    renderPeople();
    return ok;
  },
  openWelcome: (username) => { go().OpenWelcome(username).catch(showError); },
  openSheet: (username) => { go().OpenSheet(username).catch(showError); },
  installPocket: () => openInstall(['pocket-id']),
  // Their sheet opens: how to get them started, first.
  added: async (name) => {
    const added = (await go().People()).find((p) => p.name === name);
    shown = added ? { username: added.username, fresh: true } : undefined;
    await loadPeople();
  },
  open: (username) => { shown = { username, fresh: false }; renderPeople(); },
  close: () => { shown = undefined; renderPeople(); void loadPeople(); void loadPhones(); }, // a phone may have paired meanwhile
  pair: async (username) => { try { return await go().PairPerson(username); } catch (e) { showError(e); throw e; } },
  reload: () => loadPeople(),
};
