/** jsdom has no canvas. This one writes down every call, with the colors and widths at that moment. */
export function fakeCanvas() {
  const calls: { name: string; args: unknown[]; strokeStyle?: string; fillStyle?: string; lineWidth?: number }[] = []
  const state: Record<string, unknown> = {}
  const context = new Proxy(state, {
    get: (_, name: string) => {
      if (name in state) return state[name]
      return (...args: unknown[]) => {
        calls.push({ name, args, strokeStyle: state.strokeStyle as string, fillStyle: state.fillStyle as string, lineWidth: state.lineWidth as number })
        // Every letter is 6 pixels wide.
        return name === 'measureText' ? { width: String(args[0]).length * 6 } : undefined
      }
    },
  }) as unknown as CanvasRenderingContext2D
  return { context, calls, named: (name: string) => calls.filter((c) => c.name === name) }
}
