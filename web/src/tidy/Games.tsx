// Games in Music's shape (the owner's pick, Dec 21): Platforms folded to a line, then every game in a table, each row with
// its console's icon (a Wii for a Wii game). RomM's ROMs, read only: nothing here moves, renames or opens a file.
import { hue } from '../finances/ui/Legend';
import type { TidyActions } from './types';
import { count } from './words';
import { looks } from './shared';
import { Standing } from './Standing';
import { Fold, FoldRow } from './Fold';
import { ItemTable } from './Table';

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

/** The picture of each console, in its own colours (web/dist/platforms, made by web/platforms.py), by its folder's name. */
const PICTURES: Record<string, string> = {
  nes: 'nes', snes: 'snes', n64: 'n64', gc: 'gc', ngc: 'gc', wii: 'wii', wiiu: 'wiiu', switch: 'switch',
  gb: 'gb', gbc: 'gbc', gba: 'gba', nds: 'nds', '3ds': '3ds', virtualboy: 'vb',
  psx: 'psx', ps: 'psx', ps2: 'ps2', ps3: 'ps3', psp: 'psp', psvita: 'psvita',
  genesis: 'genesis', 'genesis-slash-megadrive': 'genesis', megadrive: 'genesis', sms: 'sms', gamegear: 'gg', gg: 'gg',
  saturn: 'saturn', dc: 'dc', dreamcast: 'dc', segacd: 'segacd', '32x': '32x', sega32: '32x',
  arcade: 'arcade', mame: 'arcade', neogeo: 'neogeo', 'neo-geo': 'neogeo', tg16: 'tg16', pce: 'tg16', 'turbografx16--1': 'tg16',
  atari2600: 'a2600', atari7800: 'a7800', lynx: 'lynx', jaguar: 'jaguar', xbox: 'xbox', dos: 'dos', msx: 'msx', c64: 'c64', amiga: 'amiga',
};

/** A platform's console, as a small picture, or Games' own pad for a platform not known. */
export function PlatformIcon({ slug }: { slug: string }) {
  const p = PICTURES[slug.toLowerCase()];
  if (p) return <img class="tidyplatformicon" src={`platforms/${p}.png`} data-platform={p} title={platformName(slug)} alt="" aria-hidden="true" />;
  return (
    <span class={'fmark logo tidyicon tidyplatformicon ' + hue(looks.games.hue)} data-platform="" title={platformName(slug)} aria-hidden="true">
      <svg viewBox="0 0 24 24"><path d={looks.games.icon} /></svg>
    </span>
  );
}

export function GamesTab({ d, act }: { d: library.TidyUp; act: TidyActions }) {
  const g = d.games;
  if (!g) return null;
  const platforms = g.platforms || [];
  return (
    <>
      <Standing d={d} kind="games" act={act} />
      {g.found && (
        <div class="tidymusic tidygames">
          {platforms.length > 0 && (
            <div class="tidyfolds">
              <Fold id="tidyPlatforms" kind="tidyplatforms" head="Platforms" sub={`${count(platforms.length, 'platform')} · ${count(g.games, 'game')}`}>
                {platforms.map((p) => <FoldRow key={p.slug} lead={<PlatformIcon slug={p.slug} />} name={platformName(p.slug)}
                  sub={p.bios ? count(p.bios, 'BIOS file') : undefined} end={<span class="muted">{count(p.games, 'game')}</span>} />)}
              </Fold>
            </div>
          )}
          <ItemTable act={act} kind="games" one="game" label="Games" cls="tidygametable" find="Find a game" empty="No games here yet."
            lead={(it) => <PlatformIcon slug={it.sub || ''} />}
            cols={[
              { sort: 'title', label: 'Game', cell: (it) => it.title },
              { sort: 'artist', label: 'Platform', cell: (it) => platformName(it.sub || '') },
            ]} />
        </div>
      )}
    </>
  );
}
