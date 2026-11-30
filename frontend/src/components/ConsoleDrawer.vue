<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { LogEntry } from '../types'

const props = defineProps<{
  entries: LogEntry[]
}>()

const emit = defineEmits<{
  clear: []
}>()

const { t } = useI18n()
const open = ref(false)
const filterLevel = ref<string>('all')
const scrollEl = ref<HTMLElement | null>(null)

const filtered = computed(() => {
  if (filterLevel.value === 'all') return props.entries
  return props.entries.filter((e) => e.level === filterLevel.value)
})

const latest = computed(() => props.entries[props.entries.length - 1])

watch(
  () => props.entries.length,
  async () => {
    if (!open.value) return
    await nextTick()
    if (scrollEl.value) {
      scrollEl.value.scrollTop = scrollEl.value.scrollHeight
    }
  }
)

function levelColor(level: string) {
  if (level === 'error') return 'var(--fault-red)'
  if (level === 'warn') return 'var(--standby-amber)'
  if (level === 'debug') return 'var(--text-muted)'
  return 'var(--telemetry-green)'
}
</script>

<template>
  <div
    class="border-t shrink-0"
    style="border-color: var(--border-hairline); background-color: var(--bg-surface-1);"
  >
    <!-- Header bar (always visible 32px) -->
    <div
      class="flex items-center justify-between px-3 h-8 cursor-pointer select-none"
      @click="open = !open"
    >
      <div class="flex items-center gap-2 min-w-0">
        <span
          class="led-dot"
          :style="{ backgroundColor: latest ? levelColor(latest.level) : 'var(--text-muted)' }"
        />
        <span class="text-[11px] font-medium uppercase tracking-wider" style="color: var(--text-secondary);">
          {{ t('console.title') }}
        </span>
        <span class="font-mono-num text-[11px] px-1.5 py-0.5 rounded-[3px]" style="background: var(--bg-surface-2); color: var(--text-muted);">
          {{ entries.length }}
        </span>
        <span
          v-if="!open && latest"
          class="font-mono-num text-[11.5px] truncate ml-2"
          style="color: var(--text-secondary);"
        >
          [{{ latest.timestamp }}] [{{ latest.source }}] {{ latest.message }}
        </span>
      </div>

      <div class="flex items-center gap-2" @click.stop>
        <template v-if="open">
          <select
            v-model="filterLevel"
            class="deck-input !w-auto !py-0.5 !px-2 !text-[11px]"
          >
            <option value="all">{{ t('console.all') }}</option>
            <option value="info">INFO</option>
            <option value="warn">WARN</option>
            <option value="error">ERROR</option>
          </select>
          <button class="deck-btn !py-0.5 !px-2 !text-[11px]" @click="emit('clear')">
            {{ t('console.clear') }}
          </button>
        </template>
        <button
          class="deck-btn !py-0.5 !px-2 !text-[11px]"
          @click="open = !open"
        >
          {{ open ? '▾' : '▴' }}
        </button>
      </div>
    </div>

    <!-- Expandable log viewport -->
    <div
      v-if="open"
      ref="scrollEl"
      class="h-48 overflow-y-auto px-3 py-2 font-mono-num text-[11.5px] leading-relaxed border-t"
      style="border-color: var(--border-hairline); background-color: var(--bg-ground);"
    >
      <div v-if="filtered.length === 0" style="color: var(--text-muted);">
        {{ t('console.empty') }}
      </div>
      <div
        v-for="(entry, idx) in filtered"
        :key="idx"
        class="flex gap-2 py-0.5 border-b"
        style="border-color: color-mix(in srgb, var(--border-hairline) 45%, transparent);"
      >
        <span class="shrink-0" style="color: var(--text-muted);">{{ entry.timestamp }}</span>
        <span class="shrink-0 w-11 uppercase font-medium" :style="{ color: levelColor(entry.level) }">
          {{ entry.level }}
        </span>
        <span class="shrink-0 w-24 truncate" style="color: var(--text-secondary);">[{{ entry.source }}]</span>
        <span class="break-all" style="color: var(--text-primary);">{{ entry.message }}</span>
      </div>
    </div>
  </div>
</template>
