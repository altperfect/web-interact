import test from 'node:test'
import assert from 'node:assert/strict'

import { dnsAnswerText } from './dns.js'

const query = (overrides) => ({ qName: 'demo.zenith-satellite-yq.oob.altperfect.com', qType: 'A', ttl: 60, answer: 'A 72.62.95.211', ...overrides })

test('the answer section holds the records and nothing else', () => {
  assert.equal(dnsAnswerText(query()), [';; ANSWER SECTION:', 'demo.zenith-satellite-yq.oob.altperfect.com. 60 IN A 72.62.95.211'].join('\n'))
})

test('every record gets its own line', () => {
  const text = dnsAnswerText(query({ answer: 'A 72.62.95.211\nAAAA 2001:db8::1' }))
  assert.match(text, /60 IN A 72\.62\.95\.211\n/)
  assert.match(text, /60 IN AAAA 2001:db8::1$/)
})

test('a missing ttl is left out', () => {
  assert.equal(dnsAnswerText(query({ ttl: 0 })), ';; ANSWER SECTION:\ndemo.zenith-satellite-yq.oob.altperfect.com. IN A 72.62.95.211')
})

test('an empty answer says so once', () => {
  assert.equal(dnsAnswerText(query({ answer: '' })), ';; NOERROR, no records of this type')
})
