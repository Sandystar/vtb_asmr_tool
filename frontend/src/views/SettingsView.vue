<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend } from '../api/client'
import type { AppConfig } from '../types'

const props = defineProps<{
  config: AppConfig
}>()

const emit = defineEmits<{
  configUpdated: [cfg: AppConfig]
  refreshSystem: []
}>()

const { t } = useI18n()

const draft = ref<AppConfig>(JSON.parse(JSON.stringify(props.config)))
const passwordsText = ref(props.config.decompress.default_passwords.join(', '))
const busy = ref(false)
const feedback = ref('')
const feedbackErr = ref(false)

watch(
  () => props.config,
  (val) => {
    draft.value = JSON.parse(JSON.stringify(val))
    passwordsText.value = val.decompress.default_passwords.join(', ')
  },
  { deep: true }
)

async function save() {
  busy.value = true
  feedback.value = ''
  feedbackErr.value = false
  try {
    const pwds = passwordsText.value
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    draft.value.decompress.default_passwords = pwds.length > 0 ? pwds : ['asmrdh.net']

    const saved = await callBackend<AppConfig>('UpdateConfig', draft.value)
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
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="text-base font-semibold tracking-tight">{{ t('settings.title') }}</h1>
        <p class="text-xs mt-0.5" style="color: var(--text-secondary);">{{ t('settings.subtitle') }}</p>
      </div>
      <button class="deck-btn deck-btn-primary" :disabled="busy" @click="save">
        {{ busy ? t('app.saving') : t('app.save') }}
      </button>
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

    <!-- General & Security -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('settings.secGeneral') }}
      </h2>
      <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
        <div>
          <label class="deck-label">{{ t('settings.language') }}</label>
          <select v-model="draft.language" class="deck-input">
            <option value="zh-CN">简体中文</option>
            <option value="en-US">English</option>
          </select>
        </div>
        <div>
          <label class="deck-label">{{ t('settings.theme') }}</label>
          <select v-model="draft.theme" class="deck-input">
            <option value="system">{{ t('app.themeSystem') }}</option>
            <option value="light">{{ t('app.themeLight') }}</option>
            <option value="dark">{{ t('app.themeDark') }}</option>
          </select>
        </div>
        <div>
          <label class="deck-label">{{ t('settings.logLevel') }}</label>
          <select v-model="draft.log_level" class="deck-input">
            <option value="debug">DEBUG</option>
            <option value="info">INFO</option>
            <option value="warn">WARN</option>
            <option value="error">ERROR</option>
          </select>
        </div>
        <div>
          <label class="deck-label">{{ t('settings.logRetention') }}</label>
          <input v-model.number="draft.log_retention_days" type="number" min="1" class="deck-input font-mono-num" />
        </div>
      </div>

      <div class="pt-2 border-t grid grid-cols-1 md:grid-cols-2 gap-3 items-end" style="border-color: var(--border-hairline);">
        <div>
          <label class="deck-label">{{ t('settings.proxyUrl') }}</label>
          <input v-model="draft.proxy_url" type="text" class="deck-input font-mono-num" placeholder="http://127.0.0.1:7890" />
        </div>
        <div class="text-xs pb-1.5" style="color: var(--text-muted);">
          {{ t('settings.proxyHint') }}
        </div>
      </div>

      <div class="pt-2 border-t grid grid-cols-1 md:grid-cols-3 gap-3 items-end" style="border-color: var(--border-hairline);">
        <label class="flex items-center gap-2 text-xs cursor-pointer py-1.5">
          <input v-model="draft.web_auth.enabled" type="checkbox" class="accent-[#e96a26]" />
          <span>{{ t('settings.webAuthEnabled') }}</span>
        </label>
        <div>
          <label class="deck-label">{{ t('settings.webAuthUser') }}</label>
          <input v-model="draft.web_auth.username" type="text" class="deck-input" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.webAuthPass') }}</label>
          <input v-model="draft.web_auth.password" type="password" class="deck-input" />
        </div>
      </div>
    </div>

    <!-- Source Site -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('settings.secSite') }}
      </h2>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div>
          <label class="deck-label">{{ t('settings.siteBaseUrl') }}</label>
          <input v-model="draft.site.base_url" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.siteLoginUrl') }}</label>
          <input v-model="draft.site.login_url" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.siteUser') }}</label>
          <input v-model="draft.site.username" type="text" class="deck-input" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.sitePass') }}</label>
          <input v-model="draft.site.password" type="password" class="deck-input" />
        </div>
        <div class="md:col-span-2">
          <label class="deck-label">{{ t('settings.siteCookie') }}</label>
          <input v-model="draft.site.cookie_header" type="password" class="deck-input font-mono-num" />
        </div>
      </div>
      <label class="flex items-center gap-2 text-xs cursor-pointer">
        <input v-model="draft.site.use_system_proxy" type="checkbox" class="accent-[#e96a26]" />
        <span>{{ t('settings.siteProxy') }}</span>
      </label>
    </div>

    <!-- FNOS & Baidu Netdisk -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('settings.secFnos') }}
      </h2>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="deck-label">{{ t('settings.fnosUrl') }}</label>
          <input v-model="draft.fnos.base_url" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosUser') }}</label>
          <input v-model="draft.fnos.username" type="text" class="deck-input" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosPass') }}</label>
          <input v-model="draft.fnos.password" type="password" class="deck-input" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosTransferRoot') }}</label>
          <input v-model="draft.fnos.transfer_root_dir" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosNasDir') }}</label>
          <input v-model="draft.fnos.nas_download_dir" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosLocalDir') }}</label>
          <input v-model="draft.fnos.local_download_dir" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosDeviceId') }}</label>
          <input v-model="draft.fnos.device_id" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosPollSec') }}</label>
          <input v-model.number="draft.fnos.poll_interval_sec" type="number" min="3" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.fnosTimeoutMin') }}</label>
          <input v-model.number="draft.fnos.download_timeout_minutes" type="number" min="5" class="deck-input font-mono-num" />
        </div>
        <div class="md:col-span-3">
          <label class="deck-label">{{ t('settings.fnosCookie') }}</label>
          <input v-model="draft.fnos.cookie" type="password" class="deck-input font-mono-num" />
        </div>
      </div>
      <label class="flex items-center gap-2 text-xs cursor-pointer">
        <input v-model="draft.fnos.use_system_proxy" type="checkbox" class="accent-[#e96a26]" />
        <span>{{ t('settings.fnosProxy') }}</span>
      </label>
    </div>

    <!-- Decompress -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('settings.secDecompress') }}
      </h2>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="deck-label">{{ t('settings.decompressOut') }}</label>
          <input v-model="draft.decompress.output_dir" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.decompressPwds') }}</label>
          <input v-model="passwordsText" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.decompressDepth') }}</label>
          <input v-model.number="draft.decompress.max_depth" type="number" min="1" max="5" class="deck-input font-mono-num" />
        </div>
      </div>
      <div class="flex flex-wrap gap-6 text-xs">
        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="draft.decompress.skip_existing_same_size" type="checkbox" class="accent-[#e96a26]" />
          <span>{{ t('settings.decompressSkipSame') }}</span>
        </label>
        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="draft.decompress.cleanup_after_archive" type="checkbox" class="accent-[#e96a26]" />
          <span>{{ t('settings.decompressCleanup') }}</span>
        </label>
      </div>
    </div>

    <!-- WebDAV -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('settings.secWebdav') }}
      </h2>
      <label class="flex items-center gap-2 text-xs cursor-pointer">
        <input v-model="draft.webdav.enabled" type="checkbox" class="accent-[#e96a26]" />
        <span>{{ t('settings.webdavEnabled') }}</span>
      </label>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="deck-label">{{ t('settings.webdavUrl') }}</label>
          <input v-model="draft.webdav.url" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.webdavPath') }}</label>
          <input v-model="draft.webdav.target_path" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.webdavTimeout') }}</label>
          <input v-model.number="draft.webdav.connect_timeout_sec" type="number" min="2" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.webdavUser') }}</label>
          <input v-model="draft.webdav.username" type="text" class="deck-input" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.webdavPass') }}</label>
          <input v-model="draft.webdav.password" type="password" class="deck-input" />
        </div>
        <div class="flex items-end pb-1.5">
          <label class="flex items-center gap-2 text-xs cursor-pointer">
            <input v-model="draft.webdav.skip_existing_same_size" type="checkbox" class="accent-[#e96a26]" />
            <span>{{ t('settings.webdavSkipSame') }}</span>
          </label>
        </div>
      </div>
    </div>

    <!-- Git Sync -->
    <div class="deck-panel p-4 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider" style="color: var(--text-secondary);">
        {{ t('settings.secGit') }}
      </h2>
      <div class="flex flex-wrap gap-6 text-xs">
        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="draft.git_sync.enabled" type="checkbox" class="accent-[#e96a26]" />
          <span>{{ t('settings.gitEnabled') }}</span>
        </label>
        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="draft.git_sync.use_proxy" type="checkbox" class="accent-[#e96a26]" />
          <span>{{ t('settings.gitProxy') }}</span>
        </label>
      </div>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="deck-label">{{ t('settings.gitWorkDir') }}</label>
          <input v-model="draft.git_sync.work_dir" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.gitRepoUrl') }}</label>
          <input v-model="draft.git_sync.repo_url" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.gitBranch') }}</label>
          <input v-model="draft.git_sync.branch" type="text" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.gitToken') }}</label>
          <input v-model="draft.git_sync.token" type="password" class="deck-input font-mono-num" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.gitAuthor') }}</label>
          <input v-model="draft.git_sync.author_name" type="text" class="deck-input" />
        </div>
        <div>
          <label class="deck-label">{{ t('settings.gitEmail') }}</label>
          <input v-model="draft.git_sync.author_email" type="text" class="deck-input font-mono-num" />
        </div>
      </div>
    </div>
  </div>
</template>
