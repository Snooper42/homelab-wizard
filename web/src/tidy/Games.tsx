// Games in Music's shape (the owner's pick, Dec 21): Platforms folded to a line, then every game in a table, each row with
// its console's icon (a Wii for a Wii game). Games not where RomM looks are one line above them (the owner's pick, Dec 22):
// Preview lists what goes where, and File moves them, from the Mac only. No line when every game is in place.
import { hue } from '../finances/ui/Legend';
import type { TidyActions, TidyJob } from './types';
import { count } from './words';
import { Go, LibIcon, looks, OnHost } from './shared';
import { BoxRow } from '../settings/Box';
import { hostOnlyJob } from '../mirror';
import { filedLately, gamesBack, gamesBios, gamesNow, gamesPreview, type GamesBios, type GamesNow } from './gamesFiling';
import { DoneWidget } from './widgets';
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

/** A console's shape, drawn in the library icons' line style (24×24). */
const SHAPES = {
  // An upright slim console with its disc slot: the Wii (and Wii U).
  upright: 'M9 2h6a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H9a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 5h2M10.5 18h3',
  // A flat console with a disc: PlayStation, Saturn, Dreamcast, Sega CD, Xbox.
  disc: 'M2 8h20v10H2zM14 13a3 3 0 1 0 6 0 3 3 0 1 0-6 0M5 15h4',
  // A console with a cartridge in its top: NES to GameCube, Genesis, Atari.
  cartridge: 'M3 10h18v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM7 10V5h10v5M7 15h3M15 15h2',
  // A handheld held upright: Game Boy and Game Boy Color.
  handheld: 'M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM8 5h8v6H8zM8 16h3M9.5 14.5v3M15.5 16h.01',
  // A handheld held wide: Game Boy Advance, PSP, Vita, Game Gear, Lynx.
  wide: 'M5 6h14a4 4 0 0 1 4 4v4a4 4 0 0 1-4 4H5a4 4 0 0 1-4-4v-4a4 4 0 0 1 4-4zM8 9h8v6H8zM3.5 12h2M4.5 11v2M19.5 12h.01',
  // Two screens, one above the other: Nintendo DS and 3DS.
  clamshell: 'M6 2h12a1 1 0 0 1 1 1v7H5V3a1 1 0 0 1 1-1zM5 12h14v9a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1zM8 4h8v4H8zM9 15h6v4H9z',
  // A screen between two controllers: Switch.
  tablet: 'M7 5h10v14H7zM7 5H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h2M17 5h2a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-2M5 9h.01M19 15h.01',
  // A cabinet: Arcade and Neo Geo.
  arcade: 'M7 2h10v6l2 3v11H5V11l2-3zM9 4h6v4H9zM8 15h3M15 15h.01',
  // A screen on a stand: DOS, MSX, Commodore 64, Amiga.
  computer: 'M3 4h18v12H3zM8 20h8M12 16v4',
};
const SHAPE_OF: Record<string, keyof typeof SHAPES> = {
  wii: 'upright', wiiu: 'upright',
  psx: 'disc', ps: 'disc', ps2: 'disc', ps3: 'disc', saturn: 'disc', dc: 'disc', dreamcast: 'disc', segacd: 'disc', xbox: 'disc',
  nes: 'cartridge', snes: 'cartridge', n64: 'cartridge', gc: 'cartridge', ngc: 'cartridge', genesis: 'cartridge', 'genesis-slash-megadrive': 'cartridge',
  megadrive: 'cartridge', sms: 'cartridge', '32x': 'cartridge', sega32: 'cartridge', tg16: 'cartridge', pce: 'cartridge', 'turbografx16--1': 'cartridge',
  atari2600: 'cartridge', atari7800: 'cartridge', jaguar: 'cartridge',
  gb: 'handheld', gbc: 'handheld', virtualboy: 'handheld',
  gba: 'wide', psp: 'wide', psvita: 'wide', gamegear: 'wide', gg: 'wide', lynx: 'wide',
  nds: 'clamshell', '3ds': 'clamshell',
  switch: 'tablet',
  arcade: 'arcade', mame: 'arcade', neogeo: 'arcade', 'neo-geo': 'arcade',
  dos: 'computer', msx: 'computer', c64: 'computer', amiga: 'computer',
};

/** A platform's console, as a small icon: its shape, or Games' own pad for a platform not known. */
export function PlatformIcon({ slug }: { slug: string }) {
  const s = SHAPE_OF[slug.toLowerCase()];
  return (
    <span class={'fmark logo tidyicon tidyplatformicon ' + hue(looks.games.hue)} data-shape={s || 'pad'} title={platformName(slug)} aria-hidden="true">
      <svg viewBox="0 0 24 24"><path d={s ? SHAPES[s] : looks.games.icon} /></svg>
    </span>
  );
}

/** A console's BIOS in two or three words; which files it hasn't on hover. Before the first look, only how many there are. */
function Bios({ b, files }: { b?: GamesBios; files: number }) {
  if (!b) return files ? <>{count(files, 'BIOS file')}</> : null;
  const tip = b.missing.length ? 'Missing: ' + b.missing.join(', ') : undefined;
  return b.state === 'complete' ? <>BIOS complete</> : b.state === 'missing' ? <span class="warn" title={tip}>BIOS missing</span>
    : <span title={tip}>{b.have ? `${b.have} of ${b.of} BIOS files` : 'No BIOS files'}</span>;
}

/** The one line: what's to file, with Preview; or, for a day after, what was filed, with Undo. */
function FilingLine({ g, filed, job, act }: { g: GamesNow | null; filed: number; job: TidyJob | null; act: TidyActions }) {
  const away = (action: string) => hostOnlyJob('games', action);
  const row = g?.to_file ? <BoxRow lead={<LibIcon kind="games" />} name={<strong>{count(g.to_file, 'game')} to file</strong>}
      end={<Go label="Preview" primary job={job} onClick={() => act.ask(gamesPreview(g, act, away('file')))} />} />
    : g?.cut_off ? <BoxRow lead={<LibIcon kind="games" />} name={<strong>Last filing stopped part-way</strong>}
      end={away('file') ? <OnHost /> : <Go label="Finish" primary job={job} onClick={() => act.run('games', 'file', ['--apply'], true)} />} />
    : filed ? <BoxRow lead={<LibIcon kind="games" />} name={<strong>{count(filed, 'game')} filed</strong>}
      end={away('undo') ? <OnHost /> : <Go label="Undo" job={job} onClick={() => act.ask(gamesBack(act))} />} />
    : null;
  return row && <section class="setgroup" id="tidyGamesFiling"><div class="setbox">{row}</div></section>;
}

/** RomM's own line, only while it wants something: to be connected (once games were filed, or it dropped the connection), or a yes on its page. */
function RommLine({ d, filed, act }: { d: library.TidyUp; filed: number; act: TidyActions }) {
  const romm = d.games?.romm;
  if (!romm || romm === 'on' || (romm === 'off' && !filed && !act.rommWaits)) return null;
  const again = romm === 'again';
  return (
    <section class="setgroup" id="tidyRomm"><div class="setbox">
      <BoxRow lead={<LibIcon kind="games" />} name={<strong>{act.rommWaits ? 'Say yes in RomM' : again ? 'RomM is disconnected' : "RomM hasn't looked yet"}</strong>}
        end={!act.connectRomm ? <OnHost /> : <button type="button" class="btn small" title={act.rommWaits ? "Opens RomM's page again" : 'RomM then shows filed games by itself. It opens to ask you once.'} onClick={act.connectRomm}>{act.rommWaits ? 'Open again' : again ? 'Connect again' : 'Connect RomM'}</button>} />
    </div></section>
  );
}

export function GamesTab({ d, job, act }: { d: library.TidyUp; job: TidyJob | null; act: TidyActions }) {
  const g = d.games;
  if (!g) return null;
  const platforms = g.platforms || [], now = gamesNow(d), filed = now?.can_undo ? filedLately(d) : 0, look = now?.look || [];
  const bios = gamesBios(d), without = platforms.filter((p) => bios[p.slug]?.state === 'missing').length;
  return (
    <>
      <Standing d={d} kind="games" act={act} />
      {g.found && (
        <div class="tidymusic tidygames">
          {(platforms.length > 0 || now) && (
            <div class="tidyfolds">
              <FilingLine g={now} filed={filed} job={job} act={act} />
              <RommLine d={d} filed={filed} act={act} />
              {look.length > 0 && <Fold id="tidyGamesLook" kind="tidyneeds" head="Needs a look" sub={count(look.reduce((t, l) => t + l.n, 0), 'file')}>
                {look.map((l) => <FoldRow key={l.why} lead={<LibIcon kind="games" />} name={l.why} sub={<span title={l.paths.join('\n')}>{l.paths[0]}{l.n > 1 ? ` and ${count(l.n - 1, 'more', 'more')}` : ''}</span>} />)}
              </Fold>}
              {!filed && <DoneWidget d={d} job={job} act={act} kind="games" boxed max={3} />}
              {platforms.length > 0 && <Fold id="tidyPlatforms" kind="tidyplatforms" head="Platforms" sub={<>{count(platforms.length, 'platform')} · {count(g.games, 'game')}{without > 0 && <> · <span class="warn">{without} without BIOS</span></>}</>}
                foot={act.addBios && Object.values(bios).some((b) => b.state !== 'complete') ? <span class="tidybiosadd"><span class="muted">Add BIOS files</span>
                  <Go label="From a zip…" job={job} onClick={() => act.addBios!(true)} /><Go label="From a folder…" job={job} onClick={() => act.addBios!(false)} /></span> : undefined}>
                {platforms.map((p) => <FoldRow key={p.slug} lead={<PlatformIcon slug={p.slug} />} name={platformName(p.slug)}
                  sub={bios[p.slug] || p.bios ? <Bios b={bios[p.slug]} files={p.bios || 0} /> : undefined} end={<span class="muted">{count(p.games, 'game')}</span>} />)}
              </Fold>}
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
