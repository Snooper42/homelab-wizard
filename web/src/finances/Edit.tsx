// The sheet Finances' forms open in: one form per file in ./forms, and what they share in ./forms/shared.tsx.
import { useState } from 'preact/hooks';
import { render } from '../parts/guard';
import { Sheet } from '../parts/Sheet';
import { AccountForm } from './forms/Account';
import { BalancesForm } from './forms/Balances';
import { BudgetsForm } from './forms/Budgets';
import { CardForm } from './forms/Card';
import { CategoriesForm } from './forms/Categories';
import { ConnectForm } from './forms/Connect';
import { GoalForm } from './forms/Goal';
import { ImportForm } from './forms/Import';
import { LogosForm } from './forms/Logos';
import { PaymentForm } from './forms/Payment';
import { PersonForm } from './forms/Person';
import { ApplePayForm } from './forms/ApplePay';
import { ScoreForm } from './forms/Score';
import { EventForm } from './forms/Event';
import { RulesForm } from './forms/Rules';
import { TransactionForm } from './forms/Transaction';
import { WhatIfForm } from './forms/WhatIf';
import { type BankOps, type EditProps, type What, Refused, startOn, startWith } from './forms/shared';

export { startOn };
export type { What, EditProps, BankOps };

/** A transaction's form; Add again turns one kept into a new one like it, in place. */
function Transact(edit: EditProps) {
  const [copy, setCopy] = useState(false);
  return <TransactionForm key={copy ? 'copy' : 'kept'} {...edit} id={copy ? undefined : edit.id} again={(t) => { startWith(t); setCopy(true); }} />;
}

const none = { n: 0, say: '' };
function FinanceSheet({ edit }: { edit: EditProps | null }) {
  return (
    <Sheet id="finSheet" titleId="finSheetTitle" x>
     <Refused.Provider value={edit?.refused || none}>
      {edit?.what === 'payment' && <PaymentForm key={'p' + edit.n} {...edit} />}
      {edit?.what === 'account' && <AccountForm key={'a' + edit.n} {...edit} />}
      {edit?.what === 'person' && <PersonForm key={'e' + edit.n} {...edit} />}
      {edit?.what === 'balances' && <BalancesForm key={'b' + edit.n} {...edit} />}
      {edit?.what === 'transaction' && <Transact key={'t' + edit.n} {...edit} />}
      {edit?.what === 'categories' && <CategoriesForm key={'c' + edit.n} {...edit} />}
      {edit?.what === 'budgets' && <BudgetsForm key={'g' + edit.n} {...edit} />}
      {(edit?.what === 'import' || edit?.what === 'bank') && <ImportForm key={'i' + edit.n} {...edit} />}
      {edit?.what === 'connect' && edit.link && <ConnectForm key={'h' + edit.n} plan={edit.plan} link={edit.link} host={edit.bank} save={edit.save} sync={edit.sync!} close={edit.close} />}
      {edit?.what === 'logos' && <LogosForm key={'l' + edit.n} {...edit} />}
      {edit?.what === 'rules' && <RulesForm key={'r' + edit.n} {...edit} />}
      {edit?.what === 'applepay' && <ApplePayForm key={'y' + edit.n} {...edit} />}
      {edit?.what === 'goal' && <GoalForm key={'o' + edit.n} {...edit} />}
      {edit?.what === 'card' && <CardForm key={'k' + edit.n} {...edit} />}
      {edit?.what === 'score' && <ScoreForm key={'s' + edit.n} {...edit} />}
      {edit?.what === 'event' && <EventForm key={'v' + edit.n} {...edit} />}
      {edit?.what === 'whatif' && <WhatIfForm key={'w' + edit.n} {...edit} />}
      {!edit && <h2 id="finSheetTitle">Finances</h2>}
     </Refused.Provider>
    </Sheet>
  );
}

/** Draws the sheet with a form in it (closed, or for null, empty). */
export function mountFinanceSheet(el: Element, edit: EditProps | null) { render(<FinanceSheet edit={edit} />, el); }
