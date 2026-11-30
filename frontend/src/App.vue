<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { callBackend, subscribeLogs } from './api/client'
import { setLocale } from './i18n'
import ConsoleDrawer from './components/ConsoleDrawer.vue'
import PipelineView from './views/PipelineView.vue'
import TargetsView from './views/TargetsView.vue'
import TransferView from './views/TransferView.vue'
import ArchiveView from './views/ArchiveView.vue'
import GitView from './views/GitView.vue'
import SettingsView from './views/SettingsView.vue'
import type { AppConfig, LogEntry, SystemInfo } from './types'

type NavTab = 'pipeline' | 'targets' | 'transfer' | 'archive' | 'git' | 'settings'

const { t } = useI18n()

const activeTab = ref<NavTab>('pipeline')
const sysInfo = ref<SystemInfo | null>(null)
const appConfig = ref<AppConfig | null>(null)
const logs = ref<LogEntry[]>([])
const loadErr = ref('')

let unsubLogs: (() => void) | null = null

const navItems: { id: NavTab; labelKey: string; code: string }[] = [
  { id: 'pipeline', labelKey: 'nav.pipeline', code: '01' },
  { id: 'targets', labelKey: 'nav.targets', code: '02' },
  { id: 'transfer', labelKey: 'nav.transfer', code: '03' },
  { id: 'archive', labelKey: 'nav.archive', code: '04' },
  { id: 'git', labelKey: 'nav.git', code: '05' },
  { id: 'settings', labelKey: 'nav.settings', code: '06' },
]

function applyTheme(theme: string) {
  let resolved = theme
  if (theme === 'system') {
    resolved = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  }
  document.documentElement.setAttribute('data-theme', resolved === 'dark' ? 'dark' : 'light')
}

async function refreshSystemInfo() {
  sysInfo.value = await callBackend<SystemInfo>('GetSystemInfo')
}

async function handleConfigUpdated(cfg: AppConfig) {
  appConfig.value = cfg
  setLocale(cfg.language)
  applyTheme(cfg.theme)
}

async function toggleLanguage() {
  if (!appConfig.value) return
  const nextLang = appConfig.value.language === 'zh-CN' ? 'en-US' : 'zh-CN'
  const saved = await callBackend<AppConfig>('UpdateConfig', { ...appConfig.value, language: nextLang })
  await handleConfigUpdated(saved)
}

async function cycleTheme() {
  if (!appConfig.value) return
  const order = ['system', 'light', 'dark']
  const nextTheme = order[(order.indexOf(appConfig.value.theme) + 1) % order.length]
  const saved = await callBackend<AppConfig>('UpdateConfig', { ...appConfig.value, theme: nextTheme })
  await handleConfigUpdated(saved)
}

async function clearLogs() {
  await callBackend('ClearLogs')
  logs.value = []
}

onMounted(async () => {
  try {
    const [info, cfg, recent] = await Promise.all([
      callBackend<SystemInfo>('GetSystemInfo'),
      callBackend<AppConfig>('GetConfig'),
      callBackend<LogEntry[]>('GetRecentLogs', 200),
    ])
    sysInfo.value = info
    appConfig.value = cfg
    logs.value = recent || []
    setLocale(cfg.language)
    applyTheme(cfg.theme)

    unsubLogs = subscribeLogs((entry) => {
      logs.value.push(entry)
      if (logs.value.length > 500) {
        logs.value.shift()
      }
    })
  } catch (e: unknown) {
    loadErr.value = e instanceof Error ? e.message : String(e)
  }
})

onUnmounted(() => {
  if (unsubLogs) unsubLogs()
})
</script>

<template>
  <div class="h-screen w-screen flex flex-col overflow-hidden">
    <!-- Top Telemetry Bar (44px) -->
    <header
      class="h-11 shrink-0 border-b px-4 flex items-center justify-between gap-3"
      style="border-color: var(--border-hairline); background-color: var(--bg-surface-1);"
    >
      <div class="flex items-center gap-3 min-w-0">
        <span class="led-dot" style="background-color: var(--signal-orange);" />
        <span class="font-semibold text-xs tracking-wide uppercase truncate">{{ t('app.title') }}</span>
        <span
          v-if="sysInfo"
          class="font-mono-num text-[10.5px] px-1.5 py-0.5 rounded-[2px] border"
          style="border-color: var(--border-strong); color: var(--text-secondary);"
        >
          v{{ sysInfo.version }} · {{ sysInfo.mode.toUpperCase() }}
        </span>
      </div>

      <div class="flex items-center gap-2 text-xs">
        <span
          v-if="sysInfo?.scheduler_active"
          class="hidden md:inline-flex items-center gap-1.5 font-mono-num text-[11px] px-2 py-0.5 rounded-[3px]"
          style="background: var(--telemetry-green-soft); color: var(--telemetry-green);"
        >
          <span class="led-dot" style="background-color: var(--telemetry-green);" />
          {{ t('status.nextRun') }}: {{ sysInfo.next_cron_run }}
        </span>
        <button class="deck-btn !py-1 !px-2 !text-[11px] font-mono-num" @click="toggleLanguage">
          {{ appConfig?.language === 'en-US' ? 'EN' : '中文' }}
        </button>
        <button class="deck-btn !py-1 !px-2 !text-[11px]" @click="cycleTheme">
          {{
            appConfig?.theme === 'dark'
              ? t('app.themeDark')
              : appConfig?.theme === 'light'
              ? t('app.themeLight')
              : t('app.themeSystem')
          }}
        </button>
      </div>
    </header>

    <!-- Main Body: Left Rail + Workspace -->
    <div class="flex-1 flex min-h-0 overflow-hidden">
      <!-- Left Rail (216px) -->
      <aside
        class="w-52 shrink-0 border-r flex flex-col justify-between p-2.5 overflow-y-auto"
        style="border-color: var(--border-hairline); background-color: var(--bg-surface-1);"
      >
        <nav class="space-y-1">
          <button
            v-for="item in navItems"
            :key="item.id"
            class="w-full text-left px-2.5 py-2 rounded-[3px] flex items-center gap-2.5 text-xs font-medium cursor-pointer transition-colors"
            :style="{
              backgroundColor: activeTab === item.id ? 'var(--bg-surface-2)' : 'transparent',
              color: activeTab === item.id ? 'var(--text-primary)' : 'var(--text-secondary)',
              border: activeTab === item.id ? '1px solid var(--border-strong)' : '1px solid transparent',
            }"
            @click="activeTab = item.id"
          >
            <span
              class="led-dot"
              :style="{
                backgroundColor: activeTab === item.id ? 'var(--signal-orange)' : 'var(--border-strong)',
              }"
            />
            <span class="font-mono-num text-[10.5px]" style="color: var(--text-muted);">{{ item.code }}</span>
            <span class="truncate">{{ t(item.labelKey) }}</span>
          </button>
        </nav>

        <div
          v-if="sysInfo"
          class="deck-slot p-2.5 mt-4 space-y-1 font-mono-num text-[10.5px]"
          style="color: var(--text-muted);"
        >
          <div class="uppercase tracking-wider" style="color: var(--text-secondary);">PORTABLE DATA</div>
          <div class="truncate" :title="sysInfo.portable_data_dir">{{ sysInfo.portable_data_dir }}</div>
        </div>
      </aside>

      <!-- Main Workspace -->
      <main class="flex-1 overflow-y-auto p-5">
        <div
          v-if="loadErr"
          class="deck-panel p-4 text-xs"
          style="border-color: var(--fault-red); color: var(--fault-red);"
        >
          {{ loadErr }}
        </div>
        <div v-else-if="!appConfig" class="text-xs" style="color: var(--text-muted);">
          {{ t('app.loading') }}
        </div>
        <div v-else class="max-w-5xl mx-auto">
          <PipelineView
            v-if="activeTab === 'pipeline'"
            :config="appConfig"
            @config-updated="handleConfigUpdated"
            @refresh-system="refreshSystemInfo"
          />
          <TargetsView
            v-else-if="activeTab === 'targets'"
            :config="appConfig"
            @config-updated="handleConfigUpdated"
          />
          <TransferView v-else-if="activeTab === 'transfer'" />
          <ArchiveView v-else-if="activeTab === 'archive'" :config="appConfig" />
          <GitView v-else-if="activeTab === 'git'" />
          <SettingsView
            v-else-if="activeTab === 'settings'"
            :config="appConfig"
            @config-updated="handleConfigUpdated"
            @refresh-system="refreshSystemInfo"
          />
        </div>
      </main>
    </div>

    <!-- Bottom Live Console Drawer -->
    <ConsoleDrawer :entries="logs" @clear="clearLogs" />
  </div>
</template>
