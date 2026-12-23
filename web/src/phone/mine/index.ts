// A household member's own Homelab, on their phone, iPad or browser: drawn in Home's and Library's places (style.css hides
// the owner's), so the tabs, Back and Forward work as they do for the owner. Finances are the screen everyone has.
import { h } from 'preact';
import { navigate } from '../../app';
import { applyAppearance } from '../../appearance';
import { onPhone, showError } from '../../core';
import { watchPrivate } from '../../finances/privacy';
import { render } from '../../parts/guard';
import { statusData } from '../../screens/status';
import { financesData, sharedData } from '../../screens/finances';
import { homeData, isMember, mine, type Home } from './data';
import { Edit } from './Edit';
import { MineHome } from './Mine';
import { MineLibrary } from './MineLibrary';

const root = document.documentElement;
let may = '';
/** Their theme and colour, over the page's own look. */
function look(home: Home) {
  applyAppearance({ theme: home.look || 'system', accent: home.colour || '', icon: '', contrast: 'system', layout: 'classic', motion: 'system', transparency: 'system' } as tray.Appearance);
}
const box = (screen: string, id: string) => document.getElementById(id) || document.getElementById(screen)!.appendChild(Object.assign(document.createElement('div'), { id }));
const showing = (id: string) => !!document.getElementById(id)?.classList.contains('active');

let saving = Promise.resolve();
/** Drawn at once, then kept: a change the homelab didn't take is put back, and said. */
function save(home: Home) {
  const was = homeData.value!;
  homeData.set({ ...was, home });
  saving = saving.then(() => mine().SaveMyHome(home)).catch((e) => { showError(e); return homeData.load(); });
}

function draw() {
  if (!isMember()) return;
  const me = homeData.value, apps = statusData.value?.apps, finances = may === 'view' || may === 'edit';
  // Locked from the start: until they are, Finances show how to lock them and nothing to fill in.
  root.classList.toggle('lockfirst', !!me?.lockFirst && may === 'edit');
  if (me) look(me.home);
  render(h(MineHome, { me, failed: homeData.error, apps, money: financesData.value, shared: sharedData.value, finances,
    edit: () => { document.getElementById('mineEditSheet')!.hidden = false; }, again: () => Promise.all([homeData.load(), statusData.load()]) }), box('status', 'mineHome'));
  render(h(MineLibrary, { apps: apps || [], on: showing('tidy') }), box('tidy', 'mineLibrary'));
  render(me ? h(Edit, { me, apps: apps || [], finances, set: save, close: () => {} }) : null, box('status', 'mineEditBox'));
}

const theirs = ['status', 'tidy', 'finances'];
function fresh() {
  if (!isMember()) return;
  // One of the owner's screens (a shortcut, a notification tapped, a place kept from when the phone was theirs): Home.
  const on = document.querySelector('.screen.active')?.id;
  if (on && !theirs.includes(on)) { navigate('status'); return; }
  if (showing('status')) {
    void homeData.fresh(60000);
    if (may === 'view' || may === 'edit') void sharedData.fresh(5 * 60000).then(() => { if (!homeData.value?.lockFirst) return financesData.fresh(5 * 60000); });
  }
  draw();
}

if (onPhone()) void window.phoneMe?.then((me) => {
  if (!me.person) return;
  may = me.finances || '';
  for (const s of [homeData, statusData, financesData, sharedData]) s.watch(draw);
  // Locked or turned off: what the page says of them, and whether they still have to be, is read again.
  watchPrivate(() => { void homeData.load(); });
  // An app that stops or comes back: whether it can be restarted is read again with it.
  let states = '';
  statusData.watch(() => { const now = (statusData.value?.apps || []).map((a) => a.id + a.state + (a.health || '') + (a.notAnswering || '')).join(); if (states && now !== states) void homeData.load(); states = now; });
  for (const s of document.querySelectorAll('.screen')) new MutationObserver(fresh).observe(s, { attributes: true, attributeFilter: ['class'] });
  // Find anything (⌘K) and the list of shortcuts are the owner's: they name screens and settings a member hasn't.
  addEventListener('keydown', (e) => {
    const typing = (e.target as Element).closest?.('input, textarea, select');
    if (isMember() && ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k' || e.key === '?' && !typing)) e.stopImmediatePropagation();
  }, true);
  fresh();
});
