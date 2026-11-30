<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend } from '../api/client'
import type { AppConfig, RunState, StageStatus } from '../types'

const props = defineProps<{
  config: AppConfig
}>()

const emit = defineEmits<{
  configUpdated: [cfg: AppConfig]
  refreshSystem: []
}>()

const { t } = useI18n()

const state = ref<RunState | null>(null)
const reports = ref<RunState[]>([])
const busy = ref(false)
const feedback = ref('')
const feedbackErr = ref(false)

const switches = ref({
  run_git_pull: true,
  run_crawl: true,
  run_transfer: true,
  run_wait_download: true,
  run_decompress: true,
  run_webdav_archive: true,
  run_git_push: true,
})

const cronEnabled = ref(false)
const cronExpr = ref('0 3 * * *')

let timer: number | undefined

function syncFromConfig() {
  const s = props.config.scheduler
  switches.value = {
    run_git_pull: s.run_git_pull,
    run_crawl: s.run_crawl,
    run_transfer: s.run_transfer,
    run_wait_download: s.run_wait_download,
    run_decompress: s.run_decompress,
    run_webdav_archive: s.run_webdav_archive,
    run_git_push: s.run_git_push,
  }
  cronEnabled.value = s.enabled
  cronExpr.value = s.cron_expr || '0 3 * * *'
}

async function pollState() {
  try {
    state.value = await callBackend<RunState>('GetPipelineState')
  } catch {
    // ignore transient poll errors
  }
}

async function loadReports() {
  try {
    reports.value = await callBackend<RunState[]>('GetRunReports', 12)
  } catch {
    // ignore
  }
}

async function startPipeline(full: boolean) {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const req = full
      ? {
          trigger: 'manual',
          run_git_pull: true,
          run_crawl: true,
          run_transfer: true,
          run_wait_download: true,
          run_decompress: true,
          run_webdav_archive: true,
          run_git_push: true,
        }
      : {
          trigger: 'manual',
          ...switches.value,
        }
    state.value = await callBackend<RunState>('StartPipeline', req)
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function cancelPipeline() {
  await callBackend('CancelPipeline')
  await pollState()
}

async function saveSchedule() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const next: AppConfig = {
      ...props.config,
      scheduler: {
        enabled: cronEnabled.value,
        cron_expr: cronExpr.value.trim() || '0 3 * * *',
        ...switches.value,
      },
    }
    const saved = await callBackend<AppConfig>('UpdateConfig', next)
    emit('configUpdated', saved)
    emit('refreshSystem')
    feedback.value = t('app.saved')
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

function statusColor(st: StageStatus): string {
  switch (st) {
    case 'running':
      return 'var(--signal-orange)'
    case 'success':
      return 'var(--telemetry-green)'
    case 'warning':
    case 'skipped':
      return 'var(--standby-amber)'
    case 'failed':
      return 'var(--fault-red)'
    default:
      return 'var(--text-muted)'
  }
}

onMounted(async () => {
  syncFromConfig()
  await Promise.all([pollState(), loadReports()])
  timer = window.setInterval(async () => {
    const wasRunning = state.value?.running
    await pollState()
    if (wasRunning && !state.value?.running) {
      await loadReports()
    }
  }, 2000)
})

onUnmounted(() => {
  if (timer) window.clearInterval(timer)
})
</script>

<template>
  <div class="space-y-4">
    <!-- Header -->
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="text-base font-semibold tracking-tight">{{ t('pipeline.title') }}</h1>
        <p class="text-xs mt-0.5" style="color: var(--text-secondary);">{{ t('pipeline.subtitle') }}</p>
      </div>
      <div class="flex items-center gap-2">
        <button
          v-if="state?.running"
          class="deck-btn deck-btn-danger"
          @click="cancelPipeline"
        >
          {{ t('app.cancel') }}
        </button>
        <button
          class="deck-btn"
          :disabled="busy || state?.running"
          @click="startPipeline(false)"
        >
          {{ t('pipeline.runSelected') }}
        </button>
        <button
          class="deck-btn deck-btn-primary"
          :disabled="busy || state?.running"
          @click="startPipeline(true)"
        >
          {{ t('pipeline.runAll') }}
        </button>
      </div>
    </div>

    <!-- Feedback banner -->
    <div
      v-if="feedback"
      class="deck-slot px-3 py-2 text-xs"
      :style="{
        borderColor: feedbackErr ? 'var(--fault-red)' : 'var(--telemetry-green)',
        color: feedbackErr ? 'var(--fault-red)' : 'var(--telemetry-green)',
      }"
    >
      {{ feedback }}
    </div>

    <!-- 8-Stage Horizontal Rack -->
    <div class="deck-panel p-4">
      <div class="flex items-center justify-between mb-3">
        <div class="flex items-center gap-2">
          <span
            class="led-dot"
            :class="{ 'led-pulse': state?.running }"
            :style="{ backgroundColor: state?.running ? 'var(--signal-orange)' : 'var(--telemetry-green)' }"
          />
          <span class="text-xs font-medium uppercase tracking-wider" style="color: var(--text-secondary);">
            {{ state?.running ? t('app.running') : t('app.idle') }}
          </span>
          <span v-if="state?.run_id" class="font-mono-num text-xs" style="color: var(--text-muted);">
            #{{ state.run_id }}
          </span>
        </div>
        <span class="text-xs" style="color: var(--text-secondary);">{{ state?.summary }}</span>
      </div>

      <div class="grid grid-cols-2 sm:grid-cols-4 gap-2">
        <div
          v-for="(st, idx) in state?.stages || []"
          :key="st.id"
          class="deck-slot p-2.5 flex flex-col justify-between min-h-[82px]"
          :style="{
            borderColor: st.status === 'running' ? 'var(--signal-orange)' : 'var(--border-hairline)',
          }"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="font-mono-num text-[11px]" style="color: var(--text-muted);">0{{ idx + 1 }}</span>
            <span class="flex items-center gap-1 text-[11px] font-medium" :style="{ color: statusColor(st.status) }">
              <span
                class="led-dot"
                :class="{ 'led-pulse': st.status === 'running' }"
                :style="{ backgroundColor: statusColor(st.status) }"
              />
              {{ t('status.' + st.status) }}
            </span>
          </div>
          <div class="text-xs font-medium mt-1">{{ t('stages.' + st.id) }}</div>
          <div class="text-[11px] truncate mt-1" style="color: var(--text-secondary);" :title="st.message">
            {{ st.message || '—' }}
          </div>
          <div v-if="st.duration_ms" class="font-mono-num text-[10.5px] mt-1" style="color: var(--text-muted);">
            {{ (st.duration_ms / 1000).toFixed(1) }}s
          </div>
        </div>
      </div>

      <div v-if="state?.batch_root || state?.log_file_path" class="mt-3 pt-2.5 border-t flex flex-wrap gap-4 text-[11.5px] font-mono-num" style="border-color: var(--border-hairline); color: var(--text-secondary);">
        <span v-if="state?.batch_root">{{ t('pipeline.batchRoot') }}: {{ state.batch_root }}</span>
        <span v-if="state?.log_file_path" class="truncate max-w-full">{{ t('pipeline.logFile') }}: {{ state.log_file_path }}</span>
      </div>
    </div>

    <!-- Stage Switches + Cron Scheduler -->
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <!-- Stage Switches -->
      <div class="deck-panel p-4">
        <h2 class="text-xs font-semibold uppercase tracking-wider mb-3" style="color: var(--text-secondary);">
          {{ t('pipeline.stageSwitches') }}
        </h2>
        <div class="grid grid-cols-2 gap-2 text-xs">
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer">
            <input v-model="switches.run_git_pull" type="checkbox" class="accent-[#e96a26]" />
            <span>01 {{ t('stages.git_pull') }}</span>
          </label>
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer">
            <input v-model="switches.run_crawl" type="checkbox" class="accent-[#e96a26]" />
            <span>02 {{ t('stages.crawl') }}</span>
          </label>
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer">
            <input v-model="switches.run_transfer" type="checkbox" class="accent-[#e96a26]" />
            <span>04 {{ t('stages.transfer') }}</span>
          </label>
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer">
            <input v-model="switches.run_wait_download" type="checkbox" class="accent-[#e96a26]" />
            <span>05 {{ t('stages.wait_download') }}</span>
          </label>
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer">
            <input v-model="switches.run_decompress" type="checkbox" class="accent-[#e96a26]" />
            <span>06 {{ t('stages.decompress') }}</span>
          </label>
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer">
            <input v-model="switches.run_webdav_archive" type="checkbox" class="accent-[#e96a26]" />
            <span>07 {{ t('stages.webdav_archive') }}</span>
          </label>
          <label class="deck-slot px-2.5 py-2 flex items-center gap-2 cursor-pointer col-span-2">
            <input v-model="switches.run_git_push" type="checkbox" class="accent-[#e96a26]" />
            <span>08 {{ t('stages.git_push') }}</span>
          </label>
        </div>
      </div>

      <!-- Cron Scheduler -->
      <div class="deck-panel p-4 flex flex-col justify-between gap-3">
        <div>
          <h2 class="text-xs font-semibold uppercase tracking-wider mb-3" style="color: var(--text-secondary);">
            {{ t('pipeline.schedulerTitle') }}
          </h2>
          <label class="flex items-center gap-2 text-xs mb-3 cursor-pointer">
            <input v-model="cronEnabled" type="checkbox" class="accent-[#e96a26]" />
            <span class="font-medium">{{ t('pipeline.schedulerEnable') }}</span>
          </label>
          <div>
            <label class="deck-label">{{ t('pipeline.cronExpr') }}</label>
            <input v-model="cronExpr" type="text" class="deck-input font-mono-num" placeholder="0 3 * * *" />
          </div>
          <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
            <span class="text-[11px]" style="color: var(--text-muted);">{{ t('pipeline.presets') }}:</span>
            <button class="deck-btn !py-1 !px-2 !text-[11px]" @click="cronExpr = '0 3 * * *'">
              {{ t('pipeline.presetDaily3') }}
            </button>
            <button class="deck-btn !py-1 !px-2 !text-[11px]" @click="cronExpr = '0 */6 * * *'">
              {{ t('pipeline.presetEvery6h') }}
            </button>
            <button class="deck-btn !py-1 !px-2 !text-[11px]" @click="cronExpr = '0 3 * * 0'">
              {{ t('pipeline.presetWeekly') }}
            </button>
          </div>
        </div>
        <div class="flex justify-end">
          <button class="deck-btn deck-btn-primary" :disabled="busy" @click="saveSchedule">
            {{ t('pipeline.saveSchedule') }}
          </button>
        </div>
      </div>
    </div>

    <!-- Historical Reports -->
    <div class="deck-panel p-4">
      <div class="flex items-center justify-between mb-3">
        <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
          {{ t('pipeline.reportsTitle') }}
        </h2>
        <button class="deck-btn !py-1 !px-2 !text-[11px]" @click="loadReports">{{ t('app.refresh') }}</button>
      </div>
      <div v-if="reports.length === 0" class="text-xs py-4 text-center" style="color: var(--text-muted);">
        {{ t('pipeline.noReports') }}
      </div>
      <div v-else class="space-y-1.5">
        <div
          v-for="rep in reports"
          :key="rep.run_id"
          class="deck-slot px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-xs"
        >
          <div class="flex items-center gap-2.5">
            <span class="font-mono-num font-medium">{{ rep.run_id }}</span>
            <span
              class="font-mono-num text-[10.5px] px-1.5 py-0.5 rounded-[2px] border"
              style="border-color: var(--border-strong); color: var(--text-secondary);"
            >
              {{ rep.trigger === 'cron' ? t('pipeline.triggerCron') : t('pipeline.triggerManual') }}
            </span>
            <span style="color: var(--text-secondary);">{{ rep.summary }}</span>
          </div>
          <span class="font-mono-num text-[11px]" style="color: var(--text-muted);">
            {{ rep.started_at }} → {{ rep.finished_at || '—' }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
