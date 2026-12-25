import { SECTIONS, languages, names } from '../tidy/words';

// Each by the code a file's tracks carry; the engine knows its other codes (internal/media/languages.go).
const tracks = ['eng', 'ara', 'chi', 'dan', 'dut', 'fin', 'fre', 'ger', 'gre', 'heb', 'hin', 'ita', 'jpn', 'kor', 'nor', 'pol', 'por', 'rus', 'spa', 'swe', 'tur', 'ukr'];
// The ones Paperless comes with; it stops at one it doesn't have.
const papers = ['eng', 'fra', 'deu', 'ita', 'spa'];
// ProtonVPN's countries with servers for torrents, as Gluetun writes them: it won't start when it knows none of those given.
const countries = 'Albania,Algeria,Angola,Argentina,Australia,Austria,Azerbaijan,Bangladesh,Belarus,Belgium,Brazil,Bulgaria,Cambodia,Canada,Chad,Chile,Colombia,Comoros,Costa Rica,Croatia,Cyprus,Czech Republic,Denmark,Ecuador,Egypt,El Salvador,Estonia,Finland,France,Germany,Greece,Hong Kong,Hungary,Iceland,India,Indonesia,Ireland,Israel,Italy,Japan,Jordan,Kazakhstan,Kenya,Korea,Latvia,Lithuania,Luxembourg,Malaysia,Malta,Mauritania,Mauritius,Mexico,Montenegro,Morocco,Mozambique,Nepal,Netherlands,New Zealand,Pakistan,Peru,Philippines,Poland,Portugal,Puerto Rico,Qatar,Romania,Rwanda,Senegal,Serbia,Singapore,Slovakia,Slovenia,Somalia,South Africa,South Sudan,Spain,Sri Lanka,Sweden,Switzerland,Syrian Arab Republic,Taiwan,Thailand,Togo,Tunisia,Turkey,Ukraine,United Arab Emirates,United Kingdom,United States,Uzbekistan,Venezuela,Vietnam'.split(',');

/** A setting that is a list of known things: what to offer, how one is shown, what parts them in .env, and whether one must stay. */
interface Pick { offer: string[]; name: (v: string) => string; by: string; split: RegExp; one: string; empty?: string; last?: string }
const picks: Record<string, Pick> = {
  TIDY_KEEP_LANGUAGES: { offer: tracks, name: languages, by: ',', split: /[\s,;]+/, one: 'a language', last: 'eng' },
  PAPERLESS_OCR_LANGUAGE: { offer: papers, name: languages, by: '+', split: /[\s,;+]+/, one: 'a language', last: 'eng' },
  PROTONVPN_SERVER_COUNTRIES: { offer: countries, name: (v) => v, by: ',', split: /[,;]+/, one: 'a country', empty: 'Any country' },
  TIDY_HIDDEN: { offer: [...SECTIONS], name: (v) => names[v] || v, by: ',', split: /[\s,;]+/, one: 'a library', empty: 'None' },
};
/** Whether a setting is picked from a list, several at a time. */
export const isPicked = (key: string): boolean => key in picks;

/** What a setting holds, each once and as the list writes it: "English, fr" is eng and fre. One the list doesn't know stays as typed, to be seen and taken out. */
export function picked(key: string, value: string): string[] {
  const p = picks[key]!;
  const same = new Map(p.offer.map((c) => [p.name(c).toLowerCase(), c]));
  return [...new Set((value || p.last || '').split(p.split).map((w) => w.trim()).filter(Boolean).map((w) => same.get(p.name(w).toLowerCase()) || w))];
}

/** Several from a list: each by name, taken away with its ×, one more from the list. Where one is needed, the last stays. */
export function Picked({ id, value, label, disabled, edit }: { id: string; value: string; label: string; disabled?: boolean; edit: (v: string) => void }) {
  const p = picks[id]!;
  const list = picked(id, value);
  return (
    <div class="langpick" role="group" aria-label={label}>
      {!list.length && <span class="muted">{p.empty}</span>}
      {list.map((c) => (
        <span class="langchip" key={c}>{p.name(c)}
          {!disabled && (list.length > 1 || !p.last) && <button type="button" aria-label={`Take ${p.name(c)} out`} onClick={() => edit(list.filter((x) => x !== c).join(p.by))}>×</button>}
        </span>
      ))}
      {!disabled && <select aria-label={`Add ${p.one}`} value="" onChange={(e) => { if (e.currentTarget.value) edit([...list, e.currentTarget.value].join(p.by)); e.currentTarget.value = ''; }}>
        <option value="">Add…</option>
        {p.offer.filter((c) => !list.includes(c)).map((c) => <option key={c} value={c}>{p.name(c)}</option>)}
      </select>}
    </div>
  );
}
