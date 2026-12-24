export const formatClock = (iso: string) => new Date(iso).toLocaleTimeString(undefined, { timeStyle: 'medium' })

/** The day in the time zone of the reader. */
export function formatDay(iso: string, now = new Date()): string {
  const date = new Date(iso)
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (date.toDateString() === now.toDateString()) return 'Today'
  if (date.toDateString() === yesterday.toDateString()) return 'Yesterday'
  return date.toLocaleDateString(undefined, { dateStyle: 'medium' })
}
