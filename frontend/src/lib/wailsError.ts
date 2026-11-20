/**
 * Wails' native file dialogs report a user cancel as a rejected promise
 * (`RuntimeError: cancelled by user`) rather than an empty path. A cancelled
 * dialog is not a failure, so every dialog call site checks this before it
 * shows an error.
 */
export function isDialogCancelled(error: unknown): boolean {
  const message = String((error as Error)?.message ?? error ?? '')
  return /cancel+ed by user|user cancel/i.test(message)
}
