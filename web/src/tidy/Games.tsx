// Games: RomM's ROMs, read only: where they are, how many, and each platform. Nothing here moves, renames or opens a file.
import { Widget } from '../finances/ui/Widget';
import { hue } from '../finances/ui/Legend';
import { Row, Rows } from '../parts/Row';
import { Empty } from '../parts/Empty';
import type { TidyActions } from './types';
import { count, lead, unit } from './words';
import { HideButton, LibIcon, looks } from './shared';
import { Standing } from './Standing';
import { Art } from './Overview';

/** RomM's platform folders by name (its slugs); one not here reads as its folder, upper-cased. */
const PLATFORMS: Record<string, string> = {
  nes: 'NES', snes: 'Super Nintendo', n64: 'Nintendo 64', gc: 'GameCube', ngc: 'GameCube', wii: 'Wii', wiiu: 'Wii U', switch: 'Switch',
  gb: 'Game Boy', gbc: 'Game Boy Color', gba: 'Game Boy Advance', nds: 'Nintendo DS', '3ds': 'Nintendo 3DS', 'virtualboy': 'Virtual Boy',
  psx: 'PlayStation', ps: 'PlayStation', ps2: 'PlayStation 2', ps3: 'PlayStation 3', psp: 'PSP', psvita: 'PS Vita',
  genesis: 'Genesis', 'genesis-slash-megadrive': 'Genesis', megadrive: 'Mega Drive', sms: 'Master System', gamegear: 'Game Gear', gg: 'Game Gear',
  saturn: 'Saturn', dc: 'Dreamcast', dreamcast: 'Dreamcast', segacd: 'Sega CD', '32x': '32X', 'sega32': '32X',
  arcade: 'Arcade', mame: 'Arcade', neogeo: 'Neo Geo', 'neo-geo': 'Neo Geo', tg16: 'TurboGrafx-16', pce: 'PC Engine', 'turbografx16--1': 'TurboGrafx-16',
  atari2600: 'Atari 2600', atari7800: 'Atari 7800', lynx: 'Lynx', jaguar: 'Jaguar', xbox: 'Xbox', dos: 'DOS', msx: 'MSX', c64: 'Commodore 64', amiga: 'Amiga',
};
export const platformName = (slug: string) => PLATFORMS[slug.toLowerCase()] || slug.toUpperCase();

export function GamesTab({ d, act }: { d: library.TidyUp; act: TidyActions }) {
  const g = d.games;
  if (!g) return null;
  const platforms = g.platforms || [];
  const facts: [string, string][] = g.found ? [[lead(unit.games[1]), g.games.toLocaleString()], ['Platforms', platforms.length.toLocaleString()]] : [];
  return (
    <>
      <Standing d={d} kind="games" act={act} />
      {g.found && <div class="fx-board">
        <Widget title={<><LibIcon kind="games" />Games</>} span="all" kind={'tidyhero ' + hue(looks.games.hue)} actions={<HideButton kind="games" act={act} />}>
          <div class="tidyherorow">
            <span class="muted tidyfolder">{g.folder}</span>
            <Art kind="games" act={act} />
            <dl class="tidyfacts">{facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
          </div>
        </Widget>
        <Widget title="Platforms" span="all" kind="fx-renewing tidyplatforms">
          {platforms.length ? (
            <Rows kind="tidyplatformrows">
              {platforms.map((p) => <Row key={p.slug} title={platformName(p.slug)} sub={`roms/${p.slug}${p.bios ? ' · ' + count(p.bios, 'BIOS file') : ''}`} end={<span class="fx-amount">{count(p.games, 'game')}</span>} />)}
            </Rows>
          ) : <Empty>No platform folders in roms yet.</Empty>}
        </Widget>
      </div>}
    </>
  );
}
