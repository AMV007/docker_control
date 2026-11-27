import { vi } from 'vitest'

type Listener = (event: MessageEvent<string>) => void

export class FakeEventSource {
  static instances: FakeEventSource[] = []

  readonly url: string
  closed = false
  onerror: ((event: Event) => void) | null = null
  private listeners = new Map<string, Set<Listener>>()

  constructor(url: string) {
    this.url = url
    FakeEventSource.instances.push(this)
  }

  addEventListener(type: string, listener: Listener) {
    const listeners = this.listeners.get(type) ?? new Set<Listener>()
    listeners.add(listener)
    this.listeners.set(type, listeners)
  }

  removeEventListener(type: string, listener: Listener) {
    this.listeners.get(type)?.delete(listener)
  }

  close() {
    this.closed = true
  }

  emitOpen() {
    this.dispatch('open', new MessageEvent('open'))
  }

  emitRun(data: unknown) {
    this.dispatch('run', new MessageEvent('run', { data: JSON.stringify(data) }))
  }

  emitError() {
    this.onerror?.(new Event('error'))
  }

  private dispatch(type: string, event: MessageEvent<string>) {
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event)
    }
  }
}

export function mockEventSource(): typeof FakeEventSource {
  FakeEventSource.instances = []
  vi.stubGlobal('EventSource', FakeEventSource)
  return FakeEventSource
}
