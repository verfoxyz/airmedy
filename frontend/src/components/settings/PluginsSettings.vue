<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileDown, FolderOpen, Puzzle, RefreshCw, Upload, X } from '@lucide/vue'
import * as PluginService from '../../../bindings/airmedy/internal/infra/wails/pluginservice'
import { isDialogCancelled } from '@/lib/wailsError'
import SettingSection from './SettingSection.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import PluginRow from './PluginRow.vue'
import type { PluginInfo, PluginRowLabels } from './pluginTypes'

/**
 * The plugin id whose row owns a sub-list. It is data, not a feature check: the
 * page only needs to know which row gets the "manage" affordance, and the
 * backend owns everything else (see internal/app/lx).
 */
const LX_PLUGIN_ID = 'lx'

// The page can be asked to open the lx source list; SettingsView owns the
// category switch, so navigation is an event rather than a router push here.
const emit = defineEmits<{
  openLxSources: []
}>()

function managesSources(plugin: PluginInfo) {
  return plugin.id === LX_PLUGIN_ID
}

/**
 * Settings → Plugins.
 *
 * One plugin = one functional unit = one row with one switch. The backend returns
 * a flat list and the page renders it as-is: there is no grouping and no nested
 * row, because plugins no longer have children.
 */
const { t, locale } = useI18n()

const plugins = ref<PluginInfo[]>([])
const loading = ref(true)
const loadError = ref('')
const busyIds = ref<string[]>([])
const actionError = ref('')
const importing = ref(false)
const importResult = ref('')
const pendingArchive = ref('')
const overwriteDialogOpen = ref(false)
/** exportMode swaps every row's state controls for "export this plugin". */
const exportMode = ref(false)
const exportingIds = ref<string[]>([])
const exportedId = ref('')
let exportedTimer = 0

function toggleExportMode() {
  exportMode.value = !exportMode.value
  exportedId.value = ''
}

/**
 * exportPlugin asks for a destination and packs the installed folder. A
 * cancelled dialog returns an empty path and changes nothing.
 */
async function exportPlugin(plugin: PluginInfo) {
  if (exportingIds.value.includes(plugin.id)) return
  actionError.value = ''
  exportedId.value = ''
  try {
    const path = await PluginService.SelectPluginExportPath(
      `${plugin.id}-${plugin.version || '0'}.zip`,
    )
    if (!path) return
    exportingIds.value = [...exportingIds.value, plugin.id]
    await PluginService.ExportPlugin(plugin.id, path)
    exportedId.value = plugin.id
    window.clearTimeout(exportedTimer)
    exportedTimer = window.setTimeout(() => {
      exportedId.value = ''
    }, 1600)
  } catch (error) {
    // A cancelled save dialog is a no-op, not a failure.
    if (isDialogCancelled(error)) return
    actionError.value = `${t('settings.plugins.export_failed')}: ${String(error)}`
  } finally {
    exportingIds.value = exportingIds.value.filter(id => id !== plugin.id)
  }
}

onUnmounted(() => {
  window.clearTimeout(exportedTimer)
})

/**
 * Import a plugin archive. A conflict is not an error the user can act on, so
 * it opens the overwrite confirmation instead of being shown as a failure.
 */
async function runImport(path: string, overwrite: boolean) {
  importing.value = true
  actionError.value = ''
  importResult.value = ''
  try {
    const installed = await PluginService.ImportPlugin(path, overwrite)
    importResult.value = t('settings.plugins.import_success', { name: installed?.name || '' })
    await loadPlugins()
  } catch (error) {
    const message = String(error)
    if (!overwrite && message.includes('already installed')) {
      pendingArchive.value = path
      overwriteDialogOpen.value = true
    } else {
      actionError.value = message
    }
  } finally {
    importing.value = false
  }
}

async function importPlugin() {
  actionError.value = ''
  try {
    const path = await PluginService.SelectPluginArchive()
    if (!path) return
    importResult.value = ''
    await runImport(path, false)
  } catch (error) {
    // Wails rejects on cancel instead of returning an empty path.
    if (isDialogCancelled(error)) return
    actionError.value = String(error)
  }
}

async function confirmOverwrite() {
  const path = pendingArchive.value
  pendingArchive.value = ''
  if (path) await runImport(path, true)
}

const labels = computed<PluginRowLabels>(() => ({
  running: t('settings.plugins.status_running'),
  idle: t('settings.plugins.status_idle'),
  failed: t('settings.plugins.status_failed'),
  invalid: t('settings.plugins.status_invalid'),
  error: t('settings.plugins.show_error'),
  hideError: t('settings.plugins.hide_error'),
  networkLabel: t('settings.plugins.network_label'),
  networkHosts: t('settings.plugins.network_hosts'),
  networkAny: t('settings.plugins.network_any'),
  storageLabel: t('settings.plugins.storage_label'),
  exportThis: t('settings.plugins.export_this'),
  exportDone: t('settings.plugins.export_done'),
}))

/**
 * Where the app looks for plugins, straight from the backend. It is a path, not
 * a sentence: hardcoding it in the locale files would be wrong on every platform
 * the app is not currently built for.
 */
const pluginsDirectory = ref('')

async function loadPlugins() {
  loading.value = true
  loadError.value = ''
  try {
    pluginsDirectory.value = await PluginService.GetPluginsDirectory()
    plugins.value = await PluginService.ListPlugins()
  } catch (error) {
    loadError.value = String(error)
  } finally {
    loading.value = false
  }
}

async function rescan() {
  loading.value = true
  loadError.value = ''
  actionError.value = ''
  try {
    plugins.value = await PluginService.RescanPlugins()
  } catch (error) {
    // A scan with one broken manifest still returns the good plugins, so the
    // list is reloaded either way and the failure is shown as a notice.
    loadError.value = String(error)
  } finally {
    loading.value = false
  }
}

async function setEnabled(plugin: PluginInfo, enabled: boolean) {
  busyIds.value = [...busyIds.value, plugin.id]
  actionError.value = ''
  try {
    await PluginService.SetPluginEnabled(plugin.id, enabled)
    await loadPlugins()
  } catch (error) {
    actionError.value = String(error)
  } finally {
    busyIds.value = busyIds.value.filter(id => id !== plugin.id)
  }
}

async function setSetting(plugin: PluginInfo, key: string, value: boolean | number) {
  busyIds.value = [...busyIds.value, plugin.id]
  actionError.value = ''
  try {
    await PluginService.SetPluginSetting(plugin.id, key, value)
    await loadPlugins()
  } catch (error) {
    actionError.value = String(error)
  } finally {
    busyIds.value = busyIds.value.filter(id => id !== plugin.id)
  }
}

function isBusy(id: string) {
  return busyIds.value.includes(id)
}

onMounted(loadPlugins)
</script>

<template>
  <div class="space-y-10 animate-in fade-in slide-in-from-bottom-2 duration-500">
    <SettingSection :icon="Puzzle" :label="t('settings.plugins.title')" variant="panel">
      <div class="flex items-start justify-between gap-4 mb-6">
        <p class="text-xs text-dim max-w-md">{{ t('settings.plugins.description') }}</p>
        <div class="flex items-center gap-2 shrink-0">
          <button
            v-if="!exportMode"
            class="flex items-center gap-2 px-3 py-2 bg-foreground/[0.04] text-foreground rounded-xl hover:bg-foreground/[0.08] transition-all text-sm font-bold shrink-0"
            :disabled="loading || importing"
            data-test="plugins-import"
            :title="t('settings.plugins.import_risk')"
            @click="importPlugin"
          >
            <FileDown class="w-4 h-4" aria-hidden="true" />
            {{ t('settings.plugins.import') }}
          </button>
          <button
            class="flex items-center gap-2 px-3 py-2 bg-foreground/[0.04] text-foreground rounded-xl hover:bg-foreground/[0.08] transition-all text-sm font-bold shrink-0"
            data-test="plugins-export"
            @click="toggleExportMode"
          >
            <X v-if="exportMode" class="w-4 h-4" aria-hidden="true" />
            <Upload v-else class="w-4 h-4" aria-hidden="true" />
            {{ exportMode ? t('settings.plugins.exit_export') : t('settings.plugins.export') }}
          </button>
          <button
            class="flex items-center gap-2 px-3 py-2 bg-foreground/[0.04] text-foreground rounded-xl hover:bg-foreground/[0.08] transition-all text-sm font-bold shrink-0"
            :disabled="loading"
            data-test="plugins-rescan"
            @click="rescan"
          >
            <RefreshCw class="w-4 h-4" :class="loading ? 'opacity-40' : ''" />
            {{ t('settings.plugins.refresh') }}
          </button>
        </div>
      </div>

      <p v-if="importing" class="mb-4 h-1 w-full animate-pulse rounded-full bg-foreground/[0.10]" data-test="plugins-importing" />
      <p v-if="importResult" class="mb-4 text-xs text-dim" data-test="plugins-import-success">{{ importResult }}</p>
      <p v-if="actionError" class="mb-4 text-xs text-dim" data-test="plugins-action-error">
        {{ actionError }}
      </p>

      <div v-if="loading && plugins.length === 0" class="text-sm text-dim" data-test="plugins-loading">
        {{ t('settings.plugins.loading') }}
      </div>

      <p v-else-if="loadError && plugins.length === 0" class="text-sm text-dim" data-test="plugins-load-error">
        {{ loadError }}
      </p>

      <div
        v-else-if="plugins.length === 0"
        class="flex flex-col items-center gap-3 py-10 text-center"
        data-test="plugins-empty"
      >
        <FolderOpen class="w-8 h-8 text-dim" />
        <p class="text-sm font-semibold">{{ t('settings.plugins.empty_title') }}</p>
        <p class="text-xs text-dim max-w-sm">{{ t('settings.plugins.empty_desc') }}</p>
        <code class="text-[11px] text-dim bg-foreground/[0.04] rounded-md px-2 py-1">
          {{ pluginsDirectory }}
        </code>
      </div>

      <div v-else class="divide-y divide-foreground/[0.06] -mx-6" data-test="plugins-list">
        <PluginRow
          v-for="plugin in plugins"
          :key="plugin.id"
          :plugin="plugin"
          :busy="isBusy(plugin.id)"
          :labels="labels"
          :locale="locale"
          :manage-sources="managesSources(plugin)"
          :export-mode="exportMode"
          :exporting="exportingIds.includes(plugin.id)"
          :exported="exportedId === plugin.id"
          @toggle="enabled => setEnabled(plugin, enabled)"
          @setting-change="(key, value) => setSetting(plugin, key, value)"
          @open="emit('openLxSources')"
          @export="exportPlugin(plugin)"
        />
      </div>
    </SettingSection>
    <ConfirmDialog
      v-model:open="overwriteDialogOpen"
      :title="t('settings.plugins.import_overwrite_title')"
      :message="t('settings.plugins.import_overwrite_message')"
      :confirm-label="t('common.confirm')"
      :cancel-label="t('common.cancel')"
      danger
      data-test="plugins-overwrite-confirm"
      @confirm="confirmOverwrite"
    />
  </div>
</template>
