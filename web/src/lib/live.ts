// The connection for live updates. It has no React in it, so it is easy to test.

const FIRST_DELAY_MS = 500
const MAX_DELAY_MS = 15_000
/** The server sends a heartbeat every 5 seconds. */
const SILENCE_MS = 15_000

type Listener = (data: unknown) => void

interface Message {
  type: 'data' | 'heartbeat' | 'subscribed' | 'unsubscribed' | 'error'
  channel?: string
  data?: unknown
}

export class LiveConnection {
  private socket: WebSocket | null = null
  private open = false
  private wasOpen = false
  private failures = 0
  private retry: ReturnType<typeof setTimeout> | undefined
  private silence: ReturnType<typeof setTimeout> | undefined
  private readonly channels = new Map<string, Set<Listener>>()
  private readonly watchers = new Set<() => void>()
  private readonly reconnected = new Set<() => void>()

  start() {
    const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
    const socket = new WebSocket(`${protocol}//${location.host}/ws`)
    this.socket = socket
    socket.onopen = () => {
      this.failures = 0
      this.listenForSilence(socket)
      for (const channel of this.channels.keys()) this.send('subscribe', channel)
      this.setOpen(true)
      // While we were away, anything could have happened.
      if (this.wasOpen) for (const listener of this.reconnected) listener()
      this.wasOpen = true
    }
    socket.onmessage = (event: MessageEvent<string>) => {
      this.listenForSilence(socket)
      const message = JSON.parse(event.data) as Message
      if (message.type !== 'data' || !message.channel) return
      for (const listener of this.channels.get(message.channel) ?? []) listener(message.data)
    }
    socket.onclose = () => {
      if (socket === this.socket) this.reconnectLater()
    }
  }

  stop() {
    const socket = this.socket
    this.socket = null // Its onclose must not connect again.
    clearTimeout(this.retry)
    clearTimeout(this.silence)
    socket?.close()
    this.setOpen(false)
  }

  /** Calls the listener for every message, until the returned function is called. */
  subscribe(channel: string, listener: Listener): () => void {
    const listeners = this.channels.get(channel) ?? new Set()
    listeners.add(listener)
    if (listeners.size === 1) {
      this.channels.set(channel, listeners)
      if (this.open) this.send('subscribe', channel)
    }
    return () => {
      if (!listeners.delete(listener) || listeners.size > 0) return
      this.channels.delete(channel)
      if (this.open) this.send('unsubscribe', channel)
    }
  }

  onReconnect(listener: () => void): () => void {
    this.reconnected.add(listener)
    return () => this.reconnected.delete(listener)
  }

  readonly isLive = () => this.open

  /** For useSyncExternalStore: calls the watcher when isLive changes. */
  readonly watch = (watcher: () => void): (() => void) => {
    this.watchers.add(watcher)
    return () => this.watchers.delete(watcher)
  }

  private send(op: string, channel: string) {
    this.socket?.send(JSON.stringify({ op, channel }))
  }

  private setOpen(open: boolean) {
    if (this.open === open) return
    this.open = open
    for (const watcher of this.watchers) watcher()
  }

  // A broken network often doesn't close the connection. It just goes quiet.
  private listenForSilence(socket: WebSocket) {
    clearTimeout(this.silence)
    this.silence = setTimeout(() => {
      socket.close()
      // Without a network, the browser can take minutes to call onclose.
      if (socket === this.socket) this.reconnectLater()
    }, SILENCE_MS)
  }

  private reconnectLater() {
    this.socket = null
    clearTimeout(this.silence)
    this.setOpen(false)
    // The random part keeps thousands of pages from returning at the same
    // moment after a restart.
    const delay = Math.min(FIRST_DELAY_MS * 2 ** this.failures, MAX_DELAY_MS) * (0.5 + Math.random() / 2)
    this.failures++
    clearTimeout(this.retry)
    this.retry = setTimeout(() => {
      this.start()
    }, delay)
  }
}
