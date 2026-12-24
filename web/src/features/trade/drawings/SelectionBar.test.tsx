import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { SelectionBar } from './SelectionBar'

const show = (locked: boolean) => {
  const onLocked = vi.fn()
  const onDelete = vi.fn()
  render(<SelectionBar name="Trendline" locked={locked} onLocked={onLocked} onDelete={onDelete} />)
  return { onLocked, onDelete }
}

test('shows the name, locks, and deletes', async () => {
  const { onLocked, onDelete } = show(false)
  expect(screen.getByRole('toolbar', { name: 'Trendline' })).toHaveTextContent('Trendline')
  await userEvent.click(screen.getByRole('button', { name: 'Lock Trendline' }))
  expect(onLocked).toHaveBeenCalledExactlyOnceWith(true)
  const trash = screen.getByRole('button', { name: 'Delete Trendline' })
  expect(trash).toHaveAttribute('title', 'Delete Trendline (Delete)')
  await userEvent.click(trash)
  expect(onDelete).toHaveBeenCalledOnce()
})

test('a locked drawing can be unlocked, but not deleted', async () => {
  const { onLocked, onDelete } = show(true)
  const trash = screen.getByRole('button', { name: 'Delete Trendline' })
  expect(trash).toBeDisabled()
  await userEvent.click(trash)
  expect(onDelete).not.toHaveBeenCalled()
  await userEvent.click(screen.getByRole('button', { name: 'Unlock Trendline' }))
  expect(onLocked).toHaveBeenCalledExactlyOnceWith(false)
})
