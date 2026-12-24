import { useState } from 'react'
import { Link } from 'react-router'
import { Dialog } from '../../components/Dialog'
import { ErrorMessage } from '../../components/form'
import { useSession } from '../auth/useSession'
import { NAMES, useRunning, useStartScenario, type Running, type Scenario } from './api'

const CHOICES: { scenario: Scenario; sign: string; color: string; text: string }[] = [
  { scenario: 'pump', sign: '▲', color: 'text-buy', text: 'All prices rise by 15% in one minute.' },
  { scenario: 'crash', sign: '▼', color: 'text-sell', text: 'All prices fall by 15% in one minute.' },
  { scenario: 'calm', sign: '▬', color: 'text-muted', text: 'All prices almost stand still for five minutes.' },
]

const timeLeft = ({ elapsed_seconds, total_seconds }: Running) => {
  const seconds = Math.max(0, total_seconds - elapsed_seconds)
  return `${String(Math.floor(seconds / 60))}:${String(seconds % 60).padStart(2, '0')}`
}

/** A button that lets every user pump, dump, or calm the market, and shows when somebody does. */
export function MoveMarket() {
  const [open, setOpen] = useState(false)
  const loggedIn = Boolean(useSession().data)
  const status = useRunning(loggedIn)
  const running = status.data?.running
  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        className={`rounded border px-2.5 py-1 font-medium xl:py-0 tabular-nums hover:border-accent ${running ? 'border-accent text-accent' : 'border-line'}`}
        onClick={() => {
          setOpen(true)
        }}
      >
        {running ? `${NAMES[running.scenario]} ${timeLeft(running)}` : 'Move the market'}
      </button>
      {open && (
        <Dialog
          title="Move the market"
          onClose={() => {
            setOpen(false)
          }}
        >
          <p className="leading-relaxed">
            Everybody trades in the same market, so this moves the prices for all users. It can liquidate positions,
            also yours.
          </p>
          {loggedIn ? (
            <Choices
              running={running}
              known={status.isSuccess}
              problem={status.error?.message}
              onStarted={() => {
                setOpen(false)
              }}
            />
          ) : (
            <p>
              <Link to="/login" className="text-accent underline">
                Log in
              </Link>{' '}
              to try it.
            </p>
          )}
        </Dialog>
      )}
    </>
  )
}

interface ChoicesProps {
  running: Running | null | undefined
  known: boolean
  problem: string | undefined
  onStarted: () => void
}

function Choices({ running, known, problem, onStarted }: ChoicesProps) {
  const start = useStartScenario()
  return (
    <>
      <div className="space-y-2">
        {CHOICES.map(({ scenario, sign, color, text }) => (
          <button
            key={scenario}
            type="button"
            disabled={!known || Boolean(running) || start.isPending}
            className="flex w-full items-center gap-3 rounded-md border border-line bg-surface p-3 text-left enabled:hover:border-accent disabled:cursor-not-allowed disabled:opacity-60"
            onClick={() => {
              start.mutate(scenario, { onSuccess: onStarted })
            }}
          >
            <span aria-hidden="true" className={`text-lg ${color}`}>
              {sign}
            </span>
            <span>
              <span className="block font-semibold">{NAMES[scenario]}</span>
              <span className="text-muted">{text}</span>
            </span>
          </button>
        ))}
      </div>
      <ErrorMessage error={start.error?.message ?? problem} />
      {running && (
        <div>
          <label className="block">
            {NAMES[running.scenario]}
            <progress className="mt-1 block w-full" value={running.elapsed_seconds} max={running.total_seconds} />
          </label>
          <p className="text-xs text-muted">Only one can run at a time. The next one can start in {timeLeft(running)}.</p>
        </div>
      )}
    </>
  )
}
