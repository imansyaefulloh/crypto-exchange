import { TextField } from '../../components/form'

export interface Triggers {
  take_profit: string
  stop_loss: string
}

export const NO_TRIGGERS: Triggers = { take_profit: '', stop_loss: '' }

export function TriggerFields({ value, onChange }: { value: Triggers; onChange: (value: Triggers) => void }) {
  const field = (name: keyof Triggers, label: string) => (
    <TextField
      label={label}
      inputMode="decimal"
      autoComplete="off"
      value={value[name]}
      onChange={(e) => {
        onChange({ ...value, [name]: e.target.value })
      }}
    />
  )
  return (
    <div className="grid grid-cols-2 gap-3">
      {field('take_profit', 'Take-profit price')}
      {field('stop_loss', 'Stop-loss price')}
    </div>
  )
}

/** A long position is liquidated on the way down, before the stop-loss. */
export function StopLossWarning({ liquidation }: { liquidation: string | null }) {
  if (!liquidation) return null
  return (
    <p role="status" className="text-sell">
      This position would be liquidated at about {liquidation}, so this stop-loss would never trigger.
    </p>
  )
}
