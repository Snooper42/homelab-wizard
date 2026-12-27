// The numbers missing from an audiobook series, by series, those nearest to complete first. Find opens the series in
// ReadMeABook, where one is asked for. Nothing missing, or no Audiobookshelf: no fold.
import { useEffect, useState } from 'preact/hooks';
import type { TidyActions } from './types';
import { count } from './words';
import { LibIcon } from './shared';
import { Fold, FoldRow } from './Fold';

const FIRST = 8; // series listed before Show all

export function Gaps({ gaps, open }: { gaps: NonNullable<TidyActions['gaps']>; open?: (app: string, path: string) => void }) {
  const [got, setGot] = useState<library.TidyGaps | null>(null);
  const [all, setAll] = useState(false);
  useEffect(() => { let on = true; gaps().then((g) => { if (on) setGot(g); }); return () => { on = false; }; }, []);
  if (!got?.series.length) return null;
  return (
    <Fold id="tidyGaps" kind="tidygaps" head="Complete a series" sub={`${count(got.books, 'book')}, in ${count(got.series.length, 'series', 'series')}`}
      foot={!all && got.series.length > FIRST && <button type="button" class="linkbtn" onClick={() => setAll(true)}>Show all {got.series.length}</button>}>
      {got.series.slice(0, all ? undefined : FIRST).map((s) => (
        <FoldRow key={s.id} lead={<LibIcon kind="audiobooks" />} name={s.name} sub={<span title="Up to the highest number here">Missing {s.missing}</span>}
          end={got.find && open ? <button type="button" class="small" aria-label={`Find ${s.name}`} title="Opens in ReadMeABook"
            onClick={() => open('readmeabook', '/series?q=' + encodeURIComponent(s.name))}>Find</button> : undefined} />
      ))}
    </Fold>
  );
}
