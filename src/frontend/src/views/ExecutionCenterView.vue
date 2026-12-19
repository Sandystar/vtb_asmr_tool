<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Play,
  Square,
  RefreshCw,
  PlugZap,
  Download,
  FolderSearch,
  CloudUpload,
  GitPullRequest,
  GitCommitHorizontal,
  CheckCircle2,
  AlertCircle,
  KeyRound,
  FileSearch,
  Send,
  Archive,
  PlayCircle,
} from 'lucide-vue-next'
import { api } from '../api/client'
import type {
  AppConfig,
  ArchiveResult,
  BatchCrawlResult,
  DecompressResult,
  DiscoveredArchive,
  FileTask,
  FnosStatus,
  LogRecord,
  PendingWebDAVSummary,
  ProbeResult,
  RepoStatus,
  RunRequest,
  RunState,
  StageStatus,
  SyncResult,
  TargetWithStats,
  TransferResult,
} from '../types/api'
import MainCard from '../components/MainCard.vue'

type StageFlagKey =
  | 'run_git_pull'
  | 'run_crawl'
  | 'run_transfer'
  | 'run_wait_download'
  | 'run_decompress'
  | 'run_webdav_archive'
  | 'run_git_push'

type ToolTab = 'crawl' | 'transfer' | 'archive' | 'git'

const props = defineProps<{
  config: AppConfig
  pipeline: RunState
  targets: TargetWithStats[]
}>()

const emit = defineEmits<{
  (e: 'start-pipeline', req: RunRequest): void
  (e: 'cancel-pipeline'): void
  (e: 'refresh-targets'): void
  (e: 'toast', ok: boolean, text: string): void
}>()

const { t } = useI18n()

const stageOptions: Array<{ key: StageFlagKey; labelKey: string }> = [
  { key: 'run_git_pull', labelKey: 'execution.runGitPull' },
  { key: 'run_crawl', labelKey: 'execution.runCrawl' },
  { key: 'run_transfer', labelKey: 'execution.runTransfer' },
  { key: 'run_wait_download', labelKey: 'execution.runWaitDownload' },
  { key: 'run_decompress', labelKey: 'execution.runDecompress' },
  { key: 'run_webdav_archive', labelKey: 'execution.runWebDAVArchive' },
  { key: 'run_git_push', labelKey: 'execution.runGitPush' },
]

const selectedStages = ref<Record<StageFlagKey, boolean>>({
  run_git_pull: true,
  run_crawl: true,
  run_transfer: true,
  run_wait_download: true,
  run_decompress: true,
  run_webdav_archive: true,
  run_git_push: true,
})

const selectedTargetNames = ref<string[]>([])
const initializedTargets = ref(false)

watch(
  () => props.targets,
  (list) => {
    const valid = new Set(list.map((x) => x.name))
    const kept = selectedTargetNames.value.filter((n) => valid.has(n))
    if (!initializedTargets.value && list.length > 0) {
      selectedTargetNames.value = list.filter((x) => x.enabled).map((x) => x.name)
      initializedTargets.value = true
    } else {
      selectedTargetNames.value = kept
    }
  },
  { immediate: true, deep: true }
)

const activeToolTab = ref<ToolTab>('crawl')

// Tab 1: Crawl
const testingLogin = ref(false)
const loginResult = ref<{ ok: boolean; text: string } | null>(null)
const crawling = ref(false)
const crawlResult = ref<BatchCrawlResult | null>(null)

// Tab 2: Transfer & NAS
const loadingFnos = ref(false)
const fnosStatus = ref<FnosStatus | null>(null)
const refreshingAuth = ref(false)
const crawlLogs = ref<string[]>([])
const selectedCrawlLog = ref('')
const parsingLog = ref(false)
const parsedRecords = ref<LogRecord[] | null>(null)
const transferring = ref(false)
const transferResult = ref<TransferResult | null>(null)
const loadingTasks = ref(false)
const downloadTasks = ref<FileTask[]>([])

// Tab 3: Decompress & WebDAV
const decompressSourceDir = ref(props.config.fnos.local_download_dir || '')
const decompressOutputDir = ref(props.config.decompress.output_dir || '')
const decompressExtraPwd = ref('')
const previewingDecompress = ref(false)
const previewArchives = ref<DiscoveredArchive[] | null>(null)
const runningDecompress = ref(false)
const decompressResult = ref<DecompressResult | null>(null)

const probingWebDAV = ref(false)
const webdavProbe = ref<ProbeResult | null>(null)
const scanningPending = ref(false)
const pendingSummary = ref<PendingWebDAVSummary | null>(null)
const archivingWebDAV = ref(false)
const archiveResult = ref<ArchiveResult | null>(null)

// Tab 4: Git Sync
const loadingGit = ref(false)
const gitStatus = ref<RepoStatus | null>(null)
const pullingGit = ref(false)
const pushingGit = ref(false)
const commitMessage = ref('')
const gitResult = ref<SyncResult | null>(null)

watch(
  () => [props.config.fnos.local_download_dir, props.config.decompress.output_dir],
  ([localDir, outDir]) => {
    if (!decompressSourceDir.value && localDir) decompressSourceDir.value = localDir
    if (!decompressOutputDir.value && outDir) decompressOutputDir.value = outDir
  }
)

watch(activeToolTab, (tab) => {
  if (tab === 'transfer' && !fnosStatus.value && !loadingFnos.value) {
    void loadTransferContext()
  } else if (tab === 'git' && !gitStatus.value && !loadingGit.value) {
    void loadGitStatus()
  }
})

const progressPct = computed(() => {
  const stages = props.pipeline.stages
  if (!stages.length) return 0
  let score = 0
  for (const s of stages) {
    if (s.status === 'success' || s.status === 'skipped' || s.status === 'warning' || s.status === 'failed') {
      score += 1
    } else if (s.status === 'running') {
      score += 0.5
    }
  }
  return Math.min(100, Math.round((score / stages.length) * 100))
})

const hasSelectedStage = computed(() => Object.values(selectedStages.value).some(Boolean))
const allTargetsSelected = computed(
  () => props.targets.length > 0 && selectedTargetNames.value.length === props.targets.length
)

const pipelineStatusColor = computed(() => {
  if (props.pipeline.running) return 'var(--status-ok)'
  if (props.pipeline.error) return 'var(--status-err)'
  if (props.pipeline.stages.some((s) => s.status === 'failed')) return 'var(--status-err)'
  if (props.pipeline.stages.some((s) => s.status === 'warning')) return 'var(--status-warn)'
  if (props.pipeline.stages.length > 0) return 'var(--status-ok)'
  return 'var(--text-muted)'
})

const pipelineStatusText = computed(() => {
  if (props.pipeline.running) return t('status.running')
  if (props.pipeline.error || props.pipeline.stages.some((s) => s.status === 'failed')) return t('status.failed')
  if (props.pipeline.stages.some((s) => s.status === 'warning')) return t('status.warning')
  if (props.pipeline.stages.length > 0) return t('status.success')
  return t('status.idle')
})

function stageBadgeStyle(status: StageStatus): Record<string, string> {
  switch (status) {
    case 'running':
      return {
        backgroundColor: 'var(--primary-soft)',
        color: 'var(--primary)',
        borderColor: 'rgba(33, 150, 243, 0.35)',
      }
    case 'success':
      return {
        backgroundColor: 'var(--status-ok-soft)',
        color: 'var(--status-ok)',
        borderColor: 'rgba(0, 200, 83, 0.32)',
      }
    case 'warning':
      return {
        backgroundColor: 'var(--status-warn-soft)',
        color: 'var(--status-warn)',
        borderColor: 'rgba(217, 119, 6, 0.32)',
      }
    case 'failed':
      return {
        backgroundColor: 'var(--status-err-soft)',
        color: 'var(--status-err)',
        borderColor: 'rgba(244, 67, 54, 0.35)',
      }
    case 'skipped':
      return {
        backgroundColor: 'var(--bg-surface-2)',
        color: 'var(--text-muted)',
        borderColor: 'var(--border-hairline)',
      }
    default:
      return {
        backgroundColor: 'var(--bg-surface-2)',
        color: 'var(--text-secondary)',
        borderColor: 'var(--border-hairline)',
      }
  }
}

function stageLabel(id: string, fallback: string): string {
  const key = `stages.${id}`
  const translated = t(key)
  return translated === key ? fallback : translated
}

function stageStatusLabel(status: StageStatus): string {
  return t(`status.${status}`)
}

function formatDuration(ms?: number): string {
  if (!ms || ms <= 0) return '--'
  if (ms < 1000) return `${ms}ms`
  const sec = ms / 1000
  if (sec < 60) return `${sec.toFixed(1)}s`
  const min = Math.floor(sec / 60)
  const rem = Math.round(sec % 60)
  return `${min}m ${rem}s`
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let val = bytes
  let idx = 0
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  return `${val.toFixed(idx === 0 ? 0 : 1)} ${units[idx]}`
}

function toggleTarget(name: string) {
  const idx = selectedTargetNames.value.indexOf(name)
  if (idx >= 0) {
    selectedTargetNames.value.splice(idx, 1)
  } else {
    selectedTargetNames.value.push(name)
  }
}

function toggleSelectAllTargets() {
  if (allTargetsSelected.value) {
    selectedTargetNames.value = []
  } else {
    selectedTargetNames.value = props.targets.map((x) => x.name)
  }
}

function runFullPipeline() {
  const chosenTargets =
    selectedTargetNames.value.length > 0
      ? [...selectedTargetNames.value]
      : props.targets.filter((x) => x.enabled).map((x) => x.name)
  emit('start-pipeline', {
    trigger: 'manual',
    tag_names: chosenTargets,
    run_git_pull: true,
    run_crawl: true,
    run_transfer: true,
    run_wait_download: true,
    run_decompress: true,
    run_webdav_archive: true,
    run_git_push: true,
  })
}

function runSelectedPipeline() {
  const chosenTargets =
    selectedTargetNames.value.length > 0
      ? [...selectedTargetNames.value]
      : props.targets.filter((x) => x.enabled).map((x) => x.name)
  emit('start-pipeline', {
    trigger: 'manual',
    tag_names: chosenTargets,
    ...selectedStages.value,
  })
}

function errMsg(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

async function onTestSiteLogin() {
  testingLogin.value = true
  loginResult.value = null
  try {
    const msg = await api.testSiteLogin()
    loginResult.value = { ok: true, text: msg || t('status.success') }
    emit('toast', true, msg || t('status.success'))
  } catch (err) {
    const text = errMsg(err)
    loginResult.value = { ok: false, text }
    emit('toast', false, text)
  } finally {
    testingLogin.value = false
  }
}

async function onRunCrawl() {
  crawling.value = true
  crawlResult.value = null
  try {
    const chosen =
      selectedTargetNames.value.length > 0
        ? [...selectedTargetNames.value]
        : props.targets.filter((x) => x.enabled).map((x) => x.name)
    const res = await api.runCrawl(chosen)
    crawlResult.value = res
    emit('toast', res.failed_tag_names.length === 0, `${res.stopped_reason} (${res.total_saved})`)
    emit('refresh-targets')
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    crawling.value = false
  }
}

async function loadTransferContext() {
  loadingFnos.value = true
  try {
    const [status, logs] = await Promise.all([api.getFnosStatus(), api.listCrawlLogs()])
    fnosStatus.value = status
    crawlLogs.value = logs
    if (!selectedCrawlLog.value && logs.length > 0) {
      selectedCrawlLog.value = logs[0]
    }
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    loadingFnos.value = false
  }
}

async function onRefreshFnosAuth() {
  refreshingAuth.value = true
  try {
    await api.refreshFnosAuth()
    fnosStatus.value = await api.getFnosStatus()
    emit('toast', true, t('status.success'))
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    refreshingAuth.value = false
  }
}

async function onParseCrawlLog() {
  if (!selectedCrawlLog.value) return
  parsingLog.value = true
  parsedRecords.value = null
  try {
    parsedRecords.value = await api.parseCrawlLog(selectedCrawlLog.value)
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    parsingLog.value = false
  }
}

async function onTransferFromLog() {
  if (!selectedCrawlLog.value) return
  transferring.value = true
  transferResult.value = null
  try {
    const res = await api.transferFromLog(selectedCrawlLog.value)
    transferResult.value = res
    emit('toast', res.failed_count === 0, res.summary)
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    transferring.value = false
  }
}

async function onListDownloadTasks() {
  loadingTasks.value = true
  try {
    downloadTasks.value = await api.listDownloadTasks()
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    loadingTasks.value = false
  }
}

async function onPreviewDecompress() {
  previewingDecompress.value = true
  previewArchives.value = null
  try {
    previewArchives.value = await api.previewDecompress(
      decompressSourceDir.value.trim(),
      decompressOutputDir.value.trim()
    )
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    previewingDecompress.value = false
  }
}

async function onRunDecompress() {
  runningDecompress.value = true
  decompressResult.value = null
  try {
    const res = await api.runDecompress(
      decompressSourceDir.value.trim(),
      decompressOutputDir.value.trim(),
      decompressExtraPwd.value
    )
    decompressResult.value = res
    emit('toast', res.failed_count === 0, res.summary)
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    runningDecompress.value = false
  }
}

async function onProbeWebDAV() {
  probingWebDAV.value = true
  webdavProbe.value = null
  try {
    const res = await api.probeWebDAV()
    webdavProbe.value = res
    emit('toast', res.reachable, res.message)
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    probingWebDAV.value = false
  }
}

async function onScanPendingWebDAV() {
  scanningPending.value = true
  pendingSummary.value = null
  try {
    pendingSummary.value = await api.scanPendingWebDAV()
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    scanningPending.value = false
  }
}

async function onRunWebDAVArchive() {
  archivingWebDAV.value = true
  archiveResult.value = null
  try {
    const res = await api.runWebDAVArchive()
    archiveResult.value = res
    emit('toast', res.failed_files === 0, res.summary)
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    archivingWebDAV.value = false
  }
}

async function loadGitStatus() {
  loadingGit.value = true
  try {
    gitStatus.value = await api.getGitStatus()
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    loadingGit.value = false
  }
}

async function onGitPull() {
  pullingGit.value = true
  gitResult.value = null
  try {
    const res = await api.runGitPull()
    gitResult.value = res
    emit('toast', true, res.message)
    await loadGitStatus()
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    pullingGit.value = false
  }
}

async function onGitPush() {
  pushingGit.value = true
  gitResult.value = null
  try {
    const res = await api.runGitPush(commitMessage.value.trim())
    gitResult.value = res
    commitMessage.value = ''
    emit('toast', true, res.message)
    await loadGitStatus()
  } catch (err) {
    emit('toast', false, errMsg(err))
  } finally {
    pushingGit.value = false
  }
}

function fileBasename(path: string): string {
  const parts = path.split(/[/\\]/)
  return parts[parts.length - 1] || path
}
</script>

<template>
  <div class="flex h-full w-full flex-col gap-5">
    <!-- Top Compact Live Pipeline Progress Card -->
    <MainCard :title="t('execution.pipelineTitle')">
      <template #secondary>
        <button
          class="btn btn-outlined h-[38px] text-sm"
          :disabled="pipeline.running || !hasSelectedStage"
          @click="runSelectedPipeline"
        >
          <PlayCircle class="h-4 w-4" />
          {{ t('execution.customStages') }}
        </button>
        <button
          v-if="!pipeline.running"
          class="btn btn-primary h-[38px] text-sm font-semibold"
          @click="runFullPipeline"
        >
          <Play class="h-4 w-4" />
          {{ t('execution.startPipeline') }}
        </button>
        <button
          v-else
          class="btn btn-danger h-[38px] text-sm font-semibold"
          @click="emit('cancel-pipeline')"
        >
          <Square class="h-4 w-4" />
          {{ t('execution.cancelPipeline') }}
        </button>
      </template>

      <div v-if="pipeline.running || pipeline.stages.length > 0" class="flex flex-col gap-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex min-w-0 items-center gap-2.5">
            <span class="h-2.5 w-2.5 shrink-0 rounded-full" :style="{ backgroundColor: pipelineStatusColor }" />
            <span class="text-sm font-semibold" style="color: var(--text-heading)">{{ pipelineStatusText }}</span>
            <span v-if="pipeline.batch_name" class="code-chip">{{ pipeline.batch_name }}</span>
            <span v-if="pipeline.summary" class="truncate text-sm" style="color: var(--text-secondary)">
              {{ pipeline.summary }}
            </span>
          </div>
          <span class="font-mono-num text-xs font-semibold" style="color: var(--text-secondary)">
            {{ progressPct }}%
          </span>
        </div>

        <div class="h-2 w-full overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
          <div
            class="h-full rounded-full transition-all duration-300"
            :style="{
              width: `${progressPct}%`,
              backgroundColor: pipeline.error ? 'var(--status-err)' : 'var(--accent)',
            }"
          />
        </div>

        <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4 xl:grid-cols-8">
          <div
            v-for="stage in pipeline.stages"
            :key="stage.id"
            class="flex min-w-0 flex-col justify-between gap-1.5 rounded-lg border px-3 py-2.5"
            :style="stageBadgeStyle(stage.status)"
          >
            <div class="flex items-center justify-between gap-1.5">
              <span class="truncate text-xs font-semibold">{{ stageLabel(stage.id, stage.name) }}</span>
              <span class="font-mono-num shrink-0 text-[11px] opacity-80">
                {{ formatDuration(stage.duration_ms) }}
              </span>
            </div>
            <div class="flex items-center justify-between gap-1.5 text-[11px]">
              <span class="shrink-0 font-medium">{{ stageStatusLabel(stage.status) }}</span>
              <span v-if="stage.message" class="truncate opacity-80" :title="stage.message">
                {{ stage.message }}
              </span>
            </div>
          </div>
        </div>

        <div
          v-if="pipeline.error"
          class="flex items-center gap-2 rounded-lg border px-3 py-2 text-sm"
          style="
            background: var(--status-err-soft);
            border-color: rgba(244, 67, 54, 0.3);
            color: var(--status-err);
          "
        >
          <AlertCircle class="h-4 w-4 shrink-0" />
          <span class="min-w-0 truncate">{{ pipeline.error }}</span>
        </div>
      </div>

      <div v-else class="flex flex-wrap items-center justify-between gap-3 py-1">
        <div class="flex items-center gap-2.5">
          <span class="h-2.5 w-2.5 rounded-full" style="background: var(--text-muted)" />
          <span class="text-sm font-medium" style="color: var(--text-heading)">{{ t('status.idle') }}</span>
          <span v-if="pipeline.summary" class="text-sm" style="color: var(--text-muted)">{{ pipeline.summary }}</span>
        </div>
        <span class="font-mono-num text-xs" style="color: var(--text-muted)">
          {{ t('common.items', { n: selectedTargetNames.length }) }}
        </span>
      </div>
    </MainCard>

    <!-- Bottom Balanced 50/50 Grid -->
    <div class="grid min-h-0 flex-1 grid-cols-1 items-stretch gap-5 xl:grid-cols-2">
      <!-- Left MainCard: Pipeline Stages & Targets -->
      <MainCard :title="t('execution.presetTargets')" class="flex h-full flex-col">
        <template #secondary>
          <button class="btn btn-outlined h-[38px] text-sm" @click="emit('refresh-targets')">
            <RefreshCw class="h-4 w-4" />
            {{ t('common.refresh') }}
          </button>
          <button class="btn btn-outlined h-[38px] text-sm" @click="toggleSelectAllTargets">
            {{ allTargetsSelected ? t('common.deselectAll') : t('common.selectAll') }}
          </button>
        </template>

        <div class="flex flex-col gap-5">
          <!-- 7 Stage Toggles -->
          <div class="flex flex-col gap-2.5">
            <div class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-muted)">
              {{ t('execution.customStages') }}
            </div>
            <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-4">
              <button
                v-for="opt in stageOptions"
                :key="opt.key"
                type="button"
                class="flex h-12 items-center justify-center rounded-lg border px-3 text-sm font-medium transition-colors"
                :style="{
                  backgroundColor: selectedStages[opt.key] ? 'var(--accent-soft)' : 'var(--bg-surface-2)',
                  borderColor: selectedStages[opt.key] ? 'var(--accent)' : 'var(--border-hairline)',
                  color: selectedStages[opt.key] ? 'var(--accent-text)' : 'var(--text-secondary)',
                }"
                @click="selectedStages[opt.key] = !selectedStages[opt.key]"
              >
                <span class="truncate">{{ t(opt.labelKey) }}</span>
              </button>
            </div>
          </div>

          <!-- Minimal Clickable Target Cards (no left checkbox icon) -->
          <div class="flex flex-col gap-2.5">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-muted)">
                {{ t('settings.tabTargets') }}
              </span>
              <span class="font-mono-num text-xs" style="color: var(--text-muted)">
                {{ selectedTargetNames.length }} / {{ targets.length }}
              </span>
            </div>

            <div
              v-if="targets.length === 0"
              class="panel-sub p-6 text-center text-sm"
              style="color: var(--text-muted)"
            >
              {{ t('execution.noTargets') }}
            </div>
            <div v-else class="flex flex-col gap-2.5">
              <button
                v-for="target in targets"
                :key="target.name"
                type="button"
                class="flex w-full min-w-0 flex-col gap-1.5 rounded-xl border p-3.5 text-left transition-colors"
                :style="{
                  backgroundColor: selectedTargetNames.includes(target.name)
                    ? 'var(--accent-soft)'
                    : 'var(--bg-surface-2)',
                  borderColor: selectedTargetNames.includes(target.name)
                    ? 'var(--accent)'
                    : 'var(--border-hairline)',
                }"
                @click="toggleTarget(target.name)"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate text-sm font-semibold" style="color: var(--text-heading)">
                    {{ target.name }}
                  </span>
                  <div class="flex shrink-0 items-center gap-1.5">
                    <span class="code-chip !py-0.5 !text-[11px]">
                      {{ t('execution.archivedBadge', { n: target.archived_count }) }}
                    </span>
                    <span
                      class="chip !py-0.5 !text-[11px]"
                      :style="{
                        background: target.enabled ? 'var(--status-ok-soft)' : 'var(--bg-surface-1)',
                        color: target.enabled ? 'var(--status-ok)' : 'var(--text-muted)',
                      }"
                    >
                      {{ target.enabled ? t('common.enabled') : t('common.disabled') }}
                    </span>
                  </div>
                </div>
                <div class="font-mono-num truncate text-xs" style="color: var(--text-muted)" :title="target.url">
                  {{ target.url }}
                </div>
              </button>
            </div>
          </div>
        </div>
      </MainCard>

      <!-- Right MainCard: Single-Step Operations -->
      <MainCard :title="t('execution.quickTools')" class="flex h-full flex-col">
        <div class="flex flex-col gap-4">
          <!-- 4 Single-Row Segmented Tabs -->
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <button
              type="button"
              class="btn h-[38px] text-sm"
              :class="activeToolTab === 'crawl' ? 'btn-primary' : 'btn-outlined'"
              @click="activeToolTab = 'crawl'"
            >
              {{ t('execution.runCrawl') }}
            </button>
            <button
              type="button"
              class="btn h-[38px] text-sm"
              :class="activeToolTab === 'transfer' ? 'btn-primary' : 'btn-outlined'"
              @click="activeToolTab = 'transfer'"
            >
              {{ t('execution.runTransfer') }}
            </button>
            <button
              type="button"
              class="btn h-[38px] text-sm"
              :class="activeToolTab === 'archive' ? 'btn-primary' : 'btn-outlined'"
              @click="activeToolTab = 'archive'"
            >
              {{ t('settings.tabStorage') }}
            </button>
            <button
              type="button"
              class="btn h-[38px] text-sm"
              :class="activeToolTab === 'git' ? 'btn-primary' : 'btn-outlined'"
              @click="activeToolTab = 'git'"
            >
              {{ t('execution.tabGit') }}
            </button>
          </div>

          <!-- Tab 1: Crawl -->
          <div v-if="activeToolTab === 'crawl'" class="flex flex-col gap-3">
            <div class="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="testingLogin"
                @click="onTestSiteLogin"
              >
                <PlugZap class="h-4 w-4" />
                {{ testingLogin ? t('common.testing') : t('execution.testLogin') }}
              </button>
              <button
                type="button"
                class="btn btn-primary h-[38px] text-sm"
                :disabled="crawling"
                @click="onRunCrawl"
              >
                <Play class="h-4 w-4" />
                {{ crawling ? t('status.running') : t('execution.runCrawl') }}
              </button>
            </div>

            <div
              v-if="loginResult"
              class="panel-sub flex items-center gap-2 px-3.5 py-2.5 text-sm"
              :style="{ color: loginResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
            >
              <CheckCircle2 v-if="loginResult.ok" class="h-4 w-4 shrink-0" />
              <AlertCircle v-else class="h-4 w-4 shrink-0" />
              <span class="min-w-0 truncate">{{ loginResult.text }}</span>
            </div>

            <div v-if="crawlResult" class="panel-sub flex flex-col gap-2.5 p-3.5 text-sm">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="font-semibold" style="color: var(--text-heading)">{{ crawlResult.stopped_reason }}</span>
                <div class="flex items-center gap-1.5">
                  <span class="code-chip">{{ crawlResult.total_saved }}</span>
                  <span
                    v-if="crawlResult.failed_tag_names.length > 0"
                    class="chip"
                    style="background: var(--status-err-soft); color: var(--status-err)"
                  >
                    {{ t('overview.failedCount', { n: crawlResult.failed_tag_names.length }) }}
                  </span>
                </div>
              </div>
              <div class="flex flex-col gap-1.5">
                <div
                  v-for="s in crawlResult.crawl_summaries"
                  :key="s.tag_name"
                  class="flex items-center justify-between gap-2 text-xs"
                  style="color: var(--text-secondary)"
                >
                  <span class="truncate font-semibold" style="color: var(--text-primary)">{{ s.tag_name }}</span>
                  <span class="font-mono-num shrink-0">
                    +{{ s.saved_detail_count }} / {{ s.skipped_archived_count }}
                  </span>
                </div>
              </div>
            </div>
          </div>

          <!-- Tab 2: Transfer & NAS -->
          <div v-else-if="activeToolTab === 'transfer'" class="flex flex-col gap-3">
            <div class="panel-sub flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-sm">
              <div class="flex min-w-0 items-center gap-2">
                <span
                  class="h-2.5 w-2.5 shrink-0 rounded-full"
                  :style="{
                    backgroundColor: fnosStatus?.has_cookie
                      ? 'var(--status-ok)'
                      : fnosStatus?.configured
                        ? 'var(--status-warn)'
                        : 'var(--text-muted)',
                  }"
                />
                <span class="truncate font-mono-num text-xs" style="color: var(--text-primary)">
                  {{ fnosStatus?.base_url || t('common.noData') }}
                </span>
                <span v-if="fnosStatus?.device_id" class="code-chip !py-0.5 !text-[11px]">
                  {{ fnosStatus.device_id }}
                </span>
              </div>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="btn btn-outlined h-[38px] text-sm"
                  :disabled="loadingFnos"
                  @click="loadTransferContext"
                >
                  <RefreshCw class="h-4 w-4" :class="{ 'animate-spin': loadingFnos }" />
                  {{ t('common.refresh') }}
                </button>
                <button
                  type="button"
                  class="btn btn-outlined h-[38px] text-sm"
                  :disabled="refreshingAuth"
                  @click="onRefreshFnosAuth"
                >
                  <KeyRound class="h-4 w-4" />
                  {{ t('execution.refreshFnos') }}
                </button>
              </div>
            </div>

            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-32 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('execution.selectCrawlLog') }}
              </label>
              <select v-model="selectedCrawlLog" class="input-base h-[38px] min-w-0 flex-1 font-mono-num">
                <option value="" disabled>{{ t('common.none') }}</option>
                <option v-for="path in crawlLogs" :key="path" :value="path">
                  {{ fileBasename(path) }}
                </option>
              </select>
            </div>

            <div class="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="!selectedCrawlLog || parsingLog"
                @click="onParseCrawlLog"
              >
                <FileSearch class="h-4 w-4" />
                {{ t('execution.parseLog') }}
              </button>
              <button
                type="button"
                class="btn btn-primary h-[38px] text-sm"
                :disabled="!selectedCrawlLog || transferring"
                @click="onTransferFromLog"
              >
                <Send class="h-4 w-4" />
                {{ t('execution.transferLog') }}
              </button>
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="loadingTasks"
                @click="onListDownloadTasks"
              >
                <Download class="h-4 w-4" />
                {{ t('execution.listDownloads') }}
              </button>
            </div>

            <div v-if="parsedRecords" class="panel-sub flex items-center justify-between px-3.5 py-2 text-xs">
              <span style="color: var(--text-secondary)">{{ fileBasename(selectedCrawlLog) }}</span>
              <span class="code-chip">{{ t('common.items', { n: parsedRecords.length }) }}</span>
            </div>

            <div v-if="transferResult" class="panel-sub flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-sm">
              <span class="truncate" style="color: var(--text-primary)">{{ transferResult.summary }}</span>
              <span class="code-chip">{{ transferResult.transferred_count }} / {{ transferResult.failed_count }}</span>
            </div>

            <div v-if="downloadTasks.length > 0" class="flex flex-col gap-2">
              <div
                v-for="task in downloadTasks"
                :key="task.task_id"
                class="panel-sub flex flex-col gap-1.5 px-3.5 py-2.5 text-xs"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate font-semibold" style="color: var(--text-heading)">{{ task.name }}</span>
                  <span class="font-mono-num shrink-0" style="color: var(--text-secondary)">
                    {{ Math.round(task.progress) }}% · {{ formatBytes(task.speed) }}/s
                  </span>
                </div>
                <div class="h-1.5 overflow-hidden rounded-full" style="background: var(--bg-surface-3)">
                  <div
                    class="h-full rounded-full"
                    style="background: var(--primary)"
                    :style="{ width: `${Math.min(100, Math.max(0, task.progress))}%` }"
                  />
                </div>
              </div>
            </div>
          </div>

          <!-- Tab 3: Decompress & WebDAV -->
          <div v-else-if="activeToolTab === 'archive'" class="flex flex-col gap-3">
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-28 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('execution.sourceDir') }}
              </label>
              <input v-model="decompressSourceDir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-28 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('execution.outputDir') }}
              </label>
              <input v-model="decompressOutputDir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-28 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('execution.extraPassword') }}
              </label>
              <input v-model="decompressExtraPwd" type="password" class="input-base h-[38px] min-w-0 flex-1" />
            </div>
            <div class="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="previewingDecompress"
                @click="onPreviewDecompress"
              >
                <FolderSearch class="h-4 w-4" />
                {{ t('execution.preview') }}
              </button>
              <button
                type="button"
                class="btn btn-primary h-[38px] text-sm"
                :disabled="runningDecompress"
                @click="onRunDecompress"
              >
                <Archive class="h-4 w-4" />
                {{ t('execution.decompressNow') }}
              </button>
            </div>

            <div v-if="previewArchives" class="panel-sub flex items-center justify-between px-3.5 py-2 text-xs">
              <span style="color: var(--text-secondary)">{{ t('execution.preview') }}</span>
              <span class="code-chip">{{ t('common.items', { n: previewArchives.length }) }}</span>
            </div>
            <div v-if="decompressResult" class="panel-sub flex items-center justify-between gap-2 px-3.5 py-2 text-sm">
              <span class="truncate">{{ decompressResult.summary }}</span>
              <span class="code-chip">{{ decompressResult.success_count }} / {{ decompressResult.failed_count }}</span>
            </div>

            <div class="my-1 border-t" style="border-color: var(--border-hairline)" />

            <div class="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="probingWebDAV"
                @click="onProbeWebDAV"
              >
                <PlugZap class="h-4 w-4" />
                {{ t('execution.probeWebDAV') }}
              </button>
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="scanningPending"
                @click="onScanPendingWebDAV"
              >
                <FolderSearch class="h-4 w-4" />
                {{ t('execution.scanPending') }}
              </button>
              <button
                type="button"
                class="btn btn-primary h-[38px] text-sm"
                :disabled="archivingWebDAV"
                @click="onRunWebDAVArchive"
              >
                <CloudUpload class="h-4 w-4" />
                {{ t('execution.archiveNow') }}
              </button>
            </div>

            <div
              v-if="webdavProbe"
              class="panel-sub flex items-center gap-2 px-3.5 py-2 text-sm"
              :style="{ color: webdavProbe.reachable ? 'var(--status-ok)' : 'var(--status-err)' }"
            >
              <CheckCircle2 v-if="webdavProbe.reachable" class="h-4 w-4 shrink-0" />
              <AlertCircle v-else class="h-4 w-4 shrink-0" />
              <span class="truncate">{{ webdavProbe.status }} · {{ webdavProbe.message }}</span>
            </div>
            <div v-if="pendingSummary" class="panel-sub flex items-center justify-between gap-2 px-3.5 py-2 text-xs">
              <span class="truncate font-mono-num" style="color: var(--text-secondary)">
                {{ pendingSummary.output_dir }}
              </span>
              <span class="code-chip shrink-0">
                {{ pendingSummary.total_files }} · {{ formatBytes(pendingSummary.total_bytes) }}
              </span>
            </div>
            <div v-if="archiveResult" class="panel-sub flex items-center justify-between gap-2 px-3.5 py-2 text-sm">
              <span class="truncate">{{ archiveResult.summary }}</span>
              <span class="code-chip">{{ archiveResult.uploaded_files }} / {{ archiveResult.failed_files }}</span>
            </div>
          </div>

          <!-- Tab 4: Git Sync -->
          <div v-else class="flex flex-col gap-3">
            <div class="panel-sub flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-sm">
              <div class="flex min-w-0 items-center gap-2">
                <span class="code-chip">{{ gitStatus?.branch || '--' }}</span>
                <span
                  class="chip"
                  :style="{
                    background: gitStatus?.clean ? 'var(--status-ok-soft)' : 'var(--status-warn-soft)',
                    color: gitStatus?.clean ? 'var(--status-ok)' : 'var(--status-warn)',
                  }"
                >
                  {{ gitStatus ? t('common.items', { n: gitStatus.changed_files.length }) : '--' }}
                </span>
                <span class="truncate text-xs" style="color: var(--text-muted)">
                  {{ gitStatus?.last_commit || '--' }}
                </span>
              </div>
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="loadingGit"
                @click="loadGitStatus"
              >
                <RefreshCw class="h-4 w-4" :class="{ 'animate-spin': loadingGit }" />
                {{ t('common.refresh') }}
              </button>
            </div>

            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-28 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('execution.commitMessage') }}
              </label>
              <input v-model="commitMessage" class="input-base h-[38px] min-w-0 flex-1" placeholder="chore: sync archive" />
            </div>

            <div class="flex flex-wrap items-center gap-2.5">
              <button
                type="button"
                class="btn btn-outlined h-[38px] text-sm"
                :disabled="pullingGit"
                @click="onGitPull"
              >
                <GitPullRequest class="h-4 w-4" />
                {{ t('execution.gitPull') }}
              </button>
              <button
                type="button"
                class="btn btn-primary h-[38px] text-sm"
                :disabled="pushingGit"
                @click="onGitPush"
              >
                <GitCommitHorizontal class="h-4 w-4" />
                {{ t('execution.gitPush') }}
              </button>
            </div>

            <div v-if="gitResult" class="panel-sub flex items-center justify-between gap-2 px-3.5 py-2.5 text-sm">
              <span class="truncate">{{ gitResult.message }}</span>
              <span v-if="gitResult.commit_hash" class="code-chip">{{ gitResult.commit_hash.slice(0, 7) }}</span>
            </div>
          </div>
        </div>
      </MainCard>
    </div>
  </div>
</template>
