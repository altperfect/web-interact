import test from 'node:test'
import assert from 'node:assert/strict'

import { dnsRailLabel, dnsAnswerText } from './dns.js'

const SLUG = 'zenith-satellite-yq'
const ZONE = 'oob.altperfect.com'

test('a bare channel host is labelled by the channel', () => {
  assert.equal(dnsRailLabel(`${SLUG}.${ZONE}`, SLUG, ZONE), SLUG)
})

test('a payload label is shown without the channel suffix', () => {
  assert.equal(dnsRailLabel(`demo.${SLUG}.${ZONE}`, SLUG, ZONE), 'demo')
})

test('a trailing dot does not change the label', () => {
  assert.equal(dnsRailLabel(`demo.${SLUG}.${ZONE}.`, SLUG, ZONE), 'demo')
})

test('without a known zone the name is shown whole', () => {
  assert.equal(dnsRailLabel(`${SLUG}.${ZONE}`, SLUG, ''), `${SLUG}.${ZONE}`)
})

test('a name under another channel keeps its full form', () => {
  assert.equal(dnsRailLabel('demo.other-slug.example', SLUG, ZONE), 'demo.other-slug.example')
})
