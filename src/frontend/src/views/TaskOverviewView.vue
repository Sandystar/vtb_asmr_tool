<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Activity,
  AlertTriangle,
  Archive,
  Ban,
  CalendarClock,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Clock,
  ExternalLink,
  History,
  MinusCircle,
  Play,
  RefreshCw,
  Search,
  Trash2,
  X,
  XCircle,
} from 'lucide-vue-next'
import MainCard from '../components/MainCard.vue'
import type {
  RunState,
  SchedulerStatus,
  StageState,
  StageStatus,
  TaskHistoryResponse,
  TaskRecord,
} from '../types/api'

const props = defineProps<{
  history: TaskHistoryResponse
  loading: boolean
  pipeline: RunState
  schedulerStatus: SchedulerStatus
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'delete-record', id: string): void
  (e: 'clear-history'): void
  (e: 'go-execution'): void
  (e: 'trigger-scheduled'): void
}>()

const { t, locale } = useI18n()

const PAGE_SIZE_KEY = 'vtb_asmr_history_page_size'
const VALID_PAGE_SIZES = [10, 20, 50, 100]

function loadSavedPageSize(): number {
  try {
    const raw = Number(localStorage.getItem(PAGE_SIZE_KEY))
    if (VALID_PAGE_SIZES.includes(raw)) return raw
  } catch {
    // ignore storage access issues
  }
  return 10
}

const searchQuery = ref('')
const statusFilter = ref<'all' | 'success' | 'partial' | 'failed' | 'cancelled'>('all')
const triggerFilter = ref<'all' | 'scheduled' | 'manual'>('all')
const failedOnly = ref(false)

const currentPage = ref(1)
const pageSize = ref(loadSavedPageSize())
const expandedIds = ref<Set<string>>(new Set())
const confirmClear = ref(false)

watch(pageSize, (val) => {
  try {
    localStorage.setItem(PAGE_SIZE_KEY, String(val))
  } catch {
    // ignore
  }
  currentPage.value = 1
})

watch([searchQuery, statusFilter, triggerFilter, failedOnly], () => {
  currentPage.value = 1
})

const summary = computed(() => props.history.summary)
const records = computed(() => props.history.records || [])
const latestRecord = computed<TaskRecord | null>(() => records.value[0] || null)

function normalizeTrigger(trigger: string): string {
  const lower = (trigger || '').toLowerCase()
  if (lower === 'schedule' || lower === 'scheduled' || lower === 'cron') {
    return 'scheduled'
  }
  return 'manual'
}

const filteredRecords = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return records.value.filter((rec) => {
    if (statusFilter.value !== 'all' && rec.status !== statusFilter.value) {
      return false
    }
    if (triggerFilter.value !== 'all' && normalizeTrigger(rec.trigger) !== triggerFilter.value) {
      return false
    }
    if (
      failedOnly.value &&
      rec.failed_count <= 0 &&
      rec.status !== 'failed' &&
      rec.status !== 'partial'
    ) {
      return false
    }
    if (q) {
      const targetMatch = (rec.targets || []).some((name) => name.toLowerCase().includes(q))
      const summaryMatch = (rec.summary || '').toLowerCase().includes(q)
      const errorMatch = (rec.error || '').toLowerCase().includes(q)
      const batchMatch = (rec.batch_name || '').toLowerCase().includes(q)
      const rootMatch = (rec.batch_root || '').toLowerCase().includes(q)
      const stageMatch = (rec.stages || []).some(
        (st) =>
          (st.message || '').toLowerCase().includes(q) ||
          (st.name || '').toLowerCase().includes(q)
      )
      if (!targetMatch && !summaryMatch && !errorMatch && !batchMatch && !rootMatch && !stageMatch) {
        return false
      }
    }
    return true
  })
})

const totalFiltered = computed(() => filteredRecords.value.length)
const totalPages = computed(() => Math.max(1, Math.ceil(totalFiltered.value / pageSize.value)))

watch(totalPages, (tp) => {
  if (currentPage.value > tp) {
    currentPage.value = tp
  }
})

const pagedRecords = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return filteredRecords.value.slice(start, start + pageSize.value)
})

const hasActiveFilters = computed(() => {
  return (
    searchQuery.value.trim().length > 0 ||
    statusFilter.value !== 'all' ||
    triggerFilter.value !== 'all' ||
    failedOnly.value
  )
})

function resetFilters() {
  searchQuery.value = ''
  statusFilter.value = 'all'
  triggerFilter.value = 'all'
  failedOnly.value = false
}

function toggleExpand(id: string) {
  const next = new Set(expandedIds.value)
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
  }
  expandedIds.value = next
}

function isExpanded(id: string): boolean {
  return expandedIds.value.has(id)
}

function formatDateTime(iso?: string): string {
  if (!iso) return '--'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(locale.value === 'en-US' ? 'en-US' : 'zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
}

function formatDurationMs(ms?: number): string {
  if (!ms || ms <= 0) return '0s'
  const seconds = ms / 1000
  if (seconds < 60) return `${seconds.toFixed(seconds < 10 ? 1 : 0)}s`
  const mins = Math.floor(seconds / 60)
  const secs = Math.round(seconds % 60)
  if (mins < 60) return `${mins}m ${secs}s`
  const hrs = Math.floor(mins / 60)
  return `${hrs}h ${mins % 60}m`
}

function getStatusMeta(status: string) {
  switch (status) {
    case 'success':
      return {
        label: t('status.success'),
        color: 'var(--status-ok)',
        bg: 'var(--status-ok-soft)',
        icon: CheckCircle2,
      }
    case 'partial':
      return {
        label: t('status.partial'),
        color: 'var(--status-warn)',
        bg: 'var(--status-warn-soft)',
        icon: AlertTriangle,
      }
    case 'warning':
      return {
        label: t('status.warning'),
        color: 'var(--status-warn)',
        bg: 'var(--status-warn-soft)',
        icon: AlertTriangle,
      }
    case 'failed':
      return {
        label: t('status.failed'),
        color: 'var(--status-err)',
        bg: 'var(--status-err-soft)',
        icon: XCircle,
      }
    case 'cancelled':
      return {
        label: t('status.cancelled'),
        color: 'var(--text-muted)',
        bg: 'var(--bg-surface-3)',
        icon: Ban,
      }
    case 'running':
      return {
        label: t('status.running'),
        color: 'var(--primary)',
        bg: 'var(--primary-soft)',
        icon: Activity,
      }
    case 'skipped':
      return {
        label: t('status.skipped'),
        color: 'var(--text-muted)',
        bg: 'var(--bg-surface-3)',
        icon: MinusCircle,
      }
    default:
      return {
        label: t('status.pending'),
        color: 'var(--text-secondary)',
        bg: 'var(--bg-surface-3)',
        icon: Clock,
      }
  }
}

function getStageStatusMeta(status: StageStatus) {
  return getStatusMeta(status)
}

function getStageLabel(st: StageState): string {
  const key = `stages.${st.id}`
  const translated = t(key)
  return translated === key ? st.name || st.id : translated
}

function getTriggerLabel(trigger: string): string {
  return normalizeTrigger(trigger) === 'scheduled' ? t('status.scheduled') : t('status.manual')
}

function getTriggerStyle(trigger: string) {
  if (normalizeTrigger(trigger) === 'scheduled') {
    return {
      backgroundColor: 'var(--accent-soft)',
      color: 'var(--accent-text)',
      borderColor: 'transparent',
    }
  }
  return {
    backgroundColor: 'var(--bg-surface-3)',
    color: 'var(--text-primary)',
    borderColor: 'transparent',
  }
}

function handleConfirmClear() {
  confirmClear.value = false
  emit('clear-history')
}
</script>

<template>
  <div class="w-full space-y-5">
    <!-- Top 4 Equal-Height KPI Cards -->
    <div class="grid grid-cols-1 items-stretch gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <!-- KPI 1: Total Runs -->
      <div class="panel flex h-full items-start justify-between gap-4 p-5">
        <div class="flex h-full min-w-0 flex-col justify-between">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiTotalRuns') }}
          </div>
          <div
            class="font-mono-num mt-2 text-2xl font-bold tracking-tight md:text-3xl"
            style="color: var(--text-heading)"
          >
            {{ summary.total_runs }}
          </div>
          <div
            class="mt-2 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs"
            style="color: var(--text-secondary)"
          >
            <span class="font-mono-num" style="color: var(--status-ok)">
              {{ t('status.success') }} {{ summary.success_runs }}
            </span>
            <span
              v-if="summary.partial_runs > 0"
              class="font-mono-num"
              style="color: var(--status-warn)"
            >
              {{ t('status.partial') }} {{ summary.partial_runs }}
            </span>
            <span
              v-if="summary.failed_runs > 0"
              class="font-mono-num"
              style="color: var(--status-err)"
            >
              {{ t('status.failed') }} {{ summary.failed_runs }}
            </span>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          style="background-color: var(--accent-soft); color: var(--accent-text)"
        >
          <History class="h-6 w-6" />
        </div>
      </div>

      <!-- KPI 2: Total Archived -->
      <div class="panel flex h-full items-start justify-between gap-4 p-5">
        <div class="flex h-full min-w-0 flex-col justify-between">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiTotalArchived') }}
          </div>
          <div
            class="font-mono-num mt-2 text-2xl font-bold tracking-tight md:text-3xl"
            style="color: var(--status-ok)"
          >
            {{ summary.total_archived }}
          </div>
          <div class="mt-2 text-xs" style="color: var(--text-secondary)">
            <span
              v-if="summary.total_failed > 0"
              class="font-mono-num"
              style="color: var(--status-err)"
            >
              {{ t('overview.failedCount', { n: summary.total_failed }) }}
            </span>
            <span v-else class="font-mono-num">
              {{ t('overview.failedCount', { n: 0 }) }}
            </span>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          style="background-color: var(--status-ok-soft); color: var(--status-ok)"
        >
          <Archive class="h-6 w-6" />
        </div>
      </div>

      <!-- KPI 3: Latest Run Status & Time -->
      <div class="panel flex h-full items-start justify-between gap-4 p-5">
        <div class="flex h-full min-w-0 flex-col justify-between">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiLastRun') }}
          </div>
          <div class="mt-2 flex items-center gap-2">
            <template v-if="pipeline.running">
              <span
                class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
                style="background-color: var(--primary-soft); color: var(--primary)"
              >
                <span
                  class="h-2 w-2 animate-pulse rounded-full"
                  style="background-color: var(--primary)"
                />
                {{ t('status.running') }}
              </span>
            </template>
            <template v-else-if="latestRecord">
              <span
                class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
                :style="{
                  backgroundColor: getStatusMeta(latestRecord.status).bg,
                  color: getStatusMeta(latestRecord.status).color,
                }"
              >
                <component :is="getStatusMeta(latestRecord.status).icon" class="h-3.5 w-3.5" />
                {{ getStatusMeta(latestRecord.status).label }}
              </span>
            </template>
            <template v-else>
              <span class="text-lg font-semibold" style="color: var(--text-muted)">
                {{ t('scheduler.neverRun') }}
              </span>
            </template>
          </div>
          <div class="font-mono-num mt-2 truncate text-xs" style="color: var(--text-secondary)">
            <template v-if="pipeline.running && pipeline.summary">
              {{ pipeline.summary }}
            </template>
            <template v-else-if="latestRecord">
              {{ formatDateTime(latestRecord.started_at || summary.last_run_at) }}
            </template>
            <template v-else>
              --
            </template>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          style="background-color: var(--primary-soft); color: var(--primary)"
        >
          <Activity class="h-6 w-6" />
        </div>
      </div>

      <!-- KPI 4: Scheduler Status -->
      <div class="panel flex h-full items-start justify-between gap-4 p-5">
        <div class="flex h-full min-w-0 flex-col justify-between">
          <div class="text-sm font-medium" style="color: var(--text-muted)">
            {{ t('overview.kpiScheduler') }}
          </div>
          <div class="mt-2 flex items-center gap-2">
            <span
              class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
              :style="
                schedulerStatus.enabled
                  ? { backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }
                  : { backgroundColor: 'var(--bg-surface-3)', color: 'var(--text-muted)' }
              "
            >
              <span
                class="h-2 w-2 rounded-full"
                :style="{
                  backgroundColor: schedulerStatus.enabled
                    ? 'var(--status-ok)'
                    : 'var(--text-muted)',
                }"
              />
              {{
                schedulerStatus.enabled
                  ? t('status.scheduledActive')
                  : t('status.scheduledOff')
              }}
            </span>
          </div>
          <div class="font-mono-num mt-2 truncate text-xs" style="color: var(--text-secondary)">
            <template v-if="schedulerStatus.enabled && schedulerStatus.next_run_at">
              {{ formatDateTime(schedulerStatus.next_run_at) }}
            </template>
            <template v-else-if="schedulerStatus.config_error">
              <span style="color: var(--status-err)">{{ schedulerStatus.config_error }}</span>
            </template>
            <template v-else>
              {{ t('scheduler.notScheduled') }}
            </template>
          </div>
        </div>
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl"
          :style="
            schedulerStatus.enabled
              ? { backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }
              : { backgroundColor: 'var(--bg-surface-3)', color: 'var(--text-muted)' }
          "
        >
          <CalendarClock class="h-6 w-6" />
        </div>
      </div>
    </div>

    <!-- MainCard: Task Execution History -->
    <MainCard :title="t('overview.historyTitle')" no-padding>
      <template #secondary>
        <button class="btn btn-primary h-[38px]" @click="emit('go-execution')">
          <ExternalLink class="h-4 w-4" />
          <span>{{ t('overview.goExecution') }}</span>
        </button>

        <button
          class="btn btn-outlined h-[38px]"
          :disabled="pipeline.running"
          @click="emit('trigger-scheduled')"
        >
          <Play class="h-4 w-4" />
          <span>{{ t('overview.runNow') }}</span>
        </button>

        <button
          class="btn h-[38px]"
          :disabled="loading"
          :title="t('common.refresh')"
          @click="emit('refresh')"
        >
          <RefreshCw class="h-4 w-4" :class="{ 'animate-spin': loading }" />
          <span class="hidden sm:inline">{{ t('common.refresh') }}</span>
        </button>

        <!-- Inline 2-step Confirm Clear History -->
        <div
          v-if="confirmClear"
          class="flex h-[38px] items-center gap-2 rounded-lg px-2.5"
          style="
            background-color: var(--status-err-soft);
            border: 1px solid rgba(244, 67, 54, 0.3);
          "
        >
          <span class="text-xs font-medium whitespace-nowrap" style="color: var(--status-err)">
            {{ t('overview.clearConfirm') }}
          </span>
          <button
            type="button"
            class="btn btn-danger !min-h-[28px] !px-2.5 !py-0.5 !text-xs"
            @click="handleConfirmClear"
          >
            {{ t('common.confirm') }}
          </button>
          <button
            type="button"
            class="btn !min-h-[28px] !px-2.5 !py-0.5 !text-xs"
            @click="confirmClear = false"
          >
            {{ t('common.cancel') }}
          </button>
        </div>
        <button
          v-else
          class="btn btn-danger h-[38px]"
          :disabled="records.length === 0"
          @click="confirmClear = true"
        >
          <Trash2 class="h-4 w-4" />
          <span>{{ t('overview.clearHistory') }}</span>
        </button>
      </template>

      <!-- Filter Toolbar -->
      <div
        class="flex flex-col gap-3 px-5 py-4 md:px-6"
        style="
          border-bottom: 1px solid var(--border-hairline);
          background-color: var(--bg-surface-2);
        "
      >
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <!-- Keyword Search -->
          <div class="relative w-full md:w-[420px]">
            <Search
              class="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2"
              style="color: var(--text-muted)"
            />
            <input
              v-model="searchQuery"
              type="text"
              class="input-base h-[38px] !pl-10 !pr-9"
              :placeholder="t('overview.searchPlaceholder')"
            />
            <button
              v-if="searchQuery"
              type="button"
              class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 transition-colors"
              style="color: var(--text-muted)"
              :aria-label="t('common.clear')"
              @click="searchQuery = ''"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <!-- Status Dropdown + Failed Only Toggle + Trigger Pills -->
          <div class="flex flex-wrap items-center gap-2.5">
            <select
              v-model="statusFilter"
              class="input-base h-[38px] !w-auto min-w-[140px]"
            >
              <option value="all">{{ t('common.all') }}</option>
              <option value="success">{{ t('status.success') }}</option>
              <option value="partial">{{ t('status.partial') }}</option>
              <option value="failed">{{ t('status.failed') }}</option>
              <option value="cancelled">{{ t('status.cancelled') }}</option>
            </select>

            <button
              type="button"
              class="btn h-[38px] !px-3.5 text-sm"
              :style="
                failedOnly
                  ? {
                      backgroundColor: 'var(--status-err-soft)',
                      borderColor: 'var(--status-err)',
                      color: 'var(--status-err)',
                    }
                  : undefined
              "
              @click="failedOnly = !failedOnly"
            >
              <AlertTriangle class="h-3.5 w-3.5" />
              <span>{{ t('overview.filterFailedOnly') }}</span>
            </button>

            <div class="flex items-center gap-1.5">
              <button
                v-for="item in [
                  { key: 'all', label: t('common.all') },
                  { key: 'scheduled', label: t('status.scheduled') },
                  { key: 'manual', label: t('status.manual') },
                ] as const"
                :key="item.key"
                type="button"
                class="h-[38px] cursor-pointer rounded-lg px-3 text-xs font-medium transition-colors"
                :style="
                  triggerFilter === item.key
                    ? {
                        backgroundColor: 'var(--accent)',
                        color: '#ffffff',
                        border: '1px solid transparent',
                      }
                    : {
                        backgroundColor: 'var(--bg-surface-1)',
                        color: 'var(--text-secondary)',
                        border: '1px solid var(--border-hairline)',
                      }
                "
                @click="triggerFilter = item.key"
              >
                {{ item.label }}
              </button>
            </div>

            <button
              v-if="hasActiveFilters"
              type="button"
              class="btn btn-outlined h-[38px] !px-3 text-xs"
              @click="resetFilters"
            >
              {{ t('common.clear') }}
            </button>
          </div>
        </div>
      </div>

      <!-- Empty State -->
      <div
        v-if="pagedRecords.length === 0"
        class="flex flex-col items-center justify-center px-6 py-16 text-center"
      >
        <div
          class="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl"
          style="background-color: var(--bg-surface-2); color: var(--text-muted)"
        >
          <History class="h-7 w-7" />
        </div>
        <div class="text-sm font-medium" style="color: var(--text-muted)">
          {{ t('overview.emptyHistory') }}
        </div>
        <div class="mt-4 flex items-center gap-3">
          <button
            v-if="hasActiveFilters"
            type="button"
            class="btn btn-outlined h-[38px]"
            @click="resetFilters"
          >
            {{ t('common.clear') }}
          </button>
          <button
            v-else
            type="button"
            class="btn btn-primary h-[38px]"
            @click="emit('go-execution')"
          >
            <ExternalLink class="h-4 w-4" />
            <span>{{ t('overview.goExecution') }}</span>
          </button>
        </div>
      </div>

      <!-- Desktop Full-Width Expandable Table -->
      <div v-else class="hidden overflow-x-auto md:block">
        <table class="w-full border-collapse text-left">
          <thead>
            <tr
              class="text-xs font-semibold uppercase tracking-wider"
              style="
                color: var(--text-muted);
                background-color: var(--bg-surface-2);
                border-bottom: 1px solid var(--border-hairline);
              "
            >
              <th class="w-12 px-4 py-3.5 text-center"></th>
              <th class="px-4 py-3.5">{{ t('overview.colTime') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colTrigger') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colTargets') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colStatus') }}</th>
              <th class="px-4 py-3.5">{{ t('overview.colMetrics') }}</th>
              <th class="w-28 px-4 py-3.5 text-right">{{ t('overview.colActions') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="rec in pagedRecords" :key="rec.id">
              <tr
                class="cursor-pointer transition-colors"
                style="border-bottom: 1px solid var(--border-hairline)"
                :style="
                  isExpanded(rec.id)
                    ? { backgroundColor: 'var(--bg-surface-2)' }
                    : undefined
                "
                @mouseenter="
                  ($event.currentTarget as HTMLElement).style.backgroundColor = 'var(--bg-surface-2)'
                "
                @mouseleave="
                  ($event.currentTarget as HTMLElement).style.backgroundColor = isExpanded(rec.id)
                    ? 'var(--bg-surface-2)'
                    : ''
                "
                @click="toggleExpand(rec.id)"
              >
                <!-- Expand chevron -->
                <td class="px-4 py-4 text-center">
                  <button
                    type="button"
                    class="inline-flex h-7 w-7 items-center justify-center rounded-md transition-colors"
                    style="color: var(--text-secondary)"
                  >
                    <ChevronDown v-if="isExpanded(rec.id)" class="h-4 w-4" />
                    <ChevronRight v-else class="h-4 w-4" />
                  </button>
                </td>

                <!-- Time & Duration -->
                <td class="whitespace-nowrap px-4 py-4">
                  <div class="font-mono-num text-sm font-medium" style="color: var(--text-heading)">
                    {{ formatDateTime(rec.started_at) }}
                  </div>
                  <div
                    class="mt-0.5 flex items-center gap-1.5 text-xs"
                    style="color: var(--text-muted)"
                  >
                    <Clock class="h-3.5 w-3.5" />
                    <span class="font-mono-num">{{ formatDurationMs(rec.duration_ms) }}</span>
                  </div>
                </td>

                <!-- Trigger chip -->
                <td class="px-4 py-4 whitespace-nowrap">
                  <span class="chip" :style="getTriggerStyle(rec.trigger)">
                    {{ getTriggerLabel(rec.trigger) }}
                  </span>
                </td>

                <!-- Targets -->
                <td class="max-w-[260px] px-4 py-4">
                  <div v-if="rec.targets && rec.targets.length > 0" class="flex flex-wrap gap-1.5">
                    <span
                      v-for="(target, idx) in rec.targets.slice(0, 3)"
                      :key="`${rec.id}-t-${idx}`"
                      class="chip max-w-[160px] truncate"
                    >
                      {{ target }}
                    </span>
                    <span v-if="rec.targets.length > 3" class="chip font-mono-num">
                      +{{ rec.targets.length - 3 }}
                    </span>
                  </div>
                  <span v-else class="text-xs" style="color: var(--text-muted)">--</span>
                </td>

                <!-- Status chip -->
                <td class="whitespace-nowrap px-4 py-4">
                  <span
                    class="chip font-semibold"
                    :style="{
                      backgroundColor: getStatusMeta(rec.status).bg,
                      color: getStatusMeta(rec.status).color,
                      borderColor: 'transparent',
                    }"
                  >
                    <component :is="getStatusMeta(rec.status).icon" class="h-3.5 w-3.5" />
                    {{ getStatusMeta(rec.status).label }}
                  </span>
                </td>

                <!-- Metrics chips (Crawled / Transferred / Archived / Failed) -->
                <td class="px-4 py-4">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="chip font-mono-num">
                      {{ t('overview.crawledCount', { n: rec.crawled_count }) }}
                    </span>
                    <span
                      v-if="rec.transferred_count > 0"
                      class="chip font-mono-num"
                      style="
                        background-color: var(--primary-soft);
                        color: var(--primary);
                        border-color: transparent;
                      "
                    >
                      {{ t('overview.transferredCount', { n: rec.transferred_count }) }}
                    </span>
                    <span
                      v-if="rec.archived_count > 0"
                      class="chip font-mono-num font-semibold"
                      style="
                        background-color: var(--status-ok-soft);
                        color: var(--status-ok);
                        border-color: transparent;
                      "
                    >
                      {{ t('overview.archivedCount', { n: rec.archived_count }) }}
                    </span>
                    <span
                      v-if="rec.failed_count > 0"
                      class="chip font-mono-num font-semibold"
                      style="
                        background-color: var(--status-err-soft);
                        color: var(--status-err);
                        border-color: transparent;
                      "
                    >
                      {{ t('overview.failedCount', { n: rec.failed_count }) }}
                    </span>
                  </div>
                </td>

                <!-- Actions -->
                <td class="whitespace-nowrap px-4 py-4 text-right" @click.stop>
                  <div class="inline-flex items-center gap-1.5">
                    <button
                      type="button"
                      class="btn !min-h-[32px] !px-2.5 !py-1"
                      @click="toggleExpand(rec.id)"
                    >
                      <ChevronDown v-if="isExpanded(rec.id)" class="h-3.5 w-3.5" />
                      <ChevronRight v-else class="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      class="btn btn-danger !min-h-[32px] !px-2.5 !py-1"
                      :title="t('common.delete')"
                      @click="emit('delete-record', rec.id)"
                    >
                      <Trash2 class="h-3.5 w-3.5" />
                    </button>
                  </div>
                </td>
              </tr>

              <!-- Expanded Detail Row -->
              <tr
                v-if="isExpanded(rec.id)"
                style="
                  background-color: var(--bg-ground);
                  border-bottom: 1px solid var(--border-hairline);
                "
              >
                <td colspan="7" class="px-6 py-5">
                  <div class="space-y-4">
                    <!-- Error Banner -->
                    <div
                      v-if="rec.error"
                      class="flex items-start gap-3 rounded-lg p-3.5 text-sm"
                      style="
                        background-color: var(--status-err-soft);
                        border: 1px solid rgba(244, 67, 54, 0.28);
                        color: var(--status-err);
                      "
                    >
                      <XCircle class="mt-0.5 h-4 w-4 shrink-0" />
                      <div class="min-w-0 break-all font-mono-num text-xs">{{ rec.error }}</div>
                    </div>

                    <!-- Batch Info -->
                    <div
                      v-if="rec.batch_name || rec.batch_root"
                      class="grid grid-cols-1 gap-3 md:grid-cols-2"
                    >
                      <div v-if="rec.batch_name" class="panel-sub flex items-center gap-3 px-4 py-2.5">
                        <span class="shrink-0 text-xs font-medium" style="color: var(--text-muted)">
                          {{ t('overview.batchName') }}
                        </span>
                        <span
                          class="font-mono-num min-w-0 truncate text-xs font-medium"
                          style="color: var(--text-heading)"
                        >
                          {{ rec.batch_name }}
                        </span>
                      </div>
                      <div v-if="rec.batch_root" class="panel-sub flex items-center gap-3 px-4 py-2.5">
                        <span class="shrink-0 text-xs font-medium" style="color: var(--text-muted)">
                          {{ t('overview.batchRoot') }}
                        </span>
                        <span
                          class="font-mono-num min-w-0 truncate text-xs font-medium"
                          style="color: var(--text-heading)"
                          :title="rec.batch_root"
                        >
                          {{ rec.batch_root }}
                        </span>
                      </div>
                    </div>

                    <!-- 8-Stage Breakdown -->
                    <div v-if="rec.stages && rec.stages.length > 0">
                      <div
                        class="mb-2.5 text-xs font-semibold uppercase tracking-wider"
                        style="color: var(--text-muted)"
                      >
                        {{ t('overview.stageBreakdown') }}
                      </div>
                      <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
                        <div
                          v-for="st in rec.stages"
                          :key="`${rec.id}-${st.id}`"
                          class="panel-sub flex flex-col justify-between gap-2 p-3.5"
                          style="background-color: var(--bg-surface-1)"
                        >
                          <div class="flex items-center justify-between gap-2">
                            <span
                              class="truncate text-sm font-medium"
                              style="color: var(--text-heading)"
                            >
                              {{ getStageLabel(st) }}
                            </span>
                            <span
                              class="chip shrink-0 font-semibold"
                              :style="{
                                backgroundColor: getStageStatusMeta(st.status).bg,
                                color: getStageStatusMeta(st.status).color,
                                borderColor: 'transparent',
                              }"
                            >
                              {{ getStageStatusMeta(st.status).label }}
                            </span>
                          </div>
                          <div
                            v-if="st.message"
                            class="line-clamp-2 break-all text-xs"
                            style="color: var(--text-secondary)"
                            :title="st.message"
                          >
                            {{ st.message }}
                          </div>
                          <div
                            class="font-mono-num flex items-center gap-1.5 text-xs"
                            style="color: var(--text-muted)"
                          >
                            <Clock class="h-3 w-3" />
                            <span>{{ formatDurationMs(st.duration_ms) }}</span>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>

      <!-- Mobile Stacked Cards -->
      <div
        v-if="pagedRecords.length > 0"
        class="divide-y md:hidden"
        style="border-color: var(--border-hairline)"
      >
        <div
          v-for="rec in pagedRecords"
          :key="`mob-${rec.id}`"
          class="p-4"
          style="border-bottom: 1px solid var(--border-hairline)"
        >
          <div class="flex items-start justify-between gap-2" @click="toggleExpand(rec.id)">
            <div class="min-w-0 space-y-1.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="chip font-semibold"
                  :style="{
                    backgroundColor: getStatusMeta(rec.status).bg,
                    color: getStatusMeta(rec.status).color,
                    borderColor: 'transparent',
                  }"
                >
                  <component :is="getStatusMeta(rec.status).icon" class="h-3.5 w-3.5" />
                  {{ getStatusMeta(rec.status).label }}
                </span>
                <span class="chip" :style="getTriggerStyle(rec.trigger)">
                  {{ getTriggerLabel(rec.trigger) }}
                </span>
              </div>
              <div class="font-mono-num text-xs" style="color: var(--text-muted)">
                {{ formatDateTime(rec.started_at) }} | {{ formatDurationMs(rec.duration_ms) }}
              </div>
            </div>

            <div class="flex shrink-0 items-center gap-1.5" @click.stop>
              <button
                type="button"
                class="btn !min-h-[32px] !px-2 !py-1"
                @click="toggleExpand(rec.id)"
              >
                <ChevronDown v-if="isExpanded(rec.id)" class="h-4 w-4" />
                <ChevronRight v-else class="h-4 w-4" />
              </button>
              <button
                type="button"
                class="btn btn-danger !min-h-[32px] !px-2 !py-1"
                :title="t('common.delete')"
                @click="emit('delete-record', rec.id)"
              >
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          <div v-if="rec.targets && rec.targets.length > 0" class="mt-2.5 flex flex-wrap gap-1.5">
            <span v-for="(target, idx) in rec.targets" :key="`mob-${rec.id}-t-${idx}`" class="chip">
              {{ target }}
            </span>
          </div>

          <div class="mt-2.5 flex flex-wrap gap-1.5">
            <span class="chip font-mono-num">
              {{ t('overview.crawledCount', { n: rec.crawled_count }) }}
            </span>
            <span
              v-if="rec.transferred_count > 0"
              class="chip font-mono-num"
              style="
                background-color: var(--primary-soft);
                color: var(--primary);
                border-color: transparent;
              "
            >
              {{ t('overview.transferredCount', { n: rec.transferred_count }) }}
            </span>
            <span
              v-if="rec.archived_count > 0"
              class="chip font-mono-num font-semibold"
              style="
                background-color: var(--status-ok-soft);
                color: var(--status-ok);
                border-color: transparent;
              "
            >
              {{ t('overview.archivedCount', { n: rec.archived_count }) }}
            </span>
            <span
              v-if="rec.failed_count > 0"
              class="chip font-mono-num font-semibold"
              style="
                background-color: var(--status-err-soft);
                color: var(--status-err);
                border-color: transparent;
              "
            >
              {{ t('overview.failedCount', { n: rec.failed_count }) }}
            </span>
          </div>

          <!-- Mobile Expanded Details -->
          <div
            v-if="isExpanded(rec.id)"
            class="mt-3 space-y-2.5 rounded-lg p-3"
            style="background-color: var(--bg-ground)"
          >
            <div
              v-if="rec.error"
              class="rounded-lg p-2.5 font-mono-num text-xs break-all"
              style="background-color: var(--status-err-soft); color: var(--status-err)"
            >
              {{ rec.error }}
            </div>

            <div
              v-if="rec.batch_name || rec.batch_root"
              class="space-y-1 text-xs"
              style="color: var(--text-secondary)"
            >
              <div v-if="rec.batch_name" class="truncate font-mono-num">
                {{ t('overview.batchName') }}: {{ rec.batch_name }}
              </div>
              <div v-if="rec.batch_root" class="truncate font-mono-num">
                {{ t('overview.batchRoot') }}: {{ rec.batch_root }}
              </div>
            </div>

            <div v-if="rec.stages && rec.stages.length > 0" class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--text-muted)">
                {{ t('overview.stageBreakdown') }}
              </div>
              <div
                v-for="st in rec.stages"
                :key="`mob-${rec.id}-${st.id}`"
                class="panel-sub flex flex-col gap-1 p-2.5"
                style="background-color: var(--bg-surface-1)"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate text-xs font-medium" style="color: var(--text-heading)">
                    {{ getStageLabel(st) }}
                  </span>
                  <span
                    class="chip shrink-0 font-semibold"
                    :style="{
                      backgroundColor: getStageStatusMeta(st.status).bg,
                      color: getStageStatusMeta(st.status).color,
                      borderColor: 'transparent',
                    }"
                  >
                    {{ getStageStatusMeta(st.status).label }}
                  </span>
                </div>
                <div
                  v-if="st.message"
                  class="break-all text-xs"
                  style="color: var(--text-secondary)"
                >
                  {{ st.message }}
                </div>
                <div class="font-mono-num text-[11px]" style="color: var(--text-muted)">
                  {{ formatDurationMs(st.duration_ms) }}
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Pagination Bar -->
      <div
        v-if="totalFiltered > 0"
        class="flex flex-col gap-3 px-5 py-4 sm:flex-row sm:items-center sm:justify-between md:px-6"
        style="border-top: 1px solid var(--border-hairline)"
      >
        <div class="flex items-center gap-3 text-sm" style="color: var(--text-secondary)">
          <span class="font-mono-num">{{ t('common.items', { n: totalFiltered }) }}</span>
          <select
            v-model.number="pageSize"
            class="input-base h-[34px] !w-auto !py-1 !px-2.5 !text-xs"
          >
            <option v-for="sz in VALID_PAGE_SIZES" :key="sz" :value="sz">
              {{ t('common.perPage', { n: sz }) }}
            </option>
          </select>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="btn !min-h-[34px] !px-3 !py-1.5 !text-xs"
            :disabled="currentPage <= 1"
            @click="currentPage--"
          >
            <ChevronLeft class="h-4 w-4" />
            <span>{{ t('common.prevPage') }}</span>
          </button>
          <span
            class="font-mono-num px-2 text-xs font-medium"
            style="color: var(--text-secondary)"
          >
            {{ currentPage }} / {{ totalPages }}
          </span>
          <button
            type="button"
            class="btn !min-h-[34px] !px-3 !py-1.5 !text-xs"
            :disabled="currentPage >= totalPages"
            @click="currentPage++"
          >
            <span>{{ t('common.nextPage') }}</span>
            <ChevronRight class="h-4 w-4" />
          </button>
        </div>
      </div>
    </MainCard>
  </div>
</template>
