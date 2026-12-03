import { describe, it, expect } from 'vitest'
import { resolveNotificationLink } from '../notification'

describe('resolveNotificationLink', () => {
  it('maps PC links cleanly', () => {
    expect(resolveNotificationLink('/agent', false)).toBe('/agent/assistant')
    expect(resolveNotificationLink('/repair/orders', false)).toBe('/repair/orders')
    expect(resolveNotificationLink('', false)).toBe('/dashboard')
  })

  it('maps links to H5 routes on mobile', () => {
    expect(resolveNotificationLink('/repair/orders', true)).toBe('/h5/repair/execute')
    expect(resolveNotificationLink('/spareparts', true)).toBe('/h5/spareparts')
    expect(resolveNotificationLink('/agent/assistant', true)).toBe('/h5')
    expect(resolveNotificationLink('/h5/notifications', true)).toBe('/h5/notifications')
    expect(resolveNotificationLink('', true)).toBe('/h5')
  })
})
