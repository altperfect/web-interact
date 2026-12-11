const CACHE_PREFIX = 'client-info:'

export const CLIENT_CACHE_TTL_MS = 24 * 60 * 60 * 1000

export const CLIENT_PROVIDERS = [
  { name: 'ipwho.is', url: (ip) => `https://ipwho.is/${encodeURIComponent(ip)}` },
  { name: 'ipinfo.io', url: (ip) => `https://ipinfo.io/${encodeURIComponent(ip)}/json` }
]

const REGION_CODE = /^[A-Z]{2}$/
const ASN_ORG = /^(AS\d+)\s*(.*)$/

export function flagEmoji(countryCode) {
  const code = (countryCode || '').toUpperCase()
  if (!REGION_CODE.test(code)) return ''
  return String.fromCodePoint(...[...code].map((letter) => 0x1f1e6 + letter.charCodeAt(0) - 65))
}

export function countryName(countryCode) {
  const code = (countryCode || '').toUpperCase()
  if (!REGION_CODE.test(code)) return ''
  try {
    return new Intl.DisplayNames(['en'], { type: 'region' }).of(code) || code
  } catch {
    return code
  }
}

function fromIpWhois(payload) {
  const connection = payload.connection ?? {}
  const asn = Number.isFinite(connection.asn) ? `AS${connection.asn}` : ''
  return {
    flag: payload.flag?.emoji || flagEmoji(payload.country_code),
    country: payload.country || countryName(payload.country_code),
    countryCode: payload.country_code || '',
    city: payload.city || '',
    asn,
    company: connection.org || connection.isp || ''
  }
}

function fromIpInfo(payload) {
  const [asn = '', company = ''] = String(payload.org || '').match(ASN_ORG)?.slice(1) || []
  const countryCode = String(payload.country || '').toUpperCase()
  return {
    flag: flagEmoji(countryCode),
    country: countryName(countryCode),
    countryCode,
    city: payload.city || '',
    asn,
    company
  }
}

export function parseClientInfo(payload) {
  if (!payload || typeof payload !== 'object' || payload.success === false) return null

  let info = null
  if (payload.success === true) info = fromIpWhois(payload)
  else if (typeof payload.country === 'string' && typeof payload.org === 'string') info = fromIpInfo(payload)

  if (!info) return null
  if (!info.country && !info.asn) return null
  return info
}

export function locationLabel(info) {
  if (!info) return ''
  return [info.city, info.countryCode || info.country].filter(Boolean).join(', ')
}

function isPrivateIpv4([a, b]) {
  if (a === 10 || a === 127 || a === 0) return true
  if (a === 172 && b >= 16 && b <= 31) return true
  if (a === 192 && b === 168) return true
  if (a === 169 && b === 254) return true
  return a === 100 && b >= 64 && b <= 127
}

export function isPrivateAddress(ip) {
  const value = String(ip ?? '').trim().toLowerCase()
  if (!value) return false
  if (value.startsWith('::ffff:')) return isPrivateAddress(value.slice(7))
  if (value.includes(':')) {
    if (value === '::' || value === '::1') return true
    return ['fc', 'fd', 'fe80', 'fec0'].some((prefix) => value.startsWith(prefix))
  }
  const parts = value.split('.')
  if (parts.length !== 4 || !parts.every((part) => /^\d{1,3}$/.test(part))) return false
  const octets = parts.map(Number)
  if (octets.some((octet) => octet > 255)) return false
  return isPrivateIpv4(octets)
}

export function localClientInfo() {
  return { flag: '', country: 'Local address', countryCode: '', city: '', asn: '', company: '', local: true }
}

export function readCachedClientInfo(storage, ip, now = Date.now()) {
  if (!storage || !ip) return null
  try {
    const raw = storage.getItem(`${CACHE_PREFIX}${ip}`)
    if (!raw) return null
    const entry = JSON.parse(raw)
    const savedAt = entry?.savedAt
    if (typeof savedAt !== 'number' || now - savedAt > CLIENT_CACHE_TTL_MS) return null
    return entry.info ?? null
  } catch {
    return null
  }
}

export function writeCachedClientInfo(storage, ip, info, now = Date.now()) {
  if (!storage || !ip || !info) return
  try {
    storage.setItem(`${CACHE_PREFIX}${ip}`, JSON.stringify({ savedAt: now, info }))
  } catch {
    // A full or unavailable store is not a reason to lose the view.
  }
}
