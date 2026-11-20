import { computed, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore, type LyricsSecondaryMode } from '../stores/app'
import { useRomanizationStore } from '../stores/romanization'
import { useLyricTranslation } from './useLyricTranslation'
import { useRomanization } from './useRomanization'
import type { LyricLine, PlainLine } from './useLyrics'

export interface LyricsSecondaryInput {
  isSynced: Ref<boolean>
  syncedLines: Ref<LyricLine[]>
  plainLines: Ref<PlainLine[]>
  /** The provider's stored translation body, or "" when there is none. */
  translationContent: Ref<string | undefined>
  /** Timestamps of the rendered lines, used to align a timed translation. */
  lineTimes: Ref<number[]>
  /**
   * Whether this caller offers romanization at all (false while loading, or for
   * a surface that has no toggle). Defaults to true.
   */
  romanizationAllowed?: Ref<boolean>
}

export interface LyricsSecondaryOption {
  id: LyricsSecondaryMode
  label: string
  disabled: boolean
  /** Why the option is unavailable; shown as the button's native tooltip. */
  tooltip?: string
}

/**
 * The original / translation / romanization choice shared by the lyrics drawer
 * and the fullscreen lyrics panel.
 *
 * `mode` is the effective mode: a stored choice this track cannot satisfy
 * renders no secondary line but is never overwritten, so it comes back for a
 * track that can satisfy it. Choosing romanization also starts the background
 * conversion; choosing anything else leaves the session's conversion alone.
 */
export function useLyricsSecondary(input: LyricsSecondaryInput) {
  const { t } = useI18n()
  const appStore = useAppStore()
  const romanizationStore = useRomanizationStore()

  const mainLines = computed(() =>
    input.isSynced.value
      ? input.syncedLines.value.map((line) => line.text)
      : input.plainLines.value.map((line) => line.primary),
  )
  const romanizationAllowed = computed(() => input.romanizationAllowed?.value ?? true)
  const { supported, secondary: romanizationSecondary } = useRomanization(mainLines, romanizationAllowed)

  // A stored translation is aligned to the rendered lines by timestamp or line
  // order. Older/local bilingual lyrics still carry their translation inside the
  // line, so those parsed secondaries are the fallback when nothing is stored.
  const lineCount = computed(() =>
    input.isSynced.value ? input.syncedLines.value.length : input.plainLines.value.length,
  )
  const translatedLines = useLyricTranslation(input.translationContent, lineCount, input.lineTimes)
  const inlineSecondary = computed(() =>
    (input.isSynced.value ? input.syncedLines.value : input.plainLines.value).map((line) => line.secondary),
  )

  const translationAvailable = computed(
    () => translatedLines.value.some(Boolean) || inlineSecondary.value.some(Boolean),
  )
  const romanizationAvailable = computed(() => supported.value)

  const mode = computed<LyricsSecondaryMode>(() => {
    if (appStore.lyricsSecondaryMode === 'translation' && translationAvailable.value) return 'translation'
    if (appStore.lyricsSecondaryMode === 'romanization' && romanizationAvailable.value) return 'romanization'
    return 'none'
  })

  const secondaryLines = computed<(string | undefined)[]>(() => {
    if (mode.value === 'translation') {
      return translatedLines.value.some(Boolean) ? translatedLines.value : inlineSecondary.value
    }
    if (mode.value === 'romanization') return romanizationSecondary.value
    return []
  })

  const options = computed<LyricsSecondaryOption[]>(() => [
    { id: 'none', label: t('player.secondary_none'), disabled: false },
    {
      id: 'translation',
      label: t('player.secondary_translation'),
      disabled: !translationAvailable.value,
      tooltip: translationAvailable.value ? undefined : t('player.secondary_no_translation'),
    },
    {
      id: 'romanization',
      label: t('player.secondary_romanization'),
      disabled: !romanizationAvailable.value,
      tooltip: romanizationAvailable.value ? undefined : t('player.secondary_unsupported'),
    },
  ])

  // The whole control is pointless when this track can satisfy neither choice.
  const showSecondaryControl = computed(() => translationAvailable.value || romanizationAvailable.value)

  function select(next: LyricsSecondaryMode) {
    const option = options.value.find((item) => item.id === next)
    if (!option || option.disabled) return
    void appStore.updateLyricsSecondaryMode(next)
  }

  /** navigate moves to the next or previous enabled option, wrapping around. */
  function navigate(delta: number) {
    const enabled = options.value.filter((item) => !item.disabled)
    if (enabled.length === 0) return
    const current = enabled.findIndex((item) => item.id === mode.value)
    const next = enabled[(Math.max(current, 0) + delta + enabled.length) % enabled.length]
    select(next.id)
  }

  function onKeydown(event: KeyboardEvent) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
    event.preventDefault()
    navigate(event.key === 'ArrowRight' ? 1 : -1)
  }

  // Choosing romanization must also start the conversion; the store keeps the
  // result cached, so reopening the panel does not repeat the work.
  watch(mode, (current) => {
    if (current === 'romanization' && !romanizationStore.enabled) void romanizationStore.setEnabled(true)
  }, { immediate: true })

  return {
    mode,
    options,
    translatedLines,
    romanizationSecondary,
    translationAvailable,
    romanizationAvailable,
    secondaryLines,
    showSecondaryControl,
    select,
    navigate,
    onKeydown,
  }
}
