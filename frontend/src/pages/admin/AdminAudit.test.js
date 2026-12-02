import { describe, it, expect } from 'vitest'
import { auditPath, auditSummary } from './AdminAudit'
import { isRunning } from './AdminAnnouncements'

describe('admin audit helpers', () => {
  it('builds the filter query', () => {
    expect(auditPath('', '')).toBe('/admin/audit')
    expect(auditPath('u1', '')).toBe('/admin/audit?adminId=u1')
    expect(auditPath('u1', 'block')).toBe('/admin/audit?adminId=u1&action=block')
  })

  it('summarises each action from its detail', () => {
    expect(auditSummary({ action: 'block', detail: { reason: 'spam' } })).toBe('Reason: spam')
    expect(auditSummary({ action: 'notify', detail: { title: 'Hi' } })).toBe('“Hi”')
    expect(auditSummary({ action: 'announce', detail: { title: 'Hi', users: 12 } })).toBe('“Hi” to 12 users')
    expect(auditSummary({ action: 'reset_password', detail: { delivery: 'email' } })).toBe('Emailed')
    expect(auditSummary({ action: 'reset_password', detail: {} })).toBe('Link copied')
    expect(auditSummary({ action: 'unblock', detail: {} })).toBe('')
  })

  it('knows when an announcement is still going', () => {
    expect(['queued', 'sending', 'done', 'failed'].map(status => isRunning({ status }))).toEqual([true, true, false, false])
  })
})
