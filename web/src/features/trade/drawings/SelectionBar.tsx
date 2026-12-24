import { Icon, PadlockIcon, TRASH } from './DrawingToolbar'

interface Props {
  /** The name of the selected drawing's tool, such as "Trendline". */
  name: string
  locked: boolean
  onLocked: (locked: boolean) => void
  onDelete: () => void
}

const BUTTON = 'grid size-7 place-items-center rounded hover:bg-line'

/** A small bar above the chart for the selected drawing. */
export function SelectionBar({ name, locked, onLocked, onDelete }: Props) {
  const lock = `${locked ? 'Unlock' : 'Lock'} ${name}`
  return (
    <div
      role="toolbar"
      aria-label={name}
      className="flex w-max items-center gap-1 rounded-lg border border-line bg-panel p-1 text-xs text-slate-300 shadow-xl shadow-black/50"
    >
      <span className="px-2 text-slate-100">{name}</span>
      <button
        type="button"
        aria-label={lock}
        title={lock}
        className={`${BUTTON} ${locked ? 'text-accent' : ''}`}
        onClick={() => {
          onLocked(!locked)
        }}
      >
        <Icon>
          <PadlockIcon locked={locked} />
        </Icon>
      </button>
      <button
        type="button"
        aria-label={`Delete ${name}`}
        title={`Delete ${name} (Delete)`}
        disabled={locked}
        className={`${BUTTON} disabled:cursor-not-allowed disabled:opacity-40`}
        onClick={onDelete}
      >
        <Icon>{TRASH}</Icon>
      </button>
    </div>
  )
}
