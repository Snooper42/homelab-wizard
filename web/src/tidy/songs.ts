// An album's files, said as its songs: a number and a name, not "01 Airbag.flac".

const audio = /\.(flac|mp3|m4a|aac|alac|ogg|oga|opus|wav|wma|aiff?|ape|wv)$/i;
const base = (path: string) => path.slice(path.lastIndexOf('/') + 1);
const folder = (path: string) => path.slice(0, Math.max(0, path.lastIndexOf('/')));

/** A disc then a track ("2-01 Airbag"), or a track alone ("01 Airbag", "01. Airbag", "01 - Airbag"). */
const numbered = /^(?:([1-9])-(?=\d\d\D))?(\d{1,3})(?:\s*[-._]\s*|\s+)(\S.*)$/;

export interface Song { n: string; title: string }

/** Each song by its file's path. A folder's numbers are read only when every song in it has its own ("99 Problems" is a
 * name), and an artist before every name goes. What isn't a song is left out: it keeps its file's name. */
export function songs(paths: string[]): Map<string, Song> {
  const said = new Map<string, Song>(), folders = new Map<string, string[]>();
  for (const p of paths) if (audio.test(p)) folders.set(folder(p), [...(folders.get(folder(p)) || []), p]);
  for (const files of folders.values()) {
    const names = files.map((p) => base(p).replace(audio, ''));
    const read = names.map((x) => numbered.exec(x));
    const all = files.length > 1 && read.every(Boolean) && new Set(read.map((m) => `${m![1] || ''}-${Number(m![2])}`)).size === files.length;
    const titles = all ? read.map((m) => m![3]) : names;
    const cut = titles[0].indexOf(' - '), artist = cut > 0 ? titles[0].slice(0, cut + 3) : '';
    const same = files.length > 1 && !!artist && titles.every((t) => t.length > artist.length && t.startsWith(artist));
    files.forEach((p, i) => said.set(p, { n: all ? String(Number(read[i]![2])) : '', title: same ? titles[i].slice(artist.length) : titles[i] }));
  }
  return said;
}
