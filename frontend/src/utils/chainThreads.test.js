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

test('two chains meet in the middle of the gap between them', () => {
  const segments = threadSegments(rows(['a', 'b', 'c', 'd']), [
    ['b', 'a'],
    ['d', 'c']
  ])
  // row 0 is 0..44, row 1 is 50..94, row 2 is 100..144: chain a-b runs to 97,
  // half way into the 6px gap, and its neighbour starts from 97, so they meet
  // in the middle of the gap instead of leaving it to the background
  assert.deepEqual(segments[0], { key: 'a', top: 0, height: 97 })
  assert.deepEqual(segments[1], { key: 'c', top: 97, height: 97 })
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
