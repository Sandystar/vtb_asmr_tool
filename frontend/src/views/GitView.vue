<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend } from '../api/client'
import type { RepoStatus, SyncResult } from '../types'

const { t } = useI18n()

const status = ref<RepoStatus | null>(null)
const commitMsg = ref('')
const busy = ref(false)
const feedback = ref('')
const feedbackErr = ref(false)

async function refresh() {
  try {
    status.value = await callBackend<RepoStatus>('GetGitStatus')
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  }
}

async function runPull() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const res = await callBackend<SyncResult>('RunGitPull')
    feedback.value = res.message
    await refresh()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function runPush() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const res = await callBackend<SyncResult>('RunGitPush', commitMsg.value)
    feedback.value = res.message
    commitMsg.value = ''
    await refresh()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

onMounted(refresh)
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="text-base font-semibold tracking-tight">{{ t('git.title') }}</h1>
        <p class="text-xs mt-0.5" style="color: var(--text-secondary);">{{ t('git.subtitle') }}</p>
      </div>
      <div class="flex gap-2">
        <button class="deck-btn" :disabled="busy" @click="refresh">{{ t('app.refresh') }}</button>
        <button class="deck-btn" :disabled="busy" @click="runPull">{{ t('git.pull') }}</button>
      </div>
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

    <!-- Repo Metadata -->
    <div class="deck-panel p-4 grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
      <div class="deck-slot p-3">
        <div class="deck-label">{{ t('git.workDir') }}</div>
        <div class="font-mono-num break-all">{{ status?.work_dir || '—' }}</div>
      </div>
      <div class="deck-slot p-3">
        <div class="deck-label">{{ t('git.branch') }}</div>
        <div class="font-mono-num">{{ status?.branch || '—' }}</div>
      </div>
      <div class="deck-slot p-3">
        <div class="deck-label">{{ t('git.remote') }}</div>
        <div class="font-mono-num break-all">{{ status?.remote_url || '—' }}</div>
      </div>
      <div class="deck-slot p-3">
        <div class="deck-label">{{ t('git.lastCommit') }}</div>
        <div class="truncate">{{ status?.last_commit || '—' }}</div>
        <div class="font-mono-num text-[11px] mt-0.5" style="color: var(--text-muted);">
          {{ status?.last_commit_at }}
        </div>
      </div>
    </div>

    <!-- Commit & Push -->
    <div class="deck-panel p-4 space-y-3">
      <div class="flex flex-wrap items-end gap-2">
        <div class="flex-1 min-w-[240px]">
          <label class="deck-label">{{ t('git.commitMsg') }}</label>
          <input v-model="commitMsg" type="text" class="deck-input" placeholder="chore: update archive records" />
        </div>
        <button class="deck-btn deck-btn-primary" :disabled="busy" @click="runPush">
          {{ t('git.push') }}
        </button>
      </div>

      <div>
        <div class="deck-label">{{ t('git.changedFiles') }} ({{ status?.changed_files?.length ?? 0 }})</div>
        <div v-if="!status?.changed_files?.length" class="text-xs py-2" style="color: var(--text-muted);">
          {{ t('git.clean') }}
        </div>
        <div v-else class="space-y-1 max-h-48 overflow-y-auto">
          <div
            v-for="f in status.changed_files"
            :key="f"
            class="deck-slot px-2.5 py-1 text-xs font-mono-num"
          >
            {{ f }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
