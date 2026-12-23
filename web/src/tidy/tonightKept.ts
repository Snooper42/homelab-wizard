// What was last picked for Tonight, on this device: how long and which mood.
const KEY = 'homelab.library.tonight';
export function kept(): { minutes: number; mood: string } {
  try { const k = JSON.parse(localStorage.getItem(KEY) || '{}'); return { minutes: Number(k.minutes) || 0, mood: String(k.mood || '') }; } catch { return { minutes: 0, mood: '' }; }
}
export function keep(w: { minutes: number; mood: string }) { try { localStorage.setItem(KEY, JSON.stringify(w)); } catch { /* none kept */ } }
