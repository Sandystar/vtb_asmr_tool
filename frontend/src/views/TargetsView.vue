<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend } from '../api/client'
import type { AppConfig, TargetWithStats, VtbTarget } from '../types'

const props = defineProps<{
  config: AppConfig
}>()

const emit = defineEmits<{
  configUpdated: [cfg: AppConfig]
}>()

const { t } = useI18n()

const targets = ref<TargetWithStats[]>([])
const selected = ref<Record<string, boolean>>({})
const busy = ref(false)
const feedback = ref('')
const feedbackErr = ref(false)

async function loadTargets() {
  try {
    targets.value = await callBackend<TargetWithStats[]>('GetTargetsWithStats')
  } catch {
    targets.value = props.config.vtb_targets.map((x) => ({ ...x, archived_count: 0 }))
  }
}

function addRow() {
  targets.value.push({
    name: '',
    url: 'https://vtbasmr.cc/tag/',
    enabled: true,
    crawl_mode: 'until_archived',
    page_order: 'ascending',
    archived_count: 0,
  })
}

function removeRow(idx: number) {
  targets.value.splice(idx, 1)
}

async function saveTargets() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const cleaned: VtbTarget[] = targets.value
      .filter((x) => x.name.trim() && x.url.trim())
      .map((x) => ({
        name: x.name.trim(),
        url: x.url.trim(),
        enabled: x.enabled,
        crawl_mode: x.crawl_mode,
        page_order: x.page_order,
      }))
    const saved = await callBackend<AppConfig>('UpdateConfig', {
      ...props.config,
      vtb_targets: cleaned,
    })
    emit('configUpdated', saved)
    await loadTargets()
    feedback.value = t('app.saved')
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function testLogin() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const msg = await callBackend<string>('TestSiteLogin')
    feedback.value = msg
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function runCrawl(onlySelected: boolean) {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const names = onlySelected
      ? targets.value.filter((x) => selected.value[x.name]).map((x) => x.name)
      : []
    const res = await callBackend<{ total_saved: number; stopped_reason: string; failed_tag_names: string[] }>(
      'RunCrawl',
      names
    )
    feedback.value = `Saved ${res.total_saved} records (stopped=${res.stopped_reason}, failed=${res.failed_tag_names?.length || 0})`
    await loadTargets()
  } catch (e: unknown) {
    feedbackErr.value = true
    feedback.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

onMounted(loadTargets)
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="text-base font-semibold tracking-tight">{{ t('targets.title') }}</h1>
        <p class="text-xs mt-0.5" style="color: var(--text-secondary);">{{ t('targets.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button class="deck-btn" :disabled="busy" @click="testLogin">{{ t('targets.testLogin') }}</button>
        <button class="deck-btn" :disabled="busy" @click="runCrawl(true)">{{ t('targets.crawlSelected') }}</button>
        <button class="deck-btn deck-btn-primary" :disabled="busy" @click="runCrawl(false)">
          {{ t('targets.crawlAll') }}
        </button>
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

    <div class="deck-panel p-4">
      <div class="flex items-center justify-between mb-3">
        <button class="deck-btn" @click="addRow">+ {{ t('targets.addTarget') }}</button>
        <button class="deck-btn deck-btn-primary" :disabled="busy" @click="saveTargets">
          {{ busy ? t('app.saving') : t('app.save') }}
        </button>
      </div>

      <div v-if="targets.length === 0" class="text-xs py-6 text-center" style="color: var(--text-muted);">
        {{ t('targets.empty') }}
      </div>

      <div v-else class="overflow-x-auto">
        <table class="w-full text-left border-collapse text-xs">
          <thead>
            <tr class="border-b" style="border-color: var(--border-hairline); color: var(--text-secondary);">
              <th class="py-2 pr-2 w-7"></th>
              <th class="py-2 pr-2 w-14">{{ t('targets.enabled') }}</th>
              <th class="py-2 pr-2 min-w-[140px]">{{ t('targets.name') }}</th>
              <th class="py-2 pr-2 min-w-[220px]">{{ t('targets.url') }}</th>
              <th class="py-2 pr-2 w-36">{{ t('targets.mode') }}</th>
              <th class="py-2 pr-2 w-36">{{ t('targets.order') }}</th>
              <th class="py-2 pr-2 w-16 text-right">{{ t('targets.archived') }}</th>
              <th class="py-2 w-16 text-right">{{ t('targets.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(item, idx) in targets"
              :key="idx"
              class="border-b"
              style="border-color: var(--border-hairline);"
            >
              <td class="py-2 pr-2">
                <input v-model="selected[item.name]" type="checkbox" class="accent-[#e96a26]" />
              </td>
              <td class="py-2 pr-2">
                <input v-model="item.enabled" type="checkbox" class="accent-[#e96a26]" />
              </td>
              <td class="py-2 pr-2">
                <input v-model="item.name" type="text" class="deck-input !py-1" />
              </td>
              <td class="py-2 pr-2">
                <input v-model="item.url" type="text" class="deck-input !py-1 font-mono-num !text-[12px]" />
              </td>
              <td class="py-2 pr-2">
                <select v-model="item.crawl_mode" class="deck-input !py-1">
                  <option value="until_archived">{{ t('targets.modeUntil') }}</option>
                  <option value="skip_archived">{{ t('targets.modeSkip') }}</option>
                  <option value="all">{{ t('targets.modeAll') }}</option>
                </select>
              </td>
              <td class="py-2 pr-2">
                <select v-model="item.page_order" class="deck-input !py-1">
                  <option value="ascending">{{ t('targets.orderAsc') }}</option>
                  <option value="descending">{{ t('targets.orderDesc') }}</option>
                </select>
              </td>
              <td class="py-2 pr-2 text-right font-mono-num" style="color: var(--text-secondary);">
                {{ item.archived_count }}
              </td>
              <td class="py-2 text-right">
                <button class="deck-btn deck-btn-danger !py-1 !px-2 !text-[11px]" @click="removeRow(idx)">
                  {{ t('targets.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
