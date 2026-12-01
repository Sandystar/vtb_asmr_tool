<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend } from '../api/client'
import type { FileTask, FnosStatus, LogRecord, TransferResult } from '../types'

const { t } = useI18n()

const fnosStatus = ref<FnosStatus | null>(null)
const logFiles = ref<string[]>([])
const selectedLog = ref('')
const parsedRecords = ref<LogRecord[]>([])
const tasks = ref<FileTask[]>([])
const busy = ref(false)
const feedback = ref('')
const feedbackErr = ref(false)

async function refreshAll() {
  try {
    fnosStatus.value = await callBackend<FnosStatus>('GetFnosStatus')
    logFiles.value = (await callBackend<string[]>('ListCrawlLogs')) || []
    if (!selectedLog.value && logFiles.value.length > 0) {
      selectedLog.value = logFiles.value[0]
    }
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  }
}

async function refreshAuth() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const res = await callBackend<{ device_id: string }>('RefreshFnosAuth')
    feedback.value = `FNOS Auth OK (device_id=${res.device_id})`
    await refreshAll()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function parseLog() {
  if (!selectedLog.value) return
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    parsedRecords.value = await callBackend<LogRecord[]>('ParseCrawlLog', selectedLog.value)
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function submitTransfer() {
  if (!selectedLog.value) return
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const res = await callBackend<TransferResult>('TransferFromLog', selectedLog.value)
    feedback.value = res.summary
    await refreshTasks()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function refreshTasks() {
  busy.value = true
  try {
    tasks.value = (await callBackend<FileTask[]>('ListDownloadTasks')) || []
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

function fmtBytes(b: number): string {
  if (!b) return '—'
  if (b > 1024 * 1024 * 1024) return (b / 1024 / 1024 / 1024).toFixed(2) + ' GB'
  return (b / 1024 / 1024).toFixed(1) + ' MB'
}

onMounted(refreshAll)
</script>

<template>
  <div class="space-y-4">
    <div>
      <h1 class="text-base font-semibold tracking-tight">{{ t('transfer.title') }}</h1>
      <p class="text-xs mt-0.5" style="color: var(--text-secondary);">{{ t('transfer.subtitle') }}</p>
    </div>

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

    <!-- FNOS Auth Card -->
    <div class="deck-panel p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="space-y-1">
        <div class="flex items-center gap-2">
          <span
            class="led-dot"
            :style="{ backgroundColor: fnosStatus?.has_cookie ? 'var(--telemetry-green)' : 'var(--standby-amber)' }"
          />
          <span class="text-xs font-semibold uppercase tracking-wider">{{ t('transfer.authPanel') }}</span>
        </div>
        <div class="text-xs" style="color: var(--text-secondary);">{{ fnosStatus?.message }}</div>
        <div class="font-mono-num text-[11px]" style="color: var(--text-muted);">
          {{ fnosStatus?.base_url }} · {{ t('transfer.deviceId') }}: {{ fnosStatus?.device_id || '—' }}
        </div>
      </div>
      <button class="deck-btn deck-btn-primary" :disabled="busy" @click="refreshAuth">
        {{ t('transfer.refreshAuth') }}
      </button>
    </div>

    <!-- Replay Crawl Log -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('transfer.logPanel') }}
      </h2>
      <div class="flex flex-wrap items-end gap-2">
        <div class="flex-1 min-w-[240px]">
          <label class="deck-label">{{ t('transfer.selectLog') }}</label>
          <select v-model="selectedLog" class="deck-input font-mono-num !text-xs">
            <option v-if="logFiles.length === 0" value="">{{ t('transfer.noLogs') }}</option>
            <option v-for="f in logFiles" :key="f" :value="f">{{ f }}</option>
          </select>
        </div>
        <button class="deck-btn" :disabled="busy || !selectedLog" @click="parseLog">
          {{ t('transfer.parseLog') }}
        </button>
        <button class="deck-btn deck-btn-primary" :disabled="busy || !selectedLog" @click="submitTransfer">
          {{ t('transfer.submitTransfer') }}
        </button>
      </div>

      <div v-if="parsedRecords.length > 0" class="space-y-1.5 pt-2">
        <div
          v-for="(rec, idx) in parsedRecords"
          :key="idx"
          class="deck-slot px-3 py-2 text-xs flex flex-wrap items-center justify-between gap-2"
        >
          <div>
            <span class="font-medium">{{ rec.tag_name }}</span>
            <span class="font-mono-num ml-2" style="color: var(--text-muted);">{{ rec.published_at }}</span>
          </div>
          <div class="font-mono-num text-[11px] truncate max-w-md" style="color: var(--text-secondary);">
            {{ rec.download_links?.[0]?.link_url || '—' }}
          </div>
        </div>
      </div>
    </div>

    <!-- Live NAS Download Queue -->
    <div class="deck-panel p-4 space-y-3">
      <div class="flex items-center justify-between">
        <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
          {{ t('transfer.tasksPanel') }}
        </h2>
        <button class="deck-btn !py-1 !px-2 !text-[11px]" :disabled="busy" @click="refreshTasks">
          {{ t('transfer.refreshTasks') }}
        </button>
      </div>
      <div v-if="tasks.length === 0" class="text-xs py-4 text-center" style="color: var(--text-muted);">
        {{ t('transfer.noTasks') }}
      </div>
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left border-collapse text-xs">
          <thead>
            <tr class="border-b" style="border-color: var(--border-hairline); color: var(--text-secondary);">
              <th class="py-1.5 pr-2">{{ t('transfer.colName') }}</th>
              <th class="py-1.5 pr-2 w-24">{{ t('transfer.colStatus') }}</th>
              <th class="py-1.5 pr-2 w-24 text-right">{{ t('transfer.colProgress') }}</th>
              <th class="py-1.5 w-28 text-right">{{ t('transfer.colSize') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="tk in tasks" :key="tk.task_id" class="border-b" style="border-color: var(--border-hairline);">
              <td class="py-1.5 pr-2 font-mono-num">{{ tk.name || tk.target_path }}</td>
              <td class="py-1.5 pr-2 uppercase text-[11px]">{{ tk.status }}</td>
              <td class="py-1.5 pr-2 text-right font-mono-num">{{ tk.progress.toFixed(1) }}%</td>
              <td class="py-1.5 text-right font-mono-num">{{ fmtBytes(tk.total_size) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
