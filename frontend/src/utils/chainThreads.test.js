import assert from 'node:assert/strict'
import { test } from 'node:test'

import { threadSegments } from './chainThreads.js'

// Rows as the rail stacks them: newest first, each 44 tall with a 6 gap.
function rows(ids) {
  return ids.map((id, at) => ({ id, top: at * 50, bottom: at * 50 + 44 }))
}

test('one chain is one line, from its first row to its last', () => {
  const segments = threadSegments(rows(['a', 'b', 'c']), [['c', 'b', 'a']])
  assert.deepEqual(segments, [{ key: 'a', top: 0, height: 144 }])
})

test('two chains reach into the gap between them instead of stopping short', () => {
  const segments = threadSegments(rows(['a', 'b', 'c', 'd']), [
    ['b', 'a'],
    ['d', 'c']
  ])
  // chain a-b: row 0 at 0..44 and row 1 at 50..94, reaching the next row's top
  assert.deepEqual(segments[0], { key: 'a', top: 0, height: 100 })
  // chain c-d: from the previous row's bottom to the bottom of its last
  assert.deepEqual(segments[1], { key: 'c', top: 94, height: 100 })
})

test('the ends of the list do not reach past their own rows', () => {
  const segments = threadSegments(rows(['a', 'b']), [['b', 'a']])
  assert.equal(segments[0].top, 0)
  assert.equal(segments[0].top + segments[0].height, 94)
})

test('a chain whose rows are gone draws nothing', () => {
  assert.deepEqual(threadSegments(rows(['a']), [['gone', 'also-gone']]), [])
  assert.deepEqual(threadSegments([], [['a', 'b']]), [])
})
