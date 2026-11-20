/**
 * Memory-only "this list changed" markers.
 *
 * The cards page marks a list after a refresh that actually changed its rows;
 * the detail page consumes the marker on its next visit and plays the row
 * entrance exactly once. Restarting the app drops the markers, which is fine
 * for a one-shot animation.
 */
const freshKinds = new Set<string>()

function baseKind(kind: string): string {
  const index = kind.indexOf(':')
  return index === -1 ? kind : kind.slice(0, index)
}

export function markLastFmListFresh(kind: string): void {
  const base = baseKind(kind)
  if (base) freshKinds.add(base)
}

/** Returns true once per marked list; the marker is cleared either way. */
export function consumeLastFmListFresh(kind: string): boolean {
  return freshKinds.delete(baseKind(kind))
}

/** Test helper: forget every marker. */
export function resetLastFmFreshMarks(): void {
  freshKinds.clear()
}
