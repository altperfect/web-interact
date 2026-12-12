export const DNS_RESPONSE_TYPES = ['A', 'AAAA', 'CNAME', 'TXT', 'NS']

export const DNS_RESPONSE_STRATEGIES = [
  { value: 'all', label: 'All values' },
  { value: 'round-robin', label: 'Round-robin' },
  { value: 'rebind', label: 'Rebind' }
]

export const DNS_TTL_DEFAULT = 60
export const DNS_TTL_MAX = 86400
export const DNS_RESPONSE_LIMIT = 20

// Rebinding alternates addresses for one name, so it only means something
// where a name can hold more than one address.
export function rebindAllowed(type) {
  return type === 'A' || type === 'AAAA'
}

export function strategyAllowed(type, strategy) {
  return strategy === 'all' || rebindAllowed(type)
}

// A stored rule as the card edits it: one value per line, and a key so Vue can
// tell two rows apart after an add or a remove.
export function dnsRowFromRule(rule, key) {
  const r = rule || {}
  return {
    key,
    name: r.name || '*',
    type: String(r.type || 'A').toUpperCase(),
    ttl: r.ttl || DNS_TTL_DEFAULT,
    strategy: r.strategy || 'all',
    values: valueLines(r.values)
  }
}

function valueLines(values) {
  return (values || []).join('\n')
}

export function emptyDNSRow(key) {
  return { key, name: '*', type: 'A', ttl: DNS_TTL_DEFAULT, strategy: 'all', values: '' }
}

export function dnsRowValues(row) {
  return String(row?.values || '')
    .split('\n')
    .map((value) => value.trim())
    .filter(Boolean)
}

// The card edits lines, the API stores a list. A row whose type cannot hold a
// strategy must not send one the server would reject.
export function dnsRulesFromRows(rows) {
  return (rows || []).map((row) => {
    const type = (row.type || 'A').toUpperCase()
    return {
      name: String(row.name || '').trim() || '*',
      type,
      ttl: Number(row.ttl) || DNS_TTL_DEFAULT,
      values: dnsRowValues(row),
      strategy: strategyAllowed(type, row.strategy) ? row.strategy || 'all' : 'all'
    }
  })
}

// A rule the server will refuse, named before the round trip rather than after.
export function dnsRowProblem(row) {
  if (!dnsRowValues(row).length) return 'add at least one value'
  const ttl = Number(row.ttl)
  if (!Number.isFinite(ttl) || ttl < 0 || ttl > DNS_TTL_MAX) return `ttl must be 0 to ${DNS_TTL_MAX}`
  return ''
}
