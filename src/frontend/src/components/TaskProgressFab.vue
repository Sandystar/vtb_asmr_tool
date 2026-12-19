<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Square, PlayCircle } from 'lucide-vue-next'
import type { RunState } from '../types/api'

const props = defineProps<{
  pipeline: RunState
  visible: boolean
}>()

const emit = defineEmits<{
  (e: 'open-execution'): void
  (e: 'stop'): void
}>()

const { t } = useI18n()

const totalStages = computed(() => props.pipeline.stages.length || 8)

const completedCount = computed(() =>
  props.pipeline.stages.filter(
    (s) => s.status === 'success' || s.status === 'skipped' || s.status === 'warning' || s.status === 'failed'
  ).length
)

const currentStage = computed(() =>
  props.pipeline.stages.find((s) => s.status === 'running') || null
)

const currentStageLabel = computed(() => {
  if (!currentStage.value) return t('fab.preparing')
  return t(`stages.${currentStage.value.id}`, currentStage.value.name)
})

const progressPct = computed(() => {
  if (!totalStages.value) return 0
  return Math.min(100, Math.round((completedCount.value / totalStages.value) * 100))
})
</script>

<template>
  <Transition
    enter-active-class="transition duration-200 ease-out"
    enter-from-class="translate-y-4 opacity-0"
    enter-to-class="translate-y-0 opacity-100"
    leave-active-class="transition duration-150 ease-in"
    leave-from-class="translate-y-0 opacity-100"
    leave-to-class="translate-y-4 opacity-0"
  >
    <div
      v-if="visible && pipeline.running"
      class="panel fixed bottom-5 right-5 z-40 w-80 p-4 md:w-96"
      style="border-color: var(--accent)"
    >
      <div class="flex items-start justify-between gap-3">
        <div class="flex min-w-0 items-center gap-2.5">
          <span
            class="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-lg"
            style="background-color: var(--accent-soft); color: var(--accent-text)"
          >
            <PlayCircle class="h-4 w-4" />
            <span
              class="absolute -right-0.5 -top-0.5 h-2.5 w-2.5 animate-ping rounded-full"
              style="background-color: var(--status-ok)"
            />
            <span
              class="absolute -right-0.5 -top-0.5 h-2.5 w-2.5 rounded-full"
              style="background-color: var(--status-ok)"
            />
          </span>
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="truncate text-sm font-semibold" style="color: var(--text-heading)">
                {{ t('fab.runningTitle') }}
              </span>
              <span
                class="chip"
                style="background-color: var(--primary-soft); color: var(--primary); border-color: transparent"
              >
                {{ pipeline.trigger === 'scheduled' ? t('status.scheduled') : t('status.manual') }}
              </span>
            </div>
            <div class="mt-0.5 truncate text-xs" style="color: var(--text-muted)">
              {{ currentStageLabel }}
            </div>
          </div>
        </div>
      </div>

      <!-- Progress bar & stage counter -->
      <div class="mt-3">
        <div class="mb-1.5 flex items-center justify-between text-xs" style="color: var(--text-secondary)">
          <span class="truncate max-w-[70%]">
            {{ currentStage?.message || pipeline.summary || t('fab.executing') }}
          </span>
          <span class="font-mono-num shrink-0 font-medium" style="color: var(--primary)">
            {{ completedCount }} / {{ totalStages }}
          </span>
        </div>
        <div class="h-2 w-full overflow-hidden rounded-full" style="background-color: var(--bg-surface-3)">
          <div
            class="h-full rounded-full transition-all duration-300"
            :style="{
              width: `${Math.max(5, progressPct)}%`,
              background: 'linear-gradient(90deg, var(--primary), var(--accent))',
            }"
          />
        </div>
      </div>

      <!-- Actions -->
      <div class="mt-3 flex items-center justify-end gap-2">
        <button class="btn btn-outlined !min-h-[32px] !px-3 !py-1.5 !text-xs" @click="emit('open-execution')">
          <ArrowUpRight class="h-3.5 w-3.5" />
          <span>{{ t('fab.openExecution') }}</span>
        </button>
        <button class="btn btn-danger !min-h-[32px] !px-3 !py-1.5 !text-xs" @click="emit('stop')">
          <Square class="h-3.5 w-3.5" />
          <span>{{ t('common.stop') }}</span>
        </button>
      </div>
    </div>
  </Transition>
</template>
