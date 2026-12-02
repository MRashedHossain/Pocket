import { describe, it, expect } from 'vitest'
import { consumeAddExpensePopup, requestAddExpensePopup, resetLanding } from './landing'

describe('landing popup flag', () => {
  it.each(['/', '/dashboard'])('is pending once after loading %s', path => {
    resetLanding(path)
    expect(consumeAddExpensePopup()).toBe(true)
    expect(consumeAddExpensePopup()).toBe(false)
  })

  it.each(['/expenses', '/settings', '/login'])('is not pending after loading %s', path => {
    resetLanding(path)
    expect(consumeAddExpensePopup()).toBe(false)
  })

  it('can be re-armed once after sign-up', () => {
    resetLanding('/register')
    expect(consumeAddExpensePopup()).toBe(false)
    requestAddExpensePopup()
    expect(consumeAddExpensePopup()).toBe(true)
    expect(consumeAddExpensePopup()).toBe(false)
  })
})
