export type CrawlMode = 'until_archived' | 'skip_archived' | 'all'
export type PageOrder = 'ascending' | 'descending'
export type SchedulerMode = 'interval' | 'daily' | 'cron'
export type ThemeMode = 'light' | 'dark' | 'system'

export interface SiteConfig {
  base_url: string
  login_url: string
  username: string
  password: string
  cookie_header: string
  resource_link_markers: string[]
  request_timeout_sec: number
  use_system_proxy: boolean
}

export interface VtbTarget {
  name: string
  url: string
  enabled: boolean
  crawl_mode: CrawlMode
  page_order: PageOrder
}

export interface TargetWithStats extends VtbTarget {
  archived_count: number
}

export interface FnosConfig {
  base_url: string
  username: string
  password: string
  cookie: string
  device_id: string
  appid: string
  product: string
  verify_ssl: boolean
  use_system_proxy: boolean
  transfer_root_dir: string
  nas_download_dir: string
  local_download_dir: string
  poll_interval_sec: number
  download_timeout_minutes: number
}

export interface DecompressConfig {
  output_dir: string
  default_passwords: string[]
  max_depth: number
  skip_existing_same_size: boolean
  cleanup_after_archive: boolean
}

export interface WebDAVConfig {
  enabled: boolean
  url: string
  target_path: string
  username: string
  password: string
  verify_ssl: boolean
  connect_timeout_sec: number
  skip_existing_same_size: boolean
}

export interface GitSyncConfig {
  enabled: boolean
  use_proxy: boolean
  work_dir: string
  repo_url: string
  branch: string
  token: string
  author_name: string
  author_email: string
}

export interface SchedulerConfig {
  enabled: boolean
  mode: SchedulerMode
  interval_minutes: number
  daily_time: string
  cron_expression: string
  run_git_pull: boolean
  run_crawl: boolean
  run_transfer: boolean
  run_wait_download: boolean
  run_decompress: boolean
  run_webdav_archive: boolean
  run_git_push: boolean
}

export interface AppConfig {
  language: string
  theme: ThemeMode
  log_level: string
  log_retention_days: number
  task_history_limit: number
  proxy_url: string
  site: SiteConfig
  vtb_targets: VtbTarget[]
  fnos: FnosConfig
  decompress: DecompressConfig
  webdav: WebDAVConfig
  git_sync: GitSyncConfig
  scheduler: SchedulerConfig
}

export interface SystemInfo {
  app_name: string
  display_name: string
  version: string
  mode: 'desktop' | 'server'
  os: string
  arch: string
  data_dir: string
  config_path: string
  logs_dir: string
}

export interface LogEntry {
  timestamp: string
  level: string
  source: string
  message: string
}

export type StageStatus = 'pending' | 'running' | 'success' | 'skipped' | 'warning' | 'failed'

export interface StageState {
  id: string
  name: string
  status: StageStatus
  message: string
  started_at?: string
  finished_at?: string
  duration_ms?: number
}

export interface RunState {
  running: boolean
  run_id: string
  trigger: string
  started_at?: string
  finished_at?: string
  batch_name?: string
  batch_root?: string
  log_file_path?: string
  summary: string
  error?: string
  stages: StageState[]
}

export interface RunRequest {
  trigger: string
  tag_names?: string[]
  run_git_pull: boolean
  run_crawl: boolean
  run_transfer: boolean
  run_wait_download: boolean
  run_decompress: boolean
  run_webdav_archive: boolean
  run_git_push: boolean
}

export interface SchedulerStatus {
  enabled: boolean
  mode: SchedulerMode
  cron_spec: string
  next_run_at: string
  last_run_at: string
  last_result: string
  last_summary: string
  config_error: string
}

export interface CronValidationResult {
  valid: boolean
  cron_spec: string
  next_runs: string[]
  error?: string
}

export interface ActionResult {
  ok: boolean
  message?: string
  error?: string
}

export interface StatusResponse {
  pipeline: RunState
  logs: LogEntry[]
  scheduler: SchedulerStatus
}

export interface TaskRecord {
  id: string
  trigger: string
  started_at: string
  finished_at: string
  duration_ms: number
  status: 'success' | 'partial' | 'failed' | 'cancelled'
  targets: string[]
  summary: string
  error?: string
  batch_name?: string
  batch_root?: string
  crawled_count: number
  transferred_count: number
  decompressed_count: number
  archived_count: number
  failed_count: number
  stages: StageState[]
}

export interface TaskHistorySummary {
  total_runs: number
  success_runs: number
  partial_runs: number
  failed_runs: number
  cancelled_runs: number
  total_archived: number
  total_failed: number
  last_run_at?: string
}

export interface TaskHistoryResponse {
  records: TaskRecord[]
  summary: TaskHistorySummary
}

export interface FnosStatus {
  configured: boolean
  has_cookie: boolean
  device_id: string
  base_url: string
  message: string
}

export interface AuthResult {
  cookie: string
  device_id: string
  appid: string
}

export interface FileTask {
  task_id: string
  name: string
  target_path: string
  status: string
  raw_status: number
  progress: number
  total_size: number
  finish_size: number
  speed: number
}

export interface DownloadLinkItem {
  link_type: string
  link_url: string
  link_text: string
}

export interface LogRecord {
  tag_name: string
  published_at: string
  saved_detail_file_path: string
  download_links: DownloadLinkItem[]
  archive_password?: string
}

export interface TransferResult {
  batch_root: string
  transferred_count: number
  failed_count: number
  download_submitted: boolean
  errors?: string[]
  summary: string
}

export interface TargetCrawlSummary {
  tag_name: string
  crawl_mode: string
  page_order: string
  processed_page_count: number
  processed_cover_count: number
  saved_detail_count: number
  skipped_archived_count: number
  archive_added_count: number
  stopped_reason: string
  error_message?: string
}

export interface BatchCrawlResult {
  crawl_summaries: TargetCrawlSummary[]
  failed_tag_names: string[]
  log_file_path: string
  records: LogRecord[]
  stopped_reason: string
  total_saved: number
}

export interface DiscoveredArchive {
  tag_name: string
  content_id: string
  published_date: string
  source_file_path: string
  format: string
  size_bytes: number
  final_output_dir: string
}

export interface DecompressResult {
  processed_count: number
  success_count: number
  failed_count: number
  summary: string
}

export interface ProbeResult {
  reachable: boolean
  status: number
  message: string
}

export interface PendingFile {
  local_path: string
  rel_path: string
  size_bytes: number
}

export interface PendingWebDAVSummary {
  output_dir: string
  total_files: number
  total_bytes: number
  files: PendingFile[]
}

export interface ArchiveResult {
  skipped: boolean
  skip_reason?: string
  total_files: number
  uploaded_files: number
  skipped_same_size: number
  failed_files: number
  uploaded_bytes: number
  errors?: string[]
  summary: string
}

export interface RepoStatus {
  work_dir: string
  is_repo: boolean
  branch: string
  remote_url: string
  last_commit: string
  last_commit_at: string
  changed_files: string[]
  clean: boolean
  error_message?: string
}

export interface SyncResult {
  action: string
  changed_count: number
  commit_hash?: string
  message: string
  files?: string[]
}
