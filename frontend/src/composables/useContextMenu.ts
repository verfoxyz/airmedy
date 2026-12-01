import { getCurrentScope, onScopeDispose, ref } from 'vue'
import type { Component } from 'vue'

export interface ContextMenuItem {
  label?: string
  icon?: Component
  iconRight?: Component
  action?: () => void
  children?: ContextMenuItem[]
  danger?: boolean
  disabled?: boolean
  separator?: boolean
  tooltip?: string
}

export function useContextMenu() {
  const visible = ref(false)
  const x = ref(0)
  const y = ref(0)
  const items = ref<ContextMenuItem[]>([])
  /**
   * The element the menu was opened from. Only scrolls that can move it are
   * allowed to dismiss the menu; unrelated scrollers (lyrics following the
   * playing line, another pane, a synced header) leave it alone.
   */
  const anchor = ref<Element | null>(null)

  function detachScrollWatcher() {
    window.removeEventListener('scroll', onScroll, true)
  }

  /**
   * Dismissal rule, in order — first match wins:
   * no anchor (synthetic/programmatic open) closes, an anchor that left the
   * document closes, a page-level scroll closes, a scroll of one of the
   * anchor's ancestors closes, anything else keeps the menu open. The menu is
   * teleported to `body`, so its own submenu scroll is "anything else" and
   * stays open without extra bookkeeping here.
   */
  function onScroll(event: Event) {
    if (!visible.value) return
    const el = anchor.value
    if (!el || !document.contains(el)) {
      close()
      return
    }
    const target = event.target
    // Window-level scrolling is the only case whose target is not a node.
    if (!(target instanceof Node) || target === document) {
      close()
      return
    }
    if (target.contains(el)) close()
  }

  function open(e: MouseEvent, menuItems: ContextMenuItem[]) {
    e.preventDefault()
    e.stopPropagation()
    detachScrollWatcher()
    x.value = e.clientX
    y.value = e.clientY
    items.value = menuItems
    visible.value = true
    anchor.value = e.target instanceof Element
      ? e.target
      : e.currentTarget instanceof Element ? e.currentTarget : null
    // Capture, because most lists scroll an inner container rather than the
    // window and scroll does not bubble.
    window.addEventListener('scroll', onScroll, true)
  }

  function close() {
    detachScrollWatcher()
    anchor.value = null
    visible.value = false
  }

  if (getCurrentScope()) onScopeDispose(close)

  return { visible, x, y, items, anchor, open, close }
}
