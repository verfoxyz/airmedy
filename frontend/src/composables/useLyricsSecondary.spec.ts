import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { useLyrics } from './useLyrics'
import { useLyricsSecondary } from './useLyricsSecondary'
import { useAppStore } from '../stores/app'
import { useRomanizationStore } from '../stores/romanization'

const api = vi.hoisted(() => ({
  InspectRomanization: vi.fn(),
  RomanizeLyrics: vi.fn(),
  GetRomanizationEnabled: vi.fn(),
  SetRomanizationEnabled: vi.fn(),
}))

vi.mock('../../bindings/airmedy/internal/infra/wails', () => ({ LyricsService: api }))
vi.mock('../../bindings/airmedy/internal/infra/wails/lyricsservice', () => api)
vi.mock('../../bindings/airmedy/internal/infra/wails/settingsservice', () => ({
  GetSettings: vi.fn().mockResolvedValue(null),
  SaveSettings: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn(() => vi.fn()) },
  Create: {
    Nullable: (fn: (value: unknown) => unknown) => (value: unknown) => value == null ? null : fn(value),
    Array: (fn: (value: unknown) => unknown) => (value: unknown[]) => (value ?? []).map(fn),
    Struct: (ctor: new (value: unknown) => unknown) => (value: unknown) => value == null ? null : new ctor(value),
    Map: () => (value: unknown) => value,
  },
}))

function harness(content: string, translation = '') {
  const lyrics = ref<string | undefined>(content)
  const translationContent = ref<string | undefined>(translation)
  let secondary!: ReturnType<typeof useLyricsSecondary>
  // The composable registers an unmount hook (romanization inspection), so it
  // runs inside a probe component like it does in the drawer and the panel.
  mount(defineComponent({
    setup() {
      const { isSynced, syncedLines, plainLines } = useLyrics(lyrics)
      const lineTimes = computed(() => isSynced.value ? syncedLines.value.map(line => line.time) : [])
      secondary = useLyricsSecondary({
        isSynced,
        syncedLines,
        plainLines,
        translationContent,
        lineTimes,
        romanizationAllowed: ref(true),
      })
      return () => null
    },
  }))
  return { secondary, translationContent }
}

const SYNCED = '[00:01.00]你好\n[00:05.00]再见'
const STORED_TRANSLATION = '[00:01.00]Hello\n[00:05.00]Bye'

describe('useLyricsSecondary', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useAppStore().lyricsSecondaryMode = 'translation'
    api.InspectRomanization.mockImplementation(() =>
      Object.assign(Promise.resolve({ supported: true, mandarinDefault: false }), { cancel: vi.fn().mockResolvedValue(undefined) }))
    api.RomanizeLyrics.mockImplementation(() =>
      Object.assign(Promise.resolve([{ text: 'nǐ hǎo', status: 'converted' }, { text: '', status: 'unsupported' }]),
        { cancel: vi.fn().mockResolvedValue(undefined) }))
    api.GetRomanizationEnabled.mockResolvedValue(false)
    api.SetRomanizationEnabled.mockResolvedValue(undefined)
  })

  afterEach(() => { vi.clearAllMocks() })

  it('renders the stored translation under each line', async () => {
    const { secondary } = harness(SYNCED, STORED_TRANSLATION)
    await flushPromises()

    expect(secondary.mode.value).toBe('translation')
    expect(secondary.translatedLines.value).toEqual(['Hello', 'Bye'])
    expect(secondary.secondaryLines.value).toEqual(['Hello', 'Bye'])
  })

  it('falls back to the legacy inline translation', async () => {
    const { secondary } = harness('[00:01.00]你好 ^ Translation')
    await flushPromises()

    expect(secondary.translationAvailable.value).toBe(true)
    expect(secondary.secondaryLines.value).toEqual(['Translation'])
  })

  it('keeps an unrenderable stored choice but falls back to none', async () => {
    useAppStore().lyricsSecondaryMode = 'translation'
    const { secondary } = harness('[00:01.00]你好')
    await flushPromises()

    expect(secondary.translationAvailable.value).toBe(false)
    expect(secondary.mode.value).toBe('none')
    expect(secondary.secondaryLines.value).toEqual([])
    expect(useAppStore().lyricsSecondaryMode).toBe('translation')
    expect(secondary.options.value[1]).toMatchObject({
      disabled: true,
      tooltip: 'player.secondary_no_translation',
    })
  })

  it('switches to romanization and starts the conversion', async () => {
    const { secondary } = harness(SYNCED)
    await flushPromises()
    expect(secondary.romanizationAvailable.value).toBe(true)

    secondary.select('romanization')
    await flushPromises()
    await flushPromises()

    expect(useAppStore().lyricsSecondaryMode).toBe('romanization')
    expect(useRomanizationStore().enabled).toBe(true)
    expect(secondary.mode.value).toBe('romanization')
    expect(secondary.secondaryLines.value).toEqual(['nǐ hǎo', undefined])
  })

  it('greys romanization for an unsupported language', async () => {
    api.InspectRomanization.mockImplementation(() =>
      Object.assign(Promise.resolve({ supported: false, mandarinDefault: false }), { cancel: vi.fn().mockResolvedValue(undefined) }))
    useAppStore().lyricsSecondaryMode = 'romanization'
    const { secondary } = harness(SYNCED)
    await flushPromises()

    expect(secondary.romanizationAvailable.value).toBe(false)
    expect(secondary.mode.value).toBe('none')
    expect(secondary.options.value[2]).toMatchObject({
      disabled: true,
      tooltip: 'player.secondary_unsupported',
    })
    expect(useAppStore().lyricsSecondaryMode).toBe('romanization')
  })

  it('cycles the enabled options and skips disabled ones', async () => {
    const { secondary } = harness(SYNCED, STORED_TRANSLATION)
    await flushPromises()

    secondary.navigate(1)
    await flushPromises()
    expect(useAppStore().lyricsSecondaryMode).toBe('romanization')

    secondary.navigate(1)
    await flushPromises()
    expect(useAppStore().lyricsSecondaryMode).toBe('none')

    secondary.navigate(-1)
    await flushPromises()
    expect(useAppStore().lyricsSecondaryMode).toBe('romanization')
  })

  it('ignores keyboard keys other than the arrows', async () => {
    const { secondary } = harness(SYNCED, STORED_TRANSLATION)
    await flushPromises()

    secondary.onKeydown(new KeyboardEvent('keydown', { key: 'Enter' }))
    expect(useAppStore().lyricsSecondaryMode).toBe('translation')
  })

  it('hides the whole control when neither choice can satisfy the track', async () => {
    api.InspectRomanization.mockImplementation(() =>
      Object.assign(Promise.resolve({ supported: false, mandarinDefault: false }), { cancel: vi.fn().mockResolvedValue(undefined) }))
    const { secondary } = harness('[00:01.00]Hello')
    await flushPromises()

    expect(secondary.showSecondaryControl.value).toBe(false)
  })
})
