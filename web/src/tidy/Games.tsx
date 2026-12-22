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
            word={(only) => platformName(only.replace(/^platform:/, ''))}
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
