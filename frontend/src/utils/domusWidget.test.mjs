import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import test from 'node:test'

test('domus-widget.js exposes only the Domus host API without auto-initialization', () => {
  const window = {}
  const messages = []
  const source = readFileSync(new URL('../../public/domus-widget.js', import.meta.url), 'utf8')
  runInNewContext(source, {
    window,
    document: { currentScript: null },
    console: { warn: (...args) => messages.push(args), error: (...args) => messages.push(args) },
  })
  assert.deepEqual(Object.keys(window), ['Domus'])
  for (const method of ['init', 'open', 'close', 'toggle', 'destroy', 'on', 'off', 'setContext', 'openWithQuery', 'setLocale']) {
    assert.equal(typeof window.Domus[method], 'function', method)
  }
  window.Domus.open()
  window.Domus.close()
  window.Domus.destroy()
  assert.equal(messages.length, 0)
})
