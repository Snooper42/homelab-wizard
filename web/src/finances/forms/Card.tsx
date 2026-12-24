import { useEffect, useState } from 'preact/hooks';
import { todayISO } from '../money';
import { Actions, type EditProps, Field, MoneyField, asDataURL, input, money2, num, takeAccount, tick, useSaving } from './shared';

async function shrinkPhoto(f: File): Promise<string> {
  const bmp = await createImageBitmap(f);
  const scale = Math.min(800 / bmp.width, 800 / bmp.height, 1);
  const w = Math.max(1, Math.round(bmp.width * scale)), h = Math.max(1, Math.round(bmp.height * scale));
  const c = new OffscreenCanvas(w, h);
  c.getContext('2d')!.drawImage(bmp, 0, 0, w, h);
  return asDataURL(await c.convertToBlob({ type: 'image/jpeg', quality: 0.85 }));
}

/** The account a new collection starts in, when no account holds cards yet. */
const cardsAccount = (plan: finance.Plan): finance.Account => {
  const taken = new Set((plan.accounts || []).map((a) => a.id));
  let id = 'pokemon-cards';
  for (let i = 2; taken.has(id); i++) id = `pokemon-cards-${i}`;
  return { id, name: 'Pokémon cards', kind: 'collectible', balance: 0 };
};

export function CardForm(props: EditProps) {
  const { plan, id } = props;
  const c = (plan.collection || []).find((x) => x.id === id);
  const [asked] = useState(takeAccount);
  const holding = (plan.accounts || []).filter((a) => a.kind === 'collectible' && (a.id === asked || (plan.collection || []).some((x) => x.account === a.id)));
  const [name, setName] = useState(c?.name || '');
  const [set, setSet] = useState(c?.set || '');
  const [number, setNumber] = useState(c?.number || '');
  const [grade, setGrade] = useState(c?.grade || '');
  const [count, setCount] = useState(String(c?.count || 1));
  const [paid, setPaid] = useState(money2(c?.paid));
  const [paidOn, setPaidOn] = useState(c?.paidOn || (c ? '' : todayISO()));
  const [price, setPrice] = useState(money2(c?.price));
  const [typed, setTyped] = useState(!!c?.typed);
  const [account, setAccount] = useState(c?.account || holding.find((a) => a.id === asked)?.id || holding[0]?.id || '');
  const [picture, setPicture] = useState(c?.picture || '');
  const [shown, setShown] = useState('');
  const [reading, setReading] = useState('');
  const { busy, keep, touched, watch } = useSaving(props);
  const [problem, setProblem] = useState('');
  useEffect(() => {
    if (!picture || !props.cardPictures) { setShown(''); return; }
    let live = true;
    props.cardPictures.read(picture).then((u) => { if (live) setShown(u); }, () => {});
    return () => { live = false; };
  }, [picture]);
  // A photo picked here: made small on this device, then kept by the computer, which gives its name.
  const pickPhoto = async (e: Event) => {
    const f = (e.target as HTMLInputElement).files?.[0];
    if (!f || !props.cardPictures) return;
    setReading('Keeping the photo…');
    try { setPicture(await props.cardPictures.save(await shrinkPhoto(f))); setReading(''); } catch (err) { setReading(`The photo wasn't kept: ${(err as Error)?.message || err}`); }
  };
  const submit = (e: Event) => {
    e.preventDefault();
    const n = Math.round(num(count));
    const wrong = !name.trim() ? 'Give it a name: what is on the card.' : !(n >= 1) ? 'How many: 1 or more.' : num(paid) < 0 || num(price) < 0 ? 'A price is nothing or more.' : '';
    setProblem(wrong);
    if (wrong) return;
    const fresh = !account ? cardsAccount(plan) : null;
    const worth = num(price);
    const next: finance.Collected = {
      ...(c || { id: '' }), account: fresh?.id || account, name: name.trim(), set: set.trim() || undefined, number: number.trim() || undefined, grade: grade.trim() || undefined,
      count: n > 1 ? n : undefined, paid: num(paid) || undefined, paidOn: paidOn || undefined, price: worth || undefined, typed: typed || undefined, picture: picture || undefined,
      // A price changed here is set today.
      priceOn: worth !== (c?.price || 0) ? todayISO() : c?.priceOn || (worth ? todayISO() : undefined),
    };
    const collection = (plan.collection || []).slice();
    const at = collection.findIndex((x) => x.id === c?.id);
    if (at >= 0) collection[at] = next; else collection.push(next);
    keep({ ...plan, accounts: fresh ? [...(plan.accounts || []), fresh] : plan.accounts, collection });
  };
  const remove = () => keep({ ...plan, collection: (plan.collection || []).filter((x) => x.id !== c?.id) });
  return (
    <form class="finform" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">{c ? c.name : 'Add a card'}</h2></div>
      <p class="formsub muted">{holding.length ? 'Its worth counts in your net worth, in the account it is kept in.' : 'Your cards are kept in a new account, Pokémon cards, worth what they are: it counts in your net worth.'}</p>
      <div class="formgrid">
        <Field label="Name" wide><input value={name} onInput={input(setName)} placeholder="As it says on the card" /></Field>
        <Field label="Set (optional)"><input value={set} onInput={input(setSet)} placeholder="Base Set" /></Field>
        <Field label="Number (optional)"><input value={number} onInput={input(setNumber)} placeholder="4/102" /></Field>
        <Field label="Condition or grade (optional)"><input value={grade} onInput={input(setGrade)} placeholder="Near mint, or Graded 9" /></Field>
        <Field label="How many"><input inputmode="numeric" value={count} onInput={input(setCount)} /></Field>
        <MoneyField label="Paid, each (optional)" value={paid} set={setPaid} hint="45.00" />
        <Field label="Paid on (optional)"><input type="date" value={paidOn} onInput={input(setPaidOn)} /></Field>
        <MoneyField label="Worth now, each" value={price} set={setPrice} hint="182.40" />
        {holding.length > 1 && <Field label="Kept in"><select value={account} onChange={(e) => setAccount((e.target as HTMLSelectElement).value)}>{holding.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}</select></Field>}
      </div>
      <label class="fcheckbox"><input type="checkbox" checked={typed} onClick={tick(setTyped)} /> Keep this price: never look it up (a graded card the price service doesn't list)</label>
      {props.cardPictures && <div class="fx-cardphoto">
        {shown ? <img class="fx-cardpic" src={shown} alt="" /> : <span class="fx-cardpic" aria-hidden="true"><svg viewBox="0 0 24 24"><rect x="4" y="3" width="16" height="18" rx="2" /><circle cx="12" cy="11" r="3.5" /></svg></span>}
        <label class="btn">{picture ? 'Another photo' : 'Use my own photo'}<input type="file" accept="image/*" class="sr" onChange={pickPhoto} /></label>
        {picture && <button type="button" class="small" onClick={() => setPicture('')}>No photo</button>}
        {reading && <span class="muted" role="status">{reading}</span>}
      </div>}
      <Actions busy={busy} exists={!!c} remove={remove} close={props.close} problem={problem} touched={touched} />
    </form>
  );
}
