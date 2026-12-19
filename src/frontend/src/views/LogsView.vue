<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDownToLine, Check, Copy, Search, Terminal, Trash2, X } from 'lucide-vue-next'
import MainCard from '../components/MainCard.vue'
import type { LogEntry } from '../types/api'

const props = defineProps<{
  logs: LogEntry[]
}>()

const emit = defineEmits<{
  (e: 'clear-logs'): void
  (e: 'toast', ok: boolean, text: string): void
}>()

const { t } = useI18n()

const selectedLevel = ref<'ALL' | 'INFO' | 'WARN' | 'ERROR' | 'DEBUG'>('ALL')
const searchQuery = ref('')
const autoScroll = ref(true)
const copied = ref(false)
const logContainerRef = ref<HTMLElement | null>(null)

const levelOptions: Array<'ALL' | 'INFO' | 'WARN' | 'ERROR' | 'DEBUG'> = [
  'ALL',
  'INFO',
  'WARN',
  'ERROR',
  'DEBUG',
]

const filteredLogs = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return props.logs.filter((log) => {
    if (selectedLevel.value !== 'ALL') {
      const normalized = (log.level || '').toUpperCase()
      const matches =
        normalized === selectedLevel.value ||
        (selectedLevel.value === 'WARN' && normalized === 'WARNING') ||
        (selectedLevel.value === 'ERROR' && normalized === 'FATAL')
      if (!matches) return false
    }
    if (q) {
      const matchMsg = (log.message || '').toLowerCase().includes(q)
      const matchSource = (log.source || '').toLowerCase().includes(q)
      const matchTime = (log.timestamp || '').toLowerCase().includes(q)
      const matchLevel = (log.level || '').toLowerCase().includes(q)
      if (!matchMsg && !matchSource && !matchTime && !matchLevel) {
        return false
      }
    }
    return true
  })
})

function scrollToBottom() {
  if (!autoScroll.value) return
  nextTick(() => {
    if (logContainerRef.value) {
      logContainerRef.value.scrollTop = logContainerRef.value.scrollHeight
    }
  })
}

watch(
  () => props.logs.length,
  () => {
    scrollToBottom()
  }
)

watch(autoScroll, (enabled) => {
  if (enabled) scrollToBottom()
})

async function handleCopy() {
  try {
    const text = filteredLogs.value
      .map((l) => {
        const src = l.source ? ` [${l.source}]` : ''
        return `[${l.timestamp}] [${(l.level || '').toUpperCase()}]${src} ${l.message}`
      })
      .join('\n')
    await navigator.clipboard.writeText(text)
    copied.value = true
    emit('toast', true, t('logs.copiedCount', { n: filteredLogs.value.length }))
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch (err) {
    emit('toast', false, String(err))
  }
}

function getLevelStyle(level: string) {
  const l = (level || '').toUpperCase()
  if (l === 'ERROR' || l === 'FATAL') {
    return {
      backgroundColor: 'var(--status-err-soft)',
      color: 'var(--status-err)',
      borderColor: 'rgba(244, 67, 54, 0.28)',
    }
  }
  if (l === 'WARN' || l === 'WARNING') {
    return {
      backgroundColor: 'var(--status-warn-soft)',
      color: 'var(--status-warn)',
      borderColor: 'rgba(255, 193, 7, 0.28)',
    }
  }
  if (l === 'DEBUG') {
    return {
      backgroundColor: 'var(--accent-soft)',
      color: 'var(--accent-text)',
      borderColor: 'transparent',
    }
  }
  return {
    backgroundColor: 'var(--primary-soft)',
    color: 'var(--primary)',
    borderColor: 'transparent',
  }
}
</script>

<template>
  <MainCard :title="t('logs.title')">
    <template #secondary>
      <!-- Level Filter Pills -->
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          v-for="lvl in levelOptions"
          :key="lvl"
          type="button"
          class="font-mono-num flex h-[38px] cursor-pointer items-center justify-center rounded-lg px-3 text-xs font-semibold transition-colors"
          :style="
            selectedLevel === lvl
              ? {
                  backgroundColor: 'var(--accent)',
                  color: '#ffffff',
                  border: '1px solid transparent',
                }
              : {
                  backgroundColor: 'var(--bg-surface-2)',
                  color: 'var(--text-secondary)',
                  border: '1px solid var(--border-hairline)',
                }
          "
          @click="selectedLevel = lvl"
        >
          {{ lvl === 'ALL' ? t('common.all') : lvl }}
        </button>
      </div>

      <!-- Search Input -->
      <div class="relative h-[38px] w-full sm:w-56 md:w-64">
        <Search
          class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2"
          style="color: var(--text-muted)"
        />
        <input
          v-model="searchQuery"
          type="text"
          :placeholder="t('logs.searchPlaceholder')"
          class="input-base h-[38px] w-full !pl-9 !pr-8 text-sm"
        />
        <button
          v-if="searchQuery"
          type="button"
          class="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5"
          style="color: var(--text-muted)"
          :aria-label="t('common.clear')"
          @click="searchQuery = ''"
        >
          <X class="h-3.5 w-3.5" />
        </button>
      </div>

      <!-- Auto-Scroll Toggle -->
      <button
        type="button"
        class="btn h-[38px] !px-3 text-sm"
        :style="
          autoScroll
            ? {
                backgroundColor: 'var(--primary-soft)',
                borderColor: 'var(--primary)',
                color: 'var(--primary)',
              }
            : undefined
        "
        :title="t('logs.autoScroll')"
        @click="autoScroll = !autoScroll"
      >
        <ArrowDownToLine class="h-4 w-4" />
        <span class="hidden sm:inline">{{ t('logs.autoScroll') }}</span>
      </button>

      <!-- Copy Filtered Logs -->
      <button
        type="button"
        class="btn btn-outlined h-[38px] !px-3 text-sm"
        :disabled="filteredLogs.length === 0"
        :title="t('logs.copyAll')"
        @click="handleCopy"
      >
        <Check v-if="copied" class="h-4 w-4" style="color: var(--status-ok)" />
        <Copy v-else class="h-4 w-4" />
        <span class="hidden sm:inline">{{ copied ? t('common.copied') : t('logs.copyAll') }}</span>
      </button>

      <!-- Clear Logs -->
      <button
        type="button"
        class="btn btn-danger h-[38px] !px-3 text-sm"
        :disabled="logs.length === 0"
        :title="t('logs.clearLogs')"
        @click="emit('clear-logs')"
      >
        <Trash2 class="h-4 w-4" />
        <span class="hidden sm:inline">{{ t('logs.clearLogs') }}</span>
      </button>
    </template>

    <!-- Full-Height Monospace Log Viewer -->
    <div
      ref="logContainerRef"
      class="panel-sub flex h-[calc(100vh-240px)] min-h-[420px] w-full flex-col gap-0.5 overflow-y-auto p-3 font-mono text-xs select-text"
    >
      <template v-if="filteredLogs.length > 0">
        <div
          v-for="(log, idx) in filteredLogs"
          :key="idx"
          class="flex items-start gap-2 rounded px-2 py-1 leading-relaxed transition-colors"
          @mouseenter="
            ($event.currentTarget as HTMLElement).style.backgroundColor = 'var(--bg-surface-3)'
          "
          @mouseleave="($event.currentTarget as HTMLElement).style.backgroundColor = ''"
        >
          <span
            class="font-mono-num w-9 shrink-0 select-none pt-0.5 text-right"
            style="color: var(--text-muted)"
          >
            {{ idx + 1 }}
          </span>
          <span
            class="font-mono-num shrink-0 select-none pt-0.5"
            style="color: var(--text-muted)"
          >
            {{ log.timestamp }}
          </span>
          <span
            class="shrink-0 select-none rounded border px-1.5 py-0.5 text-[10px] font-semibold uppercase"
            :style="getLevelStyle(log.level)"
          >
            {{ log.level }}
          </span>
          <span
            v-if="log.source"
            class="chip shrink-0 select-none !px-2 !py-0 !text-[10px]"
          >
            {{ log.source }}
          </span>
          <span
            class="min-w-0 flex-1 break-all whitespace-pre-wrap"
            style="color: var(--text-primary)"
          >
            {{ log.message }}
          </span>
        </div>
      </template>
      <div
        v-else
        class="flex h-full flex-col items-center justify-center gap-2 select-none"
        style="color: var(--text-muted)"
      >
        <Terminal class="h-6 w-6 opacity-50" />
        <span class="text-sm">{{ t('logs.empty') }}</span>
      </div>
    </div>
  </MainCard>
</template>
