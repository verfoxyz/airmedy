import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { h, nextTick, onUnmounted } from 'vue'
import { createTestingPinia } from '@pinia/testing'
import FullScreenPlayer from './FullScreenPlayer.vue'
import fullScreenPlayerSource from './FullScreenPlayer.vue?raw'
import { usePlayerStore } from '../stores/player'
import { useAppStore } from '../stores/app'
import { useFavoritesStore } from '../stores/favorites'
import PlayerTrackInfo from './player/PlayerTrackInfo.vue'
import { PlaybackState, RepeatMode } from '../../bindings/airmedy/internal/domain/models'

const mocks = vi.hoisted(() => ({
  quickSettingsOpen: vi.fn(),
  trackContextOpen: vi.fn(),
  queueScrollToCurrent: vi.fn(),
  lyricsUnmounted: vi.fn(),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn(), Off: vi.fn() },
  Create: {
    Nullable: (fn: any) => (v: any) => (v == null ? null : fn(v)),
    Array: (fn: any) => (arr: any[]) => (arr ?? []).map(fn),
    Struct: (ctor: any) => (v: any) => (v == null ? null : new ctor(v)),
    Map: (k: any, v: any) => (val: any) => val,
  },
  Call: { ByID: vi.fn().mockResolvedValue(null) },
}))

vi.mock('./player/PlayerQuickSettingsMenu.vue', () => ({
  default: {
    setup(_: unknown, { expose }: { expose: (value: object) => void }) {
      expose({ open: mocks.quickSettingsOpen })
      return () => null
    },
  },
}))

vi.mock('./TrackContextMenu.vue', () => ({
  default: {
    setup(_: unknown, { expose }: { expose: (value: object) => void }) {
      expose({ open: mocks.trackContextOpen })
      return () => null
    },
  },
}))

describe('FullScreenPlayer', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    window.localStorage.clear()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  async function advance(ms: number) {
    vi.advanceTimersByTime(ms)
    await nextTick()
  }

  function mountPlayer(storeState = {}, appState = {}) {
    const pinia = createTestingPinia({
      createSpy: vi.fn,
      initialState: {
        player: {
          theme: null,
          queue: [
            { id: 't1', title: 'Track 1', duration: 180, artists: [] },
            { id: 't2', title: 'Track 2', duration: 200, artists: [] },
          ],
          currentTrack: { id: 't1', title: 'Track 1', duration: 180, artists: [] },
          status: {
            track_id: 't1',
            playback_state: PlaybackState.PlaybackStatePlaying,
            position: 0,
            duration: 180,
            volume: 1,
            muted: false,
            repeat_mode: RepeatMode.RepeatModeOff,
            shuffle: false,
          },
          isQueueOpen: true,
          isLyricsOpen: false,
          playerMode: 'fullscreen',
          lyrics: null,
          lyricsLoading: false,
          ...storeState,
        },
        device: {
          isMac: false,
          isWindowFullscreen: false,
        },
        app: {
          showPlayerIndicator: false,
          highContrastLyrics: true,
          livingArtworkBackground: true,
          ...appState,
        },
      },
    })
    vi.mocked(useFavoritesStore(pinia).isFavorite).mockImplementation(track => track.is_favorite)
    return mount(FullScreenPlayer, {
      global: {
        plugins: [pinia],
        stubs: {
          LivingArtworkBackground: true,
          PlayerArtwork: {
            props: ['maxSize', 'sizeVar', 'pausedScale', 'isPlaying'],
            template: '<div data-test="artwork" :data-max-size="maxSize" :data-paused-scale="pausedScale === false ? \'false\' : \'default\'" :data-playing="String(isPlaying)" :style="sizeVar ? { height: `var(${sizeVar})` } : undefined" />',
          },
          MarqueeText: {
            name: 'MarqueeText',
            props: { text: String, contentClass: String, fade: Boolean },
            template: '<div :class="contentClass">{{ text }}</div>',
          },
          PlayerSeekBar: true,
          PlayerPlaybackControls: true,
          PlayerVolumeControl: true,
          ...Object.fromEntries(['PlayerLyricsPanel', 'ImmersiveLyricsPanel'].map(name => [name, {
            setup() {
              onUnmounted(mocks.lyricsUnmounted)
              return () => h(name === 'PlayerLyricsPanel' ? 'player-lyrics-panel-stub' : 'immersive-lyrics-panel-stub')
            },
          }])),
          TabSwitcher: true,
          Transition: false,
          PlayerQueuePanel: {
            props: ['queue'],
            emits: ['close', 'play-track'],
            setup(_: unknown, { expose }: { expose: (value: object) => void }) {
              expose({ scrollToCurrentTrack: mocks.queueScrollToCurrent })
              return {}
            },
            template: '<button data-test="queue-play" @click="$emit(\'play-track\', { id: \'t2\' })">play</button>',
          },
        },
      },
    })
  }

  async function enterVinyl(wrapper: ReturnType<typeof mountPlayer>) {
    await wrapper.get('[data-test="fullscreen-artwork-button"]').trigger('click')
    await advance(450)
    await wrapper.get('[data-test="fullscreen-vinyl"]').trigger('click')
    await advance(900)
  }

  it('switches fullscreen metadata layout with the favorite setting', async () => {
    const wrapper = mountPlayer({
      currentTrack: { id: 't1', title: 'Track 1', artists: [{ name: 'Artist' }], album: { title: 'Album' }, is_favorite: false },
    })
    const info = () => wrapper.getComponent(PlayerTrackInfo)
    const fades = () => info().findAllComponents({ name: 'MarqueeText' }).map(text => text.props('fade'))
    expect(fades()).toEqual([false, false, false])
    expect(info().text()).toContain('Album')
    expect(info().classes()).toContain('text-center')
    expect(wrapper.find('button[aria-pressed].h-9').exists()).toBe(false)

    useAppStore().showPlayerFavoriteButton = true
    await wrapper.vm.$nextTick()
    expect(info().text()).toContain('Track 1')
    expect(info().text()).toContain('Artist')
    expect(info().text()).not.toContain('Album')
    expect(fades()).toEqual([true, true])
    expect(info().classes()).toEqual(expect.arrayContaining(['text-left', 'min-w-0', 'flex-1']))
    expect(info().findAllComponents({ name: 'MarqueeText' }).every(text => text.classes().includes('text-left'))).toBe(true)
    const row = wrapper.get('[data-test="fullscreen-track-info"]')
    expect(row.classes()).toEqual(expect.arrayContaining(['w-full', 'max-w-sm', 'flex', 'items-center']))
    expect(row.find('button[aria-pressed]').exists()).toBe(true)

    useAppStore().showPlayerFavoriteButton = false
    await wrapper.vm.$nextTick()
    expect(fades()).toEqual([false, false, false])
    expect(info().text()).toContain('Album')
    expect(info().classes()).toContain('text-center')
    expect(wrapper.find('button[aria-pressed].h-9').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([false, true])('toggles fullscreen favorite without opening track info (favorite: %s)', async (isFavorite) => {
    const wrapper = mountPlayer({
      currentTrack: { id: 't1', title: 'Track 1', artists: [], is_favorite: isFavorite },
    }, { showPlayerFavoriteButton: true })
    const favorites = useFavoritesStore()
    const button = wrapper.get('button[aria-pressed].h-9')
    expect(button.classes()).toEqual(expect.arrayContaining(['h-9', 'w-9']))
    expect(button.get('svg').classes()).toEqual(expect.arrayContaining(['h-5', 'w-5']))
    expect(button.attributes('aria-pressed')).toBe(String(isFavorite))
    await button.trigger('click')
    await flushPromises()
    expect(favorites.toggle).toHaveBeenCalledWith('t1')
    expect(favorites.toggle).toHaveBeenCalledOnce()
    expect(usePlayerStore().openTrackInfo).not.toHaveBeenCalled()
    expect(usePlayerStore().setPlayerMode).not.toHaveBeenCalled()

    usePlayerStore().currentTrack = { ...usePlayerStore().currentTrack!, is_favorite: !isFavorite }
    await wrapper.vm.$nextTick()
    expect(button.attributes('aria-pressed')).toBe(String(!isFavorite))
    wrapper.unmount()
  })

  it('routes fullscreen queue clicks through playQueueTrack by id', async () => {
    const wrapper = mountPlayer()
    const store = usePlayerStore()

    await wrapper.get('[data-test="queue-play"]').trigger('click')

    expect(store.playQueueTrack).toHaveBeenCalledOnce()
    expect(store.playQueueTrack).toHaveBeenCalledWith('t2')
    expect(store.playTracks).not.toHaveBeenCalled()
  })

  it('scrolls to the current track when the queue opens', async () => {
    const wrapper = mountPlayer({ isQueueOpen: false })
    const store = usePlayerStore()

    store.isQueueOpen = true
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()

    expect(mocks.queueScrollToCurrent).toHaveBeenCalledOnce()
  })

  it('opens quick settings when right clicking an empty fullscreen area', async () => {
    const wrapper = mountPlayer()

    await wrapper.get('[data-test="fullscreen-player"]').trigger('contextmenu')

    expect(mocks.quickSettingsOpen).toHaveBeenCalledOnce()
  })

  it('returns to the sticky player when Escape is pressed', async () => {
    const wrapper = mountPlayer()
    const store = usePlayerStore()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))

    expect(store.setPlayerMode).toHaveBeenCalledOnce()
    expect(store.setPlayerMode).toHaveBeenCalledWith('sticky')
    wrapper.unmount()
  })

  it('keeps the track context menu on artwork right click', async () => {
    const wrapper = mountPlayer()

    await wrapper.get('[data-test="artwork"]').trigger('contextmenu')

    expect(mocks.trackContextOpen).toHaveBeenCalledOnce()
    expect(mocks.quickSettingsOpen).not.toHaveBeenCalled()
  })

  it('moves fixed columns with compositor-only properties', async () => {
    const wrapper = mountPlayer({ isQueueOpen: false })
    const store = usePlayerStore()
    const left = wrapper.get('[data-test="fullscreen-player-left-column"]')
    const right = wrapper.get('[data-test="fullscreen-player-right-column"]')

    expect(left.classes()).toEqual(expect.arrayContaining([
      'w-1/2', 'translate-x-1/2', 'fullscreen-player-motion', 'transform-gpu',
    ]))
    expect(right.classes()).toEqual(expect.arrayContaining([
      'w-1/2', '[contain:layout]', 'pointer-events-none',
    ]))
    expect(wrapper.get('[data-test="fullscreen-player-content"]').classes()).toContain('overflow-visible')
    expect(wrapper.get('[data-test="artwork"]').attributes('data-max-size')).toBe('24')
    expect(wrapper.get('[data-test="fullscreen-queue-panel-motion"]').classes()).toContain('translate-x-1/2')
    expect(wrapper.find('[data-test="queue-play"]').exists()).toBe(false)

    store.isQueueOpen = true
    await wrapper.vm.$nextTick()

    expect(left.classes()).toContain('translate-x-0')
    expect(right.classes()).toContain('pointer-events-auto')
    expect(wrapper.get('[data-test="fullscreen-queue-panel-motion"]').classes()).toContain('translate-x-0')
  })

  it('moves the queue and artwork in the same render', async () => {
    const wrapper = mountPlayer()
    const store = usePlayerStore()
    const queue = () => wrapper.get('[data-test="fullscreen-queue-panel-motion"]')
    const left = wrapper.get('[data-test="fullscreen-player-left-column"]')

    store.isQueueOpen = false
    await wrapper.vm.$nextTick()
    expect(queue().classes()).toContain('translate-x-1/2')
    expect(left.classes()).toContain('translate-x-1/2')

    store.isQueueOpen = true
    await wrapper.vm.$nextTick()
    expect(queue().classes()).toContain('translate-x-0')
    expect(left.classes()).toContain('translate-x-0')
  })

  it.each([true, false])('keeps lyrics alive until leave finishes (high contrast: %s)', async (highContrastLyrics) => {
    const wrapper = mountPlayer({ isQueueOpen: false, isLyricsOpen: true }, { highContrastLyrics })
    const store = usePlayerStore()
    const selector = highContrastLyrics ? 'player-lyrics-panel-stub' : 'immersive-lyrics-panel-stub'
    const lyrics = () => wrapper.get('[data-test="fullscreen-lyrics-panel-motion"]')

    store.isLyricsOpen = false
    await wrapper.vm.$nextTick()
    expect(lyrics().classes()).toContain('translate-x-1/2')
    expect(mocks.lyricsUnmounted).not.toHaveBeenCalled()
    await lyrics().trigger('transitionend', { propertyName: 'opacity' })
    expect(mocks.lyricsUnmounted).toHaveBeenCalledOnce()
    expect(wrapper.find(selector).exists()).toBe(false)

    store.isLyricsOpen = true
    await wrapper.vm.$nextTick()
    store.isLyricsOpen = false
    await wrapper.vm.$nextTick()
    store.isLyricsOpen = true
    await wrapper.vm.$nextTick()
    await lyrics().trigger('transitionend', { propertyName: 'opacity' })
    expect(wrapper.find(selector).exists()).toBe(true)
    expect(mocks.lyricsUnmounted).toHaveBeenCalledOnce()
  })

  it('fades the romanization action with the lyrics panel when switching tabs', async () => {
    const wrapper = mountPlayer({ isQueueOpen: false, isLyricsOpen: true })
    const store = usePlayerStore()
    const actions = wrapper.get('#fullscreen-lyrics-actions')

    expect(actions.classes()).toContain('opacity-100')
    expect(actions.classes()).toContain('absolute')
    expect(actions.classes()).toContain('right-full')
    expect(actions.classes()).toContain('transition-opacity')
    expect(actions.classes()).not.toContain('transition-all')

    store.isLyricsOpen = false
    store.isQueueOpen = true
    await wrapper.vm.$nextTick()

    expect(actions.classes()).toContain('opacity-0')
    expect(actions.classes()).toContain('pointer-events-none')
    expect(wrapper.find('player-lyrics-panel-stub').exists()).toBe(true)

    await wrapper.get('[data-test="fullscreen-lyrics-panel-motion"]').trigger('transitionend', { propertyName: 'opacity' })
    expect(wrapper.find('player-lyrics-panel-stub').exists()).toBe(false)

    store.isQueueOpen = false
    store.isLyricsOpen = true
    await wrapper.vm.$nextTick()
    expect(actions.classes()).toContain('opacity-100')
  })

  it('uses the high-contrast lyrics panel when enabled', () => {
    const wrapper = mountPlayer({ isQueueOpen: false, isLyricsOpen: true })

    expect(wrapper.find('player-lyrics-panel-stub').exists()).toBe(true)
    expect(wrapper.find('immersive-lyrics-panel-stub').exists()).toBe(false)
  })

  it('uses the immersive lyrics panel when high contrast is disabled', () => {
    const wrapper = mountPlayer({ isQueueOpen: false, isLyricsOpen: true }, { highContrastLyrics: false })

    expect(wrapper.find('player-lyrics-panel-stub').exists()).toBe(false)
    expect(wrapper.find('immersive-lyrics-panel-stub').exists()).toBe(true)
  })

  it('uses the living artwork background by default', () => {
    const wrapper = mountPlayer()

    expect(wrapper.find('living-artwork-background-stub').exists()).toBe(true)
    expect(wrapper.find('[data-test="solid-artwork-background"]').exists()).toBe(false)
  })

  it('uses the artwork tint and crossfade duration for the solid background', () => {
    const wrapper = mountPlayer({
      theme: { vibrant: '#ff0000', backdrop: '#556677' },
      artworkCrossfade: { transitionId: 1, durationMs: 600 },
    }, { livingArtworkBackground: false, blendArtworkDuringCrossfade: true })

    const background = wrapper.get('[data-test="solid-artwork-background"]')
    expect(background.attributes('style')).toContain('--fullscreen-player-artwork-tint: rgba(85, 102, 119, 0.4)')
    expect(background.attributes('style')).toContain('--fullscreen-player-artwork-tint-duration: 600ms')
    expect(wrapper.find('living-artwork-background-stub').exists()).toBe(false)
  })

  it('starts in cover mode and peeks the disc on hover', async () => {
    const wrapper = mountPlayer()
    const stage = wrapper.get('[data-test="fullscreen-artwork-stage"]')
    const cover = () => wrapper.get('[data-test="fullscreen-artwork-button"]')

    expect(cover().attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(false)
    expect(cover().attributes('style')).toContain('translateX(0%)')

    await stage.trigger('mouseenter')
    expect(cover().attributes('style')).toContain('translateX(-12%)')
    expect(wrapper.get('.fullscreen-vinyl-peek').attributes('style')).toContain('translateX(8%)')

    await stage.trigger('mouseleave')
    expect(cover().attributes('style')).toContain('translateX(0%)')
  })

  it('moves cover and disc into the half view and back', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    const stage = () => wrapper.get('[data-test="fullscreen-artwork-stage"]')
    const cover = () => wrapper.get('[data-test="fullscreen-artwork-button"]')
    const peek = () => wrapper.get('.fullscreen-vinyl-peek')

    await cover().trigger('click')
    expect(stage().attributes('style')).toContain('--vinyl-duration: 450ms')
    await advance(450)

    expect(cover().attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(true)
    expect(cover().attributes('style')).toContain('translateX(-25%)')
    expect(peek().attributes('style')).toContain('translateX(25%)')

    await cover().trigger('click')
    await advance(450)

    expect(cover().attributes('aria-pressed')).toBe('false')
    expect(cover().attributes('style')).toContain('translateX(0%)')
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(false)
  })

  it('spreads the cards further while hovering the half view', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    await wrapper.get('[data-test="fullscreen-artwork-button"]').trigger('click')
    await advance(450)
    const stage = wrapper.get('[data-test="fullscreen-artwork-stage"]')

    await stage.trigger('mouseenter')
    expect(wrapper.get('[data-test="fullscreen-artwork-button"]').attributes('style')).toContain('translateX(-45%)')
    expect(wrapper.get('.fullscreen-vinyl-peek').attributes('style')).toContain('translateX(45%)')

    await stage.trigger('mouseleave')
    expect(wrapper.get('[data-test="fullscreen-artwork-button"]').attributes('style')).toContain('translateX(-25%)')
    expect(wrapper.get('.fullscreen-vinyl-peek').attributes('style')).toContain('translateX(25%)')
  })

  it('merges into the vinyl view and persists the choice', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    await enterVinyl(wrapper)

    expect(wrapper.find('[data-test="fullscreen-artwork-button"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="fullscreen-vinyl"]').attributes('aria-pressed')).toBe('true')
    expect(window.localStorage.getItem('player:vinylView')).toBe('vinyl')
  })

  it('returns from vinyl to the cover with the reverse animation', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    await enterVinyl(wrapper)

    await wrapper.get('[data-test="fullscreen-vinyl"]').trigger('click')
    await nextTick()
    await advance(50)

    const cover = () => wrapper.get('[data-test="fullscreen-artwork-button"]')
    expect(cover().attributes('style')).toContain('translateX(-52%)')
    expect(cover().attributes('style')).toContain('scale(1)')

    await advance(450)
    expect(cover().attributes('style')).toContain('translateX(0%)')
    await advance(450)

    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(false)
    expect(cover().attributes('aria-pressed')).toBe('false')
    expect(window.localStorage.getItem('player:vinylView')).toBe('cover')
  })

  it('ignores card clicks while an animation is running', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    const cover = () => wrapper.get('[data-test="fullscreen-artwork-button"]')

    await cover().trigger('click')
    await cover().trigger('click')
    await advance(450)

    expect(cover().attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(true)
  })

  it('restores the persisted view and keeps it across track changes', async () => {
    window.localStorage.setItem('player:vinylView', 'half')
    const wrapper = mountPlayer()

    expect(wrapper.get('[data-test="fullscreen-artwork-button"]').attributes('style')).toContain('translateX(-25%)')
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(true)

    usePlayerStore().currentTrack = { id: 't2', title: 'Track 2', duration: 200, artists: [] }
    await flushPromises()

    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('lifts the disc on hover in the vinyl view without moving it sideways', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    await enterVinyl(wrapper)
    const peek = () => wrapper.get('.fullscreen-vinyl-peek')

    expect(peek().attributes('style')).toContain('translateY(0px)')
    await wrapper.get('[data-test="fullscreen-artwork-stage"]').trigger('mouseenter')

    expect(peek().attributes('style')).toContain('translateY(-4px)')
    expect(peek().attributes('style')).toContain('translateX(0%)')
    expect(wrapper.get('.fullscreen-vinyl-disc').classes()).toContain('is-lifted')

    await wrapper.get('[data-test="fullscreen-artwork-stage"]').trigger('mouseleave')
    expect(wrapper.get('.fullscreen-vinyl-disc').classes()).not.toContain('is-lifted')
  })

  it('switches cards with Enter and Space', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()

    await wrapper.get('[data-test="fullscreen-artwork-button"]').trigger('keydown.enter')
    await advance(450)
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(true)

    await wrapper.get('[data-test="fullscreen-vinyl"]').trigger('keydown.space')
    await advance(900)
    expect(wrapper.find('[data-test="fullscreen-artwork-button"]').exists()).toBe(false)
  })

  it('jumps straight to the target view when reduced motion is requested', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: query.includes('prefers-reduced-motion'),
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })))
    const wrapper = mountPlayer()

    await wrapper.get('[data-test="fullscreen-artwork-button"]').trigger('click')
    expect(wrapper.find('[data-test="fullscreen-vinyl"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="fullscreen-artwork-button"]').attributes('aria-pressed')).toBe('true')

    await wrapper.get('[data-test="fullscreen-vinyl"]').trigger('click')
    expect(wrapper.find('[data-test="fullscreen-artwork-button"]').exists()).toBe(false)
  })

  it('shows a pointer cursor on the disc and transitions its size like the cover', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    await wrapper.get('[data-test="fullscreen-artwork-button"]').trigger('click')
    await advance(450)

    expect(wrapper.get('[data-test="fullscreen-vinyl"]').classes()).toContain('cursor-pointer')
    expect(fullScreenPlayerSource).toMatch(/width 700ms cubic-bezier\(0\.4, 0, 0\.2, 1\)/)
    expect(fullScreenPlayerSource).toMatch(/height 700ms cubic-bezier\(0\.4, 0, 0\.2, 1\)/)
  })

  it('spins the disc only while playing', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    await enterVinyl(wrapper)
    const disc = () => wrapper.get('.fullscreen-vinyl-disc')
    expect(disc().classes()).toContain('is-playing')

    const store = usePlayerStore()
    store.status = {
      ...store.status,
      playback_state: PlaybackState.PlaybackStatePaused,
    }
    await wrapper.vm.$nextTick()
    expect(disc().classes()).toContain('is-paused')
  })

  it('shares one size variable between the artwork stage and the disc', () => {
    const wrapper = mountPlayer()
    const stage = wrapper.get('[data-test="fullscreen-artwork-stage"]')

    expect(stage.classes()).toContain('aspect-square')
    expect(stage.attributes('style')).toContain('var(--fullscreen-artwork-size)')
    expect(wrapper.get('[data-test="artwork"]').attributes('style')).toContain('var(--fullscreen-artwork-size)')
  })

  it('center-aligns the cover and the disc on the stage', () => {
    const wrapper = mountPlayer()
    const cover = wrapper.get('[data-test="fullscreen-artwork-button"]')

    expect(cover.attributes('style')).toContain('translate(-50%, -50%)')
    expect(cover.classes()).not.toContain('-translate-y-4')
    expect(wrapper.get('.fullscreen-vinyl-peek').attributes('style')).toContain('translate(-50%, -50%)')
  })

  it('shrinks the disc in step with the cover while paused', async () => {
    const wrapper = mountPlayer()
    const artwork = () => wrapper.get('[data-test="artwork"]')
    const peek = () => wrapper.get('.fullscreen-vinyl-peek')

    expect(artwork().attributes('data-paused-scale')).toBe('default')
    expect(peek().attributes('style')).toContain('scale(1)')

    const store = usePlayerStore()
    store.status = {
      ...store.status,
      playback_state: PlaybackState.PlaybackStatePaused,
    }
    await wrapper.vm.$nextTick()

    expect(artwork().attributes('data-paused-scale')).toBe('default')
    expect(peek().attributes('style')).toContain('scale(0.8)')
  })

  it('keeps a fixed stage size and clickable disc in every view', async () => {
    vi.useFakeTimers()
    const wrapper = mountPlayer()
    const stage = () => wrapper.get('[data-test="fullscreen-artwork-stage"]')

    expect(stage().attributes('style')).toContain('var(--fullscreen-artwork-size)')

    await enterVinyl(wrapper)

    expect(stage().attributes('style')).toContain('var(--fullscreen-artwork-size)')
    const discButton = wrapper.get('[data-test="fullscreen-vinyl"]')
    expect(discButton.classes()).toContain('pointer-events-auto')
    expect(discButton.classes()).toContain('absolute')
  })
})
