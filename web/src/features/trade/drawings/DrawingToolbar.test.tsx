import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { expect, test, vi } from 'vitest'
import { DrawingToolbar, type ToolbarProps } from './DrawingToolbar'
import type { Magnet, ToolKind } from './types'

vi.mock('./tools', () => {
  const tool = (kind: string, name: string, shortcut?: string) => ({ kind, name, shortcut, icon: null, clicks: 2, shapes: () => [] })
  return {
    GROUPS: [
      {
        name: 'Trend tools',
        sections: [
          { name: 'Lines', tools: [tool('trendline', 'Trendline', 'T'), tool('horizontalLine', 'Flat line', 'H')] },
          { name: 'Channels', tools: [tool('parallelChannel', 'Channel')] },
        ],
      },
      { name: 'Brushes', sections: [{ name: 'Brushes', tools: [tool('brush', 'Brush'), tool('highlighter', 'Marker')] }] },
    ],
    TOOLS: { measure: tool('measure', 'Measure') },
  }
})

/** The page: it keeps the state of the toolbar. */
function Page({ start }: { start: Partial<ToolbarProps> }) {
  const [tool, setTool] = useState<ToolKind | null>(start.tool ?? null)
  const [magnet, setMagnet] = useState<Magnet>(start.magnet ?? 'off')
  const [locked, setLocked] = useState(start.locked ?? false)
  const [drawingsHidden, setDrawingsHidden] = useState(start.drawingsHidden ?? false)
  const [indicatorsHidden, setIndicatorsHidden] = useState(start.indicatorsHidden ?? false)
  const [count, setCount] = useState(start.count ?? 0)
  return (
    <>
      <DrawingToolbar
        tool={tool}
        onTool={setTool}
        magnet={magnet}
        onMagnet={setMagnet}
        locked={locked}
        onLocked={setLocked}
        drawingsHidden={drawingsHidden}
        onDrawingsHidden={setDrawingsHidden}
        indicatorsHidden={indicatorsHidden}
        onIndicatorsHidden={setIndicatorsHidden}
        count={count}
        onDeleteAll={() => {
          setCount(0)
        }}
      />
      <button
        type="button"
        onClick={() => {
          setTool('highlighter')
        }}
      >
        Outside
      </button>
      <p data-testid="state">{[tool, magnet, locked, drawingsHidden, indicatorsHidden, count].map(String).join(' ')}</p>
    </>
  )
}

const show = (start: Partial<ToolbarProps> = {}) => render(<Page start={start} />)
const state = () => screen.getByTestId('state').textContent.split(' ')
const button = (name: string) => screen.getByRole('button', { name })
const press = (name: string) => userEvent.click(button(name))
const menu = (name: string) => within(screen.getByRole('dialog', { name }))
const choose = async (arrow: string, row: string) => {
  await press(arrow)
  await userEvent.click(menu(arrow).getByRole('button', { name: row }))
}
const isPressed = (name: string) => button(name).getAttribute('aria-pressed') === 'true'
const rows = (name: string) => menu(name).getAllByRole('button').map((b) => b.getAttribute('aria-label') ?? b.textContent)

test('a click uses the tool, and a second click returns to the pointer', async () => {
  show()
  expect(screen.getByRole('toolbar', { name: 'Drawing tools' })).toHaveAttribute('aria-orientation', 'vertical')
  expect(isPressed('Pointer')).toBe(true)
  await press('Trendline')
  expect(state()[0]).toBe('trendline')
  expect(isPressed('Trendline')).toBe(true)
  expect(isPressed('Pointer')).toBe(false)
  await press('Trendline')
  expect(state()[0]).toBe('null')
  await press('Brush')
  await press('Pointer')
  expect(state()[0]).toBe('null')
})

test('measure is a switch too', async () => {
  show()
  await press('Measure (Shift + click on the chart)')
  expect(state()[0]).toBe('measure')
  await press('Measure (Shift + click on the chart)')
  expect(state()[0]).toBe('null')
})

test('the menu shows its sections and shortcuts', async () => {
  show()
  await press('Trend tools')
  expect(button('Trend tools')).toHaveAttribute('aria-expanded', 'true')
  const lines = within(menu('Trend tools').getByRole('group', { name: 'Lines' }))
  expect(lines.getAllByRole('button')).toHaveLength(2)
  expect(lines.getByRole('button', { name: 'Trendline' })).toHaveTextContent('TrendlineAlt + T')
  expect(lines.getByRole('button', { name: 'Trendline' })).toHaveAttribute('aria-keyshortcuts', 'Alt+T')
  expect(menu('Trend tools').getByRole('group', { name: 'Channels' })).toHaveTextContent(/^ChannelsChannel$/)
})

test('a chosen tool gets the button of its group, and is remembered', async () => {
  const { unmount } = show()
  await choose('Trend tools', 'Flat line')
  expect(state()[0]).toBe('horizontalLine')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(button('Flat line')).toHaveFocus()
  expect(isPressed('Flat line')).toBe(true)
  expect(isPressed('Brush')).toBe(false)
  await choose('Brushes', 'Marker')
  unmount()
  show()
  expect(button('Flat line')).toBeInTheDocument()
  expect(button('Marker')).toBeInTheDocument()
  await choose('Trend tools', 'Trendline')
  expect(button('Trendline')).toBeInTheDocument()
})

test('a tool that the page chose is remembered as well', async () => {
  show()
  await press('Outside')
  expect(isPressed('Marker')).toBe(true)
  await press('Pointer')
  expect(isPressed('Marker')).toBe(false)
})

test('broken memories are ignored', async () => {
  localStorage.setItem('drawingTools', 'laser,,measure,horizontalLine,trendline')
  localStorage.setItem('magnetMode', 'huge')
  show()
  expect(button('Brush')).toBeInTheDocument()
  await choose('Trend tools', 'Flat line')
  await press('Flat line')
  expect(button('Flat line')).toBeInTheDocument()
  await press('Magnet')
  expect(state()[1]).toBe('weak')
})

test('the magnet switches between off and the last mode', async () => {
  const { unmount } = show()
  await press('Magnet')
  expect(state()[1]).toBe('weak')
  expect(isPressed('Magnet')).toBe(true)
  await press('Magnet')
  expect(state()[1]).toBe('off')
  await choose('Magnet modes', 'Strong magnet')
  expect(state()[1]).toBe('strong')
  expect(button('Magnet')).toHaveFocus()
  await press('Magnet modes')
  expect(menu('Magnet modes').getByRole('button', { name: 'Strong magnet' })).toHaveAttribute('aria-pressed', 'true')
  expect(menu('Magnet modes').getByRole('button', { name: 'Weak magnet' })).toHaveAttribute('aria-pressed', 'false')
  await press('Magnet')
  expect(state()[1]).toBe('off')
  unmount()
  show()
  await press('Magnet')
  expect(state()[1]).toBe('strong')
})

test('locks and unlocks all drawings', async () => {
  show()
  await press('Lock all drawings')
  expect(state()[2]).toBe('true')
  await press('Unlock all drawings')
  expect(state()[2]).toBe('false')
})

test.each([
  [false, false, 'Show or hide', ['Hide drawings', 'Hide indicators', 'Hide all']],
  [true, false, 'Show or hide, drawings are hidden', ['Show drawings', 'Hide indicators', 'Hide all']],
  [false, true, 'Show or hide, indicators are hidden', ['Hide drawings', 'Show indicators', 'Hide all']],
  [true, true, 'Show or hide, everything is hidden', ['Show drawings', 'Show indicators', 'Show all']],
])('the eye with drawings hidden: %s, indicators hidden: %s', async (drawingsHidden, indicatorsHidden, name, texts) => {
  show({ drawingsHidden, indicatorsHidden })
  await press(name)
  expect(rows('Show or hide')).toEqual(texts)
  await userEvent.click(menu('Show or hide').getByRole('button', { name: texts[2] }))
  const all = String(!(drawingsHidden && indicatorsHidden))
  expect(state().slice(3, 5)).toEqual([all, all])
})

test('hides only the drawings or only the indicators', async () => {
  show()
  await choose('Show or hide', 'Hide drawings')
  expect(state().slice(3, 5)).toEqual(['true', 'false'])
  const eye = button('Show or hide, drawings are hidden')
  expect(eye).toHaveFocus()
  await userEvent.click(eye)
  await press('Hide indicators')
  expect(state().slice(3, 5)).toEqual(['true', 'true'])
})

test('deletes everything only after a question', async () => {
  show({ count: 5 })
  await press('Delete all drawings (5)')
  const dialog = () => within(screen.getByRole('dialog', { name: 'Delete all drawings?' }))
  expect(dialog().getByText("This deletes all 5 drawings in this market. You can't undo it.")).toBeInTheDocument()
  await userEvent.click(dialog().getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(state()[5]).toBe('5')
  await press('Delete all drawings (5)')
  await userEvent.click(dialog().getByRole('button', { name: 'Delete' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(state()[5]).toBe('0')
  // A disabled button can't have the focus, so it goes to the first one.
  expect(button('Delete all drawings (0)')).toBeDisabled()
  expect(button('Pointer')).toHaveFocus()
})

test('the question for one drawing is singular', async () => {
  show({ count: 1 })
  await press('Delete all drawings (1)')
  expect(screen.getByText("This deletes 1 drawing in this market. You can't undo it.")).toBeInTheDocument()
})

test('the arrow keys move inside of a menu, and Escape returns the focus', async () => {
  const onKeyDown = vi.fn()
  document.addEventListener('keydown', onKeyDown)
  show()
  button('Trend tools').focus()
  await userEvent.keyboard('{Enter}')
  const row = (name: string) => menu('Trend tools').getByRole('button', { name })
  expect(row('Trendline')).toHaveFocus()
  await userEvent.keyboard('{ArrowDown}{ArrowDown}')
  expect(row('Channel')).toHaveFocus()
  await userEvent.keyboard('{ArrowDown}')
  expect(row('Trendline')).toHaveFocus()
  await userEvent.keyboard('{ArrowUp}')
  expect(row('Channel')).toHaveFocus()
  onKeyDown.mockClear()
  await userEvent.keyboard('{Escape}')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(button('Trend tools')).toHaveFocus()
  // Otherwise, the page would drop the unfinished drawing as well.
  expect(onKeyDown).not.toHaveBeenCalled()
  document.removeEventListener('keydown', onKeyDown)
})

test('the menu begins at the tool in use', async () => {
  show({ tool: 'parallelChannel' })
  await press('Trend tools')
  expect(menu('Trend tools').getByRole('button', { name: 'Channel' })).toHaveFocus()
})

test.each([
  ['a click outside', () => userEvent.click(document.body)],
  ['the focus elsewhere', () => { fireEvent.focusIn(button('Outside')) }],
  ['the arrow', () => press('Trend tools')],
  ['scrolling the bar', () => { fireEvent.scroll(screen.getByRole('toolbar')) }],
  ['another size of the window', () => { fireEvent(window, new Event('resize')) }],
])('%s closes the menu', async (_, close) => {
  show()
  await press('Trend tools')
  await close()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(state()[0]).toBe('null')
})

test('scrolling something else keeps the menu, and only one is open', async () => {
  show()
  await press('Trend tools')
  fireEvent.scroll(screen.getByRole('dialog'))
  fireEvent.scroll(button('Outside'))
  expect(screen.getByRole('dialog', { name: 'Trend tools' })).toBeInTheDocument()
  await press('Brushes')
  expect(screen.getAllByRole('dialog')).toHaveLength(1)
  expect(screen.getByRole('dialog', { name: 'Brushes' })).toBeInTheDocument()
})
