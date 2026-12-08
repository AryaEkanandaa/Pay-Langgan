import { afterEach, describe, expect, it, vi } from 'vitest'
import { copyText } from '../clipboard'

class FakeElement {
  focus = vi.fn()
}

function fakeDocument(copied: boolean) {
  const field = { value: '', readOnly: false, style: { cssText: '' }, select: vi.fn(), remove: vi.fn() }
  const previous = new FakeElement()
  const range = { cloneRange: () => range }
  const selection = { rangeCount: 1, getRangeAt: () => range, removeAllRanges: vi.fn(), addRange: vi.fn() }
  const document = {
    activeElement: previous,
    getSelection: () => selection,
    createElement: vi.fn(() => field),
    body: { appendChild: vi.fn() },
    execCommand: vi.fn(() => copied),
  }
  return { document, field, previous, selection, range }
}

describe('copyText', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('uses the Clipboard API when it is available', async () => {
    const writeText = vi.fn(async () => {})
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    await copyText('INV-1')
    expect(writeText).toHaveBeenCalledWith('INV-1')
  })

  it('falls back to a hidden field and restores focus and selection', async () => {
    vi.stubGlobal('navigator', { clipboard: { writeText: () => Promise.reject(new Error('denied')) } })
    vi.stubGlobal('HTMLElement', FakeElement)
    const fake = fakeDocument(true)
    vi.stubGlobal('document', fake.document)
    await copyText('https://pay.example/checkout/abc')
    expect(fake.field.value).toBe('https://pay.example/checkout/abc')
    expect(fake.field.readOnly).toBe(true)
    expect(fake.document.execCommand).toHaveBeenCalledWith('copy')
    expect(fake.field.remove).toHaveBeenCalled()
    expect(fake.previous.focus).toHaveBeenCalledWith({ preventScroll: true })
    expect(fake.selection.addRange).toHaveBeenCalledWith(fake.range)
  })

  it('reports a failure but still cleans up', async () => {
    vi.stubGlobal('navigator', {})
    vi.stubGlobal('HTMLElement', FakeElement)
    const fake = fakeDocument(false)
    vi.stubGlobal('document', fake.document)
    await expect(copyText('x')).rejects.toThrow('Clipboard unavailable')
    expect(fake.field.remove).toHaveBeenCalled()
    expect(fake.previous.focus).toHaveBeenCalled()
  })
})
