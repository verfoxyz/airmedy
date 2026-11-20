<script setup lang="ts">
import {
  ListMusic,
  Mic2,
  Minimize2,
} from '@lucide/vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { usePlayerStore } from '../stores/player'
import { useDeviceStore } from '../stores/device'
import LivingArtworkBackground from './LivingArtworkBackground.vue'
import { TabSwitcher } from '@airmedy/ui'
import { useI18n } from 'vue-i18n'
import { getTrackDisplayArtist, getTrackDisplayTitle, hexToRgba } from '@airmedy/utils'

import PlayerArtwork from './player/PlayerArtwork.vue'
import PlayerTrackInfo from './player/PlayerTrackInfo.vue'
import PlayerFavoriteButton from './player/PlayerFavoriteButton.vue'
import PlayerSeekBar from './player/PlayerSeekBar.vue'
import PlayerPlaybackControls from './player/PlayerPlaybackControls.vue'
import PlayerVolumeControl from './player/PlayerVolumeControl.vue'
import PlayerQueuePanel from './player/PlayerQueuePanel.vue'
import PlayerLyricsPanel from './player/PlayerLyricsPanel.vue'
import ImmersiveLyricsPanel from './player/ImmersiveLyricsPanel.vue'
import TrackContextMenu from './TrackContextMenu.vue'
import PlayerQuickSettingsMenu from './player/PlayerQuickSettingsMenu.vue'
import { useAppStore } from '../stores/app'

const { t } = useI18n()
const store = usePlayerStore()
const deviceStore = useDeviceStore()
const appStore = useAppStore()

const trackContextMenu = ref<InstanceType<typeof TrackContextMenu> | null>(null)
const quickSettingsMenu = ref<InstanceType<typeof PlayerQuickSettingsMenu> | null>(null)
const queuePanel = ref<InstanceType<typeof PlayerQueuePanel> | null>(null)

// Queue panel holds a 50k-track virtual list; keep it mounted after first
// open (v-show toggle) instead of remounting on every open/close. Lyrics
// panel mounts fresh on open, but keeps its GPU renderer alive through leave.
// Vinyl view is a three-stop card animation — cover → half → vinyl — that
// persists across track changes and fullscreen visits through localStorage.
type VinylView = 'cover' | 'half' | 'vinyl'
type VinylPhase = 'idle' | 'to-half' | 'to-cover' | 'merge-separate' | 'merge-close' | 'back-start' | 'back-separate' | 'back-close'

const VINYL_VIEW_STORAGE_KEY = 'player:vinylView'

function readVinylView(): VinylView {
  try {
    const stored = window.localStorage.getItem(VINYL_VIEW_STORAGE_KEY)
    if (stored === 'cover' || stored === 'half' || stored === 'vinyl') return stored
  } catch {
    // Storage may be unavailable; fall back to the default view.
  }
  return 'cover'
}

const vinylView = ref<VinylView>(readVinylView())
const vinylPhase = ref<VinylPhase>('idle')
const vinylAnimating = computed(() => vinylPhase.value !== 'idle')
const artworkHovered = ref(false)
let vinylTimers: number[] = []

function clearVinylTimers() {
  for (const id of vinylTimers) window.clearTimeout(id)
  vinylTimers = []
}

function scheduleVinyl(ms: number, step: () => void) {
  vinylTimers.push(window.setTimeout(step, ms))
}

function persistVinylView() {
  try {
    window.localStorage.setItem(VINYL_VIEW_STORAGE_KEY, vinylView.value)
  } catch {
    // Persistence is best effort; the in-memory view still works.
  }
}

function prefersReducedMotion() {
  return typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

const coverOffset = computed(() => {
  switch (vinylPhase.value) {
    case 'to-half': return -25
    case 'merge-separate':
    case 'back-separate': return -52
    case 'to-cover':
    case 'merge-close':
    case 'back-start':
    case 'back-close': return 0
    default:
      if (vinylView.value === 'half') return artworkHovered.value ? -45 : -25
      if (vinylView.value === 'cover') return artworkHovered.value ? -12 : 0
      return 0
  }
})

const discOffset = computed(() => {
  switch (vinylPhase.value) {
    case 'to-half': return 25
    case 'merge-separate':
    case 'back-separate': return 52
    case 'to-cover':
    case 'merge-close':
    case 'back-start':
    case 'back-close': return 0
    default:
      if (vinylView.value === 'half') return artworkHovered.value ? 45 : 25
      if (vinylView.value === 'cover') return artworkHovered.value ? 8 : 0
      return 0
  }
})

const coverScale = computed(() => (
  vinylPhase.value === 'merge-close' || vinylPhase.value === 'back-start' ? 0.6 : 1
))
const coverOpacity = computed(() => (
  vinylPhase.value === 'merge-close' || vinylPhase.value === 'back-start' ? 0 : 1
))
const coverZIndex = computed(() => ([
  'merge-separate', 'merge-close', 'back-start', 'back-separate',
] as VinylPhase[]).includes(vinylPhase.value) ? 1 : 2)
const discZIndex = computed(() => {
  if (vinylPhase.value !== 'idle') return 2
  return vinylView.value === 'vinyl' ? 2 : 1
})
const discLifted = computed(() => (
  vinylView.value === 'vinyl' && vinylPhase.value === 'idle' && artworkHovered.value
))
const discLift = computed(() => (discLifted.value ? -4 : 0))
const vinylTransitionMs = computed(() => {
  switch (vinylPhase.value) {
    case 'to-half':
    case 'to-cover': return 450
    case 'merge-separate': return 300
    case 'merge-close': return 600
    case 'back-start': return 0
    case 'back-separate':
    case 'back-close': return 450
    default:
      if (vinylView.value === 'half') return 300
      if (vinylView.value === 'vinyl') return 200
      return 250
  }
})

const showCoverCard = computed(() => vinylView.value !== 'vinyl' || vinylPhase.value !== 'idle')
const showDiscButton = computed(() => vinylView.value !== 'cover')
const stageStyle = computed<Record<string, string>>(() => ({
  width: 'var(--fullscreen-artwork-size)',
  '--vinyl-duration': `${vinylTransitionMs.value}ms`,
}))

function handleCoverClick() {
  if (vinylAnimating.value) return
  clearVinylTimers()

  if (vinylView.value === 'cover') {
    if (prefersReducedMotion()) {
      vinylView.value = 'half'
      persistVinylView()
      return
    }
    vinylPhase.value = 'to-half'
    scheduleVinyl(450, () => {
      vinylView.value = 'half'
      vinylPhase.value = 'idle'
      persistVinylView()
    })
    return
  }

  if (vinylView.value === 'half') {
    if (prefersReducedMotion()) {
      vinylView.value = 'cover'
      persistVinylView()
      return
    }
    vinylPhase.value = 'to-cover'
    scheduleVinyl(450, () => {
      vinylView.value = 'cover'
      vinylPhase.value = 'idle'
      persistVinylView()
    })
  }
}

function handleDiscClick() {
  if (vinylAnimating.value) return
  clearVinylTimers()

  if (vinylView.value === 'half') {
    if (prefersReducedMotion()) {
      vinylView.value = 'vinyl'
      persistVinylView()
      return
    }
    vinylPhase.value = 'merge-separate'
    scheduleVinyl(300, () => {
      vinylPhase.value = 'merge-close'
      scheduleVinyl(600, () => {
        vinylView.value = 'vinyl'
        vinylPhase.value = 'idle'
        persistVinylView()
      })
    })
    return
  }

  if (vinylView.value === 'vinyl') {
    if (prefersReducedMotion()) {
      vinylView.value = 'cover'
      persistVinylView()
      return
    }
    vinylPhase.value = 'back-start'
    nextTick(() => {
      // One deferred tick lets the browser paint the mounted cover before the transition.
      scheduleVinyl(16, () => {
        if (vinylPhase.value !== 'back-start') return
        vinylPhase.value = 'back-separate'
        scheduleVinyl(450, () => {
          vinylPhase.value = 'back-close'
          scheduleVinyl(450, () => {
            vinylView.value = 'cover'
            vinylPhase.value = 'idle'
            persistVinylView()
          })
        })
      })
    })
  }
}

const hasOpenedQueue = ref(store.isQueueOpen)
const renderLyrics = ref(store.isLyricsOpen)
watch(() => store.isLyricsOpen, (open) => {
  if (open) renderLyrics.value = true
})
watch(() => store.isQueueOpen, (open) => {
  if (!open) return
  hasOpenedQueue.value = true
  nextTick(() => queuePanel.value?.scrollToCurrentTrack())
})

function finishLyricsClose(event: TransitionEvent) {
  if (event.target === event.currentTarget && event.propertyName === 'opacity' && !store.isLyricsOpen) {
    renderLyrics.value = false
  }
}

function openContextMenu(e: MouseEvent) {
  if (!store.currentTrack) return
  trackContextMenu.value?.open(e, store.currentTrack, { excludePlayNext: true, excludeAddToQueue: true })
}

function openQuickSettingsMenu(e: MouseEvent) {
  const target = e.target as HTMLElement
  if (target.closest('button, [role="slider"], [data-fullscreen-player-interactive="true"]')) return
  quickSettingsMenu.value?.open(e)
}

function openTrackInfo() {
  if (!store.currentTrack) return
  if (store.playerMode === 'fullscreen') {
    store.setPlayerMode('sticky')
  }
  store.openTrackInfo(store.currentTrack)
}

const activeTab = computed({
  get: () => {
    if (store.isLyricsOpen) return 'lyrics'
    if (store.isQueueOpen) return 'queue'
    return null
  },
  set: (val: string | null) => {
    if (val === 'lyrics') {
      store.openLyrics()
    } else if (val === 'queue') {
      store.openQueue()
    } else {
      store.closeAllDrawers()
    }
  },
})

const tabOptions = computed(() => [
  { value: 'lyrics', label: t('player.lyrics'), icon: Mic2 },
  { value: 'queue', label: t('player.up_next'), icon: ListMusic },
])

const trackTitle = computed(() => store.currentTrack ? (getTrackDisplayTitle(store.currentTrack) || t('player.not_playing')) : t('player.not_playing'))
const trackArtist = computed(() =>
  store.currentTrack ? (getTrackDisplayArtist(store.currentTrack) || t('library.unknown_artist')) : '',
)
const albumTitle = computed(() =>
  store.currentTrack?.album?.title || store.currentTrack?.raw_album_name?.trim() || '',
)

const showRightColumn = computed(() => store.isQueueOpen || store.isLyricsOpen)
const artworkCrossfade = computed(() =>
  appStore.blendArtworkDuringCrossfade ? store.artworkCrossfade : null,
)
const solidArtworkStyle = computed(() => store.theme ? {
  '--fullscreen-player-artwork-tint': hexToRgba(store.theme.backdrop, 0.4),
  '--fullscreen-player-artwork-tint-duration': `${artworkCrossfade.value?.durationMs ?? 1500}ms`,
} : undefined)

function handleKeyDown(event: KeyboardEvent) {
  if (event.key !== 'Escape' || store.playerMode !== 'fullscreen') return

  event.preventDefault()
  store.setPlayerMode('sticky')
}

onMounted(() => {
  window.addEventListener('keydown', handleKeyDown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeyDown)
  clearVinylTimers()
})
</script>

<template>
  <div
    data-test="fullscreen-player"
    class="fixed inset-0 z-100 flex flex-col overflow-hidden bg-[#0A0A0A] select-none dark"
    @contextmenu.prevent="openQuickSettingsMenu">
    <LivingArtworkBackground v-if="appStore.livingArtworkBackground" :theme="store.theme" :is-playing="store.isPlaying"
      :artwork-crossfade="artworkCrossfade" />
    <div v-else data-test="solid-artwork-background" class="fullscreen-player-solid-background" :style="solidArtworkStyle" />

    <div class="relative z-10 flex flex-col h-full text-white">
      <!-- Top bar -->
      <div class="flex items-center justify-between px-6 py-4" 
        style="-webkit-app-region: drag"
        @dblclick="deviceStore.toggleMaximize"
      >
        <div class="w-[160px]" style="-webkit-app-region: no-drag">
          <button class="p-2 rounded-full hover:bg-white/8 transition-all text-white/60 hover:text-white"
            :class="{ 'mt-8': deviceStore.isMac && !deviceStore.isWindowFullscreen }"
            @click="store.setPlayerMode('sticky')">
            <Minimize2 class="w-5 h-5" />
          </button>
        </div>
        <span class="text-xs font-semibold text-white/40 uppercase tracking-[0.2em]">
          {{ t('player.now_playing') }}
        </span>
        <div data-fullscreen-player-interactive="true" class="flex items-center w-[160px] justify-end" style="-webkit-app-region: no-drag">
          <div class="relative">
            <div id="fullscreen-lyrics-actions"
              class="absolute right-full top-1/2 -translate-y-1/2 mr-2 w-10 h-10 transition-opacity duration-500 ease-[cubic-bezier(0.4,0,0.2,1)]"
              :class="store.isLyricsOpen ? 'opacity-100' : 'opacity-0 pointer-events-none'" />
            <TabSwitcher v-model="activeTab" :options="tabOptions" />
          </div>
        </div>
      </div>

      <!-- Main content -->
      <div data-test="fullscreen-player-content"
        class="flex-1 flex items-center justify-center px-8 w-full max-w-[1400px] mx-auto overflow-visible">
        <div class="relative h-full w-full @container">
          <!-- Left Column: Cover and Controls -->
          <div
            data-test="fullscreen-player-left-column"
            class="fullscreen-player-motion absolute inset-y-0 left-0 w-1/2 flex flex-col items-center justify-center transform-gpu"
            :class="showRightColumn ? 'translate-x-0' : 'translate-x-1/2'">
            <div class="flex flex-col items-center justify-center gap-[clamp(0.75rem,2.5vh,1.5rem)] w-full max-w-lg min-h-0">
              <!-- Cover ↔ vinyl cards: cover → half → vinyl, persisted per user -->
              <div
                class="relative mx-auto flex aspect-square items-center justify-center"
                :style="stageStyle"
                data-test="fullscreen-artwork-stage"
                @mouseenter="artworkHovered = true"
                @mouseleave="artworkHovered = false"
              >
                <div
                  class="fullscreen-vinyl-peek fullscreen-vinyl-card pointer-events-none absolute left-1/2 top-1/2 flex items-center justify-center"
                  :style="{
                    transform: `translate(-50%, -50%) translateX(${discOffset}%) translateY(${discLift}px) scale(${store.isPlaying ? 1 : 0.8})`,
                    zIndex: discZIndex,
                  }"
                >
                  <div
                    class="fullscreen-vinyl-disc"
                    :class="[store.isPlaying ? 'is-playing' : 'is-paused', { 'is-lifted': discLifted }]"
                    aria-hidden="true"
                  >
                    <img v-if="store.artworkUrl" :src="store.artworkUrl" class="fullscreen-vinyl-label" :alt="trackTitle" />
                    <div v-else class="fullscreen-vinyl-label fullscreen-vinyl-label-placeholder" />
                  </div>
                  <button
                    v-if="showDiscButton"
                    type="button"
                    role="button"
                    :aria-pressed="vinylView !== 'cover'"
                    :aria-label="t('player.vinyl_view')"
                    data-test="fullscreen-vinyl"
                    data-fullscreen-player-interactive="true"
                    class="absolute inset-0 z-10 rounded-full bg-transparent cursor-pointer pointer-events-auto focus-visible:outline-2 focus-visible:outline-primary"
                    @click="handleDiscClick"
                    @keydown.enter.prevent="handleDiscClick"
                    @keydown.space.prevent="handleDiscClick"
                    @contextmenu.prevent.stop="openContextMenu"
                  />
                </div>

                <button
                  v-if="showCoverCard"
                  type="button"
                  role="button"
                  :aria-pressed="vinylView !== 'cover'"
                  :aria-label="t('player.cover_view')"
                  data-test="fullscreen-artwork-button"
                  data-fullscreen-player-interactive="true"
                  class="fullscreen-cover-card fullscreen-vinyl-card absolute left-1/2 top-1/2 focus-visible:outline-2 focus-visible:outline-primary"
                  :style="{
                    transform: `translate(-50%, -50%) translateX(${coverOffset}%) scale(${coverScale})`,
                    opacity: coverOpacity,
                    zIndex: coverZIndex,
                  }"
                  @click="handleCoverClick"
                  @keydown.enter.prevent="handleCoverClick"
                  @keydown.space.prevent="handleCoverClick"
                  @contextmenu.prevent.stop="openContextMenu"
                >
                  <PlayerArtwork :artwork-url="store.artworkUrl" :track-title="trackTitle" :is-playing="store.isPlaying"
                    :crossfade="artworkCrossfade"
                    :max-size="24"
                    size-var="--fullscreen-artwork-size"
                    class="cursor-pointer" />
                </button>
              </div>

              <!-- Track info -->
              <div data-test="fullscreen-track-info" class="flex items-center gap-4 w-full max-w-sm">
                <PlayerTrackInfo :title="trackTitle" :artist="trackArtist"
                  :album="appStore.showPlayerFavoriteButton ? undefined : albumTitle"
                  :align="appStore.showPlayerFavoriteButton ? 'left' : 'center'"
                  :fade="appStore.showPlayerFavoriteButton"
                  data-fullscreen-player-interactive="true"
                  class="min-w-0 flex-1 cursor-pointer"
                  @click="openTrackInfo"
                  @contextmenu.prevent.stop="openContextMenu" />
                <PlayerFavoriteButton v-if="appStore.showPlayerFavoriteButton" large />
              </div>

              <!-- Seek bar -->
              <PlayerSeekBar :progress-percent="store.progressPercent" :position="store.position"
                :duration="store.duration" data-fullscreen-player-interactive="true" @seek="(v) => store.seek(v)" />

              <!-- Controls -->
              <PlayerPlaybackControls :is-playing="store.isPlaying" :shuffle="store.shuffle"
                :repeat-mode="store.repeatMode" :show-indicator="appStore.showPlayerIndicator"
                data-fullscreen-player-interactive="true"
                @toggle-play="store.togglePlayPause()" @next="store.next()"
                @previous="store.previous()" @toggle-shuffle="store.setShuffle(!store.shuffle)"
                @cycle-repeat="store.cycleRepeat()" />

              <!-- Volume -->
              <PlayerVolumeControl :volume="store.volume" :muted="store.muted"
                data-fullscreen-player-interactive="true"
                @update:volume="(v) => store.setVolume(v)" @update:muted="(v) => store.setMuted(v)" />
            </div>
          </div>

          <!-- Fixed geometry keeps panel motion on the compositor. -->
          <div
            data-test="fullscreen-player-right-column"
            data-fullscreen-player-interactive="true"
            class="absolute inset-y-0 right-0 w-1/2 max-w-2xl [contain:layout]"
            :class="showRightColumn ? 'pointer-events-auto' : 'pointer-events-none'">

            <!-- Right Column Content (Queue or Lyrics) -->
            <div data-test="fullscreen-queue-panel-motion"
              class="fullscreen-player-motion absolute inset-0"
              :class="store.isQueueOpen ? 'opacity-100 translate-x-0' : 'opacity-0 translate-x-1/2'"
              :inert="!store.isQueueOpen" :aria-hidden="!store.isQueueOpen">
              <PlayerQueuePanel v-if="hasOpenedQueue" ref="queuePanel" :queue="store.queue"
                @close="store.closeAllDrawers()" @play-track="(track) => store.playQueueTrack(track.id)" />
            </div>

            <div data-test="fullscreen-lyrics-panel-motion"
              class="fullscreen-player-motion absolute inset-0"
              :class="store.isLyricsOpen ? 'opacity-100 translate-x-0' : 'opacity-0 translate-x-1/2'"
              :inert="!store.isLyricsOpen" :aria-hidden="!store.isLyricsOpen"
              @transitionend="finishLyricsClose">
              <PlayerLyricsPanel v-if="renderLyrics && appStore.highContrastLyrics" key="high-contrast-lyrics"
                :lyrics="store.lyrics?.content" :loading="store.lyricsLoading" :position="store.position"
                @close="store.closeAllDrawers()" @seek="(time) => store.seek(time)" />
              <ImmersiveLyricsPanel v-else-if="renderLyrics" key="immersive-lyrics"
                :lyrics="store.lyrics?.content" :loading="store.lyricsLoading" :position="store.position"
                @close="store.closeAllDrawers()" @seek="(time) => store.seek(time)" />
            </div>
          </div>
        </div>
      </div>
    </div>

    <TrackContextMenu ref="trackContextMenu" />
    <PlayerQuickSettingsMenu ref="quickSettingsMenu" />
  </div>
</template>

<style scoped>
.fullscreen-player-solid-background {
  position: absolute;
  inset: 0;
  background-color: var(--fullscreen-player-solid-background);
  background-image: linear-gradient(var(--fullscreen-player-artwork-tint), var(--fullscreen-player-artwork-tint)),
    linear-gradient(var(--fullscreen-player-solid-overlay), var(--fullscreen-player-solid-overlay));
  transition: --fullscreen-player-artwork-tint var(--fullscreen-player-artwork-tint-duration) ease-in-out;
}

.fullscreen-player-motion {
  transition: translate 0.5s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.5s cubic-bezier(0.4, 0, 0.2, 1);
  will-change: translate, opacity;
}

/* Card motion runs on the compositor; the view state machine supplies the duration. */
.fullscreen-vinyl-card {
  transition:
    transform var(--vinyl-duration, 450ms) cubic-bezier(0.4, 0, 0.2, 1),
    opacity var(--vinyl-duration, 450ms) linear,
    box-shadow 200ms ease-out;
  will-change: transform, opacity;
}

.fullscreen-vinyl-disc {
  position: relative;
  width: var(--fullscreen-artwork-size);
  height: var(--fullscreen-artwork-size);
  aspect-ratio: 1;
  border-radius: 50%;
  background:
    repeating-radial-gradient(circle at center, var(--vinyl-groove) 0 1px, transparent 1px 5px),
    radial-gradient(circle at 35% 30%, var(--vinyl-highlight), var(--vinyl-base) 72%);
  box-shadow: 0 0 0 1px var(--vinyl-groove), 0 18px 50px var(--vinyl-shadow);
  /* Match PlayerArtwork's 700ms height transition so window resizes stay in step. */
  transition:
    box-shadow 200ms ease-out,
    width 700ms cubic-bezier(0.4, 0, 0.2, 1),
    height 700ms cubic-bezier(0.4, 0, 0.2, 1);
  will-change: transform;
}

/* Vinyl view hover only lifts the disc; no horizontal motion. */
.fullscreen-vinyl-disc.is-lifted {
  box-shadow: 0 0 0 1px var(--vinyl-groove), 0 26px 64px var(--vinyl-shadow);
}

.fullscreen-vinyl-disc {
  animation: fullscreen-vinyl-spin 5s linear infinite;
}

/* Pausing freezes the current angle instead of removing the animation. */
.fullscreen-vinyl-disc.is-paused {
  animation-play-state: paused;
}

.fullscreen-vinyl-label {
  position: absolute;
  inset: 0;
  width: 33%;
  height: 33%;
  margin: auto;
  border-radius: 50%;
  object-fit: cover;
  box-shadow: 0 0 0 1px var(--vinyl-groove);
}

.fullscreen-vinyl-label-placeholder {
  background: var(--vinyl-base);
}

@keyframes fullscreen-vinyl-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .fullscreen-vinyl-disc { animation: none; }
  .fullscreen-vinyl-card { transition: none; }
  .fullscreen-vinyl-disc { transition: none; }
}

</style>
