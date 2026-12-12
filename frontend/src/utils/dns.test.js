import test from 'node:test'
import assert from 'node:assert/strict'

import { decodeDNSPayload, dnsRailLabel, dnsAnswerText, dnsQuestionFields, splitDNSName } from './dns.js'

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

test('the question lists name, type and payload, in that order', () => {
  const fields = dnsQuestionFields({
    qName: 'helloworld.stellar-nebula-t0.oob.altperfect.com',
    qType: 'A',
    payloadName: 'helloworld'
  })
  assert.deepEqual(fields.map((field) => field.key), ['name', 'type', 'payload'])
  assert.deepEqual(fields.map((field) => field.value), [
    'helloworld.stellar-nebula-t0.oob.altperfect.com',
    'A IN',
    'helloworld'
  ])
})

test('a bare-host query has an empty payload field, not a missing one', () => {
  const fields = dnsQuestionFields({ qName: 'stellar-nebula-t0.oob.altperfect.com', qType: 'A', payloadName: '' })
  assert.equal(fields.length, 3)
  assert.equal(fields[2].value, '')
})

test('no query means no fields', () => {
  assert.deepEqual(dnsQuestionFields(null), [])
})

test('a hex label decodes to text', () => {
  assert.deepEqual(decodeDNSPayload('68656c6c6f'), [{ encoding: 'hex', value: 'hello' }])
})

test('a base32 label decodes to text', () => {
  // base32 only carries uppercase, which is what the operator would see.
  assert.deepEqual(decodeDNSPayload('JBSWY3DP'), [{ encoding: 'base32', value: 'Hello' }])
})

test('a base36 label decodes to text', () => {
  // The five bytes of "hello" read as one integer, written in base36.
  const label = BigInt('0x68656c6c6f').toString(36)
  assert.deepEqual(decodeDNSPayload(label), [{ encoding: 'base36', value: 'hello' }])
})

test('a base64url label decodes to text', () => {
  assert.deepEqual(decodeDNSPayload('aGVsbG8'), [{ encoding: 'base64url', value: 'hello' }])
})

test('a label that decodes to control bytes is not offered', () => {
  assert.deepEqual(decodeDNSPayload('000102'), [])
})

test('an ordinary word decodes to nothing', () => {
  assert.deepEqual(decodeDNSPayload('helloworld'), [])
})

test('an empty label has no decodings', () => {
  assert.deepEqual(decodeDNSPayload(''), [])
})

test('without a zone the channel name marks where the payload ends', () => {
  assert.deepEqual(splitDNSName('abc.nebula-zenith-fc.oob.altperfect.com.', 'nebula-zenith-fc', ''), {
    payload: 'abc',
    suffix: '.nebula-zenith-fc.oob.altperfect.com',
    name: 'abc.nebula-zenith-fc.oob.altperfect.com'
  })
})

test('a name that never mentions the channel is all payload', () => {
  assert.deepEqual(splitDNSName('example.com', 'nebula-zenith-fc', ''), {
    payload: 'example.com',
    suffix: '',
    name: 'example.com'
  })
})

test('nothing to split stays nothing', () => {
  assert.deepEqual(splitDNSName('', '', ''), { payload: '', suffix: '', name: '' })
})

test('a name that starts with the marker is treated as all payload', () => {
  // An empty payload means the channel itself, so a leading dot is not one.
  assert.deepEqual(splitDNSName('.nebula-zenith-fc.oob.altperfect.com', 'nebula-zenith-fc', ''), {
    payload: '.nebula-zenith-fc.oob.altperfect.com',
    suffix: '',
    name: '.nebula-zenith-fc.oob.altperfect.com'
  })
})

test('a decoding that contains a zero byte is not offered', () => {
  // "a\0b" encodes to these bytes; a nul byte means the label is binary, not text.
  assert.deepEqual(decodeDNSPayload('610062'), [])
})

test('without a slug there is nothing to cut at', () => {
  assert.deepEqual(splitDNSName('demo.example.com', '', 'oob.altperfect.com'), {
    payload: 'demo.example.com',
    suffix: '',
    name: 'demo.example.com'
  })
})
