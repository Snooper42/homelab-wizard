import { answer, type Asked } from '../ask';
import { dayShort, plural } from '../money';
import { Amount } from '../ui/Amount';

/** The answer to what was asked in the search, over the transactions it found: one figure, and what it is of. */
export function AnswerLine({ a, txs, amount, today, name, open }: { a: Asked; txs: finance.Transaction[]; amount: (t: finance.Transaction) => number; today: string; name: (t: finance.Transaction) => string; open?: (id: string) => void }) {
  const got = answer(txs, amount, a, today);
  const about = [a.category && `on ${a.category}`, a.words && `at “${a.words}”`, a.when].filter(Boolean).join(' ');
  const figure = (n: number) => <Amount value={Math.abs(n)} form="full" />;
  const monthly = got.monthly ? <>{figure(got.monthly)} a month</> : null;
  const top = got.biggest;
  let main: preact.ComponentChildren, sub: preact.ComponentChildren = null;
  if (!got.n || !top) main = <strong>None</strong>;
  else if (a.want === 'biggest') {
    main = <strong>{figure(amount(top))}</strong>;
    const what = `${name(top)}, ${dayShort(top.date)}`;
    sub = open ? <button type="button" class="linkbtn" onClick={() => open(top.id)}>{what}</button> : what;
  } else if (a.want === 'often') {
    main = <strong>{plural(got.n, 'time')}</strong>;
    sub = <>{got.every && got.every > 1 ? `about every ${got.every} days · ` : ''}{figure(got.total / got.n)} each</>;
  } else if (a.want === 'average' && monthly) { main = <strong>{monthly}</strong>; sub = <>{figure(got.total)} in all</>; } else {
    main = <strong>{figure(got.total)}{got.total > 0 ? ' in' : ''}</strong>;
    sub = <>{plural(got.n, 'transaction')}{monthly && <> · {monthly}</>}</>;
  }
  return <p class="fx-answer" role="status">{main}{about && <span>{about}</span>}{sub && <span class="fx-sub">{sub}</span>}</p>;
}
