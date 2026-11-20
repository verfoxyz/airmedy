import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import PlayerLyrics from './PlayerLyrics.vue'
import { useAppStore } from '../stores/app'
import { useRomanizationStore } from '../stores/romanization'
import { useGpuLyrics } from '../composables/useGpuLyrics'
import type { Lyric } from '../../bindings/airmedy/internal/domain/models'

const api = vi.hoisted(() => ({
  InspectRomanization: vi.fn(),
  RomanizeLyrics: vi.fn(),
  GetRomanizationEnabled: vi.fn(),
  SetRomanizationEnabled: vi.fn(),
}))

vi.mock('../composables/useGpuLyrics', async () => {
  const { ref } = await import('vue')
  return { useGpuLyrics: vi.fn(() => ({ ready: ref(false), draw: vi.fn(), layout: vi.fn() })) }
})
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

function lyric(content: string, translation = ''): Lyric {
  return { content, translation_content: translation } as Lyric
}

function request<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = Object.assign(new Promise<T>((yes, no) => { resolve = yes; reject = no }), {
    cancel: vi.fn().mockResolvedValue(undefined),
  })
  return { promise, resolve, reject }
}

function converted(text: string) {
  return Object.assign(
    Promise.resolve([{ text, status: 'converted' }, { text: '', status: 'unsupported' }]),
    { cancel: vi.fn().mockResolvedValue(undefined) },
  )
}

describe('fullscreen lyrics secondary line', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useAppStore().lyricsSecondaryMode = 'translation'
    api.InspectRomanization.mockImplementation(() => Object.assign(
      Promise.resolve({ supported: true, mandarinDefault: true }),
      { cancel: vi.fn().mockResolvedValue(undefined) },
    ))
    api.RomanizeLyrics.mockImplementation(() => converted('nǐ hǎo'))
    api.GetRomanizationEnabled.mockResolvedValue(false)
    api.SetRomanizationEnabled.mockResolvedValue(undefined)
    vi.stubGlobal('requestAnimationFrame', vi.fn(() => 1))
    vi.stubGlobal('cancelAnimationFrame', vi.fn())
  })
  afterEach(() => { vi.clearAllMocks(); vi.unstubAllGlobals() })

  const create = (lyrics: Lyric | undefined = lyric('你好 ^ Translation'), teleport = false) => mount(PlayerLyrics, {
    props: { lyrics, romanization: true },
    global: { mocks: { $t: (key: string) => key }, stubs: { Teleport: !teleport } },
  })

  it('sweeps enhanced lyrics and sends only clean primary text to romanization', async () => {
    const wrapper = create(lyric('[00:01]你<00:02>好<00:03> ^ Translation\n[00:04]Next'))
    await wrapper.setProps({ currentPosition: 1.5 })
    await flushPromises()
    expect(api.InspectRomanization).toHaveBeenCalledWith(['你好', 'Next'])
    expect(wrapper.get('.karaoke-word').attributes('style')).toContain('50%')
    await wrapper.get('[data-test="lyric-line"]').trigger('wheel')
    expect(wrapper.find('.karaoke-word').exists()).toBe(false)
    await wrapper.get('[data-test="lyric-line"]').trigger('click')
    expect(wrapper.emitted('seek')).toEqual([[1]])
    wrapper.unmount()
  })

  it.each([true, false])('applies the glow setting in fullscreen lyrics (immersive: %s)', async (immersive) => {
    const appStore = useAppStore()
    expect(appStore.lyricsGlow).toBe(false)
    const wrapper = mount(PlayerLyrics, {
      props: { lyrics: lyric('[00:01]Hello<00:02> world'), immersive },
      global: { mocks: { $t: (key: string) => key } },
    })
    const state = vi.mocked(useGpuLyrics).mock.calls.at(-1)![3]
    expect(state.value.lyricsGlow).toBe(false)
    appStore.lyricsGlow = true
    await wrapper.vm.$nextTick()
    expect(state.value.lyricsGlow).toBe(true)
    wrapper.unmount()
  })

  it('renders the stored translation as the secondary line, never as the primary line', async () => {
    const wrapper = create(lyric(
      '[00:01.00]你好\n[00:05.00]再见',
      '[00:01.00]Hello\n[00:05.00]Bye',
    ))
    await flushPromises()

    expect(wrapper.findAll('[data-lyric-primary]').map(line => line.text())).toEqual(['你好', '再见'])
    expect(wrapper.findAll('[data-lyric-secondary]').map(line => line.text())).toEqual(['Hello', 'Bye'])
    wrapper.unmount()
  })

  it('hides the secondary line when the original is chosen', async () => {
    const wrapper = create(lyric('[00:01.00]你好 ^ Translation'))
    await flushPromises()
    expect(wrapper.findAll('[data-lyric-secondary]')).toHaveLength(1)

    await wrapper.get('[data-test="fullscreen-secondary-none"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-lyric-secondary]').exists()).toBe(false)
    expect(useAppStore().lyricsSecondaryMode).toBe('none')
    wrapper.unmount()
  })

  it('swaps the translation for romanization when that option is chosen', async () => {
    const wrapper = create(lyric('[00:01.00]你好\n[00:05.00]再见', '[00:01.00]Hello\n[00:05.00]Bye'))
    await flushPromises()
    expect(wrapper.text()).toContain('Hello')

    const romanization = wrapper.get('[data-test="fullscreen-secondary-romanization"]')
    expect(romanization.attributes('aria-checked')).toBe('false')
    await romanization.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(useAppStore().lyricsSecondaryMode).toBe('romanization')
    expect(wrapper.text()).toContain('nǐ hǎo')
    expect(wrapper.text()).not.toContain('Hello')
    wrapper.unmount()
  })

  it('renders cached romanization without asking the backend again', async () => {
    useAppStore().lyricsSecondaryMode = 'romanization'
    useRomanizationStore().enabled = true

    const first = create(lyric('[00:01.00]你好 ^ Translation'))
    await flushPromises()
    expect(first.text()).toContain('nǐ hǎo')
    first.unmount()
    api.RomanizeLyrics.mockClear()

    const reopened = create(lyric('[00:01.00]你好 ^ Translation'))
    await flushPromises()
    expect(reopened.text()).toContain('nǐ hǎo')
    expect(api.RomanizeLyrics).not.toHaveBeenCalled()
    reopened.unmount()
  })

  it('keeps the three-way control in the fullscreen toolbar until close', async () => {
    const toolbar = document.createElement('div')
    toolbar.id = 'fullscreen-lyrics-actions'
    document.body.append(toolbar)
    const wrapper = create(lyric('[00:01]你好', '[00:01]Hello'), true)
    try {
      await flushPromises()
      const radios = toolbar.querySelectorAll('[role="radio"]')
      expect(radios).toHaveLength(3)
      expect(toolbar.querySelector('[role="radiogroup"]')?.getAttribute('aria-label')).toBe('player.lyrics_secondary')
      expect(radios[1].getAttribute('aria-checked')).toBe('true')

      wrapper.unmount()
      expect(toolbar.querySelector('[role="radiogroup"]')).toBeNull()
    } finally {
      toolbar.remove()
    }
  })

  it('greys romanization when the caller does not offer it', async () => {
    const wrapper = mount(PlayerLyrics, {
      props: { lyrics: lyric('你好 ^ Translation'), romanization: false },
      global: { mocks: { $t: (key: string) => key }, stubs: { Teleport: true } },
    })
    await flushPromises()

    const romanization = wrapper.get('[data-test="fullscreen-secondary-romanization"]')
    expect(romanization.attributes('disabled')).toBeDefined()
    expect(romanization.attributes('title')).toBe('player.secondary_unsupported')
    expect(wrapper.get('[data-test="fullscreen-secondary-translation"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('greys translation and hides the control when neither choice is available', async () => {
    api.InspectRomanization.mockImplementation(() => Object.assign(
      Promise.resolve({ supported: false, mandarinDefault: false }),
      { cancel: vi.fn().mockResolvedValue(undefined) },
    ))
    const wrapper = create(lyric('[00:01.00]Hello'))
    await flushPromises()

    expect(wrapper.find('[data-test="fullscreen-secondary-modes"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('falls back to none when romanization is disabled in settings', async () => {
    useAppStore().lyricsSecondaryMode = 'romanization'
    useRomanizationStore().enabled = true
    const wrapper = create(lyric('[00:01.00]你好 ^ Translation'))
    await flushPromises()
    expect(wrapper.text()).toContain('nǐ hǎo')

    useAppStore().romanizationEnabled = false
    await flushPromises()
    expect(wrapper.find('[data-lyric-secondary]').exists()).toBe(false)
    expect(wrapper.find('[data-test="fullscreen-secondary-romanization"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('rejects stale results, cancels on close, and preserves the session preference', async () => {
    useAppStore().lyricsSecondaryMode = 'romanization'
    useRomanizationStore().enabled = true
    const stale = request<{ text: string; status: string }[]>()
    const current = request<{ text: string; status: string }[]>()
    api.RomanizeLyrics.mockReturnValueOnce(stale.promise).mockReturnValue(current.promise)
    const wrapper = create(lyric('你好 ^ Translation'))
    await flushPromises()

    await wrapper.setProps({ lyrics: lyric('世界 ^ World') })
    await flushPromises()
    expect(stale.promise.cancel).toHaveBeenCalled()
    stale.resolve([{ text: 'STALE', status: 'converted' }])
    await flushPromises()
    expect(wrapper.text()).not.toContain('STALE')
    // The chosen mode is romanization, so the inline translation stays hidden
    // until this track's conversion arrives.
    expect(wrapper.text()).not.toContain('World')
    expect(wrapper.text()).toContain('世界')

    current.resolve([{ text: 'shìjiè', status: 'converted' }])
    await flushPromises()
    expect(wrapper.text()).toContain('shìjiè')
    wrapper.unmount()
    expect(useRomanizationStore().enabled).toBe(true)
  })

  it('keeps the chosen mode on failure and retries after reselecting', async () => {
    const failure = request<never>()
    api.RomanizeLyrics.mockReturnValue(failure.promise)
    const wrapper = create(lyric('[00:01.00]你好 ^ Translation'))
    await flushPromises()
    await wrapper.get('[data-test="fullscreen-secondary-romanization"]').trigger('click')
    failure.reject(new Error('failed'))
    await flushPromises()
    expect(useAppStore().lyricsSecondaryMode).toBe('romanization')
    expect(wrapper.find('[data-test="fullscreen-secondary-romanization"]').attributes('aria-checked')).toBe('true')

    const retry = request<{ text: string; status: string }[]>()
    api.RomanizeLyrics.mockReturnValue(retry.promise)
    await wrapper.get('[data-test="fullscreen-secondary-none"]').trigger('click')
    await wrapper.get('[data-test="fullscreen-secondary-romanization"]').trigger('click')
    await flushPromises()
    expect(api.RomanizeLyrics).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('preserves synced browsing and seeks original timestamps', async () => {
    const task = request<{ text: string; status: string }[]>()
    api.RomanizeLyrics.mockReturnValue(task.promise)
    const wrapper = create(lyric('[00:01.00]你好 ^ Translation\n[00:02.00]世界'))
    await flushPromises()
    await wrapper.setProps({ immersive: true, currentPosition: 2 })
    await wrapper.get('[data-test="lyric-line"]').trigger('wheel')
    await wrapper.get('[data-test="fullscreen-secondary-romanization"]').trigger('click')
    task.resolve([{ text: 'nǐ hǎo', status: 'converted' }, { text: '', status: 'failed' }])
    await flushPromises()
    expect(wrapper.get('[data-test="lyric-content"]').attributes('style')).toContain('opacity: 1')
    await wrapper.get('[data-test="lyric-line"]').trigger('click')
    expect(wrapper.emitted('seek')).toEqual([[1]])
    wrapper.unmount()
  })
})
