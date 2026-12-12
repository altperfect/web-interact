import test from 'node:test'
import assert from 'node:assert/strict'

import { countNewInteractions, hasNewInteraction, pickInitialInteraction } from './interactionFeed.js'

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

test('a dns row can be the one a link points at', () => {
  const http = [{ id: 'h1', protocol: 'http' }]
  const dns = [{ id: 'd1', protocol: 'dns' }, { id: 'd2', protocol: 'dns' }]
  assert.deepEqual(pickInitialInteraction({ requests: http, dnsQueries: dns, preferredId: 'd2' }), { match: dns[1], newest: http[0] })
})

test('a dns-only webhook opens its newest query', () => {
  const dns = [{ id: 'd1', protocol: 'dns', createdAt: '2026-12-12T19:00:00Z' }, { id: 'd2', protocol: 'dns', createdAt: '2026-12-12T18:00:00Z' }]
  assert.deepEqual(pickInitialInteraction({ requests: [], dnsQueries: dns, preferredId: '' }), { match: null, newest: dns[0] })
})

test('a dns query newer than the newest http request is the newest interaction', () => {
  const http = [{ id: 'h1', protocol: 'http', createdAt: '2026-12-12T18:00:00Z' }]
  const dns = [{ id: 'd1', protocol: 'dns', createdAt: '2026-12-12T18:30:00Z' }]
  assert.equal(pickInitialInteraction({ requests: http, dnsQueries: dns, preferredId: '' }).newest, dns[0])
})

test('an older dns query does not outrank a newer http request', () => {
  const http = [{ id: 'h1', protocol: 'http', createdAt: '2026-12-12T18:30:00Z' }]
  const dns = [{ id: 'd1', protocol: 'dns', createdAt: '2026-12-12T18:00:00Z' }]
  assert.equal(pickInitialInteraction({ requests: http, dnsQueries: dns, preferredId: '' }).newest, http[0])
})

test('every interaction newer than the last seen one is counted', () => {
  const seen = '2026-12-12T18:00:00Z'
  const interactions = [
    { id: 'h2', createdAt: '2026-12-12T18:05:00Z' },
    { id: 'd1', createdAt: '2026-12-12T18:02:00Z' },
    { id: 'h1', createdAt: '2026-12-12T18:00:00Z' }
  ]
  assert.equal(countNewInteractions(interactions, seen), 2)
})

test('nothing is new without a previous interaction', () => {
  const interactions = [{ id: 'h1', createdAt: '2026-12-12T18:00:00Z' }]
  assert.equal(countNewInteractions(interactions, ''), 0)
})

test('an unknown link falls back to the newest interaction', () => {
  const http = [{ id: 'h1', protocol: 'http' }]
  assert.deepEqual(pickInitialInteraction({ requests: http, dnsQueries: [], preferredId: 'gone' }), { match: null, newest: http[0] })
})

test('nothing to select stays empty', () => {
  assert.deepEqual(pickInitialInteraction({ requests: [], dnsQueries: [], preferredId: 'x' }), { match: null, newest: null })
})

test('missing fields are not new', () => {
  assert.equal(hasNewInteraction({}, {}), false)
  assert.equal(hasNewInteraction(undefined, undefined), false)
})
