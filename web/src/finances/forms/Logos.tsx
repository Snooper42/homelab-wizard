import { useState } from 'preact/hooks';
import { brandOf, Mark, ownKey, payeeBrand, Who } from '../Mark';
import { allPayments } from '../money';
import { siteFor } from '../sites';
import { brands } from '../logos';
import { Actions, type EditProps, hostOf, input, keptLogo, useSaving } from './shared';

export function LogosForm(props: EditProps) {
  const { plan, ledger, fetchLogo } = props;
  const { busy, keep, touched, watch } = useSaving(props);
  type Who = { key: string; name: string; brand?: string; site: string };
  const rows: Who[] = (() => {
    const seen = new Map<string, Who>();
    const add = (brand: string | undefined, name: string, always: boolean) => {
      const k = ownKey(brand, name), b = brand ? brands[brand] : undefined;
      if (!name.trim() || seen.has(k) || plan.logos?.[k] || (b && !b.letters) || (!b && !always)) return;
      seen.set(k, { key: k, name: b ? b.name : name.trim(), brand: b ? brand : undefined, site: siteFor(brand, name) });
    };
    // Accounts at a bank or a broker (their kind's icon until then), payments of a brand, and every payee.
    for (const a of plan.accounts || []) if (!['home', 'car', 'collectible', 'other'].includes(a.kind)) add(brandOf(a.institution, a.name, a.kind), a.name, true);
    for (const x of allPayments(plan)) add(brandOf(x.institution, x.name, x.kind), x.name, false);
    for (const q of ledger?.transactions || []) if (!q.to && q.payee && q.institution !== 'none') add(payeeBrand(q.institution, q.payee), q.payee, true);
    return [...seen.values()].sort((a, b) => (!a.site === !b.site ? a.name.localeCompare(b.name) : a.site ? -1 : 1));
  })();
  const [sites, setSites] = useState<Record<string, string>>({});
  const [got, setGot] = useState<Record<string, { img: string; from: string }>>({});
  const [wrong, setWrong] = useState<Record<string, string>>({});
  const [getting, setGetting] = useState<string[]>([]);
  const siteOf = (r: Who) => sites[r.key] ?? r.site;
  const get = async (r: Who) => {
    if (!fetchLogo || !siteOf(r).trim()) return;
    setGetting((g) => [...g, r.key]);
    try {
      const l = await fetchLogo(siteOf(r));
      const img = await keptLogo(l.image);
      setGot((g) => ({ ...g, [r.key]: { img, from: hostOf(l.from) } }));
      setWrong(({ [r.key]: _, ...rest }) => rest);
    } catch (e) { setWrong((w) => ({ ...w, [r.key]: String((e as Error)?.message || e) })); }
    setGetting((g) => g.filter((k) => k !== r.key));
  };
  // All at once: one website after another, each said as it comes.
  const getAll = async () => { for (const r of rows) if (siteOf(r).trim() && !got[r.key]) await get(r); };
  const ready = rows.filter((r) => siteOf(r).trim() && !got[r.key]).length;
  const submit = (e: Event) => {
    e.preventDefault();
    const add = Object.fromEntries(Object.entries(got).map(([k, v]) => [k, v.img]));
    if (!Object.keys(add).length) { props.close(); return; }
    keep({ ...plan, logos: { ...(plan.logos || {}), ...add } });
  };
  return (
    <form class="finform finlogos" onSubmit={submit} {...watch}>
      <div class="formhead"><h2 id="finSheetTitle">Logos</h2></div>
      <p class="formsub muted"><strong>Get the real logo</strong> asks that company's website for its icon, only when you click.</p>
      {fetchLogo && ready > 1 && <p><button type="button" class="small" disabled={getting.length > 0} onClick={getAll}>{getting.length ? 'Getting the logos…' : `Get them all (${ready})`}</button></p>}
      <ul class="logolist">
        {rows.map((r) => {
          const g = got[r.key], busyRow = getting.includes(r.key);
          return <li key={r.key}>
            <Mark brand={r.brand} name={r.name} img={g?.img} auto={!r.brand} />
            <span class="grow"><strong>{r.name}</strong>
              {g ? <small class="muted">From {g.from}</small> : wrong[r.key] ? <small class="bad">{wrong[r.key]}</small> : !siteOf(r).trim() ? <small class="muted">Type its website to get its logo</small> : null}</span>
            {fetchLogo && <input value={siteOf(r)} onInput={(e) => setSites((s) => ({ ...s, [r.key]: (e.target as HTMLInputElement).value }))} placeholder="company.com" aria-label={`${r.name}'s website`} spellcheck={false} autocapitalize="off" />}
            {fetchLogo && (g
              ? <button type="button" class="small" onClick={() => setGot(({ [r.key]: _, ...rest }) => rest)}>Undo</button>
              : <button type="button" class="small" disabled={busyRow || !siteOf(r).trim()} aria-label={`Get ${r.name}'s real logo`} onClick={() => get(r)}>{busyRow ? 'Getting…' : 'Get'}</button>)}
          </li>;
        })}
      </ul>
      {!rows.length && <p class="muted">Every payee and account has a logo already.</p>}
      <Actions busy={busy} exists={false} remove={() => {}} close={props.close} touched={touched || Object.keys(got).length > 0} />
    </form>
  );
}
