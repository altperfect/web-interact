import test from 'node:test'
import assert from 'node:assert/strict'

import { hasNewInteraction } from './interactionFeed.js'

const at = (value) => ({ requestCount: 2, lastRequestAt: value })

test('an unchanged summary has nothing new', () => {
  assert.equal(hasNewInteraction(at('2026-12-12T18:40:45Z'), at('2026-12-12T18:40:45Z')), false)
})

test('a higher count is new even when the timestamp repeats', () => {
  assert.equal(hasNewInteraction(at('2026-12-12T18:40:45Z'), { requestCount: 3, lastRequestAt: '2026-12-12T18:40:45Z' }), true)
})

test('a newer timestamp is new even when the count repeats', () => {
  assert.equal(hasNewInteraction(at('2026-12-12T18:40:45Z'), at('2026-12-12T18:41:00Z')), true)
})

test('a first timestamp counts as new', () => {
  assert.equal(hasNewInteraction({ requestCount: 0, lastRequestAt: null }, at('2026-12-12T18:40:45Z')), true)
})

test('a summary without a timestamp is not new', () => {
  assert.equal(hasNewInteraction(at('2026-12-12T18:40:45Z'), { requestCount: 2, lastRequestAt: null }), false)
})

test('a deletion is not new', () => {
  assert.equal(hasNewInteraction(at('2026-12-12T18:41:00Z'), { requestCount: 1, lastRequestAt: '2026-12-12T18:40:45Z' }), false)
})

test('missing fields are not new', () => {
  assert.equal(hasNewInteraction({}, {}), false)
  assert.equal(hasNewInteraction(undefined, undefined), false)
})
