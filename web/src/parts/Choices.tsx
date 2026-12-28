// One answer of a few that each need a word of explanation: a list, the chosen one checked. A choice of short words alone
// is a Segmented.
import { Icon } from '../Icon';

export interface Choice {
  value: string;
  label: string;
  detail?: string;
}

export function Choices({ label, value, options, pick }: { label: string; value: string; options: Choice[]; pick: (value: string) => void }) {
  return (
    <div class="choices" role="radiogroup" aria-label={label}>
      {options.map((o) => (
        <button key={o.value} type="button" role="radio" aria-checked={o.value === value} onClick={() => pick(o.value)}>
          <span class="choicewords"><span class="choicename">{o.label}</span>{o.detail && <span class="choicedetail">{o.detail}</span>}</span>
          <Icon name="check" />
        </button>
      ))}
    </div>
  );
}
