import { useId, useState, type KeyboardEvent, type ReactNode } from 'react'

interface Tab {
  name: string
  title: string
  content: ReactNode
  /** Keep it in the page while it's hidden, so that nothing typed there is lost. */
  keep?: boolean
}

/** Shows one of several lists. The arrow keys move between the titles. */
export function Tabs({ label, tabs }: { label: string; tabs: [Tab, ...Tab[]] }) {
  const id = useId()
  const [chosen, setChosen] = useState(tabs[0].name)

  function move(event: KeyboardEvent) {
    const now = tabs.findIndex((t) => t.name === chosen)
    const next = { ArrowRight: now + 1, ArrowLeft: now - 1, Home: 0, End: tabs.length - 1 }[event.key]
    if (next === undefined) return
    event.preventDefault()
    const tab = tabs[(next + tabs.length) % tabs.length] ?? tabs[0]
    setChosen(tab.name)
    document.getElementById(`${id}-${tab.name}`)?.focus()
  }

  return (
    <div className="flex min-w-0 flex-col rounded bg-panel text-sm">
      <div role="tablist" aria-label={label} className="flex gap-5 overflow-x-auto [scrollbar-width:none] border-b border-line px-4" onKeyDown={move}>
        {tabs.map((t) => (
          <button
            key={t.name}
            type="button"
            role="tab"
            id={`${id}-${t.name}`}
            aria-selected={t.name === chosen}
            aria-controls={`${id}-${t.name}-panel`}
            // The Tab key goes to the chosen title, and then into its list.
            tabIndex={t.name === chosen ? 0 : -1}
            className={`shrink-0 -outline-offset-2 border-b-2 py-2.5 whitespace-nowrap ${t.name === chosen ? 'border-accent font-semibold' : 'border-transparent text-muted'}`}
            onClick={() => {
              setChosen(t.name)
            }}
          >
            {t.title}
          </button>
        ))}
      </div>
      {tabs.map((t) => (
        <div
          key={t.name}
          role="tabpanel"
          id={`${id}-${t.name}-panel`}
          aria-labelledby={`${id}-${t.name}`}
          hidden={t.name !== chosen}
          // On a wide screen, a long list scrolls instead of making the page longer.
          className="relative min-h-40 p-4 xl:h-0 xl:grow xl:overflow-y-auto xl:[scrollbar-width:thin]"
        >
          {(t.keep || t.name === chosen) && t.content}
        </div>
      ))}
    </div>
  )
}
