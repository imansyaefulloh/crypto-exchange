import { PageTitle } from '../../components/PageTitle'
import { BalancePanel } from './BalancePanel'
import { DepositForm } from './DepositForm'
import { History } from './History'
import { OpenPositions } from './OpenPositions'
import { Panel } from './Panel'

export function WalletPage() {
  return (
    <div className="mx-auto mt-6 max-w-5xl space-y-4 sm:space-y-6">
      <PageTitle className="text-2xl font-semibold">Wallet</PageTitle>
      <div className="grid gap-4 sm:gap-6 lg:grid-cols-[3fr_2fr]">
        <BalancePanel />
        <Panel title="Deposit">
          <DepositForm />
        </Panel>
      </div>
      <OpenPositions />
      <History />
    </div>
  )
}
