import { useState } from 'react'

/** A choice that this browser remembers. The text is null when there is none yet. */
export function useStored<T>(name: string, parse: (text: string | null) => T, write: (value: T) => string): [T, (value: T) => void] {
  const [value, setValue] = useState(() => {
    try {
      return parse(localStorage.getItem(name))
    } catch {
      return parse(null)
    }
  })
  return [
    value,
    (next) => {
      setValue(next)
      try {
        localStorage.setItem(name, write(next))
      } catch {
        // Some browsers forbid it. Then the choice lasts until the page closes.
      }
    },
  ]
}

export const useStoredFlag = (name: string) => useStored(name, (text) => text === 'yes', (on) => (on ? 'yes' : 'no'))
