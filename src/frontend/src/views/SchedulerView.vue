<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Clock, Play, Save, CheckCircle2, AlertCircle } from 'lucide-vue-next'
import { api } from '../api/client'
import type { AppConfig, SchedulerStatus } from '../types/api'
import MainCard from '../components/MainCard.vue'

type StageFlagKey =
  | 'run_git_pull'
  | 'run_crawl'
  | 'run_transfer'
  | 'run_wait_download'
  | 'run_decompress'
  | 'run_webdav_archive'
  | 'run_git_push'

const props = defineProps<{
  config: AppConfig
  schedulerStatus: SchedulerStatus
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'save-config', next: AppConfig): void
  (e: 'trigger-now'): void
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

function cloneConfig(val: AppConfig): AppConfig {
  return JSON.parse(JSON.stringify(val))
}

const draft = ref<AppConfig>(cloneConfig(props.config))
const cronValid = ref<boolean | null>(null)
const cronError = ref('')
const upcomingRuns = ref<string[]>([])
const validatingCron = ref(false)

watch(
  () => props.config,
  (val) => {
    draft.value = cloneConfig(val)
  },
  { deep: true }
)

function selectAllTargets() {
  draft.value.vtb_targets.forEach((target) => {
    target.enabled = true
  })
}

function deselectAllTargets() {
  draft.value.vtb_targets.forEach((target) => {
    target.enabled = false
  })
}

async function validateCron() {
  validatingCron.value = true
  cronValid.value = null
  cronError.value = ''
  upcomingRuns.value = []
  try {
    const res = await api.validateCron(draft.value.scheduler)
    cronValid.value = res.valid
    if (res.valid) {
      upcomingRuns.value = res.next_runs || []
      emit('toast', true, t('scheduler.validOk'))
    } else {
      cronError.value = res.error || t('scheduler.validErr')
      emit('toast', false, cronError.value)
    }
  } catch (err) {
    cronValid.value = false
    cronError.value = err instanceof Error ? err.message : String(err)
    emit('toast', false, cronError.value)
  } finally {
    validatingCron.value = false
  }
}

function formatDateTime(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
}

function resultLabel(result: string): string {
  switch (result) {
    case 'success':
      return t('status.success')
    case 'partial':
      return t('status.partial')
    case 'skipped':
      return t('status.skipped')
    case 'failed':
      return t('status.failed')
    case 'cancelled':
      return t('status.cancelled')
    default:
      return result
  }
}
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <!-- Status Summary Row with Exact Height and Baseline Alignment -->
    <div class="grid grid-cols-1 items-stretch gap-5 md:grid-cols-2">
      <MainCard :title="t('scheduler.nextRun')" class="flex h-full flex-col">
        <template #secondary>
          <div class="flex h-7 items-center">
            <Clock class="h-5 w-5" style="color: var(--accent-text)" />
          </div>
        </template>
        <div class="flex h-full flex-col justify-between">
          <div class="flex min-h-[68px] flex-1 flex-col justify-center">
            <div class="font-mono-num text-xl font-bold tracking-tight" style="color: var(--text-heading)">
              {{
                schedulerStatus.next_run_at
                  ? formatDateTime(schedulerStatus.next_run_at)
                  : t('scheduler.notScheduled')
              }}
            </div>
          </div>
          <div
            class="mt-4 flex h-9 items-center justify-between border-t pt-3 text-sm"
            style="border-color: var(--border-hairline); color: var(--text-secondary)"
          >
            <span>{{ t('scheduler.cronExpression') }}</span>
            <span class="font-mono-num font-semibold">{{ schedulerStatus.cron_spec || '--' }}</span>
          </div>
        </div>
      </MainCard>

      <MainCard :title="t('scheduler.lastRun')" class="flex h-full flex-col">
        <template #secondary>
          <div class="flex h-7 items-center">
            <span
              v-if="schedulerStatus.last_result"
              class="chip font-semibold"
              :style="{
                background:
                  schedulerStatus.last_result === 'success'
                    ? 'var(--status-ok-soft)'
                    : schedulerStatus.last_result === 'failed'
                      ? 'var(--status-err-soft)'
                      : 'var(--status-warn-soft)',
                color:
                  schedulerStatus.last_result === 'success'
                    ? 'var(--status-ok)'
                    : schedulerStatus.last_result === 'failed'
                      ? 'var(--status-err)'
                      : 'var(--status-warn)',
              }"
            >
              {{ resultLabel(schedulerStatus.last_result) }}
            </span>
          </div>
        </template>
        <div class="flex h-full flex-col justify-between">
          <div class="flex min-h-[68px] flex-1 flex-col justify-center">
            <div class="font-mono-num text-xl font-bold tracking-tight" style="color: var(--text-heading)">
              {{
                schedulerStatus.last_run_at
                  ? formatDateTime(schedulerStatus.last_run_at)
                  : t('scheduler.neverRun')
              }}
            </div>
          </div>
          <div
            class="mt-4 flex h-9 items-center justify-between truncate border-t pt-3 text-sm"
            style="border-color: var(--border-hairline); color: var(--text-secondary)"
          >
            <span class="truncate">{{ schedulerStatus.last_summary || '--' }}</span>
          </div>
        </div>
      </MainCard>
    </div>

    <!-- Bottom 50/50 Grid: Schedule Config & Participating Stages/Targets -->
    <div class="grid grid-cols-1 items-stretch gap-5 xl:grid-cols-2">
      <!-- Left MainCard: Schedule Config -->
      <MainCard :title="t('scheduler.configTitle')" class="flex h-full flex-col">
        <template #secondary>
          <button class="btn btn-outlined h-[38px] text-sm" @click="emit('trigger-now')">
            <Play class="h-4 w-4" />
            {{ t('scheduler.triggerNow') }}
          </button>
          <button
            class="btn btn-primary h-[38px] text-sm font-semibold"
            :disabled="saving"
            @click="emit('save-config', draft)"
          >
            <Save class="h-4 w-4" />
            {{ saving ? t('common.saving') : t('scheduler.saveBtn') }}
          </button>
        </template>

        <div class="flex flex-col gap-4">
          <div
            v-if="schedulerStatus.config_error"
            class="flex items-center gap-2 rounded-lg border px-3.5 py-2.5 text-sm"
            style="
              background: var(--status-err-soft);
              border-color: rgba(244, 67, 54, 0.3);
              color: var(--status-err);
            "
          >
            <AlertCircle class="h-4 w-4 shrink-0" />
            <span class="truncate">{{ t('scheduler.configError') }}: {{ schedulerStatus.config_error }}</span>
          </div>

          <!-- Enable Toggle (h-12) -->
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.scheduler.enabled = !draft.scheduler.enabled"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('scheduler.enableScheduler') }}
            </span>
            <input
              v-model="draft.scheduler.enabled"
              type="checkbox"
              class="h-5 w-5 shrink-0 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>

          <!-- Mode Segmented Buttons -->
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.mode') }}
            </label>
            <div class="grid min-w-0 flex-1 grid-cols-3 gap-2">
              <button
                type="button"
                class="btn h-[38px] text-sm font-medium"
                :class="draft.scheduler.mode === 'interval' ? 'btn-primary' : 'btn-outlined'"
                @click="draft.scheduler.mode = 'interval'"
              >
                {{ t('scheduler.modeInterval') }}
              </button>
              <button
                type="button"
                class="btn h-[38px] text-sm font-medium"
                :class="draft.scheduler.mode === 'daily' ? 'btn-primary' : 'btn-outlined'"
                @click="draft.scheduler.mode = 'daily'"
              >
                {{ t('scheduler.modeDaily') }}
              </button>
              <button
                type="button"
                class="btn h-[38px] text-sm font-medium"
                :class="draft.scheduler.mode === 'cron' ? 'btn-primary' : 'btn-outlined'"
                @click="draft.scheduler.mode = 'cron'"
              >
                {{ t('scheduler.modeCron') }}
              </button>
            </div>
          </div>

          <!-- Mode-specific Single-Row Input -->
          <div v-if="draft.scheduler.mode === 'interval'" class="flex min-h-[42px] items-center gap-3">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.intervalMinutes') }}
            </label>
            <input
              v-model.number="draft.scheduler.interval_minutes"
              type="number"
              min="5"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
            />
            <button
              type="button"
              class="btn btn-outlined h-[38px] shrink-0 text-sm"
              :disabled="validatingCron"
              @click="validateCron"
            >
              {{ t('scheduler.validateBtn') }}
            </button>
          </div>

          <div v-else-if="draft.scheduler.mode === 'daily'" class="flex min-h-[42px] items-center gap-3">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.dailyTime') }}
            </label>
            <input
              v-model="draft.scheduler.daily_time"
              type="time"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
            />
            <button
              type="button"
              class="btn btn-outlined h-[38px] shrink-0 text-sm"
              :disabled="validatingCron"
              @click="validateCron"
            >
              {{ t('scheduler.validateBtn') }}
            </button>
          </div>

          <div v-else class="flex min-h-[42px] items-center gap-3">
            <label class="w-36 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('scheduler.cronExpression') }}
            </label>
            <input
              v-model="draft.scheduler.cron_expression"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
              :placeholder="t('scheduler.cronPlaceholder')"
            />
            <button
              type="button"
              class="btn btn-outlined h-[38px] shrink-0 text-sm"
              :disabled="validatingCron"
              @click="validateCron"
            >
              {{ t('scheduler.validateBtn') }}
            </button>
          </div>

          <!-- Validation feedback & next runs preview -->
          <div v-if="cronValid === true" class="panel-sub flex flex-col gap-2 px-4 py-3">
            <div class="flex items-center gap-2 text-sm font-medium" style="color: var(--status-ok)">
              <CheckCircle2 class="h-4 w-4 shrink-0" />
              <span>{{ t('scheduler.validOk') }}</span>
            </div>
            <div v-if="upcomingRuns.length > 0" class="flex flex-col gap-1 pt-1">
              <div class="text-xs font-semibold" style="color: var(--text-muted)">
                {{ t('scheduler.upcomingRuns') }}
              </div>
              <div
                v-for="(ts, idx) in upcomingRuns"
                :key="idx"
                class="font-mono-num text-xs"
                style="color: var(--text-secondary)"
              >
                {{ formatDateTime(ts) }}
              </div>
            </div>
          </div>
          <div
            v-else-if="cronValid === false"
            class="panel-sub flex items-center gap-2 px-4 py-3 text-sm font-medium"
            style="color: var(--status-err)"
          >
            <AlertCircle class="h-4 w-4 shrink-0" />
            <span>{{ cronError || t('scheduler.validErr') }}</span>
          </div>
        </div>
      </MainCard>

      <!-- Right MainCard: Participating Stages & Targets -->
      <MainCard :title="t('scheduler.stagesTitle')" class="flex h-full flex-col">
        <template #secondary>
          <button class="btn btn-outlined h-[38px] text-sm" @click="selectAllTargets">
            {{ t('common.selectAll') }}
          </button>
          <button class="btn btn-outlined h-[38px] text-sm" @click="deselectAllTargets">
            {{ t('common.deselectAll') }}
          </button>
        </template>

        <div class="flex flex-col gap-5">
          <!-- 7 Scheduled Stage Toggles -->
          <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-4">
            <button
              v-for="opt in stageOptions"
              :key="opt.key"
              type="button"
              class="flex h-12 items-center justify-center rounded-lg border px-3 text-sm font-medium transition-colors"
              :style="{
                backgroundColor: draft.scheduler[opt.key] ? 'var(--accent-soft)' : 'var(--bg-surface-2)',
                borderColor: draft.scheduler[opt.key] ? 'var(--accent)' : 'var(--border-hairline)',
                color: draft.scheduler[opt.key] ? 'var(--accent-text)' : 'var(--text-secondary)',
              }"
              @click="draft.scheduler[opt.key] = !draft.scheduler[opt.key]"
            >
              <span class="truncate">{{ t(opt.labelKey) }}</span>
            </button>
          </div>

          <!-- Minimal Clickable VTB Target Cards -->
          <div class="flex flex-col gap-2.5">
            <div class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-muted)">
              {{ t('settings.tabTargets') }}
            </div>
            <div
              v-if="draft.vtb_targets.length === 0"
              class="panel-sub p-6 text-center text-sm"
              style="color: var(--text-muted)"
            >
              {{ t('execution.noTargets') }}
            </div>
            <div v-else class="flex flex-col gap-2.5">
              <button
                v-for="target in draft.vtb_targets"
                :key="target.name"
                type="button"
                class="flex w-full min-w-0 flex-col gap-1.5 rounded-xl border p-3.5 text-left transition-colors"
                :style="{
                  backgroundColor: target.enabled ? 'var(--accent-soft)' : 'var(--bg-surface-2)',
                  borderColor: target.enabled ? 'var(--accent)' : 'var(--border-hairline)',
                }"
                @click="target.enabled = !target.enabled"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate text-sm font-semibold" style="color: var(--text-heading)">
                    {{ target.name }}
                  </span>
                  <span
                    class="chip shrink-0 !py-0.5 !text-[11px]"
                    :style="{
                      background: target.enabled ? 'var(--status-ok-soft)' : 'var(--bg-surface-1)',
                      color: target.enabled ? 'var(--status-ok)' : 'var(--text-muted)',
                    }"
                  >
                    {{ target.enabled ? t('common.enabled') : t('common.disabled') }}
                  </span>
                </div>
                <div class="font-mono-num truncate text-xs" style="color: var(--text-muted)" :title="target.url">
                  {{ target.url }}
                </div>
              </button>
            </div>
          </div>
        </div>
      </MainCard>
    </div>
  </div>
</template>
