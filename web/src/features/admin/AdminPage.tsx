import { useState } from 'react'
import { Button, ErrorMessage } from '../../components/form'
import { PageTitle } from '../../components/PageTitle'
import { Table } from '../../components/table'
import { useStartScenario, useStatus, type Scenario } from './api'

const NAMES: Record<Scenario, string> = {
  crash: 'Crash',
  pump: 'Pump',
  calm: 'Calm',
}

const PANEL = 'rounded-lg border border-line bg-panel p-4'

export function AdminPage() {
  const status = useStatus()
  const start = useStartScenario()
  const [confirming, setConfirming] = useState(false)
  const running = status.data?.running
  const blocked = !status.isSuccess || Boolean(running) || start.isPending

  const run = (scenario: Scenario) => {
    setConfirming(false)
    start.mutate(scenario)
  }
  return (
    <div className="mx-auto mt-6 max-w-3xl space-y-4">
      <PageTitle>Simulation control</PageTitle>
      <section aria-label="Scenarios" className={`${PANEL} space-y-4`}>
        <p className="text-sm text-muted">
          A crash moves all prices down 15% in one minute, and a pump moves them up 15%. Calm makes them almost stand
          still for five minutes. Everybody on the site is affected.
        </p>
        {confirming ? (
          <div className="flex flex-wrap items-center gap-3">
            <p>Traders can lose their positions. Really start a crash?</p>
            <Button
              type="button"
              disabled={blocked}
              onClick={() => {
                run('crash')
              }}
            >
              Yes, crash the market
            </Button>
            <button
              type="button"
              onClick={() => {
                setConfirming(false)
              }}
            >
              Cancel
            </button>
          </div>
        ) : (
          <div className="flex gap-3">
            {(['crash', 'pump', 'calm'] as const).map((scenario) => (
              <Button
                key={scenario}
                type="button"
                disabled={blocked}
                onClick={() => {
                  if (scenario === 'crash') setConfirming(true)
                  else run(scenario)
                }}
              >
                {NAMES[scenario]}
              </Button>
            ))}
          </div>
        )}
        <ErrorMessage error={start.error?.message ?? status.error?.message} />
        {status.isSuccess && !running && <p>Nothing special is happening.</p>}
        {running && (
          <label className="block">
            {NAMES[running.scenario]}
            <progress className="mt-1 block w-full" value={running.elapsed_seconds} max={running.total_seconds} />
          </label>
        )}
      </section>
      {status.data && (
        <>
          <section aria-label="Bots" className={PANEL}>
            <h2 className="mb-2 font-medium">Requests from the bots since the simulator started</h2>
            <dl className="flex gap-8">
              {Object.entries({
                'Market maker': status.data.bot_requests.maker,
                'Noise trader': status.data.bot_requests.noise,
              }).map(([bot, count]) => (
                <div key={bot}>
                  <dt className="text-sm text-muted">{bot}</dt>
                  <dd className="tabular-nums">{count.toLocaleString('en-US')}</dd>
                </div>
              ))}
            </dl>
          </section>
          <section aria-label="Latest scenarios" className={PANEL}>
            <h2 className="mb-2 font-medium">Latest scenarios</h2>
            {status.data.actions.length === 0 ? (
              <p className="text-muted">None yet.</p>
            ) : (
              <Table columns={['Time', 'Scenario', 'Admin']}>
                {status.data.actions.map((a) => (
                  <tr key={a.id}>
                    <td>{new Date(a.created_at).toLocaleString()}</td>
                    <td>{NAMES[a.action]}</td>
                    <td>{a.admin_id}</td>
                  </tr>
                ))}
              </Table>
            )}
          </section>
        </>
      )}
    </div>
  )
}
