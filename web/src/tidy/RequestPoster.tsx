import { useEffect, useRef, useState } from 'preact/hooks';
import { picture } from './requestsLive';
import { LibIcon } from './shared';

/** Its poster, asked for once it is near what is on the screen. */
export function Poster({ r }: { r: { kind: string; poster?: string } }) {
  const [art, setArt] = useState('');
  const at = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    setArt('');
    if (!r.poster || !at.current) return;
    let gone = false;
    const eye = new IntersectionObserver((seen) => {
      if (!seen.some((x) => x.isIntersecting)) return;
      eye.disconnect();
      void picture(r.poster!).then((x) => { if (!gone) setArt(x); });
    }, { rootMargin: '200px' });
    eye.observe(at.current);
    return () => { gone = true; eye.disconnect(); };
  }, [r.poster]);
  return art ? <img class="reqart" src={art} alt="" /> : <span ref={at} class="reqart blank" aria-hidden="true"><LibIcon kind={r.kind} /></span>;
}
