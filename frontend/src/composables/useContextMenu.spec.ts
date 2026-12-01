import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import ContextMenu from '@/components/ContextMenu.vue'
import { useContextMenu, type ContextMenuItem } from './useContextMenu'

type Menu = ReturnType<typeof useContextMenu>

const menus: Menu[] = []

function createMenu(): Menu {
  const menu = useContextMenu()
  menus.push(menu)
  return menu
}

function makeElement(parent: HTMLElement = document.body): HTMLElement {
  const el = document.createElement('div')
  parent.appendChild(el)
  return el
}

/** Opens the menu the way a row does: from a real contextmenu event. */
function openFrom(menu: Menu, anchor: HTMLElement, items: ContextMenuItem[] = []) {
  anchor.addEventListener(
    'contextmenu',
    event => menu.open(event as MouseEvent, items),
    { once: true },
  )
  anchor.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 12, clientY: 34 }))
}

function scrollOn(target: EventTarget) {
  target.dispatchEvent(new Event('scroll'))
}

describe('useContextMenu', () => {
  afterEach(() => {
    menus.forEach(menu => menu.close())
    menus.length = 0
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('stays open when an unrelated container scrolls', () => {
    const menu = createMenu()
    const anchor = makeElement()
    const sibling = makeElement()

    openFrom(menu, anchor)
    expect(menu.visible.value).toBe(true)

    scrollOn(sibling)
    expect(menu.visible.value).toBe(true)
  })

  it('closes when a scroll container around the anchor scrolls', () => {
    const menu = createMenu()
    const container = makeElement()
    const anchor = makeElement(container)

    openFrom(menu, anchor)
    scrollOn(container)

    expect(menu.visible.value).toBe(false)
  })

  it('treats horizontal scrolling of the anchor container like vertical', () => {
    const menu = createMenu()
    const container = makeElement()
    const anchor = makeElement(container)

    openFrom(menu, anchor)
    container.scrollLeft = 64
    scrollOn(container)

    expect(menu.visible.value).toBe(false)
  })

  it('closes when the anchor left the document, whatever scrolls', () => {
    const menu = createMenu()
    const anchor = makeElement()
    const unrelated = makeElement()

    openFrom(menu, anchor)
    anchor.remove()
    scrollOn(unrelated)

    expect(menu.visible.value).toBe(false)
  })

  it('closes on a window-level scroll', () => {
    const menu = createMenu()

    openFrom(menu, makeElement())
    window.dispatchEvent(new Event('scroll'))

    expect(menu.visible.value).toBe(false)
  })

  it('closes on a document-level scroll', () => {
    const menu = createMenu()

    openFrom(menu, makeElement())
    document.dispatchEvent(new Event('scroll'))

    expect(menu.visible.value).toBe(false)
  })

  it('falls back to closing on any scroll when the event carried no anchor', () => {
    const menu = createMenu()
    const unrelated = makeElement()

    // `MobileDevicesSettings` synthesises a MouseEvent, whose target is null.
    menu.open(new MouseEvent('contextmenu', { clientX: 4, clientY: 8 }), [])
    expect(menu.visible.value).toBe(true)

    scrollOn(unrelated)
    expect(menu.visible.value).toBe(false)
  })

  it('keeps one scroll watcher for repeated opens and releases it on close', () => {
    const add = vi.spyOn(window, 'addEventListener')
    const remove = vi.spyOn(window, 'removeEventListener')
    const menu = createMenu()
    const anchor = makeElement()

    openFrom(menu, anchor)
    openFrom(menu, anchor)

    const added = add.mock.calls.filter(([type]) => type === 'scroll')
    // Public API is captured (third argument true) and the same handler, so a
    // second open can never stack a second watcher.
    expect(added).toHaveLength(2)
    expect(added[1][1]).toBe(added[0][1])
    expect(added[1][2]).toBe(true)

    menu.close()

    const removed = remove.mock.calls.filter(([type]) => type === 'scroll')
    expect(removed[removed.length - 1][1]).toBe(added[added.length - 1][1])
    expect(removed[removed.length - 1][2]).toBe(true)
  })

  it('drops the anchor reference when closed', () => {
    const menu = createMenu()
    const anchor = makeElement()

    openFrom(menu, anchor)
    expect(menu.anchor.value).toBe(anchor)

    menu.close()
    expect(menu.anchor.value).toBeNull()
  })

  it('still closes on Escape through ContextMenu', async () => {
    let menu!: Menu
    const wrapper = mount(defineComponent({
      setup() {
        menu = useContextMenu()
        menus.push(menu)
        return () => h(ContextMenu, {
          visible: menu.visible.value,
          x: menu.x.value,
          y: menu.y.value,
          items: menu.items.value,
          onClose: menu.close,
        })
      },
    }), { global: { stubs: { Teleport: true } } })

    openFrom(menu, makeElement(), [{ label: 'Play', action: vi.fn() }])
    await nextTick()
    expect(wrapper.find('.z-\\[999\\]').exists()).toBe(true)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()

    expect(menu.visible.value).toBe(false)
    expect(wrapper.find('.z-\\[999\\]').exists()).toBe(false)
    wrapper.unmount()
  })
})
