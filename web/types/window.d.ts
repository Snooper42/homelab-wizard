// The globals the frontend runs with: Wails's bridge in the desktop app, or
// companion.js's on a phone. backend.d.ts (generated) has the Go side's types.

interface WailsRuntime {
  /** Calls fn with each of the Go side's events of this name; the result stops it. */
  EventsOn<K extends keyof BackendEvents>(name: K, fn: (data: BackendEvents[K]) => void): () => void;
  EventsEmit<K extends keyof BackendEvents>(name: K, data?: BackendEvents[K]): void;
  ClipboardSetText?(text: string): Promise<boolean>;
}

interface Window {
  go: { main: { App: Backend } };
  runtime: WailsRuntime;
  /** The web page's (companion.js): a longer job this tab began before it was loaded anew, and following it to its end
   *  (an error named Gone when the homelab knows of it no more). */
  homelabJob?: { left(): { action: string; at: number } | null; again(): Promise<unknown> };
}

/** An event of companion.js's own: the page lost touch with a job that runs on at the homelab (true), or has it again. */
interface BackendEvents {
  'job:away': boolean;
}

/** What only a phone can call: homelab serve answers it (PhoneMethods in internal/cli/servecmd). */
interface Backend {
  /** A diagnostics report with every secret removed, and who to send it to. */
  Report?(): Promise<{ text: string; helper: string }>;
  Disks?(): Promise<app.Disk[] | null>;
  /** The homelab's own machine: its processor, memory and space now. */
  Machine?(): Promise<core.MachineFacts>;
  /** Whether Homelab Wizard itself has an update, as the app last found it; asks: only at the computer; drive: macOS asks about it again after. */
  /** On a phone's page: a setup step the homelab does by itself, by its name. */
  RunSetupStep?(id: string): Promise<setup.Step[]>;
  WizardUpdate?(): Promise<{ ready: boolean; version?: string; asks?: boolean; drive?: string; notes?: string[]; news?: selfupdate.News[]; last?: selfupdate.Last | null; step?: string; percent?: number; error?: string }>;
  /** Asks the app on the computer to put it in place. */
  UpdateWizard?(): Promise<void>;
  /** Add files on the web page (phone/addFiles.ts): where each can go, its parts, then the app it goes to. */
  AddPlaces?(names: string[]): Promise<{ files: { to: string[]; wants: string }[]; needsKey: boolean }>;
  AddPart?(p: { id: string; name: string; size: number; at: number; data: string; modified: number }): Promise<string>;
  AddSend?(id: string, to: string): Promise<dropin.Sent>;
  AddOff?(id: string): Promise<void>;
  /** Keeps the key pasted for Immich, once Immich has taken it. */
  AddKey?(key: string): Promise<void>;
  ReportLive?(): Promise<{ text: string; helper: string }>;
  /** A member's private Finances, as the computer keeps them (null: not private). Her own phone only. */
  FinancesSealed?(): Promise<import('../src/finances/seal').Envelope | null>;
  /** Keeps her sealed Finances: "new" turns privacy on; a stale rev is refused. */
  SaveFinancesSealed?(rev: string, e: import('../src/finances/seal').Envelope): Promise<{ rev: string }>;
  /** A sealed receipt, by its name, as her phone sealed it. */
  FinancesSealedReceipt?(name: string): Promise<string>;
  /** Keeps a sealed receipt; answers its name. */
  SaveFinancesSealedReceipt?(sealed: string): Promise<string>;
  /** Turns her privacy off: her plan and ledger kept plain again, the envelope and sealed receipts removed. */
  UnsealFinances?(rev: string, plan: unknown, ledger: unknown): Promise<boolean>;
  /** What the household shares with a member, to look at. */
  FinancesShared?(): Promise<import('../src/finances/privacy').Shared>;
}
