import type {
  ActionResult,
  AppConfig,
  ArchiveResult,
  AuthResult,
  BatchCrawlResult,
  CronValidationResult,
  DecompressResult,
  DiscoveredArchive,
  FileTask,
  FnosStatus,
  LogEntry,
  LogRecord,
  PendingWebDAVSummary,
  ProbeResult,
  RepoStatus,
  RunRequest,
  RunState,
  SchedulerConfig,
  SchedulerStatus,
  StatusResponse,
  SyncResult,
  SystemInfo,
  TargetWithStats,
  TaskHistoryResponse,
  TransferResult,
} from '../types/api'

declare global {
  interface Window {
    go?: {
      main?: {
        DesktopBridge?: Record<string, (...args: unknown[]) => Promise<unknown>>
      }
    }
    runtime?: {
      EventsOn: (eventName: string, callback: (data: Record<string, unknown>) => void) => () => void
    }
  }
}

/** Returns true when running inside the Wails native desktop container. */
export function isDesktopMode(): boolean {
  return Boolean(window.go?.main?.DesktopBridge)
}

async function callDesktop<T>(method: string, ...args: unknown[]): Promise<T> {
  const bridge = window.go?.main?.DesktopBridge
  const fn = bridge?.[method]
  if (typeof fn !== 'function') {
    throw new Error(`Desktop bridge method not found: ${method}`)
  }
  return (await fn(...args)) as T
}

async function callServer<T>(method: string, body?: unknown): Promise<T> {
  const res = await fetch(`/api/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? '{}' : JSON.stringify(body),
  })

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error((data as { error?: string })?.error || `HTTP ${res.status}`)
  }
  return data as T
}

function callSingle<T>(method: string, payload?: unknown): Promise<T> {
  if (isDesktopMode()) {
    return payload === undefined ? callDesktop<T>(method) : callDesktop<T>(method, payload)
  }
  return callServer<T>(method, payload)
}

/**
 * Subscribes to live backend events (`log`, `pipeline_state`, `scheduler_updated`, `task_history_updated`).
 * - Desktop mode: Wails EventsOn("app:event")
 * - Web / Docker mode: Server-Sent Events (/api/events) with automatic reconnect
 */
export function subscribeEvents(handler: (ev: Record<string, unknown>) => void): () => void {
  if (isDesktopMode() && window.runtime?.EventsOn) {
    return window.runtime.EventsOn('app:event', handler)
  }

  let closed = false
  let es: EventSource | null = null
  let retryTimer: number | null = null

  const connect = () => {
    if (closed) return
    es = new EventSource('/api/events')
    es.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data)
        if (parsed && typeof parsed === 'object') {
          handler(parsed as Record<string, unknown>)
        }
      } catch {
        // ignore malformed frames
      }
    }
    es.onerror = () => {
      es?.close()
      es = null
      if (!closed) {
        retryTimer = window.setTimeout(connect, 2500)
      }
    }
  }

  connect()

  return () => {
    closed = true
    if (retryTimer !== null) {
      window.clearTimeout(retryTimer)
    }
    es?.close()
  }
}

export const api = {
  getSystemInfo: () => callSingle<SystemInfo>('GetSystemInfo'),
  getStatus: () => callSingle<StatusResponse>('GetStatus'),
  getConfig: () => callSingle<AppConfig>('GetConfig'),
  updateConfig: (cfg: AppConfig) => callSingle<AppConfig>('UpdateConfig', cfg),
  getRecentLogs: (limit = 300) =>
    isDesktopMode()
      ? callDesktop<LogEntry[]>('GetRecentLogs', limit)
      : callServer<LogEntry[]>('GetRecentLogs', { limit }),
  clearLogs: () => callSingle<ActionResult>('ClearLogs'),
  getPipelineState: () => callSingle<RunState>('GetPipelineState'),
  getRunReports: (limit = 20) =>
    isDesktopMode()
      ? callDesktop<RunState[]>('GetRunReports', limit)
      : callServer<RunState[]>('GetRunReports', { limit }),
  startPipeline: (req: RunRequest) => callSingle<RunState>('StartPipeline', req),
  cancelPipeline: () => callSingle<boolean>('CancelPipeline'),
  getSchedulerStatus: () => callSingle<SchedulerStatus>('GetSchedulerStatus'),
  validateCron: (cfg: SchedulerConfig) => callSingle<CronValidationResult>('ValidateCron', cfg),
  triggerScheduledNow: () => callSingle<ActionResult>('TriggerScheduledNow'),
  getTaskHistory: () => callSingle<TaskHistoryResponse>('GetTaskHistory'),
  deleteTaskHistory: (id: string) =>
    isDesktopMode()
      ? callDesktop<ActionResult>('DeleteTaskHistory', id)
      : callServer<ActionResult>('DeleteTaskHistory', { id }),
  clearTaskHistory: () => callSingle<ActionResult>('ClearTaskHistory'),
  getTargetsWithStats: () => callSingle<TargetWithStats[]>('GetTargetsWithStats'),
  testSiteLogin: () => callSingle<string>('TestSiteLogin'),
  runCrawl: (tagNames: string[]) =>
    isDesktopMode()
      ? callDesktop<BatchCrawlResult>('RunCrawl', tagNames)
      : callServer<BatchCrawlResult>('RunCrawl', { tag_names: tagNames }),
  getFnosStatus: () => callSingle<FnosStatus>('GetFnosStatus'),
  refreshFnosAuth: () => callSingle<AuthResult>('RefreshFnosAuth'),
  listDownloadTasks: () => callSingle<FileTask[]>('ListDownloadTasks'),
  listCrawlLogs: () => callSingle<string[]>('ListCrawlLogs'),
  parseCrawlLog: (logPath: string) =>
    isDesktopMode()
      ? callDesktop<LogRecord[]>('ParseCrawlLog', logPath)
      : callServer<LogRecord[]>('ParseCrawlLog', { log_path: logPath }),
  transferFromLog: (logPath: string) =>
    isDesktopMode()
      ? callDesktop<TransferResult>('TransferFromLog', logPath)
      : callServer<TransferResult>('TransferFromLog', { log_path: logPath }),
  previewDecompress: (sourceDir: string, outputDir: string) =>
    isDesktopMode()
      ? callDesktop<DiscoveredArchive[]>('PreviewDecompress', sourceDir, outputDir)
      : callServer<DiscoveredArchive[]>('PreviewDecompress', {
          source_dir: sourceDir,
          output_dir: outputDir,
        }),
  runDecompress: (sourceDir: string, outputDir: string, extraPassword = '') =>
    isDesktopMode()
      ? callDesktop<DecompressResult>('RunDecompress', sourceDir, outputDir, extraPassword)
      : callServer<DecompressResult>('RunDecompress', {
          source_dir: sourceDir,
          output_dir: outputDir,
          extra_password: extraPassword,
        }),
  probeWebDAV: () => callSingle<ProbeResult>('ProbeWebDAV'),
  scanPendingWebDAV: () => callSingle<PendingWebDAVSummary>('ScanPendingWebDAV'),
  runWebDAVArchive: () => callSingle<ArchiveResult>('RunWebDAVArchive'),
  getGitStatus: () => callSingle<RepoStatus>('GetGitStatus'),
  runGitPull: () => callSingle<SyncResult>('RunGitPull'),
  runGitPush: (message: string) =>
    isDesktopMode()
      ? callDesktop<SyncResult>('RunGitPush', message)
      : callServer<SyncResult>('RunGitPush', { message }),
}
