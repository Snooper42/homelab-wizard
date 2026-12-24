// Complete a set: the films missing from a series some of which are here, by series, those nearest to complete first.
// Request asks Seerr for one, as its own page would. No Radarr, or nothing missing: no fold.
import { useEffect, useRef, useState } from 'preact/hooks';
import type { TidyActions } from './types';
import { count } from './words';
import { LibIcon } from './shared';
import { Fold, FoldGroup, FoldRow } from './Fold';

// Where one asked for stands, in two or three words.
const standing: Record<string, [string, string]> = {
  again: ['Trying again', 'Radarr couldn’t take it yet. It’s handed over again by itself'],
  coming: ['On the way', 'Downloading now'],
  none: ['Not found yet', 'Looked for again every few hours, by itself'],
};
const FIRST = 8; // series listed before Show all

export function Sets({ sets }: { sets: NonNullable<TidyActions['sets']> }) {
  const [got, setGot] = useState<library.TidySets | null>(null);
  const [asked, setAsked] = useState<ReadonlySet<number>>(new Set());
  const [busy, setBusy] = useState(0);
  const [all, setAll] = useState(false);
  const live = useRef(true);
  useEffect(() => { live.current = true; sets.list().then((r) => { if (live.current) setGot(r); }); return () => { live.current = false; }; }, []);
  if (!got?.sets.length) return null;
  const films = got.sets.reduce((n, s) => n + s.missing.length, 0);
  const request = async (id: number) => {
    setBusy(id);
    const took = await sets.request(id);
    if (!live.current) return;
    setBusy(0);
    if (took) setAsked((a) => new Set([...a, id]));
  };
  return (
    <Fold id="tidySets" kind="tidysets" head="Complete a set" sub={`${count(films, 'film')}, in ${count(got.sets.length, 'series', 'series')}`}
      foot={!all && got.sets.length > FIRST && <button type="button" class="linkbtn" onClick={() => setAll(true)}>Show all {got.sets.length}</button>}>
      {got.sets.slice(0, all ? undefined : FIRST).flatMap((s) => [
        <FoldGroup key={s.name} name={`${s.name} · ${s.have} of ${s.of}`} />,
        ...s.missing.map((f) => <FoldRow key={f.id} lead={<LibIcon kind="movies" />} name={f.title} sub={f.year ? String(f.year) : undefined}
          end={f.asked || asked.has(f.id) ? <span class="muted" title={standing[f.state ?? '']?.[1] ?? "It comes to the library once it's found"}>{standing[f.state ?? '']?.[0] ?? 'Requested'}</span>
            : got.requests ? <button type="button" class="small" disabled={!!busy} aria-label={`Request ${f.title}`} onClick={() => request(f.id)}>Request</button> : undefined} />),
      ])}
    </Fold>
  );
}
