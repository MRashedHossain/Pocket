import { describe, it, expect } from 'vitest'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'

// window.alert/confirm block the page, can't be styled, and break e2e runs.
// Use useToast() and useConfirm() instead. (Stands in for an ESLint rule.)
function files(dir) {
  return readdirSync(dir).flatMap(f => {
    const p = join(dir, f)
    if (statSync(p).isDirectory()) return files(p)
    return /\.(jsx?|tsx?)$/.test(f) && !/\.test\./.test(f) ? [p] : []
  })
}

describe('source', () => {
  it('does not use window.alert / window.confirm / window.prompt', () => {
    const src = join(__dirname, '..')
    const offenders = files(src).flatMap(f =>
      readFileSync(f, 'utf8').split('\n')
        .map((line, i) => ({ line, i }))
        .filter(({ line }) => /(^|[^.\w])(window\.)?(alert|prompt)\(|(^|[^.\w])window\.confirm\(|(^|[^\w.])confirm\(\s*['"`]/.test(line))
        .map(({ i }) => `${f}:${i + 1}`))
    expect(offenders).toEqual([])
  })
})
