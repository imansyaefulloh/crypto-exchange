import { useState } from 'react'
import { Dialog } from '../../../components/Dialog'
import { create, INDICATORS, MAX_INDICATORS, titleOf, type Indicator, type IndicatorKind } from './catalog'
import { IndicatorActions } from './IndicatorActions'

/** A button that opens the list of all indicators. */
export function IndicatorsButton({ indicators, onChange }: { indicators: Indicator[]; onChange: (indicators: Indicator[]) => void }) {
  const [open, setOpen] = useState(false)
  const full = indicators.length >= MAX_INDICATORS
  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        className="flex h-6 items-center gap-1 rounded px-1 text-muted hover:text-slate-100"
        onClick={() => { setOpen(true) }}
      >
        <svg aria-hidden="true" viewBox="0 0 20 20" className="size-5 shrink-0 fill-none stroke-current" strokeWidth="1.2">
          <path d="M3 3v14h14M5.5 13l3-5 3 3 5-7" />
        </svg>
        <span className="max-sm:sr-only">Indicators</span>
      </button>
      {open && (
        <Dialog title="Indicators" onClose={() => { setOpen(false) }}>
          <div className="-mx-2 max-h-[65vh] space-y-4 overflow-y-auto px-2">
            {indicators.length > 0 && (
              <section>
                <h3 className="mb-1 text-xs text-muted">On your chart</h3>
                <ul aria-label="On your chart">
                  {indicators.map((indicator) => (
                    <li key={indicator.id} className="flex items-center gap-1 py-1">
                      <span aria-hidden="true" className="mr-1 size-2.5 rounded-full" style={{ backgroundColor: indicator.colors.at(-1) }} />
                      <span className={`flex-1 ${indicator.hidden ? 'text-muted line-through' : ''}`}>{titleOf(indicator)}</span>
                      <IndicatorActions indicator={indicator} indicators={indicators} onChange={onChange} />
                    </li>
                  ))}
                </ul>
              </section>
            )}
            <section>
              <h3 className="mb-1 text-xs text-muted">{full ? `A chart can have up to ${String(MAX_INDICATORS)} indicators. Remove one to add another.` : 'Add to your chart'}</h3>
              <ul>
                {(Object.keys(INDICATORS) as IndicatorKind[]).map((kind) => (
                  <li key={kind}>
                    <button
                      type="button"
                      aria-label={`Add ${INDICATORS[kind].name}`}
                      disabled={full}
                      className="-mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded px-2 py-1.5 text-left -outline-offset-2 hover:bg-line disabled:opacity-40"
                      onClick={() => { onChange([...indicators, create(kind, indicators)]) }}
                    >
                      <span className="flex-1">
                        <span className="block">{INDICATORS[kind].name}</span>
                        <span className="block text-xs text-muted">{INDICATORS[kind].about}</span>
                      </span>
                      <span aria-hidden="true" className="text-lg leading-none text-muted">
                        +
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          </div>
        </Dialog>
      )}
    </>
  )
}
