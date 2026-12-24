// A made-up household in place of the real one, to try things or show the app: held in this window alone, and gone with it.
// Finances' calls are answered from here while it's on; internal/finance/demo.go reads it forward and touches no file.

type Held = finance.Demo;
let held: Held | null = null;
export const demoOn = () => !!held;

// The app's own calls, past the mirror's: nothing of any homelab is read, so this computer can answer.
const read = (plan: Partial<finance.Plan>, ledger: Partial<finance.Ledger>) => window.go.main.App.FinancesDemo(plan as finance.Plan, ledger as finance.Ledger);

export async function startDemo() { held = await read({}, { transactions: [] }); }
export function stopDemo() { held = null; }

/** What Finances' screen calls while the demo is on; anything that reads or writes something real is refused. */
export function demoApp(real: Backend): Backend {
  const change = async (plan: finance.Plan, ledger: finance.Ledger) => {
    const was = held;
    const next = await read(plan, ledger);
    if (held !== was || !was) throw new Error('The demo was turned off.');
    return (held = next);
  };
  const own: Record<string, (...args: never[]) => Promise<unknown>> = {
    Finances: async () => held!.view,
    FinancesLedger: async () => held!.ledger,
    SaveFinances: async (plan: finance.Plan) => (await change(plan, held!.ledger)).view,
    SaveFinancesLedger: async (ledger: finance.Ledger) => (await change(held!.view.plan, ledger)).ledger,
    TryFinances: async (plan: finance.Plan) => (await read(plan, held!.ledger)).view,
  };
  return new Proxy(real, {
    get: (t, m) => (typeof m !== 'string' ? undefined : own[m] || (/Financ/.test(m) ? async () => { throw new Error('Not in the demo.'); } : (t as unknown as Record<string, unknown>)[m])),
  });
}
