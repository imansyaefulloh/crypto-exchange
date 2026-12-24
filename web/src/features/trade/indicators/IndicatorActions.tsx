import { useState } from 'react'
import { titleOf, type Indicator } from './catalog'
import { IndicatorSettings } from './IndicatorSettings'

interface Props {
  indicator: Indicator
  indicators: Indicator[]
  onChange: (indicators: Indicator[]) => void
}

const ICONS = {
  // Two sliders, an eye, the same eye with a line through it, and a cross.
  Settings: 'M2 5h3M9 5h5M2 11h5M11 11h3M7 3a2 2 0 100 4 2 2 0 000-4zM9 9a2 2 0 100 4 2 2 0 000-4z',
  Hide: 'M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8zM8 6a2 2 0 100 4 2 2 0 000-4z',
  Show: 'M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8zM3 13 13 3',
  Remove: 'M4 4l8 8M12 4l-8 8',
}

/** The buttons for one indicator, in the list and on the chart. */
export function IndicatorActions({ indicator, indicators, onChange }: Props) {
  const [editing, setEditing] = useState(false)
  const replace = (next: Indicator) => { onChange(indicators.map((i) => (i.id === indicator.id ? next : i))) }
  const button = (name: keyof typeof ICONS, onClick: () => void) => (
    <button type="button" aria-label={`${name === 'Settings' ? 'Settings of' : name} ${titleOf(indicator)}`} title={name} className="grid size-6 place-items-center rounded text-muted hover:bg-line hover:text-slate-100" onClick={onClick}>
      <svg aria-hidden="true" viewBox="0 0 16 16" className="size-4 fill-none stroke-current" strokeWidth="1.2">
        <path d={ICONS[name]} />
      </svg>
    </button>
  )
  return (
    <>
      {button('Settings', () => { setEditing(true) })}
      {button(indicator.hidden ? 'Show' : 'Hide', () => { replace({ ...indicator, hidden: !indicator.hidden }) })}
      {button('Remove', () => { onChange(indicators.filter((i) => i.id !== indicator.id)) })}
      {editing && (
        <IndicatorSettings
          indicator={indicator}
          onSave={(next) => {
            replace(next)
            setEditing(false)
          }}
          onClose={() => { setEditing(false) }}
        />
      )}
    </>
  )
}
