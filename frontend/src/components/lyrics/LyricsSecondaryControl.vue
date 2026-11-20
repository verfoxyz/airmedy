<script setup lang="ts">
import type { LyricsSecondaryMode } from '../../stores/app'
import type { LyricsSecondaryOption } from '../../composables/useLyricsSecondary'

defineProps<{
  options: LyricsSecondaryOption[]
  mode: LyricsSecondaryMode
  /** Prefix for data-test ids, so the drawer and the fullscreen panel differ. */
  testid: string
}>()

const emit = defineEmits<{
  (e: 'select', id: LyricsSecondaryMode): void
  (e: 'navigate', delta: number): void
}>()

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  event.preventDefault()
  emit('navigate', event.key === 'ArrowRight' ? 1 : -1)
}
</script>

<template>
  <div
    :data-test="`${testid}-modes`"
    role="radiogroup"
    :aria-label="$t('player.lyrics_secondary')"
    class="flex items-center whitespace-nowrap rounded-full bg-foreground/[0.06] p-0.5 text-[11px]"
    @keydown="onKeydown"
  >
    <button
      v-for="option in options"
      :key="option.id"
      type="button"
      role="radio"
      :data-test="`${testid}-${option.id}`"
      :aria-checked="mode === option.id"
      :disabled="option.disabled"
      :title="option.disabled ? option.tooltip : undefined"
      :tabindex="mode === option.id ? 0 : -1"
      class="shrink-0 whitespace-nowrap rounded-full px-2 py-1 font-medium transition-colors disabled:opacity-40"
      :class="mode === option.id ? 'bg-foreground/[0.12] text-foreground' : 'text-dim hover:text-foreground'"
      @click="emit('select', option.id)"
    >
      {{ option.label }}
    </button>
  </div>
</template>
