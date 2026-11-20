<script setup lang="ts">
import { computed } from 'vue'
import PlainLyricsView from './PlainLyricsView.vue'
import SyncedLyricsView from './SyncedLyricsView.vue'
import LyricsSecondaryControl from './lyrics/LyricsSecondaryControl.vue'
import { useLyrics } from '../composables/useLyrics'
import { useLyricsSecondary } from '../composables/useLyricsSecondary'
import { useAppStore } from '../stores/app'
import type { Lyric } from '../../bindings/airmedy/internal/domain/models'

const props = defineProps<{
  /** The whole lyric row: the content is rendered, the translation is the second line. */
  lyrics?: Lyric
  isLoading?: boolean
  currentPosition?: number
  immersive?: boolean
  romanization?: boolean
}>()

const emit = defineEmits<{
  seek: [time: number]
}>()

const content = computed(() => props.lyrics?.content)
const { isSynced, syncedLines, plainLines } = useLyrics(content)
const appStore = useAppStore()
const lineTimes = computed(() => isSynced.value ? syncedLines.value.map(line => line.time) : [])
const {
  mode, options, secondaryLines, showSecondaryControl, select, navigate,
} = useLyricsSecondary({
  isSynced,
  syncedLines,
  plainLines,
  translationContent: computed(() => props.lyrics?.translation_content),
  lineTimes,
  romanizationAllowed: computed(() => !!props.romanization && !props.isLoading),
})
</script>

<template>
  <div class="h-full w-full flex flex-col overflow-hidden">
    <!-- Loading skeleton -->
    <div v-if="isLoading" class="flex-1 overflow-hidden px-8 py-14">
      <div class="max-w-2xl mx-auto space-y-10">
        <div
          v-for="(width, i) in ['w-3/4', 'w-1/2', 'w-5/6', 'w-2/3', 'w-1/3', 'w-4/5', 'w-1/2', 'w-2/3', 'w-3/4']"
          :key="i"
          class="h-8 md:h-12 rounded-lg bg-white/[0.06] animate-pulse"
          :class="width"
        />
      </div>
    </div>

    <!-- Empty state -->
    <div
      v-else-if="!content"
      class="flex-1 flex flex-col items-center justify-center text-white/20 p-12 text-center"
    >
      <p class="text-lg font-medium text-white/40">{{ $t('player.lyrics_not_available') }}</p>
      <p class="text-sm text-white/20 mt-2">{{ $t('player.lyrics_coming_soon') }}</p>
    </div>

    <!-- Synced lyrics -->
    <SyncedLyricsView
      v-else-if="isSynced"
      class="flex-1 min-h-0"
      :lines="syncedLines"
      :secondary="secondaryLines"
      :current-position="currentPosition ?? 0"
      :immersive="immersive"
      :lyrics-glow="appStore.lyricsGlow"
      @seek="(time) => emit('seek', time)"
    />

    <!-- Plain lyrics -->
    <PlainLyricsView
      v-else
      class="flex-1 min-h-0"
      :lines="plainLines"
      :secondary="secondaryLines"
    />
    <Teleport v-if="showSecondaryControl" to="#fullscreen-lyrics-actions">
      <LyricsSecondaryControl
        :options="options" :mode="mode" testid="fullscreen-secondary"
        @select="select" @navigate="navigate"
      />
    </Teleport>
  </div>
</template>
