import { describe, expect, it } from 'vitest'
import { platformInvoiceNumber } from '../platformInvoice'

describe('platformInvoiceNumber', () => {
  it('uses the billing month and the start of the ID', () => {
    expect(platformInvoiceNumber({ id: '5f3a7d58-59c2-49dd-b7dd-0a1b2c3d4e5f', period_start: '2026-12-07T06:39:18Z' })).toBe('PL-202612-5F3A7D58')
  })

  it('still gives a label when the period is missing', () => {
    expect(platformInvoiceNumber({ id: '5f3a7d58-59c2-49dd-b7dd-0a1b2c3d4e5f', period_start: '' })).toBe('PL-5F3A7D58')
  })
})
