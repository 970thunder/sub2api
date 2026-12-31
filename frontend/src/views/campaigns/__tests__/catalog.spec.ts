import { describe, expect, it } from 'vitest'
import { asUTC, beijingInput, displayTime, phase, validPageID } from '../catalog'

describe('campaign catalog', () => {
  const range = { opens: '2026-12-31T16:00:00Z', closes: '2027-01-02T00:00:00Z' }
  const start = Date.parse(range.opens)
  const end = Date.parse(range.closes)
  it('uses the same half-open interval as the backend', () => {
    const row = { ...range, state: 'published' as const }
    expect(phase(row, start - 1)).toBe('scheduled')
    expect(phase(row, start)).toBe('live')
    expect(phase(row, end - 1)).toBe('live')
    expect(phase(row, end)).toBe('ended')
    expect(phase({ ...range, state: 'paused' }, end)).toBe('ended')
  })
  it('distinguishes unpublished, paused and archived entries', () => {
    for (const state of ['draft', 'paused', 'archived'] as const) {
      expect(phase({ ...range, state }, start)).toBe(state)
    }
  })
  it('round-trips Beijing times across year boundaries without relying on browser timezone', () => {
    expect(displayTime(range.opens)).toBe('2027-01-01 00:00')
    expect(asUTC('2027-01-01T00:00')).toBe('2026-12-31T16:00:00.000Z')
    expect(asUTC('2027-01-01T00:01')).toBe('2026-12-31T16:01:00.000Z')
    expect(beijingInput(asUTC('2027-02-01T13:42'))).toBe('2027-02-01T13:42')
    expect(asUTC('')).toBe('')
  })
  it('only accepts page UUIDs in detail URLs', () => {
    expect(validPageID('5291c744-f381-4942-9c18-82c72c16e19e')).toBe(true)
    for (const value of ['..', 'new', 'new-year-2027', ['x'], null]) expect(validPageID(value)).toBe(false)
  })
})
