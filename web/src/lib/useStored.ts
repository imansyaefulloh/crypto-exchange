import { useState } from 'react'

/** A yes-or-no choice that this browser remembers. */
export function useStoredFlag(name: string): [boolean, (value: boolean) => void] {
  const [value, setValue] = useState(() => {
    try {
      return localStorage.getItem(name) === 'yes'
    } catch {
      return false
    }
  })
  return [
    value,
    (next) => {
      setValue(next)
      try {
        localStorage.setItem(name, next ? 'yes' : 'no')
      } catch {
        // Some browsers forbid it. Then the choice lasts until the page closes.
      }
    },
  ]
}
