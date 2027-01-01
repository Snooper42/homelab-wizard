import { useEffect, useState } from 'preact/hooks';
import { go, showError } from '../core';

// Settings › Alerts, as the homelab keeps it (internal/alertset): one copy for the page's boxes and for this device's
// own, each change sent at once, in turn, and drawn before its answer.

const calls = () => go() as unknown as {
  AlertSettings(): Promise<alertset.View>;
  SetAlerts(c: alertset.Change): Promise<alertset.View>;
  SetMyAlerts(a: companion.DeviceAlerts): Promise<alertset.View>;
  TestAlert(kind: string): Promise<void>;
};

let view: alertset.View | null = null, problem = '';
let sending = 0;
let turn: Promise<unknown> = Promise.resolve();
const listeners = new Set<() => void>();
const draw = (v: alertset.View | null) => { view = v; for (const f of listeners) f(); };

export async function loadAlerts(): Promise<void> {
  if (sending) return; // the change's own answer is newer
  try { const v = await calls().AlertSettings(); problem = ''; if (!sending) draw(v); } catch (e) { problem = String((e as Error)?.message || e); draw(view); }
}

/** Draws next at once, sends it after the changes before it, and keeps the last answer; refused, it reads what is so. */
function send(next: alertset.View, call: () => Promise<alertset.View>): void {
  draw(next);
  sending++;
  turn = turn.then(call).then((v) => { if (!--sending) draw(v); }, (e) => { sending--; showError(e); return loadAlerts(); });
}

export const setChoice = (k: alertset.Kind, c: Partial<notify.Choice>) => {
  const choice = { ...k.choice, ...c };
  send({ ...view!, kinds: view!.kinds.map((x) => (x.id === k.id ? { ...x, choice } : x)) }, () => calls().SetAlerts({ kind: k.id, choice }));
};
export const setAll = (c: Pick<alertset.Change, 'screen' | 'screenSound' | 'quiet' | 'summaryHour'>) => send({ ...view!, ...c } as alertset.View, () => calls().SetAlerts(c));
/** For so many hours, until morning (-1), or ended (0). */
export const pauseAlerts = (pause: number) => send(pause ? view! : { ...view!, pausedUntil: undefined }, () => calls().SetAlerts({ pause }));
export const setDeviceAlerts = (d: alertset.Device, c: companion.DeviceAlerts) => {
  const { muted, private: hidden, noBadge } = { ...d, ...c };
  const alerts = { muted, private: hidden, noBadge };
  send({ ...view!, devices: view!.devices.map((x) => (x.id === d.id ? { ...x, ...alerts } : x)) }, () => (d.me ? calls().SetMyAlerts(alerts) : calls().SetAlerts({ device: d.id, alerts })));
};
export const testAlert = (kind: string) => turn.then(() => calls().TestAlert(kind));

/** The settings as they are now, and why they couldn't be read. */
export function useAlerts(): { view: alertset.View | null; problem: string } {
  const [, again] = useState(0);
  const seen = view, said = problem;
  // An effect runs after the page is drawn: what came in between is drawn now.
  useEffect(() => { const f = () => again((n) => n + 1); listeners.add(f); if (view !== seen || problem !== said) f(); return () => { listeners.delete(f); }; }, []);
  return { view, problem };
}
