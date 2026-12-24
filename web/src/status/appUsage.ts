// Each running app's processor and memory now (docker stats), read at most every 9 seconds while Home shows, for
// Analytics' figures and lines, each group's memory, and the machine card's memory bar.
import { $, go } from '../core';
import { catalog } from '../screens/choose';
import { renderTiles } from '../screens/status';
import { recordTotals, type Totals } from './Analytics';
import { memoryByApp } from './memory';
import { redrawAnalytics, redrawApps } from './side';
import { state } from './state';
import { type History as UsageHistory, record as recordUsage } from './Usage';

async function loadUsage() {
  if (Date.now() - state.usageAt < 9000) return;
  state.usageAt = Date.now();
  // Analytics shows the machine's own figures too: read with the apps', so the two are of the same moment.
  if (state.statusHere.startsWith('analytics')) void Promise.resolve(go().Machine?.()).then((m) => { if (m) state.phoneMachine = m; }).catch(() => { /* the last ones stay */ });
  let stats: docker.Stat[];
  // A read that fails (the runtime busy, or a phone's computer from before it served Usage) keeps the last reading
  // for a minute rather than blanking Analytics' figures between them.
  try { stats = await go().Usage(); } catch { if (Date.now() - statsAt < 60000) return; stats = []; }
  showUsage(stats);
}
export function showUsage(stats: docker.Stat[]) {
  recordUsage(usageHistory, stats);
  recordTotals(totals, stats, catalog);
  if (stats.length) statsAt = Date.now();
  state.lastStats = stats;
  redrawAnalytics();
  // Each group's memory on its heading and in its menu.
  state.memory = memoryByApp(stats, catalog);
  if (state.appList) { state.appList = { ...state.appList, memory: state.memory }; redrawApps(); }
  // The machine card's memory bar: what the apps hold now.
  if (state.lastStatus) renderTiles(state.lastStatus);
}
let statsAt = 0; // when a reading last had the apps in it
export const totals: Totals = { at: [], cpu: [], mem: [] };
// While Status is open (and the window shown), usage is sampled every 10
// seconds for the card's lines.
export const usageHistory: UsageHistory = new Map();

/** Reads it every 10 seconds while Home shows. Set up once, from screens/status.ts, where it was before. */
export function wireUsage() {
  setInterval(() => { if (!document.hidden && $('status').classList.contains('active')) loadUsage(); }, 10000);
}
