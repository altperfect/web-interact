const PAIR_SEPARATOR = /[;&]/

export function parseRequestTarget(target) {
  const value = target || ''
  const separator = value.indexOf('?')
  if (separator === -1) return { path: value, query: '', queryLength: 0 }
  const query = value.slice(separator + 1)
  return { path: value.slice(0, separator), query, queryLength: query.length }
}

function parsePairs(value) {
  const pairs = []
  for (const segment of value.split(PAIR_SEPARATOR)) {
    if (!segment) continue
    const separator = segment.indexOf('=')
    if (separator <= 0) return []
    pairs.push({
      key: segment.slice(0, separator),
      value: segment.slice(separator + 1),
      size: segment.length
    })
  }
  return pairs
}

export function describeQuery(rawQuery) {
  const query = rawQuery || ''
  if (!query) return { kind: 'empty', params: [], query: '' }
  if (!query.includes('=')) return { kind: 'raw', params: [], query }
  const params = []
  for (const [key, value] of new URLSearchParams(query)) {
    if (!key) continue
    params.push({ key, value, size: value.length, nested: parsePairs(value) })
  }
  return { kind: 'params', params, query }
}
