import { describe, expect, it } from 'vitest'
import { isDialogCancelled } from './wailsError'

describe('isDialogCancelled', () => {
  it.each([
    'cancelled by user',
    'canceled by user',
    'RuntimeError: cancelled by user',
    'User cancel',
    'the operation was cancelled by user',
  ])('recognises %s', (message) => {
    expect(isDialogCancelled(new Error(message))).toBe(true)
    expect(isDialogCancelled(message)).toBe(true)
  })

  it.each([
    'permission denied',
    'no such file or directory',
    'connection refused',
  ])('does not treat %s as a cancel', (message) => {
    expect(isDialogCancelled(new Error(message))).toBe(false)
  })

  it('ignores empty and non-error values', () => {
    expect(isDialogCancelled(undefined)).toBe(false)
    expect(isDialogCancelled(null)).toBe(false)
  })
})
