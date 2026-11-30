import type { LogEntry } from '../types'

declare global {
  interface Window {
    go?: {
      service?: {
        AppService?: Record<string, (...args: unknown[]) => Promise<unknown>>
      }
    }
    runtime?: {
      EventsOn?: (eventName: string, cb: (data: unknown) => void) => () => void
    }
  }
}

export function isDesktopMode(): boolean {
  return Boolean(window.go?.service?.AppService)
}

/**
 * Unified backend RPC layer:
 * - Desktop (Wails): calls window.go.service.AppService[method](...args) over IPC (zero TCP port)
 * - Web / Docker: calls POST /api/<method> with JSON args array
 */
export async function callBackend<T = unknown>(method: string, ...args: unknown[]): Promise<T> {
  const desktopSvc = window.go?.service?.AppService
  if (desktopSvc && typeof desktopSvc[method] === 'function') {
    return (await desktopSvc[method](...args)) as T
  }

  const resp = await fetch(`/api/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(args),
  })
  const payload = await resp.json().catch(() => ({}))
  if (!resp.ok) {
    throw new Error(payload?.error || `HTTP ${resp.status}`)
  }
  return payload.data as T
}

export function subscribeLogs(onEntry: (entry: LogEntry) => void): () => void {
  if (isDesktopMode() && window.runtime?.EventsOn) {
    return window.runtime.EventsOn('log:entry', (data: unknown) => {
      if (data && typeof data === 'object') {
        onEntry(data as LogEntry)
      }
    })
  }

  const es = new EventSource('/api/events/logs')
  es.onmessage = (ev) => {
    try {
      const entry = JSON.parse(ev.data) as LogEntry
      onEntry(entry)
    } catch {
      // ignore malformed event
    }
  }
  return () => es.close()
}
