import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import LyricsSecondaryControl from './LyricsSecondaryControl.vue'
import type { LyricsSecondaryOption } from '../../composables/useLyricsSecondary'

const OPTIONS: LyricsSecondaryOption[] = [
  { id: 'none', label: 'None', disabled: false },
  { id: 'translation', label: 'Translation', disabled: false },
  { id: 'romanization', label: 'Romanization', disabled: true, tooltip: 'player.secondary_unsupported' },
]

function mountControl() {
  return mount(LyricsSecondaryControl, {
    props: { options: OPTIONS, mode: 'none', testid: 'x' },
    global: { mocks: { $t: (key: string) => key } },
  })
}

describe('LyricsSecondaryControl', () => {
  it('renders one radio per option and checks the active one', () => {
    const wrapper = mountControl()

    expect(wrapper.get('[data-test="x-modes"]').attributes('role')).toBe('radiogroup')
    expect(wrapper.get('[data-test="x-modes"]').attributes('aria-label')).toBe('player.lyrics_secondary')
    expect(wrapper.findAll('[role="radio"]')).toHaveLength(3)
    expect(wrapper.get('[data-test="x-none"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-test="x-translation"]').attributes('aria-checked')).toBe('false')
  })

  it('marks an unavailable option disabled and explains why', () => {
    const wrapper = mountControl()
    const romanization = wrapper.get('[data-test="x-romanization"]')

    expect(romanization.attributes('disabled')).toBeDefined()
    expect(romanization.attributes('title')).toBe('player.secondary_unsupported')
    expect(romanization.classes()).toContain('disabled:opacity-40')
  })

  it('emits the chosen option', async () => {
    const wrapper = mountControl()

    await wrapper.get('[data-test="x-translation"]').trigger('click')
    expect(wrapper.emitted('select')).toEqual([['translation']])
  })

  it('cycles with the arrow keys and ignores other keys', async () => {
    const wrapper = mountControl()
    const group = wrapper.get('[data-test="x-modes"]')

    await group.trigger('keydown', { key: 'ArrowRight' })
    await group.trigger('keydown', { key: 'ArrowLeft' })
    await group.trigger('keydown', { key: 'Enter' })

    expect(wrapper.emitted('navigate')).toEqual([[1], [-1]])
  })
})
