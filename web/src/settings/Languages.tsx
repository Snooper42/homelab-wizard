import { languages } from '../tidy/words';

// Each by the code a file's tracks carry; the engine knows its other codes (internal/media/languages.go).
const known = ['eng', 'ara', 'chi', 'dan', 'dut', 'fin', 'fre', 'ger', 'gre', 'heb', 'hin', 'ita', 'jpn', 'kor', 'nor', 'pol', 'por', 'rus', 'spa', 'swe', 'tur', 'ukr'];
const same: Record<string, string> = Object.fromEntries(known.map((c) => [languages(c).toLowerCase(), c]));

/** The languages kept as they are written in .env, each once: "English, fr" is eng and fre. */
export const kept = (value: string): string[] => [...new Set((value || 'eng').split(/[\s,;]+/).filter(Boolean).map((w) => same[languages(w).toLowerCase()] || w.toLowerCase()))];

/** Languages to keep: each by name, taken away with its ×, one more from the list. The last one stays: with none, nothing would be kept. */
export function Languages({ value, label, disabled, edit }: { value: string; label: string; disabled?: boolean; edit: (v: string) => void }) {
  const list = kept(value);
  return (
    <div class="langpick" role="group" aria-label={label}>
      {list.map((c) => (
        <span class="langchip" key={c}>{languages(c)}
          {!disabled && list.length > 1 && <button type="button" aria-label={`Take ${languages(c)} out`} onClick={() => edit(list.filter((x) => x !== c).join(','))}>×</button>}
        </span>
      ))}
      {!disabled && <select aria-label="Add a language" value="" onChange={(e) => { if (e.currentTarget.value) edit([...list, e.currentTarget.value].join(',')); e.currentTarget.value = ''; }}>
        <option value="">Add…</option>
        {known.filter((c) => !list.includes(c)).map((c) => <option key={c} value={c}>{languages(c)}</option>)}
      </select>}
    </div>
  );
}
