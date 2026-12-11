import test from 'node:test'
import assert from 'node:assert/strict'

import { parseRequestTarget, describeQuery, queryPreview } from './requestTarget.js'

test('splits a path and query', () => {
  const target = parseRequestTarget('/at/hidden-parallax/collect?c=spid%3D1')
  assert.equal(target.path, '/at/hidden-parallax/collect')
  assert.equal(target.query, 'c=spid%3D1')
  assert.equal(target.queryLength, 10)
})

test('a target without a query has no query', () => {
  const target = parseRequestTarget('/at/hidden-parallax')
  assert.equal(target.path, '/at/hidden-parallax')
  assert.equal(target.query, '')
  assert.equal(target.queryLength, 0)
})

test('decodes a semicolon envelope into nested pairs', () => {
  const query = describeQuery('c=spid%3D1%3Bspsc%3D2')
  assert.equal(query.kind, 'params')
  assert.equal(query.params.length, 1)
  assert.equal(query.params[0].key, 'c')
  assert.deepEqual(
    query.params[0].nested.map((pair) => [pair.key, pair.value]),
    [['spid', '1'], ['spsc', '2']]
  )
})

test('decodes an ampersand envelope inside one parameter', () => {
  const query = describeQuery('c=spid%3D1%26spsc%3D2')
  assert.equal(query.kind, 'params')
  assert.deepEqual(
    query.params[0].nested.map((pair) => [pair.key, pair.value]),
    [['spid', '1'], ['spsc', '2']]
  )
})

test('keeps flat parameters as rows', () => {
  const query = describeQuery('page=2&sort=asc')
  assert.equal(query.kind, 'params')
  assert.deepEqual(
    query.params.map((param) => [param.key, param.value, param.nested.length]),
    [['page', '2', 0], ['sort', 'asc', 0]]
  )
})

test('a query without key/value syntax stays raw', () => {
  const query = describeQuery('justtext')
  assert.equal(query.kind, 'raw')
  assert.equal(query.query, 'justtext')
})

test('an empty query is empty, not raw text', () => {
  const query = describeQuery('')
  assert.equal(query.kind, 'empty')
  assert.deepEqual(query.params, [])
})

test('malformed percent escapes do not throw', () => {
  const query = describeQuery('%zz=1&a=%')
  assert.equal(query.kind, 'params')
  assert.equal(query.params.length, 2)
})

test('preview lists decoded keys', () => {
  const preview = queryPreview(describeQuery('c=spid%3D1%3Bspsc%3D2'))
  assert.equal(preview, 'spid, spsc')
})

test('preview truncates several parameters', () => {
  const preview = queryPreview(describeQuery('a=1&b=2&c=3&d=4'))
  assert.equal(preview, 'a, b, c +1')
})

test('preview falls back to the raw query head', () => {
  const preview = queryPreview(describeQuery('justtext'), 6)
  assert.equal(preview, 'justte…')
})

test('preview of an empty query is empty', () => {
  assert.equal(queryPreview(describeQuery('')), '')
})
