import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'

interface Props {
  title: string
  onClose: () => void
  children: ReactNode
}

/**
 * A popup above the page. The browser keeps the focus inside, closes it with
 * Escape, and returns the focus afterwards. The element with data-autofocus
 * gets the focus first.
 */
export function Dialog({ title, onClose, children }: Props) {
  const id = useId()
  const ref = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    dialog?.querySelector<HTMLElement>('[data-autofocus]')?.focus()
    return () => dialog?.close()
  }, [])

  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      className="m-auto w-[min(26rem,calc(100vw-1.5rem))] rounded-xl border border-line bg-panel text-sm text-slate-100 backdrop:bg-black/60"
      onCancel={(event) => {
        event.preventDefault()
        onClose()
      }}
      onMouseDown={(event) => {
        // The content fills the popup, so only a click outside hits the dialog itself.
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div className="space-y-5 p-5">
        <div className="flex items-center justify-between">
          <h2 id={id} className="text-lg font-semibold">
            {title}
          </h2>
          <button type="button" aria-label="Close" className="text-xl leading-none text-muted hover:text-slate-100" onClick={onClose}>
            ×
          </button>
        </div>
        {children}
      </div>
    </dialog>
  )
}
