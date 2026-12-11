import test from 'node:test'
import assert from 'node:assert/strict'

import {
  CLIENT_CACHE_TTL_MS,
  CLIENT_PROVIDERS,
  countryName,
  flagEmoji,
  isPrivateAddress,
  localClientInfo,
  locationLabel,
  parseClientInfo,
  readCachedClientInfo,
  writeCachedClientInfo
} from './clientInfo.js'

const WHOIS_PAYLOAD = {
  ip: '81.19.83.232',
  success: true,
  type: 'IPv4',
  country: 'Russian Federation',
  country_code: 'RU',
  city: 'Moscow',
  flag: { img: 'https://cdn.ipwhois.io/flags/ru.svg', emoji: '\u{1F1F7}\u{1F1FA}', emoji_unicode: 'U+1F1F7 U+1F1FA' },
  connection: { asn: 24638, org: 'Rambler Internet Holding LLC', isp: 'Rambler Internet Holding LLC', domain: 'rambler.ru' }
}

const IPINFO_PAYLOAD = {
  ip: '81.19.83.232',
  hostname: 'nsr.nat.ramtel.ru',
  city: 'Moscow',
  region: 'Moscow',
  country: 'RU',
  loc: '55.7520,37.6178',
  org: 'AS24638 Rambler Internet Holding LLC',
  postal: '101000',
  timezone: 'Europe/Moscow'
}

function memoryStorage() {
  const map = new Map()
  return {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value))
  }
}

test('parses an ipwho.is payload into what the header shows', () => {
  const info = parseClientInfo(WHOIS_PAYLOAD)
  assert.equal(info.country, 'Russian Federation')
  assert.equal(info.countryCode, 'RU')
  assert.equal(info.city, 'Moscow')
  assert.equal(info.flag, '\u{1F1F7}\u{1F1FA}')
  assert.equal(info.asn, 'AS24638')
  assert.equal(info.company, 'Rambler Internet Holding LLC')
})

test('parses an ipinfo.io payload without a success flag', () => {
  const info = parseClientInfo(IPINFO_PAYLOAD)
  assert.equal(info.countryCode, 'RU')
  assert.equal(info.country, 'Russia')
  assert.equal(info.city, 'Moscow')
  assert.equal(info.flag, '\u{1F1F7}\u{1F1FA}')
  assert.equal(info.asn, 'AS24638')
  assert.equal(info.company, 'Rambler Internet Holding LLC')
})

test('the country code becomes a regional-indicator flag', () => {
  assert.equal(flagEmoji('RU'), '\u{1F1F7}\u{1F1FA}')
  assert.equal(flagEmoji('rs'), '\u{1F1F7}\u{1F1F8}')
  assert.equal(flagEmoji(''), '')
  assert.equal(flagEmoji('RUS'), '')
})

test('the country code becomes a readable country name', () => {
  assert.equal(countryName('RU'), 'Russia')
  assert.equal(countryName('RS'), 'Serbia')
  assert.equal(countryName(''), '')
})

test('returns null when the lookup reports a failure', () => {
  assert.equal(parseClientInfo({ success: false, message: 'Rate limit exceeded' }), null)
})

test('returns null when the payload is missing, not an object, or unknown', () => {
  assert.equal(parseClientInfo(null), null)
  assert.equal(parseClientInfo(undefined), null)
  assert.equal(parseClientInfo('nope'), null)
  assert.equal(parseClientInfo({ ip: '81.19.83.232' }), null)
})

test('keeps whatever the provider knows when fields are absent', () => {
  const info = parseClientInfo({ success: true, country: 'Serbia', country_code: 'RS' })
  assert.equal(info.city, '')
  assert.equal(info.asn, '')
  assert.equal(info.company, '')
  assert.equal(info.flag, flagEmoji('RS'))
})

test('returns null when the provider knows neither country nor ASN', () => {
  assert.equal(parseClientInfo({ success: true }), null)
  assert.equal(parseClientInfo({ country: '', org: '' }), null)
})

test('location reads city and country code on one line', () => {
  assert.equal(locationLabel(parseClientInfo(WHOIS_PAYLOAD)), 'Moscow, RU')
  assert.equal(locationLabel(parseClientInfo(IPINFO_PAYLOAD)), 'Moscow, RU')
})

test('location falls back to the country code alone when the city is unknown', () => {
  assert.equal(locationLabel(parseClientInfo({ success: true, country: 'Serbia', country_code: 'RS' })), 'RS')
})

test('location is empty when there is no info', () => {
  assert.equal(locationLabel(null), '')
})

test('every provider builds an encoded lookup url', () => {
  assert.equal(CLIENT_PROVIDERS[0].url('81.19.83.232'), 'https://ipwho.is/81.19.83.232')
  assert.equal(CLIENT_PROVIDERS[1].url('81.19.83.232'), 'https://ipinfo.io/81.19.83.232/json')
  assert.equal(CLIENT_PROVIDERS[0].url('2001:db8::1'), 'https://ipwho.is/2001%3Adb8%3A%3A1')
})

test('cached info survives a write and a read', () => {
  const storage = memoryStorage()
  const info = parseClientInfo(WHOIS_PAYLOAD)
  writeCachedClientInfo(storage, '81.19.83.232', info, 1_000)
  assert.deepEqual(readCachedClientInfo(storage, '81.19.83.232', 2_000), info)
})

test('cached info expires after its lifetime', () => {
  const storage = memoryStorage()
  writeCachedClientInfo(storage, '81.19.83.232', parseClientInfo(WHOIS_PAYLOAD), 1_000)
  assert.equal(readCachedClientInfo(storage, '81.19.83.232', 1_000 + CLIENT_CACHE_TTL_MS + 1), null)
})

test('a corrupt cache entry is treated as a miss', () => {
  const storage = memoryStorage()
  storage.setItem('client-info:81.19.83.232', '{not json')
  assert.equal(readCachedClientInfo(storage, '81.19.83.232'), null)
})

test('a missing storage or address is treated as a miss', () => {
  assert.equal(readCachedClientInfo(null, '81.19.83.232'), null)
  assert.equal(readCachedClientInfo(memoryStorage(), ''), null)
})

test('loopback, private, link-local and unique-local addresses are recognised', () => {
  for (const ip of ['127.0.0.1', '10.1.2.3', '172.16.0.9', '192.168.1.5', '169.254.1.1', '::1', 'fd00::1', 'fe80::1']) {
    assert.equal(isPrivateAddress(ip), true, ip)
  }
})

test('public addresses and junk are not treated as private', () => {
  for (const ip of ['81.19.83.232', '8.8.8.8', '2a00:1450:4001::1', '', 'not-an-ip', null]) {
    assert.equal(isPrivateAddress(ip), false, String(ip))
  }
})

test('a local address explains itself instead of pretending to have a location', () => {
  const info = localClientInfo()
  assert.equal(info.country, 'Local address')
  assert.equal(info.local, true)
  assert.equal(locationLabel(info), 'Local address')
  const parsed = parseClientInfo({ ip: '127.0.0.1', bogon: true })
  assert.equal(parsed, null)
})
