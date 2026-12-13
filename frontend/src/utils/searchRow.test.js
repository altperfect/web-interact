import test from 'node:test'
import assert from 'node:assert/strict'

import { formatClientNetwork, formatSearchResultTarget, searchResultRow } from './formatters.js'

// One box searches both feeds. A name that only ever reached us over DNS has to
// render a result row like any HTTP hit, or the operator searches, sees an
// empty list, and concludes capture is broken.
test('a dns hit renders the queried name and the record type', () => {
  const row = searchResultRow({
    webhookSlug: 'solar-planet-ep',
    webhookName: 'solar-planet-ep',
    protocol: 'dns',
    dnsQuery: {
      publicId: 'INnQyOOrdsH00lKD6LJ3f3ecIH67vOZ7',
      qName: 'dns-needle.solar-planet-ep.oob.altperfect.com',
      qType: 'A',
      remoteIp: '198.51.100.9',
      createdAt: '2026-12-13T00:14:55.795727Z'
    }
  })

  assert.equal(row.isDns, true)
  assert.equal(row.method, 'A')
  assert.equal(row.target, 'dns-needle.solar-planet-ep.oob.altperfect.com')
  assert.equal(row.remoteIp, '198.51.100.9')
  assert.equal(row.time, '2026-12-13T00:14:55.795727Z')
  assert.equal(row.key, 'solar-planet-ep:INnQyOOrdsH00lKD6LJ3f3ecIH67vOZ7')
})

// The HTTP rows keep the shape they had: the /at/<slug> prefix never reaches
// the operator.
test('an http hit keeps the request path without the webhook prefix', () => {
  const row = searchResultRow({
    webhookSlug: 'solar-planet-ep',
    webhookName: 'solar-planet-ep',
    protocol: 'http',
    request: {
      id: 'urbLia4eFrdqWtaMhQfuAKX2zglougyY',
      method: 'POST',
      path: '/at/solar-planet-ep/admin/login',
      target: '/at/solar-planet-ep/admin/login',
      remoteIp: '127.0.0.1',
      createdAt: '2026-12-13T00:10:00.000000Z'
    }
  })

  assert.equal(row.isDns, false)
  assert.equal(row.method, 'POST')
  assert.equal(row.target, '/admin/login')
  assert.equal(row.remoteIp, '127.0.0.1')
  assert.equal(row.key, 'solar-planet-ep:urbLia4eFrdqWtaMhQfuAKX2zglougyY')
})

// A row is built from whatever the hit carries; a half-filled payload must not
// throw inside the results list.
test('a row tolerates a hit with nothing in it', () => {
  // target falls back to '/' exactly as an HTTP row with no path does.
  assert.deepEqual(searchResultRow(undefined), {
    key: ':',
    isDns: false,
    method: '',
    target: '/',
    time: '',
    remoteIp: '',
    network: ''
  })

  // protocol says dns but the payload is missing: the row stays blank, and the
  // operator sees no half-rendered HTTP row either.
  const orphan = searchResultRow({ webhookSlug: 'w', protocol: 'dns' })
  assert.equal(orphan.isDns, true)
  assert.equal(orphan.method, '')
  assert.equal(orphan.target, '')
  assert.equal(orphan.key, 'w:')
})

// The target formatter reads the request half only; the DNS half is shaped in
// searchResultRow, so a dns-only payload formats to nothing here.
test('formatSearchResultTarget only reads the request half', () => {
  assert.equal(formatSearchResultTarget({ request: { path: '/at/slug/deep/path' }, webhookSlug: 'slug' }), '/deep/path')
  assert.equal(formatSearchResultTarget({ request: { path: '/at/slug' }, webhookSlug: 'slug' }), '/')
  assert.equal(formatSearchResultTarget({ protocol: 'dns', dnsQuery: { qName: 'x.oob.test' } }), '/')
})

// The network a caller came from is written after the capture has been
// answered, so a row shows the address alone until the lookup has named one.
test('a row shows the network a caller came from once it is known', () => {
  const row = searchResultRow({
    webhookSlug: 'w',
    protocol: 'http',
    request: {
      id: 'x',
      method: 'GET',
      path: '/at/w/one',
      target: '/at/w/one',
      remoteIp: '203.0.113.7',
      clientOrg: 'Cloudflare, Inc.',
      clientAsn: 'AS13335'
    }
  })
  assert.equal(row.network, 'AS13335 Cloudflare, Inc.')

  const unresolved = searchResultRow({
    webhookSlug: 'w',
    protocol: 'http',
    request: { id: 'y', remoteIp: '203.0.113.7' }
  })
  assert.equal(unresolved.network, '', 'a row with no recorded network claimed one')
})

test('a network with only one half reads as that half', () => {
  assert.equal(formatClientNetwork({ clientAsn: 'AS13335' }), 'AS13335')
  assert.equal(formatClientNetwork({ clientOrg: 'Cloudflare, Inc.' }), 'Cloudflare, Inc.')
  assert.equal(formatClientNetwork({}), '')
  assert.equal(formatClientNetwork(undefined), '')
})
