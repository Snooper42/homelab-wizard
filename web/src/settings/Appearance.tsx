import { type ComponentChildren } from 'preact';
import { Box, BoxRow } from './Box';
import { render } from '../parts/guard';
import { Hover } from '../parts/Hover';
import { Segmented } from '../parts/Segmented';

/** Accents to pick in one click; Any color… opens the system's picker. */
export const swatches: [string, string][] = [
  ['Blue', '#2563eb'], ['Purple', '#7c3aed'], ['Pink', '#db2777'], ['Red', '#dc2626'],
  ['Orange', '#ea580c'], ['Yellow', '#ca8a04'], ['Green', '#16a34a'], ['Teal', '#0d9488'], ['Graphite', '#52525b'],
];

export interface AppearanceProps {
  look: tray.Appearance;
  /** The accent the system gave, if it gave one. */
  system?: app.Accent;
  /** What to say when the system gives no accent, where that differs (differs.ts). */
  noAccent?: string;
  set: (look: tray.Appearance) => void;
}

/** One choice of several: its name, and a row of buttons at the row's end, as every other page puts its controls. */
function Choice({ label, value, options, pick }: { label: string; value: string; options: [string, string][]; pick: (v: string) => void }) {
  return <BoxRow name={label} end={<Segmented label={label} value={value} options={options} pick={pick} />} />;
}

/** The swatches, the system's accent, and the picker for any other. */
function Colours({ label, name, value, system, systemLabel, pick }: { label: string; name?: ComponentChildren; value: string; system?: string; systemLabel: string; pick: (v: string) => void }) {
  const custom = !!value && value.startsWith('#') && !swatches.some(([, c]) => c === value);
  return (
    <BoxRow name={name || label} end={
      <div class="swatches" role="radiogroup" aria-label={label}>
        <button type="button" role="radio" aria-checked={!value} title={systemLabel} class={'swatch system' + (!value ? ' on' : '')}
          style={system ? { '--c': system } : undefined} onClick={() => pick('')}><span class="sr">{systemLabel}</span></button>
        {swatches.map(([n, c]) => (
          <button key={c} type="button" role="radio" aria-checked={value === c} title={n} class={'swatch' + (value === c ? ' on' : '')}
            style={{ '--c': c }} onClick={() => pick(c)}><span class="sr">{n}</span></button>
        ))}
        <label class={'swatch any' + (custom ? ' on' : '')} title="Any color…" style={custom ? { '--c': value } : undefined}>
          <input type="color" aria-label={label + ': any color'} value={value.startsWith('#') ? value : '#2563eb'}
            onInput={(e) => pick(e.currentTarget.value)} />
        </label>
      </div>} />
  );
}

/** Settings › Appearance: the window's own look, its rows as every page's (the Settings handoff: controls at the end,
 * System for following the system, US spelling). */
export function Appearance({ look, system, noAccent, set }: AppearanceProps) {
  const put = (k: keyof tray.Appearance) => (v: string) => set({ ...look, [k]: v });
  const iconMode = !look.icon ? '' : look.icon === 'accent' ? 'accent' : 'own';
  return (
    <>
      <Box id="lookBox">
        <Choice label="Theme" value={look.theme} options={[['system', 'System'], ['light', 'Light'], ['dark', 'Dark']]} pick={put('theme')} />
        <Colours label="Accent" name={<>Accent{!system && !!noAccent && <Hover label="i" cls="helptip" tip={noAccent} />}</>} value={look.accent} system={system?.light} systemLabel={system ? 'The system’s accent' : 'The usual blue'} pick={put('accent')} />
        <Choice label="Contrast" value={look.contrast} options={[['system', 'System'], ['more', 'More']]} pick={put('contrast')} />
        <Choice label="Layout" value={look.layout} options={[['classic', 'Classic'], ['islands', 'Islands']]} pick={put('layout')} />
        <Choice label="Motion" value={look.motion} options={[['system', 'System'], ['less', 'Less'], ['none', 'None']]} pick={put('motion')} />
        <Choice label="Transparency" value={look.transparency} options={[['system', 'System'], ['off', 'Off']]} pick={put('transparency')} />
      </Box>
      <Box id="trayLookBox">
        <Choice label="Tray icon" value={iconMode} options={[['', 'Monochrome'], ['accent', 'Accent'], ['own', 'Color']]}
          pick={(v) => set({ ...look, icon: v === 'own' ? (look.icon.startsWith('#') ? look.icon : look.accent || '#2563eb') : v })} />
        {iconMode === 'own' && <Colours label="Icon color" value={look.icon} systemLabel="The usual icon" pick={(v) => set({ ...look, icon: v })} />}
      </Box>
    </>
  );
}

export function mountAppearance(el: HTMLElement, props: AppearanceProps) { render(<Appearance {...props} />, el); }
