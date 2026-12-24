import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { expect, test } from 'vitest'
import { create, MAX_INDICATORS, titleOf, type Indicator } from './catalog'
import { IndicatorsButton } from './IndicatorsButton'
import { IndicatorSettings } from './IndicatorSettings'

const changes: Indicator[][] = []
const now = () => changes.at(-1) ?? []
function Page({ start }: { start: Indicator[] }) {
  const [all, setAll] = useState(start)
  return <IndicatorsButton indicators={all} onChange={(next) => { changes.push(next); setAll(next) }} />
}
const open = async (...start: Indicator[]) => {
  render(<Page start={start} />)
  await userEvent.click(screen.getByRole('button', { name: /^Indicators/ }))
  return within(screen.getByRole('dialog', { name: 'Indicators' }))
}

test('all eight indicators can be added, some of them several times', async () => {
  const dialog = await open()
  const names = ['Moving Average', 'Exponential Moving Average', 'Bollinger Bands', 'SuperTrend', 'Relative Strength Index', 'MACD', 'Average True Range', 'Cumulative Volume Delta']
  for (const name of [...names, 'Moving Average']) await userEvent.click(dialog.getByRole('button', { name: `Add ${name}` }))
  expect(now().map((i) => i.kind)).toEqual(['ma', 'ema', 'bollinger', 'supertrend', 'rsi', 'macd', 'atr', 'cvd', 'ma'])
  expect(within(dialog.getByRole('list', { name: 'On your chart' })).getAllByRole('listitem')).toHaveLength(9)
  expect(dialog.getByText('MA 25 close')).toBeInTheDocument()
})

test('an indicator can be hidden, shown, and removed', async () => {
  const dialog = await open(create('rsi', []))
  await userEvent.click(dialog.getByRole('button', { name: 'Hide RSI 14 close 70 30' }))
  expect(now()[0]?.hidden).toBe(true)
  await userEvent.click(dialog.getByRole('button', { name: 'Show RSI 14 close 70 30' }))
  expect(now()[0]?.hidden).toBe(false)
  await userEvent.click(dialog.getByRole('button', { name: 'Remove RSI 14 close 70 30' }))
  expect(now()).toEqual([])
  expect(dialog.queryByRole('list', { name: 'On your chart' })).not.toBeInTheDocument()
})

test('there is a limit, and it is explained', async () => {
  const all: Indicator[] = []
  while (all.length < MAX_INDICATORS) all.push(create('ma', all))
  const dialog = await open(...all)
  expect(dialog.getByRole('button', { name: 'Add MACD' })).toBeDisabled()
  expect(dialog.getByText(/up to 12 indicators/)).toBeInTheDocument()
})

test('settings from the list change just that indicator', async () => {
  const [first, second] = [create('ma', []), create('macd', [])]
  const dialog = await open(first, second)
  await userEvent.click(dialog.getByRole('button', { name: 'Settings of MACD 12 26 9 close' }))
  const settings = within(screen.getByRole('dialog', { name: 'MACD' }))
  const fast = settings.getByLabelText('Fast length')
  expect(fast).toHaveValue('12')
  await userEvent.clear(fast)
  await userEvent.type(fast, '5')
  await userEvent.selectOptions(settings.getByLabelText('Source'), 'High')
  await userEvent.click(settings.getByRole('button', { name: 'Save' }))
  expect(now().map(titleOf)).toEqual(['MA 7 close', 'MACD 5 26 9 high'])
  expect(screen.queryByRole('dialog', { name: 'MACD' })).not.toBeInTheDocument()
})

test('wrong values are explained and cannot be saved', async () => {
  const saved: Indicator[] = []
  render(<IndicatorSettings indicator={create('macd', [])} onSave={(i) => { saved.push(i) }} onClose={() => undefined} />)
  const fast = screen.getByLabelText('Fast length')
  const save = screen.getByRole('button', { name: 'Save' })
  for (const [text, problem] of [['', /Fast length must be a whole number/], ['1.5', /Fast length must be a whole number/], ['30', /shorter than the slow one/]] as const) {
    await userEvent.clear(fast)
    if (text) await userEvent.type(fast, text)
    expect(screen.getByRole('status')).toHaveTextContent(problem)
    expect(save).toBeDisabled()
  }
  await userEvent.type(fast, '{Enter}')
  expect(saved).toEqual([])
})

test('colors can be chosen, and everything can go back to the usual values', async () => {
  const saved: Indicator[] = []
  const usual = create('bollinger', [])
  render(<IndicatorSettings indicator={{ ...usual, inputs: { length: 50, source: 'open', factor: 1.5 } }} onSave={(i) => { saved.push(i) }} onClose={() => undefined} />)
  fireEvent.change(screen.getByLabelText('Color of Upper'), { target: { value: '#123456' } })
  await userEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect(saved[0]).toMatchObject({ id: usual.id, inputs: { length: 50, source: 'open', factor: 1.5 }, colors: [usual.colors[0], '#123456', usual.colors[2]] })
  await userEvent.click(screen.getByRole('button', { name: 'Reset' }))
  await userEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect(saved[1]).toEqual(usual)
})
