import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, beforeEach, vi } from 'vitest'
import { FakeSocket } from './socket'

// One second, the default, is too short while the computer also builds something else.
configure({ asyncUtilTimeout: 4000 })

beforeEach(() => {
  FakeSocket.all = []
  localStorage.clear()
  vi.stubGlobal('WebSocket', FakeSocket)
})

afterEach(cleanup)

// jsdom has no popups yet. This is enough to find out whether one is open.
HTMLDialogElement.prototype.showModal = function () {
  this.open = true
}
HTMLDialogElement.prototype.close = function () {
  this.open = false
}
