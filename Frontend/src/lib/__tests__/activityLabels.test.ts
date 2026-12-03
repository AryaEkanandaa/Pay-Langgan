import { describe, expect, it } from 'vitest'
import type { AuditLogEntry } from '../api'
import { activityActor, activityDescription, activityGroupOf, dayHeading, relativeTime } from '../activityLabels'

function entry(action: string, newValue: Record<string, unknown> = {}, oldValue: Record<string, unknown> = {}, actor: AuditLogEntry['actor'] = { id: 'u1', name: 'Ayu', role: 'sales', active: true }): AuditLogEntry {
  return { id: '1', action, entity_type: '', entity_id: null, old_value: oldValue, new_value: newValue, created_at: '2026-12-03T05:00:00Z', actor }
}

describe('activity sentences', () => {
  it('describes the example from the brief', () => {
    const item = entry('mark_invoice_paid', { number: 'INV-202612-0142', status: 'paid' })
    expect(`${activityActor(item)} ${activityDescription(item)}`).toBe('Ayu (Sales) menandai INV-202612-0142 lunas')
  })

  it('covers renames, roles, subscriptions and the system actor', () => {
    expect(activityDescription(entry('update_customer', { name: 'Budi Santoso' }, { name: 'Budi' }))).toBe('mengganti nama pelanggan Budi menjadi Budi Santoso')
    expect(activityDescription(entry('change_user_role', { name: 'Rina', role: 'finance' }, { name: 'Rina', role: 'sales' }))).toBe('mengubah peran Rina dari Sales menjadi Finance')
    expect(activityDescription(entry('pause_subscription', { customer: 'Alya', plan: 'Pro' }))).toBe('menjeda langganan Pro milik Alya')
    expect(activityDescription(entry('cancel_subscription'))).toBe('membatalkan sebuah langganan')
    expect(activityDescription(entry('delete_add_on', {}, { name: 'Ekstra' }))).toBe('menghapus add-on Ekstra')
    expect(activityDescription(entry('update_payment_gateway', { provider: 'xendit', environment: 'sandbox' }))).toBe('menghubungkan payment gateway Xendit (Sandbox)')
    expect(activityActor(entry('create_customer', {}, {}, null))).toBe('Sistem')
    expect(activityGroupOf('delete_plan')).toBe('catalog')
  })

  it('formats relative times and day headings', () => {
    const now = new Date('2026-12-03T12:00:00')
    expect(relativeTime(new Date('2026-12-03T11:55:00').toISOString(), now)).toBe('5 menit yang lalu')
    expect(relativeTime(new Date('2026-12-03T11:59:50').toISOString(), now)).toBe('baru saja')
    expect(dayHeading(new Date('2026-12-03T08:00:00').toISOString(), now)).toBe('Hari ini')
    expect(dayHeading(new Date('2026-12-02T08:00:00').toISOString(), now)).toBe('Kemarin')
  })
})
