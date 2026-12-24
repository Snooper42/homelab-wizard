// Comic Vine's key, added where it is asked for: on the Comics page, on the Mac and from a phone or tablet alike (the
// owner, Dec 24: "There's also just no where to add in my ComicVine key"). One paste; Comic Vine says whether it takes
// it before it is kept.
import { render } from '../parts/guard';
import { PasteKey } from '../parts/PasteKey';
import { Sheet } from '../parts/Sheet';

const page = 'https://comicvine.gamespot.com/api/';

function ComicKeySheet({ opened, give, close }: { opened: number; give: (pasted: string) => Promise<unknown>; close: () => void }) {
  return (
    <Sheet id="comicKeySheet" titleId="comicKeyTitle">
      <h2 id="comicKeyTitle">Comic Vine key</h2>
      <PasteKey key={opened} line="Free from Comic Vine: sign in and copy it." pages={[['Comic Vine', page]]} give={give} />
      <div class="actions"><button type="button" class="btn" onClick={close}>Cancel</button></div>
    </Sheet>
  );
}

let box: HTMLElement | null = null;
let opened = 0;

/** Opens it; give keeps the key, or fails with why not (the sheet stays, saying so). */
export function askComicKey(give: (pasted: string) => Promise<unknown>) {
  if (!box) { box = document.createElement('div'); document.body.append(box); }
  const show = (on: boolean) => { const s = document.getElementById('comicKeySheet')!; if (s.hidden === on) s.hidden = !on; };
  opened++;
  render(<ComicKeySheet opened={opened} close={() => show(false)} give={async (k) => { await give(k); show(false); }} />, box);
  show(true);
}
