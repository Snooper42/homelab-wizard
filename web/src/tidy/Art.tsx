// Up to three of a library's covers, fanned out (Games' header): the Mac's own small copies, read once shown.
import { useEffect, useState } from 'preact/hooks';
import type { TidyActions } from './types';

/** Each library's shape of cover: square for albums and audiobooks, a poster or a book's for the rest. */
const square = (k: string) => k === 'music' || k === 'audiobooks';

/** Up to three of a library's covers, fanned out: read once the tile shows (the Mac's own small copies). Games' box art
 * is shown whole (contain): boxes come in every shape. */
export function Art({ kind, act, fallback }: { kind: string; act: TidyActions; fallback?: preact.ComponentChildren }) {
  const [art, setArt] = useState<string[]>([]);
  useEffect(() => { let on = true; act.artwork?.(kind).then((a) => { if (on) setArt(a.slice(0, 3)); }); return () => { on = false; }; }, [kind]);
  if (!art.length) return <>{fallback ?? null}</>;
  return (
    <span class={'tidyart' + (square(kind) ? ' square' : kind === 'games' ? ' contain' : '')} aria-hidden="true">
      {art.map((src, i) => <img key={i} src={src} alt="" style={{ '--i': String(i) }} />)}
    </span>
  );
}
