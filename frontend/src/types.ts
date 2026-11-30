export type CrawlMode = 'until_archived' | 'skip_archived' | 'all'
export type PageOrder = 'ascending' | 'descending'

export interface WebAuthConfig {
  enabled: boolean
  username: string
  password: string
}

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
  cron_expr: string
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
  theme: string
  log_level: string
  log_retention_days: number
  proxy_url: string
  web_auth: WebAuthConfig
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
  version: string
  mode: string
  portable_data_dir: string
  config_path: string
  logs_dir: string
  scheduler_active: boolean
  next_cron_run: string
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

export interface FnosStatus {
  configured: boolean
  has_cookie: boolean
  device_id: string
  base_url: string
  message: string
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
