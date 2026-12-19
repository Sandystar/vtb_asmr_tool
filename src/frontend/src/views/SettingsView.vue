<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Trash2, Save, PlugZap, KeyRound, CheckCircle2, AlertCircle } from 'lucide-vue-next'
import { api } from '../api/client'
import type { AppConfig, CrawlMode, PageOrder } from '../types/api'
import MainCard from '../components/MainCard.vue'

type SettingsTab = 'targets' | 'site' | 'fnos' | 'archive' | 'git'

const props = defineProps<{
  config: AppConfig
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'save-config', next: AppConfig): void
  (e: 'toast', ok: boolean, text: string): void
}>()

const { t } = useI18n()

function cloneConfig(val: AppConfig): AppConfig {
  return JSON.parse(JSON.stringify(val))
}

const activeTab = ref<SettingsTab>('targets')
const draft = ref<AppConfig>(cloneConfig(props.config))

const testingSite = ref(false)
const siteResult = ref<{ ok: boolean; text: string } | null>(null)
const refreshingFnos = ref(false)
const fnosResult = ref<{ ok: boolean; text: string } | null>(null)
const probingWebDAV = ref(false)
const webdavResult = ref<{ ok: boolean; text: string } | null>(null)

watch(
  () => props.config,
  (val) => {
    draft.value = cloneConfig(val)
  },
  { deep: true }
)

function parseCsv(text: string): string[] {
  return text
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

function addTarget() {
  draft.value.vtb_targets.push({
    name: `VTB ${draft.value.vtb_targets.length + 1}`,
    url: '',
    enabled: true,
    crawl_mode: 'until_archived' as CrawlMode,
    page_order: 'descending' as PageOrder,
  })
}

function removeTarget(index: number) {
  draft.value.vtb_targets.splice(index, 1)
}

function errMsg(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

async function onTestSiteLogin() {
  testingSite.value = true
  siteResult.value = null
  try {
    const msg = await api.testSiteLogin()
    siteResult.value = { ok: true, text: msg || t('status.success') }
    emit('toast', true, siteResult.value.text)
  } catch (err) {
    siteResult.value = { ok: false, text: errMsg(err) }
    emit('toast', false, siteResult.value.text)
  } finally {
    testingSite.value = false
  }
}

async function onRefreshFnosAuth() {
  refreshingFnos.value = true
  fnosResult.value = null
  try {
    const auth = await api.refreshFnosAuth()
    draft.value.fnos.cookie = auth.cookie
    if (auth.device_id) draft.value.fnos.device_id = auth.device_id
    if (auth.appid) draft.value.fnos.appid = auth.appid
    fnosResult.value = { ok: true, text: t('status.success') }
    emit('toast', true, t('status.success'))
  } catch (err) {
    fnosResult.value = { ok: false, text: errMsg(err) }
    emit('toast', false, fnosResult.value.text)
  } finally {
    refreshingFnos.value = false
  }
}

async function onProbeWebDAV() {
  probingWebDAV.value = true
  webdavResult.value = null
  try {
    const res = await api.probeWebDAV()
    webdavResult.value = { ok: res.reachable, text: `${res.status} · ${res.message}` }
    emit('toast', res.reachable, webdavResult.value.text)
  } catch (err) {
    webdavResult.value = { ok: false, text: errMsg(err) }
    emit('toast', false, webdavResult.value.text)
  } finally {
    probingWebDAV.value = false
  }
}
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <!-- Top Tabs & Save Button -->
    <MainCard :no-padding="true">
      <div class="flex min-h-[72px] flex-wrap items-center justify-between gap-3 px-5 py-3.5 md:px-6">
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="h-[38px] rounded-lg px-4 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'targets'
                ? {
                    background: 'var(--bg-surface-2)',
                    color: 'var(--text-heading)',
                    border: '1px solid var(--border-hairline)',
                  }
                : { color: 'var(--text-muted)', border: '1px solid transparent' }
            "
            @click="activeTab = 'targets'"
          >
            {{ t('settings.tabTargets') }}
          </button>
          <button
            type="button"
            class="h-[38px] rounded-lg px-4 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'site'
                ? {
                    background: 'var(--bg-surface-2)',
                    color: 'var(--text-heading)',
                    border: '1px solid var(--border-hairline)',
                  }
                : { color: 'var(--text-muted)', border: '1px solid transparent' }
            "
            @click="activeTab = 'site'"
          >
            {{ t('settings.siteTitle') }}
          </button>
          <button
            type="button"
            class="h-[38px] rounded-lg px-4 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'fnos'
                ? {
                    background: 'var(--bg-surface-2)',
                    color: 'var(--text-heading)',
                    border: '1px solid var(--border-hairline)',
                  }
                : { color: 'var(--text-muted)', border: '1px solid transparent' }
            "
            @click="activeTab = 'fnos'"
          >
            {{ t('settings.fnosTitle') }}
          </button>
          <button
            type="button"
            class="h-[38px] rounded-lg px-4 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'archive'
                ? {
                    background: 'var(--bg-surface-2)',
                    color: 'var(--text-heading)',
                    border: '1px solid var(--border-hairline)',
                  }
                : { color: 'var(--text-muted)', border: '1px solid transparent' }
            "
            @click="activeTab = 'archive'"
          >
            {{ t('settings.tabStorage') }}
          </button>
          <button
            type="button"
            class="h-[38px] rounded-lg px-4 text-sm font-semibold transition-colors"
            :style="
              activeTab === 'git'
                ? {
                    background: 'var(--bg-surface-2)',
                    color: 'var(--text-heading)',
                    border: '1px solid var(--border-hairline)',
                  }
                : { color: 'var(--text-muted)', border: '1px solid transparent' }
            "
            @click="activeTab = 'git'"
          >
            {{ t('settings.tabGit') }}
          </button>
        </div>

        <button
          type="button"
          class="btn btn-primary h-[38px] text-sm font-semibold"
          :disabled="saving"
          @click="emit('save-config', draft)"
        >
          <Save class="h-4 w-4" />
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </MainCard>

    <!-- Tab 1: VTB Targets -->
    <MainCard v-if="activeTab === 'targets'" :title="t('settings.tabTargets')">
      <template #secondary>
        <button type="button" class="btn btn-outlined h-[38px] text-sm" @click="addTarget">
          <Plus class="h-4 w-4" />
          {{ t('settings.addTarget') }}
        </button>
      </template>

      <div
        v-if="draft.vtb_targets.length === 0"
        class="panel-sub p-8 text-center text-sm"
        style="color: var(--text-muted)"
      >
        {{ t('execution.noTargets') }}
      </div>
      <div v-else class="flex flex-col gap-3">
        <div
          v-for="(target, idx) in draft.vtb_targets"
          :key="idx"
          class="panel-sub grid grid-cols-1 items-center gap-3 p-4 xl:grid-cols-[200px_1fr_180px_140px_110px_auto]"
        >
          <input
            v-model="target.name"
            class="input-base h-[38px]"
            :placeholder="t('settings.targetName')"
          />
          <input
            v-model="target.url"
            class="input-base h-[38px] font-mono-num"
            :placeholder="t('settings.targetUrl')"
          />
          <select v-model="target.crawl_mode" class="input-base h-[38px]">
            <option value="until_archived">{{ t('settings.crawlUntilArchived') }}</option>
            <option value="skip_archived">{{ t('settings.crawlSkipArchived') }}</option>
            <option value="all">{{ t('settings.crawlAll') }}</option>
          </select>
          <select v-model="target.page_order" class="input-base h-[38px]">
            <option value="descending">{{ t('settings.orderDesc') }}</option>
            <option value="ascending">{{ t('settings.orderAsc') }}</option>
          </select>
          <div
            class="flex h-[38px] cursor-pointer items-center justify-between rounded-lg border px-3"
            style="background: var(--bg-surface-1); border-color: var(--border-hairline)"
            @click="target.enabled = !target.enabled"
          >
            <span class="text-xs font-semibold" style="color: var(--text-secondary)">
              {{ t('settings.targetEnabled') }}
            </span>
            <input
              v-model="target.enabled"
              type="checkbox"
              class="h-4 w-4 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
          <button
            type="button"
            class="btn btn-danger h-[38px] px-3 text-sm"
            @click="removeTarget(idx)"
          >
            <Trash2 class="h-4 w-4" />
            {{ t('common.delete') }}
          </button>
        </div>
      </div>
    </MainCard>

    <!-- Tab 2: Site & Proxy -->
    <MainCard v-else-if="activeTab === 'site'" :title="t('settings.siteTitle')">
      <template #secondary>
        <button
          type="button"
          class="btn btn-outlined h-[38px] text-sm"
          :disabled="testingSite"
          @click="onTestSiteLogin"
        >
          <PlugZap class="h-4 w-4" />
          {{ testingSite ? t('common.testing') : t('execution.testLogin') }}
        </button>
      </template>

      <div class="flex flex-col gap-4">
        <div
          v-if="siteResult"
          class="panel-sub flex items-center gap-2 px-4 py-2.5 text-sm font-medium"
          :style="{ color: siteResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
        >
          <CheckCircle2 v-if="siteResult.ok" class="h-4 w-4 shrink-0" />
          <AlertCircle v-else class="h-4 w-4 shrink-0" />
          <span class="truncate">{{ siteResult.text }}</span>
        </div>

        <div class="grid grid-cols-1 gap-x-8 gap-y-4 xl:grid-cols-2">
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.proxyUrl') }}
            </label>
            <input
              v-model="draft.proxy_url"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
              :placeholder="t('settings.proxyPlaceholder')"
            />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.siteBaseUrl') }}
            </label>
            <input v-model="draft.site.base_url" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.siteLoginUrl') }}
            </label>
            <input v-model="draft.site.login_url" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.username') }}
            </label>
            <input v-model="draft.site.username" class="input-base h-[38px] min-w-0 flex-1" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.password') }}
            </label>
            <input v-model="draft.site.password" type="password" class="input-base h-[38px] min-w-0 flex-1" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.timeoutSec') }}
            </label>
            <input
              v-model.number="draft.site.request_timeout_sec"
              type="number"
              min="5"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
            />
          </div>
          <div class="flex min-h-[42px] items-center gap-3 xl:col-span-2">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.cookieHeader') }}
            </label>
            <input v-model="draft.site.cookie_header" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3 xl:col-span-2">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.linkMarkers') }}
            </label>
            <input
              :value="draft.site.resource_link_markers.join(', ')"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
              :placeholder="t('settings.linkMarkersPlaceholder')"
              @input="draft.site.resource_link_markers = parseCsv(($event.target as HTMLInputElement).value)"
            />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 pt-1 md:grid-cols-2 xl:grid-cols-3">
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.site.use_system_proxy = !draft.site.use_system_proxy"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.useProxy') }}
            </span>
            <input
              v-model="draft.site.use_system_proxy"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
        </div>
      </div>
    </MainCard>

    <!-- Tab 3: FNOS & Netdisk -->
    <MainCard v-else-if="activeTab === 'fnos'" :title="t('settings.fnosTitle')">
      <template #secondary>
        <button
          type="button"
          class="btn btn-outlined h-[38px] text-sm"
          :disabled="refreshingFnos"
          @click="onRefreshFnosAuth"
        >
          <KeyRound class="h-4 w-4" />
          {{ t('execution.refreshFnos') }}
        </button>
      </template>

      <div class="flex flex-col gap-4">
        <div
          v-if="fnosResult"
          class="panel-sub flex items-center gap-2 px-4 py-2.5 text-sm font-medium"
          :style="{ color: fnosResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
        >
          <CheckCircle2 v-if="fnosResult.ok" class="h-4 w-4 shrink-0" />
          <AlertCircle v-else class="h-4 w-4 shrink-0" />
          <span class="truncate">{{ fnosResult.text }}</span>
        </div>

        <div class="grid grid-cols-1 gap-x-8 gap-y-4 xl:grid-cols-2">
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.fnosBaseUrl') }}
            </label>
            <input v-model="draft.fnos.base_url" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.username') }}
            </label>
            <input v-model="draft.fnos.username" class="input-base h-[38px] min-w-0 flex-1" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.password') }}
            </label>
            <input v-model="draft.fnos.password" type="password" class="input-base h-[38px] min-w-0 flex-1" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.fnosDeviceId') }}
            </label>
            <input v-model="draft.fnos.device_id" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.fnosAppId') }}
            </label>
            <input v-model="draft.fnos.appid" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.fnosProduct') }}
            </label>
            <input v-model="draft.fnos.product" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3 xl:col-span-2">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.fnosCookie') }}
            </label>
            <input v-model="draft.fnos.cookie" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.transferRootDir') }}
            </label>
            <input v-model="draft.fnos.transfer_root_dir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.nasDownloadDir') }}
            </label>
            <input v-model="draft.fnos.nas_download_dir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.localDownloadDir') }}
            </label>
            <input v-model="draft.fnos.local_download_dir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.pollIntervalSec') }}
            </label>
            <input
              v-model.number="draft.fnos.poll_interval_sec"
              type="number"
              min="1"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
            />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.downloadTimeoutMin') }}
            </label>
            <input
              v-model.number="draft.fnos.download_timeout_minutes"
              type="number"
              min="1"
              class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
            />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 pt-1 md:grid-cols-2 xl:grid-cols-3">
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.fnos.verify_ssl = !draft.fnos.verify_ssl"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.verifySsl') }}
            </span>
            <input
              v-model="draft.fnos.verify_ssl"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.fnos.use_system_proxy = !draft.fnos.use_system_proxy"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.useProxy') }}
            </span>
            <input
              v-model="draft.fnos.use_system_proxy"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
        </div>
      </div>
    </MainCard>

    <!-- Tab 4: Decompress & WebDAV -->
    <div v-else-if="activeTab === 'archive'" class="flex flex-col gap-5">
      <MainCard :title="t('settings.decompressTitle')">
        <div class="flex flex-col gap-4">
          <div class="grid grid-cols-1 gap-x-8 gap-y-4 xl:grid-cols-2">
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.decompressOutputDir') }}
              </label>
              <input v-model="draft.decompress.output_dir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.maxDepth') }}
              </label>
              <input
                v-model.number="draft.decompress.max_depth"
                type="number"
                min="1"
                class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
              />
            </div>
            <div class="flex min-h-[42px] items-center gap-3 xl:col-span-2">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.defaultPasswords') }}
              </label>
              <input
                :value="draft.decompress.default_passwords.join(', ')"
                class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
                :placeholder="t('settings.defaultPasswordsPlaceholder')"
                @input="draft.decompress.default_passwords = parseCsv(($event.target as HTMLInputElement).value)"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 pt-1 md:grid-cols-2 xl:grid-cols-3">
            <div
              class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
              @click="draft.decompress.skip_existing_same_size = !draft.decompress.skip_existing_same_size"
            >
              <span class="text-sm font-semibold" style="color: var(--text-heading)">
                {{ t('settings.skipSameSize') }}
              </span>
              <input
                v-model="draft.decompress.skip_existing_same_size"
                type="checkbox"
                class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
                @click.stop
              />
            </div>
            <div
              class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
              @click="draft.decompress.cleanup_after_archive = !draft.decompress.cleanup_after_archive"
            >
              <span class="text-sm font-semibold" style="color: var(--text-heading)">
                {{ t('settings.cleanupAfterArchive') }}
              </span>
              <input
                v-model="draft.decompress.cleanup_after_archive"
                type="checkbox"
                class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
                @click.stop
              />
            </div>
          </div>
        </div>
      </MainCard>

      <MainCard :title="t('settings.webdavTitle')">
        <template #secondary>
          <button
            type="button"
            class="btn btn-outlined h-[38px] text-sm"
            :disabled="probingWebDAV"
            @click="onProbeWebDAV"
          >
            <PlugZap class="h-4 w-4" />
            {{ t('execution.probeWebDAV') }}
          </button>
        </template>

        <div class="flex flex-col gap-4">
          <div
            v-if="webdavResult"
            class="panel-sub flex items-center gap-2 px-4 py-2.5 text-sm font-medium"
            :style="{ color: webdavResult.ok ? 'var(--status-ok)' : 'var(--status-err)' }"
          >
            <CheckCircle2 v-if="webdavResult.ok" class="h-4 w-4 shrink-0" />
            <AlertCircle v-else class="h-4 w-4 shrink-0" />
            <span class="truncate">{{ webdavResult.text }}</span>
          </div>

          <div class="grid grid-cols-1 gap-x-8 gap-y-4 xl:grid-cols-2">
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.webdavUrl') }}
              </label>
              <input v-model="draft.webdav.url" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.webdavTargetPath') }}
              </label>
              <input v-model="draft.webdav.target_path" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.username') }}
              </label>
              <input v-model="draft.webdav.username" class="input-base h-[38px] min-w-0 flex-1" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.password') }}
              </label>
              <input v-model="draft.webdav.password" type="password" class="input-base h-[38px] min-w-0 flex-1" />
            </div>
            <div class="flex min-h-[42px] items-center gap-3">
              <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
                {{ t('settings.connectTimeoutSec') }}
              </label>
              <input
                v-model.number="draft.webdav.connect_timeout_sec"
                type="number"
                min="3"
                class="input-base h-[38px] min-w-0 flex-1 font-mono-num"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 pt-1 md:grid-cols-2 xl:grid-cols-3">
            <div
              class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
              @click="draft.webdav.enabled = !draft.webdav.enabled"
            >
              <span class="text-sm font-semibold" style="color: var(--text-heading)">
                {{ t('settings.webdavEnabled') }}
              </span>
              <input
                v-model="draft.webdav.enabled"
                type="checkbox"
                class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
                @click.stop
              />
            </div>
            <div
              class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
              @click="draft.webdav.verify_ssl = !draft.webdav.verify_ssl"
            >
              <span class="text-sm font-semibold" style="color: var(--text-heading)">
                {{ t('settings.verifySsl') }}
              </span>
              <input
                v-model="draft.webdav.verify_ssl"
                type="checkbox"
                class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
                @click.stop
              />
            </div>
            <div
              class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
              @click="draft.webdav.skip_existing_same_size = !draft.webdav.skip_existing_same_size"
            >
              <span class="text-sm font-semibold" style="color: var(--text-heading)">
                {{ t('settings.skipSameSize') }}
              </span>
              <input
                v-model="draft.webdav.skip_existing_same_size"
                type="checkbox"
                class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
                @click.stop
              />
            </div>
          </div>
        </div>
      </MainCard>
    </div>

    <!-- Tab 5: Git Sync -->
    <MainCard v-else :title="t('settings.gitTitle')">
      <div class="flex flex-col gap-4">
        <div class="grid grid-cols-1 gap-x-8 gap-y-4 xl:grid-cols-2">
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.gitWorkDir') }}
            </label>
            <input v-model="draft.git_sync.work_dir" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.gitRepoUrl') }}
            </label>
            <input v-model="draft.git_sync.repo_url" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.gitBranch') }}
            </label>
            <input v-model="draft.git_sync.branch" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.gitToken') }}
            </label>
            <input v-model="draft.git_sync.token" type="password" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.gitAuthorName') }}
            </label>
            <input v-model="draft.git_sync.author_name" class="input-base h-[38px] min-w-0 flex-1" />
          </div>
          <div class="flex min-h-[42px] items-center gap-3">
            <label class="w-40 shrink-0 text-sm font-medium" style="color: var(--text-secondary)">
              {{ t('settings.gitAuthorEmail') }}
            </label>
            <input v-model="draft.git_sync.author_email" class="input-base h-[38px] min-w-0 flex-1 font-mono-num" />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 pt-1 md:grid-cols-2 xl:grid-cols-3">
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.git_sync.enabled = !draft.git_sync.enabled"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.gitEnabled') }}
            </span>
            <input
              v-model="draft.git_sync.enabled"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
          <div
            class="panel-sub flex h-12 cursor-pointer items-center justify-between rounded-lg px-4"
            @click="draft.git_sync.use_proxy = !draft.git_sync.use_proxy"
          >
            <span class="text-sm font-semibold" style="color: var(--text-heading)">
              {{ t('settings.useProxy') }}
            </span>
            <input
              v-model="draft.git_sync.use_proxy"
              type="checkbox"
              class="h-5 w-5 cursor-pointer rounded accent-[var(--accent)]"
              @click.stop
            />
          </div>
        </div>
      </div>
    </MainCard>
  </div>
</template>
