<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  LayoutDashboard,
  PlayCircle,
  Clock,
  SlidersHorizontal,
  Settings2,
  ScrollText,
  CheckCircle2,
  AlertCircle,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Sun,
  Moon,
  Monitor,
  Languages,
  X,
} from 'lucide-vue-next'
import AppLogo from './components/AppLogo.vue'
import TaskProgressFab from './components/TaskProgressFab.vue'
import TaskOverviewView from './views/TaskOverviewView.vue'
import ExecutionCenterView from './views/ExecutionCenterView.vue'
import SchedulerView from './views/SchedulerView.vue'
import SettingsView from './views/SettingsView.vue'
import SystemView from './views/SystemView.vue'
import LogsView from './views/LogsView.vue'
import { api, isDesktopMode, subscribeEvents } from './api/client'
import { setAppLocale } from './i18n'
import type {
  AppConfig,
  LogEntry,
  RunRequest,
  RunState,
  SchedulerStatus,
  SystemInfo,
  TargetWithStats,
  TaskHistoryResponse,
} from './types/api'

const { t } = useI18n()

type NavKey = 'overview' | 'execution' | 'scheduler' | 'settings' | 'system' | 'logs'
const activeNav = ref<NavKey>('overview')

const sidebarCollapsed = ref(false)
const mobileDrawerOpen = ref(false)

const systemInfo = ref<SystemInfo>({
  app_name: 'vtb_asmr_tool',
  display_name: 'VTB ASMR Tool',
  version: '3.0.0',
  mode: isDesktopMode() ? 'desktop' : 'server',
  os: '',
  arch: '',
  data_dir: '',
  config_path: '',
  logs_dir: '',
})

const config = ref<AppConfig>({
  language: 'zh-CN',
  theme: 'system',
  log_level: 'info',
  log_retention_days: 7,
  task_history_limit: 200,
  proxy_url: 'http://127.0.0.1:7890',
  site: {
    base_url: 'https://vtbasmr.cc',
    login_url: 'https://vtbasmr.cc/login?redirect_to=https://vtbasmr.cc/',
    username: '',
    password: '',
    cookie_header: '',
    resource_link_markers: ['https://pan.baidu.com/s'],
    request_timeout_sec: 30,
    use_system_proxy: true,
  },
  vtb_targets: [],
  fnos: {
    base_url: 'http://192.168.0.101:5666',
    username: '',
    password: '',
    cookie: '',
    device_id: '',
    appid: '116623829',
    product: 'netdisk',
    verify_ssl: false,
    use_system_proxy: false,
    transfer_root_dir: '/00-vtbasmr.net',
    nas_download_dir: '/vol2/1000/UserData/Download/BaiduNetdisk/asmrdh.net',
    local_download_dir: '/downloads',
    poll_interval_sec: 10,
    download_timeout_minutes: 240,
  },
  decompress: {
    output_dir: '/decompress',
    default_passwords: ['asmrdh.net'],
    max_depth: 3,
    skip_existing_same_size: true,
    cleanup_after_archive: true,
  },
  webdav: {
    enabled: true,
    url: 'http://192.168.0.102:5005',
    target_path: '/Share/Media/02-福利姬',
    username: '',
    password: '',
    verify_ssl: false,
    connect_timeout_sec: 5,
    skip_existing_same_size: true,
  },
  git_sync: {
    enabled: true,
    use_proxy: true,
    work_dir: './data/work',
    repo_url: '',
    branch: 'main',
    token: '',
    author_name: 'vtb-asmr-bot',
    author_email: 'bot@local',
  },
  scheduler: {
    enabled: false,
    mode: 'cron',
    interval_minutes: 360,
    daily_time: '03:00',
    cron_expression: '0 3 * * 0',
    run_git_pull: true,
    run_crawl: true,
    run_transfer: true,
    run_wait_download: true,
    run_decompress: true,
    run_webdav_archive: true,
    run_git_push: true,
  },
})

const pipelineState = ref<RunState>({
  running: false,
  run_id: '',
  trigger: '',
  summary: '',
  stages: [
    { id: 'git_pull', name: 'Git Pull', status: 'pending', message: '' },
    { id: 'crawl', name: 'Crawl', status: 'pending', message: '' },
    { id: 'fnos_auth', name: 'FNOS Auth', status: 'pending', message: '' },
    { id: 'transfer', name: 'Transfer & Download', status: 'pending', message: '' },
    { id: 'wait_download', name: 'Wait Download', status: 'pending', message: '' },
    { id: 'decompress', name: 'Decompress', status: 'pending', message: '' },
    { id: 'webdav_archive', name: 'WebDAV Archive', status: 'pending', message: '' },
    { id: 'git_push', name: 'Git Push', status: 'pending', message: '' },
  ],
})

const logs = ref<LogEntry[]>([])
const targets = ref<TargetWithStats[]>([])

const schedulerStatus = ref<SchedulerStatus>({
  enabled: false,
  mode: 'cron',
  cron_spec: '',
  next_run_at: '',
  last_run_at: '',
  last_result: '',
  last_summary: '',
  config_error: '',
})

const taskHistory = ref<TaskHistoryResponse>({
  records: [],
  summary: {
    total_runs: 0,
    success_runs: 0,
    partial_runs: 0,
    failed_runs: 0,
    cancelled_runs: 0,
    total_archived: 0,
    total_failed: 0,
    last_run_at: '',
  },
})

const historyLoading = ref(false)
const saving = ref(false)
const toast = ref<{ ok: boolean; text: string } | null>(null)
let toastTimer: number | null = null
let unsubscribe: (() => void) | null = null

const navItems = computed(() => [
  { key: 'overview' as NavKey, label: t('nav.overview'), icon: LayoutDashboard },
  { key: 'execution' as NavKey, label: t('nav.execution'), icon: PlayCircle },
  {
    key: 'scheduler' as NavKey,
    label: t('nav.scheduler'),
    icon: Clock,
    dot: schedulerStatus.value.enabled,
  },
  { key: 'settings' as NavKey, label: t('nav.settings'), icon: SlidersHorizontal },
  { key: 'system' as NavKey, label: t('nav.system'), icon: Settings2 },
  { key: 'logs' as NavKey, label: t('nav.logs'), icon: ScrollText },
])

const runningStageLabel = computed(() => {
  const stage = pipelineState.value.stages.find((s) => s.status === 'running')
  if (!stage) return t('topbar.runningBanner')
  return t(`stages.${stage.id}`, stage.name)
})

const completedStageCount = computed(() =>
  pipelineState.value.stages.filter(
    (s) => s.status === 'success' || s.status === 'skipped' || s.status === 'warning' || s.status === 'failed'
  ).length
)

function showToast(ok: boolean, text: string) {
  toast.value = { ok, text }
  if (toastTimer !== null) window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    toast.value = null
  }, 3500)
}

function applyTheme(theme: AppConfig['theme']) {
  const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
  const isDark = theme === 'dark' || (theme === 'system' && prefersDark)
  document.documentElement.classList.toggle('dark', isDark)
}

function selectNav(key: NavKey) {
  activeNav.value = key
  mobileDrawerOpen.value = false
}

async function fetchTaskHistory() {
  historyLoading.value = true
  try {
    taskHistory.value = await api.getTaskHistory()
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    historyLoading.value = false
  }
}

async function fetchTargets() {
  try {
    targets.value = (await api.getTargetsWithStats()) || []
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

function handleBackendEvent(ev: Record<string, unknown>) {
  const type = String(ev.type || '')

  if (type === 'log' && ev.entry && typeof ev.entry === 'object') {
    const entry = ev.entry as LogEntry
    logs.value.push(entry)
    if (logs.value.length > 500) {
      logs.value.splice(0, logs.value.length - 500)
    }
    return
  }

  if (type === 'pipeline_state' && ev.state && typeof ev.state === 'object') {
    pipelineState.value = ev.state as RunState
    return
  }

  if (type === 'scheduler_updated' && ev.scheduler && typeof ev.scheduler === 'object') {
    schedulerStatus.value = ev.scheduler as SchedulerStatus
    return
  }

  if (type === 'task_history_updated') {
    fetchTaskHistory()
    fetchTargets()
  }
}

async function bootstrap() {
  historyLoading.value = true
  try {
    const [info, cfg, status, history, targetStats] = await Promise.all([
      api.getSystemInfo(),
      api.getConfig(),
      api.getStatus(),
      api.getTaskHistory(),
      api.getTargetsWithStats(),
    ])
    systemInfo.value = info
    config.value = cfg
    pipelineState.value = status.pipeline
    logs.value = status.logs || []
    schedulerStatus.value = status.scheduler
    taskHistory.value = history
    targets.value = targetStats || []
    setAppLocale(cfg.language)
    applyTheme(cfg.theme)
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    historyLoading.value = false
  }
}

async function handleSaveConfig(next: AppConfig) {
  saving.value = true
  try {
    const saved = await api.updateConfig(next)
    config.value = saved
    setAppLocale(saved.language)
    applyTheme(saved.theme)
    const [sched, targetStats] = await Promise.all([
      api.getSchedulerStatus(),
      api.getTargetsWithStats(),
    ])
    schedulerStatus.value = sched
    targets.value = targetStats || []
    showToast(true, t('settings.saved'))
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  } finally {
    saving.value = false
  }
}

async function toggleLanguage() {
  const nextLang = config.value.language === 'en-US' ? 'zh-CN' : 'en-US'
  const nextCfg: AppConfig = { ...config.value, language: nextLang }
  config.value = nextCfg
  setAppLocale(nextLang)
  try {
    const saved = await api.updateConfig(nextCfg)
    config.value = saved
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function setThemeQuick(nextTheme: AppConfig['theme']) {
  if (config.value.theme === nextTheme) return
  const nextCfg: AppConfig = { ...config.value, theme: nextTheme }
  config.value = nextCfg
  applyTheme(nextTheme)
  try {
    const saved = await api.updateConfig(nextCfg)
    config.value = saved
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleDeleteRecord(id: string) {
  try {
    const res = await api.deleteTaskHistory(id)
    if (res.ok) {
      await fetchTaskHistory()
      showToast(true, t('overview.recordDeleted'))
    } else {
      showToast(false, res.error || 'Failed')
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleClearHistory() {
  try {
    const res = await api.clearTaskHistory()
    if (res.ok) {
      await fetchTaskHistory()
      showToast(true, t('overview.historyCleared'))
    } else {
      showToast(false, res.error || 'Failed')
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleStartPipeline(req: RunRequest) {
  try {
    pipelineState.value = await api.startPipeline(req)
    showToast(true, t('execution.started'))
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleCancelPipeline() {
  try {
    const ok = await api.cancelPipeline()
    if (ok) {
      showToast(true, t('execution.cancelled'))
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleTriggerScheduledNow() {
  try {
    const res = await api.triggerScheduledNow()
    if (res.ok) {
      activeNav.value = 'execution'
      showToast(true, t('execution.started'))
    } else {
      showToast(false, res.error || 'Failed')
    }
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

async function handleClearLogs() {
  try {
    await api.clearLogs()
    logs.value = []
    showToast(true, t('logs.cleared'))
  } catch (err) {
    showToast(false, err instanceof Error ? err.message : String(err))
  }
}

onMounted(() => {
  bootstrap()
  unsubscribe = subscribeEvents(handleBackendEvent)
})

onUnmounted(() => {
  unsubscribe?.()
  if (toastTimer !== null) window.clearTimeout(toastTimer)
})
</script>

<template>
  <div class="flex h-full flex-col overflow-hidden">
    <!-- Sticky Top AppBar (h-16) -->
    <header
      class="sticky top-0 z-30 flex h-16 shrink-0 items-center justify-between gap-3 px-4 md:px-6"
      style="
        background-color: var(--bg-surface-1);
        border-bottom: 1px solid var(--border-hairline);
      "
    >
      <!-- Left: Sidebar Toggle & Brand Lockup -->
      <div class="flex min-w-0 items-center gap-3">
        <!-- Mobile drawer trigger -->
        <button
          type="button"
          class="flex h-10 w-10 items-center justify-center rounded-lg transition-colors md:hidden"
          style="background-color: var(--bg-surface-2); color: var(--text-primary)"
          :title="t('topbar.toggleSidebar')"
          @click="mobileDrawerOpen = !mobileDrawerOpen"
        >
          <Menu class="h-5 w-5" />
        </button>

        <!-- Desktop collapse toggle -->
        <button
          type="button"
          class="hidden h-10 w-10 cursor-pointer items-center justify-center rounded-lg transition-colors md:flex"
          style="background-color: var(--bg-surface-2); color: var(--text-primary)"
          :title="t('topbar.toggleSidebar')"
          @click="sidebarCollapsed = !sidebarCollapsed"
        >
          <PanelLeftOpen v-if="sidebarCollapsed" class="h-5 w-5" />
          <PanelLeftClose v-else class="h-5 w-5" />
        </button>

        <!-- Brand Lockup -->
        <div
          class="flex min-w-0 cursor-pointer items-center gap-2.5"
          @click="selectNav('overview')"
        >
          <AppLogo :size="36" />
          <div class="flex min-w-0 items-center gap-2">
            <span
              class="truncate text-lg font-bold tracking-tight"
              style="color: var(--text-heading)"
            >
              VTB
            </span>
            <span
              class="rounded-md px-1.5 py-0.5 text-xs font-bold tracking-wide text-white"
              style="background-color: var(--accent)"
            >
              {{ t('app.badge') }}
            </span>
            <span
              class="font-mono-num hidden rounded-md px-2 py-0.5 text-xs font-medium sm:inline-block"
              style="background-color: var(--bg-surface-2); color: var(--text-muted)"
            >
              v{{ systemInfo.version }}
            </span>
          </div>
        </div>
      </div>

      <!-- Right: Live Running Pill + Utility Pill (Lang & Theme) -->
      <div class="flex shrink-0 items-center gap-2.5">
        <!-- Live Pipeline Pill -->
        <button
          v-if="pipelineState.running"
          type="button"
          class="hidden cursor-pointer items-center gap-2 rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors sm:inline-flex"
          style="
            background-color: var(--primary-soft);
            color: var(--primary);
            border: 1px solid rgba(33, 150, 243, 0.28);
          "
          @click="selectNav('execution')"
        >
          <span class="h-2 w-2 animate-pulse rounded-full" style="background-color: var(--status-ok)" />
          <span class="max-w-[160px] truncate">{{ runningStageLabel }}</span>
          <span class="font-mono-num font-semibold">
            {{ completedStageCount }} / {{ pipelineState.stages.length || 8 }}
          </span>
        </button>

        <!-- SublinkPro-style Rounded Utility Pill -->
        <div
          class="flex items-center gap-1 rounded-full p-1"
          style="
            background-color: var(--bg-surface-2);
            border: 1px solid var(--border-hairline);
          "
        >
          <!-- Language Toggle -->
          <button
            type="button"
            class="flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-3 text-xs font-semibold transition-colors"
            style="color: var(--text-primary)"
            :title="t('topbar.langSwitch')"
            @click="toggleLanguage"
          >
            <Languages class="h-3.5 w-3.5" style="color: var(--primary)" />
            <span>{{ config.language === 'en-US' ? 'EN' : t('topbar.langZh') }}</span>
          </button>

          <span class="h-4 w-px" style="background-color: var(--border-hairline)" />

          <!-- Theme 3-way Segmented Buttons -->
          <div class="flex items-center gap-0.5">
            <button
              type="button"
              class="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs font-medium transition-colors"
              :style="
                config.theme === 'light'
                  ? { backgroundColor: 'var(--accent)', color: '#ffffff' }
                  : { color: 'var(--text-secondary)' }
              "
              :title="t('topbar.themeLight')"
              @click="setThemeQuick('light')"
            >
              <Sun class="h-3.5 w-3.5" />
              <span class="hidden lg:inline">{{ t('topbar.themeLight') }}</span>
            </button>
            <button
              type="button"
              class="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs font-medium transition-colors"
              :style="
                config.theme === 'dark'
                  ? { backgroundColor: 'var(--accent)', color: '#ffffff' }
                  : { color: 'var(--text-secondary)' }
              "
              :title="t('topbar.themeDark')"
              @click="setThemeQuick('dark')"
            >
              <Moon class="h-3.5 w-3.5" />
              <span class="hidden lg:inline">{{ t('topbar.themeDark') }}</span>
            </button>
            <button
              type="button"
              class="flex h-8 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs font-medium transition-colors"
              :style="
                config.theme === 'system'
                  ? { backgroundColor: 'var(--accent)', color: '#ffffff' }
                  : { color: 'var(--text-secondary)' }
              "
              :title="t('topbar.themeSystem')"
              @click="setThemeQuick('system')"
            >
              <Monitor class="h-3.5 w-3.5" />
              <span class="hidden xl:inline">{{ t('topbar.themeSystem') }}</span>
            </button>
          </div>
        </div>
      </div>
    </header>

    <!-- Body Shell: Collapsible Sidebar + Full-Width Main Workspace -->
    <div class="relative flex min-h-0 flex-1 overflow-hidden">
      <!-- Mobile Drawer Backdrop -->
      <div
        v-if="mobileDrawerOpen"
        class="fixed inset-0 z-40 bg-black/50 backdrop-blur-[1px] md:hidden"
        @click="mobileDrawerOpen = false"
      />

      <!-- Mobile Slide-Over Sidebar -->
      <aside
        v-if="mobileDrawerOpen"
        class="fixed inset-y-0 left-0 z-50 flex w-[260px] flex-col p-4 md:hidden"
        style="
          background-color: var(--bg-surface-1);
          border-right: 1px solid var(--border-hairline);
          box-shadow: var(--shadow-card);
        "
      >
        <div class="mb-4 flex items-center justify-between px-1">
          <div class="flex items-center gap-2">
            <AppLogo :size="32" />
            <span class="text-base font-bold" style="color: var(--text-heading)">
              {{ t('app.displayName') }}
            </span>
          </div>
          <button
            type="button"
            class="flex h-8 w-8 items-center justify-center rounded-lg"
            style="color: var(--text-muted)"
            @click="mobileDrawerOpen = false"
          >
            <X class="h-5 w-5" />
          </button>
        </div>

        <nav class="flex flex-1 flex-col gap-1.5">
          <button
            v-for="item in navItems"
            :key="`mob-nav-${item.key}`"
            type="button"
            class="flex w-full items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm font-medium transition-colors"
            :style="
              activeNav === item.key
                ? {
                    backgroundColor: 'var(--accent-soft)',
                    color: 'var(--accent-text)',
                    fontWeight: '600',
                  }
                : { color: 'var(--text-secondary)' }
            "
            @click="selectNav(item.key)"
          >
            <component
              :is="item.icon"
              class="h-5 w-5 shrink-0"
              :style="{ color: activeNav === item.key ? 'var(--accent)' : '' }"
            />
            <span class="truncate">{{ item.label }}</span>
            <span
              v-if="item.dot"
              class="ml-auto h-2 w-2 rounded-full"
              style="background-color: var(--status-ok)"
            />
          </button>
        </nav>

        <div class="mt-auto pt-4">
          <div class="panel-sub p-3 text-xs" style="color: var(--text-muted)">
            <div class="font-semibold" style="color: var(--text-primary)">
              {{ systemInfo.mode === 'desktop' ? t('app.modeDesktop') : t('app.modeServer') }}
            </div>
            <div class="mt-1.5 flex items-center gap-2">
              <span
                class="h-2 w-2 rounded-full"
                :style="{ background: schedulerStatus.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }"
              />
              <span>{{ schedulerStatus.enabled ? t('status.scheduledActive') : t('status.scheduledOff') }}</span>
            </div>
          </div>
        </div>
      </aside>

      <!-- Desktop Collapsible Sidebar -->
      <aside
        class="hidden shrink-0 flex-col py-4 transition-all duration-200 md:flex"
        :class="sidebarCollapsed ? 'w-[72px] px-2.5' : 'w-[260px] px-3.5'"
        style="
          background-color: var(--bg-surface-1);
          border-right: 1px solid var(--border-hairline);
        "
      >
        <nav class="flex flex-1 flex-col gap-1.5">
          <button
            v-for="item in navItems"
            :key="`desk-nav-${item.key}`"
            type="button"
            class="group flex w-full cursor-pointer items-center rounded-xl py-2.5 text-sm font-medium transition-colors"
            :class="sidebarCollapsed ? 'justify-center px-2' : 'gap-3 px-3.5'"
            :style="
              activeNav === item.key
                ? {
                    backgroundColor: 'var(--accent-soft)',
                    color: 'var(--accent-text)',
                    fontWeight: '600',
                  }
                : { color: 'var(--text-secondary)' }
            "
            :title="sidebarCollapsed ? item.label : undefined"
            @click="selectNav(item.key)"
          >
            <div class="relative flex shrink-0 items-center justify-center">
              <component
                :is="item.icon"
                class="h-5 w-5 transition-transform duration-150 group-hover:scale-105"
                :style="{ color: activeNav === item.key ? 'var(--accent)' : '' }"
              />
              <span
                v-if="sidebarCollapsed && item.dot"
                class="absolute -right-1 -top-1 h-2 w-2 rounded-full"
                style="background-color: var(--status-ok)"
              />
            </div>
            <span v-if="!sidebarCollapsed" class="truncate">{{ item.label }}</span>
            <span
              v-if="!sidebarCollapsed && item.dot"
              class="ml-auto h-2 w-2 rounded-full"
              style="background-color: var(--status-ok)"
            />
          </button>
        </nav>

        <!-- Bottom Runtime Pill -->
        <div v-if="!sidebarCollapsed" class="mt-auto pt-4">
          <div class="panel-sub p-3.5 text-xs" style="color: var(--text-muted)">
            <div class="font-semibold" style="color: var(--text-primary)">
              {{ systemInfo.mode === 'desktop' ? t('app.modeDesktop') : t('app.modeServer') }}
            </div>
            <div class="mt-1.5 flex items-center gap-2">
              <span
                class="h-2 w-2 rounded-full"
                :style="{ background: schedulerStatus.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }"
              />
              <span class="truncate">
                {{ schedulerStatus.enabled ? t('status.scheduledActive') : t('status.scheduledOff') }}
              </span>
            </div>
          </div>
        </div>
      </aside>

      <!-- Main Workspace (Full Width, NO max-w-* cap) -->
      <main class="min-w-0 w-full flex-1 overflow-y-auto p-4 md:p-6">
        <div class="flex min-h-full w-full flex-col">
          <div class="w-full flex-1">
            <TaskOverviewView
              v-if="activeNav === 'overview'"
              :history="taskHistory"
              :loading="historyLoading"
              :pipeline="pipelineState"
              :scheduler-status="schedulerStatus"
              @refresh="fetchTaskHistory"
              @delete-record="handleDeleteRecord"
              @clear-history="handleClearHistory"
              @go-execution="selectNav('execution')"
              @trigger-scheduled="handleTriggerScheduledNow"
            />

            <ExecutionCenterView
              v-else-if="activeNav === 'execution'"
              :config="config"
              :pipeline="pipelineState"
              :targets="targets"
              @start-pipeline="handleStartPipeline"
              @cancel-pipeline="handleCancelPipeline"
              @refresh-targets="fetchTargets"
              @toast="showToast"
            />

            <SchedulerView
              v-else-if="activeNav === 'scheduler'"
              :config="config"
              :scheduler-status="schedulerStatus"
              :saving="saving"
              @save-config="handleSaveConfig"
              @trigger-now="handleTriggerScheduledNow"
              @toast="showToast"
            />

            <SettingsView
              v-else-if="activeNav === 'settings'"
              :config="config"
              :saving="saving"
              @save-config="handleSaveConfig"
              @toast="showToast"
            />

            <SystemView
              v-else-if="activeNav === 'system'"
              :config="config"
              :saving="saving"
              @save-config="handleSaveConfig"
            />

            <LogsView
              v-else
              :logs="logs"
              @clear-logs="handleClearLogs"
              @toast="showToast"
            />
          </div>

          <!-- Subtle Footer -->
          <footer
            class="mt-8 flex flex-wrap items-center justify-between gap-2 pt-4 text-xs"
            style="border-top: 1px solid var(--border-hairline); color: var(--text-muted)"
          >
            <span>{{ t('topbar.footerCopy', { version: systemInfo.version }) }}</span>
            <span>{{ systemInfo.display_name }}</span>
          </footer>
        </div>
      </main>
    </div>

    <!-- Floating Task Progress Card (hidden on Execution Center) -->
    <TaskProgressFab
      :pipeline="pipelineState"
      :visible="activeNav !== 'execution'"
      @open-execution="selectNav('execution')"
      @stop="handleCancelPipeline"
    />

    <!-- Toast Notification -->
    <div
      v-if="toast"
      class="panel fixed top-20 right-5 z-50 flex items-center gap-2.5 px-4 py-3 text-sm font-medium"
      :style="{
        borderColor: toast.ok ? 'var(--status-ok)' : 'var(--status-err)',
        color: toast.ok ? 'var(--status-ok)' : 'var(--status-err)',
      }"
    >
      <CheckCircle2 v-if="toast.ok" class="h-4 w-4 shrink-0" />
      <AlertCircle v-else class="h-4 w-4 shrink-0" />
      <span>{{ toast.text }}</span>
    </div>
  </div>
</template>
