<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend } from '../api/client'
import type {
  AppConfig,
  ArchiveResult,
  DecompressResult,
  DiscoveredArchive,
  PendingWebDAVSummary,
  ProbeResult,
} from '../types'

const props = defineProps<{
  config: AppConfig
}>()

const { t } = useI18n()

const sourceDir = ref('')
const outputDir = ref('')
const extraPwd = ref('')
const discovered = ref<DiscoveredArchive[]>([])
const probeRes = ref<ProbeResult | null>(null)
const pending = ref<PendingWebDAVSummary | null>(null)
const busy = ref(false)
const feedback = ref('')
const feedbackErr = ref(false)

async function previewDecompress() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    discovered.value = (await callBackend<DiscoveredArchive[]>('PreviewDecompress', sourceDir.value, outputDir.value)) || []
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function runDecompress() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const res = await callBackend<DecompressResult>('RunDecompress', sourceDir.value, outputDir.value, extraPwd.value)
    feedback.value = res.summary
    await scanPending()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function probeWebDAV() {
  busy.value = true
  try {
    probeRes.value = await callBackend<ProbeResult>('ProbeWebDAV')
  } finally {
    busy.value = false
  }
}

async function scanPending() {
  try {
    pending.value = await callBackend<PendingWebDAVSummary>('ScanPendingWebDAV')
  } catch {
    // ignore
  }
}

async function runArchive() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const res = await callBackend<ArchiveResult>('RunWebDAVArchive')
    feedback.value = res.summary
    await scanPending()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

function fmtSize(bytes: number): string {
  if (bytes >= 1024 * 1024 * 1024) return (bytes / 1024 / 1024 / 1024).toFixed(2) + ' GB'
  if (bytes >= 1024 * 1024) return (bytes / 1024 / 1024).toFixed(1) + ' MB'
  return (bytes / 1024).toFixed(0) + ' KB'
}

onMounted(async () => {
  sourceDir.value = props.config.fnos.local_download_dir
  outputDir.value = props.config.decompress.output_dir
  await scanPending()
})
</script>

<template>
  <div class="space-y-4">
    <div>
      <h1 class="text-base font-semibold tracking-tight">{{ t('archive.title') }}</h1>
      <p class="text-xs mt-0.5" style="color: var(--text-secondary);">{{ t('archive.subtitle') }}</p>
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

    <!-- Pure-Go Decompress Panel -->
    <div class="deck-panel p-4 space-y-3">
      <div class="flex items-center justify-between">
        <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
          {{ t('archive.decompressPanel') }}
        </h2>
        <div class="flex gap-2">
          <button class="deck-btn" :disabled="busy" @click="previewDecompress">{{ t('archive.preview') }}</button>
          <button class="deck-btn deck-btn-primary" :disabled="busy" @click="runDecompress">
            {{ t('archive.runDecompress') }}
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="deck-label">{{ t('archive.sourceDir') }}</label>
          <input v-model="sourceDir" type="text" class="deck-input font-mono-num !text-xs" />
        </div>
        <div>
          <label class="deck-label">{{ t('archive.outputDir') }}</label>
          <input v-model="outputDir" type="text" class="deck-input font-mono-num !text-xs" />
        </div>
        <div>
          <label class="deck-label">{{ t('archive.extraPassword') }}</label>
          <input v-model="extraPwd" type="password" class="deck-input font-mono-num !text-xs" />
        </div>
      </div>

      <div v-if="discovered.length > 0" class="space-y-1.5 pt-1">
        <div
          v-for="item in discovered"
          :key="item.source_file_path"
          class="deck-slot px-3 py-2 text-xs flex flex-wrap items-center justify-between gap-2"
        >
          <div>
            <span class="font-medium">{{ item.tag_name }}</span>
            <span class="font-mono-num ml-2" style="color: var(--text-muted);">{{ item.published_date }}</span>
            <span class="font-mono-num ml-2 uppercase px-1.5 py-0.5 rounded-[2px] border text-[10.5px]" style="border-color: var(--border-strong);">
              {{ item.format }}
            </span>
          </div>
          <span class="font-mono-num text-[11px]" style="color: var(--text-secondary);">
            {{ fmtSize(item.size_bytes) }} → {{ item.final_output_dir }}
          </span>
        </div>
      </div>
    </div>

    <!-- WebDAV Archive Panel -->
    <div class="deck-panel p-4 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <span
            class="led-dot"
            :style="{
              backgroundColor: probeRes
                ? probeRes.reachable
                  ? 'var(--telemetry-green)'
                  : 'var(--standby-amber)'
                : 'var(--text-muted)',
            }"
          />
          <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
            {{ t('archive.webdavPanel') }}
          </h2>
          <span v-if="probeRes" class="text-xs" style="color: var(--text-secondary);">— {{ probeRes.message }}</span>
        </div>
        <div class="flex gap-2">
          <button class="deck-btn" :disabled="busy" @click="probeWebDAV">{{ t('archive.probe') }}</button>
          <button class="deck-btn" :disabled="busy" @click="scanPending">{{ t('archive.scanPending') }}</button>
          <button class="deck-btn deck-btn-primary" :disabled="busy" @click="runArchive">
            {{ t('archive.runArchive') }}
          </button>
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3">
        <div class="deck-slot p-3">
          <div class="deck-label">{{ t('archive.pendingCount') }}</div>
          <div class="font-mono-num text-lg font-medium">{{ pending?.total_files ?? 0 }}</div>
        </div>
        <div class="deck-slot p-3">
          <div class="deck-label">{{ t('archive.pendingSize') }}</div>
          <div class="font-mono-num text-lg font-medium">{{ fmtSize(pending?.total_bytes ?? 0) }}</div>
        </div>
      </div>

      <div v-if="pending?.files && pending.files.length > 0" class="space-y-1 max-h-56 overflow-y-auto">
        <div
          v-for="f in pending.files"
          :key="f.local_path"
          class="deck-slot px-3 py-1.5 text-xs flex items-center justify-between gap-2 font-mono-num"
        >
          <span class="truncate">{{ f.rel_path }}</span>
          <span class="shrink-0" style="color: var(--text-muted);">{{ fmtSize(f.size_bytes) }}</span>
        </div>
      </div>
      <div v-else class="text-xs py-3 text-center" style="color: var(--text-muted);">
        {{ t('archive.noPending') }}
      </div>
    </div>
  </div>
</template>
