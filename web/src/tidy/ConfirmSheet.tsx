import { useEffect, useState } from 'preact/hooks';
import { errorText } from '../core';
import { Sheet } from '../parts/Sheet';
import { OnHost } from './shared';
import type { TidyChoice, TidyConfirm, TidyField } from './types';

/** The question before a step that changes something, in a sheet. */
export function ConfirmSheet({ c, close }: { c: TidyConfirm | null; close: () => void }) {
  const [sure, setSure] = useState(false);
  // What's typed belongs to the question it was typed for: a new question starts empty at once, with no effect after
  // the sheet shows that could wipe what was already typed (a busy machine ran it after the first keys, and File it stayed grey).
  const [entry, setEntry] = useState<{ c: TidyConfirm | null; v: Record<string, string> }>({ c: null, v: {} });
  const typed: Record<string, string> = { ...(c?.start || {}), ...(entry.c === c ? entry.v : {}) };
  const type = (key: string, v: string) => setEntry((e) => ({ c, v: { ...(e.c === c ? e.v : {}), [key]: v } }));
  useEffect(() => setSure(false), [c]);
  // What Look it up found belongs to its question and to what was typed: typing again asks to look again.
  const [found, setFound] = useState<{ c: TidyConfirm | null; list?: TidyChoice[]; busy?: boolean; error?: string; picked?: string } | null>(null);
  const look = found?.c === c ? found : null;
  const val = (f: TidyField) => (typed[f.key] || '').trim();
  const ready = (c?.fields || []).every((f) => (f.optional || val(f)) && (!f.number || /^\d{0,4}$/.test(val(f))));
  const values = () => Object.fromEntries((c?.fields || []).map((f) => [f.key, val(f)]));
  // What Look it up waits for: the box it looks up, or (with none named) every box the question needs.
  const canFind = !!c?.find && (c.find.needs ? !!(typed[c.find.needs] || '').trim() : ready);
  const find = () => {
    if (!c?.find || !canFind || look?.busy) return;
    const asked = c;
    setFound({ c: asked, busy: true });
    c.find.run(values()).then(
      (list) => setFound((f) => (f?.c === asked && f.busy ? { c: asked, list, picked: list.length === 1 ? list[0].id : asked.find?.best?.() || undefined } : f)),
      (e) => setFound((f) => (f?.c === asked && f.busy ? { c: asked, error: errorText(e) } : f)));
  };
  // What the folder's name already says is looked up as the sheet opens: often the pick is there to press.
  useEffect(() => { if (c?.start && c.find) find(); }, [c]);
  // The ticks and names belong to their question too.
  const [chosen, setChosen] = useState<{ c: TidyConfirm | null; off: string[]; name: Record<string, string> }>({ c: null, off: [], name: {} });
  const mine = chosen.c === c ? chosen : { c, off: [], name: {} };
  const rows = (c?.picks || []).flatMap((g) => g.rows), on = rows.filter((r) => !mine.off.includes(r.id));
  const flip = (ids: string[], tick: boolean) => setChosen({ ...mine, off: tick ? mine.off.filter((x) => !ids.includes(x)) : [...new Set([...mine.off, ...ids])] });
  const picked = () => on.map((r) => (r.choices ? `${r.id}=${mine.name[r.id] || r.choices[0].value}` : r.id));
  const alone = !!c?.onHost || !!c?.read;
  const typeAndForget = (key: string, v: string) => { type(key, v); if (look && (!c?.find?.needs || key === c.find.needs)) setFound(null); };
  return (
    <Sheet id="tidySheet" titleId="tidySheetTitle" onClose={close}>
      <h2 id="tidySheetTitle">{c?.title}</h2>
      {c?.lead && <p class="lead">{c.lead}</p>}
      {!!c?.steps?.length && <ol class="tidyplan">{c.steps.map((s) => <li key={s}>{s}</li>)}</ol>}
      {!!c?.groups?.length && (
        <div class="tidyplangroups" tabIndex={0} role="region" aria-label="What goes where">
          {c.groups.map((g) => (
            <section key={g.name}>
              <h3>{g.name}<span class="muted">{g.n}</span></h3>
              <ul>{g.rows.map((r, i) => <li key={i}><span title={r.name}>{r.name}</span><span class="muted" title={r.sub}>{r.sub}</span></li>)}</ul>
            </section>
          ))}
        </div>
      )}
      {!!c?.picks?.length && (
        <div class="tidyplangroups tidypicks" tabIndex={0} role="region" aria-label="What changes">
          {c.picks.map((g) => (
            <section key={g.name}>
              <h3>{alone ? g.name : <label><input type="checkbox" checked={g.rows.every((r) => !mine.off.includes(r.id))} onChange={(e) => flip(g.rows.map((r) => r.id), (e.target as HTMLInputElement).checked)} />{g.name}</label>}<span class="muted">{g.rows.length.toLocaleString()}</span></h3>
              <ul>{g.rows.map((r) => (
                <li key={r.id}>
                  <label title={r.name}>{!alone && <input type="checkbox" checked={!mine.off.includes(r.id)} onChange={(e) => flip([r.id], (e.target as HTMLInputElement).checked)} />}<span>{r.name}</span></label>
                  {r.choices && !alone
                    ? <select aria-label={`Name to keep for ${r.name}`} value={mine.name[r.id] || r.choices[0].value} onChange={(e) => setChosen({ ...mine, name: { ...mine.name, [r.id]: (e.target as HTMLSelectElement).value } })}>{r.choices.map((x) => <option key={x.value} value={x.value}>{x.label}</option>)}</select>
                    : <span class="muted" title={r.sub}>{r.sub}</span>}
                </li>
              ))}</ul>
            </section>
          ))}
        </div>
      )}
      {!!c?.keep?.length && <><p><strong>Kept either way:</strong></p><ul class="tidykeep">{c.keep.map((s) => <li key={s}>{s}</li>)}</ul></>}
      {!!c?.fields?.length && (
        <div class="tidyfields">
          {c.fields.map((f) => (
            <label key={f.key} class={'field' + (f.number ? ' tidynum' : '')}>{f.label}{f.optional && <span class="muted"> (if known)</span>}
              <input value={typed[f.key] || ''} inputMode={f.number ? 'numeric' : undefined} maxLength={f.number ? 4 : 200}
                onInput={(e) => typeAndForget(f.key, (e.target as HTMLInputElement).value)}
                onKeyDown={c.find ? (e) => { if (e.key === 'Enter') { e.preventDefault(); find(); } } : undefined} /></label>
          ))}
        </div>
      )}
      {c?.find && (
        <div class="tidyfind">
          <button class="small" disabled={!canFind || !!look?.busy} onClick={find}>{look?.busy ? 'Looking…' : look?.list || look?.error ? 'Look again' : c.find.label}</button>
          <div aria-live="polite">
            {look?.error && <p class="warn">{look.error}</p>}
            {look?.list && !look.list.length && <p class="muted">{c.find.none}</p>}
            {!!look?.list?.length && (
              <div class="tidyfound" role="radiogroup" aria-label={c.find.what}>
                {look.list.map((x) => (
                  <label key={x.id} class={'tidyfoundrow' + (look.picked === x.id ? ' on' : '')}>
                    <input type="radio" name="tidyfound" value={x.id} checked={look.picked === x.id} onChange={() => setFound({ ...look, picked: x.id })} />
                    <span><strong>{x.title}</strong>{x.sub && <span class="muted">{x.sub}</span>}</span>
                  </label>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
      <div class="actions">
        <button class="small" onClick={close}>{alone ? 'Close' : 'Cancel'}</button>
        {c?.onHost ? <OnHost what={c.action} /> : c?.read ? null : <button class={'primary small' + (c?.twice ? ' twice' : '') + (sure ? ' confirm' : '')} data-or={c?.twice ? (sure ? c.action : 'Sure?') : undefined} aria-label={c?.twice && sure ? `Click again: ${c.action.toLowerCase()}` : undefined} disabled={!ready || (!!c?.picks && !on.length) || (!!c?.find && !c.find.optional && !look?.picked)} onClick={() => {
          if (c?.twice && !sure) { setSure(true); return; }
          close();
          c?.go({ ...values(), ...(c.find ? { picked: look?.picked || '' } : {}) }, picked());
        }}>{c?.twice && sure ? 'Sure?' : c?.picks ? `${c.action} ${on.length.toLocaleString()}` : c?.action}</button>}
      </div>
    </Sheet>
  );
}
