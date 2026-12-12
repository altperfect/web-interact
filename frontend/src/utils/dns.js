// Helpers for DNS interactions in the console.
//
// DNS payloads are whatever the operator encoded into the leftmost label, so
// the console offers a few decodings instead of guessing: hex, base32, base36
// and base64url, each shown only when it yields printable ASCII.

const PRINTABLE = /^[\x20-\x7e\n\t]+$/

function printable(bytes) {
  if (!bytes.length) return ''
  let out = ''
  for (const byte of bytes) {
    if (byte === 0) return ''
    out += String.fromCharCode(byte)
  }
  return PRINTABLE.test(out) ? out : ''
}

function decodeHex(label) {
  if (!/^[0-9a-f]+$/i.test(label) || label.length % 2 !== 0) return ''
  const bytes = []
  for (let i = 0; i < label.length; i += 2) bytes.push(parseInt(label.slice(i, i + 2), 16))
  return printable(bytes)
}

function decodeBase32(label) {
  if (!/^[a-z2-7]+$/i.test(label)) return ''
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = 0
  let value = 0
  const bytes = []
  for (const char of label.toUpperCase()) {
    const index = alphabet.indexOf(char)
    if (index < 0) return ''
    value = (value << 5) | index
    bits += 5
    if (bits >= 8) {
      bytes.push((value >>> (bits - 8)) & 0xff)
      bits -= 8
    }
  }
  return printable(bytes)
}

function decodeBase36(label) {
  if (!/^[0-9a-z]+$/i.test(label)) return ''
  let n = 0n
  for (const char of label.toLowerCase()) n = n * 36n + BigInt(parseInt(char, 36))
  const bytes = []
  while (n > 0n) {
    bytes.unshift(Number(n & 0xffn))
    n >>= 8n
  }
  return printable(bytes)
}

function decodeBase64Url(label) {
  if (!/^[A-Za-z0-9_-]+$/.test(label) || label.length % 4 === 1) return ''
  try {
    const padded = label.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(label.length / 4) * 4, '=')
    const binary = atob(padded)
    return printable(Array.from(binary, (char) => char.charCodeAt(0)))
  } catch {
    return ''
  }
}

// Each alphabet is read on its own, so one long function does not have to hold
// four of them at once.
const DECODERS = [
  ['hex', decodeHex],
  ['base32', decodeBase32],
  ['base36', decodeBase36],
  ['base64url', decodeBase64Url]
]

export function decodeDNSPayload(label) {
  if (!label) return []
  const out = []
  for (const [encoding, decode] of DECODERS) {
    const value = decode(label)
    if (value && !out.some((item) => item.value === value)) out.push({ encoding, value })
  }
  return out
}

// dnsRailLabel is what the request list shows for a DNS row: the label the
// operator filled in, or the channel itself when the query hit the bare host.
export function dnsRailLabel(qName, slug, zone) {
  const { payload, suffix } = splitDNSName(qName, slug, zone)
  // The bare capture host is the channel's own name, so it stands for itself.
  if (suffix) return payload || slug
  return (qName || '').replace(/\.$/, '')
}

// dnsQuestionFields is the question of a captured query as rows, so every row
// carries the same shape: a label, a value, and a key for click feedback.
export function dnsQuestionFields(query) {
  if (!query) return []
  return [
    { key: 'name', label: 'name', title: 'Copy query name', value: query.qName || '' },
    { key: 'type', label: 'type', title: 'Copy query type', value: `${query.qType} IN` },
    { key: 'payload', label: 'payload', title: 'Copy payload label', value: query.payloadName || '' }
  ]
}

// dnsAnswerText is the response section of a captured query: the records the
// resolver returned, already carrying their owner name. The question is shown
// by the Question section, so it is not repeated here.
export function dnsAnswerText(query) {
  if (!query) return ''
  if (!query.answer) return ';; NOERROR, no records of this type'
  const ttl = query.ttl ? `${query.ttl} ` : ''
  const lines = [';; ANSWER SECTION:']
  for (const record of query.answer.split('\n')) {
    lines.push(`${query.qName}. ${ttl}IN ${record}`)
  }
  return lines.join('\n')
}

// splitDNSName splits a captured qname into the operator payload and the
// channel suffix, so the list can emphasise the part that carries data.
export function splitDNSName(qName, slug, zone) {
  const name = (qName || '').replace(/\.$/, '')
  const own = slug && zone ? `${slug}.${zone}` : ''
  if (!own) return splitAcrossChannel(name, slug)
  if (name === own) return { payload: '', suffix: `.${own}`, name }
  const suffix = `.${own}`
  if (name.endsWith(suffix)) {
    return { payload: name.slice(0, name.length - suffix.length), suffix, name }
  }
  return splitAcrossChannel(name, slug)
}

// A guest may not know the zone, in which case the channel name alone marks
// where the payload ends.
function splitAcrossChannel(name, slug) {
  const marker = slug ? `.${slug}.` : ''
  const index = marker ? name.indexOf(marker) : -1
  if (index <= 0) return { payload: name, suffix: '', name }
  return { payload: name.slice(0, index), suffix: name.slice(index), name }
}
