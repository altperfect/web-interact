export function displayWebhookName(webhook) {
  return webhook?.name || webhook?.slug || ''
}

export function selectorWebhookMeta(webhook) {
  const count = webhook?.requestCount || 0
  const countLabel = `${count} ${count === 1 ? 'request' : 'requests'}`
  if (!webhook?.name || webhook.name === webhook.slug) return countLabel
  return `${webhook.slug} · ${countLabel}`
}

export function symbolCount(value) {
  return Array.from(value || '').length
}

export function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max)
}

export function formatTime(value) {
  return new Intl.DateTimeFormat(undefined, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit'
  }).format(new Date(value))
}

// stripCapturePrefix turns the target the server stored (/at/<slug>/deep/path)
// into the path the visitor used. A target that does not carry the capture
// prefix is shown as it is.
function stripCapturePrefix(target, slug) {
  const prefix = `/at/${slug}`
  if (!slug || !target.startsWith(prefix)) return target || '/'
  const rest = target.slice(prefix.length)
  return rest === '' ? '/' : rest
}

export function formatRequestPath(request, slug = '') {
  return stripCapturePrefix(request?.target || '', slug)
}

// searchResultRow shapes one search hit for the results list. A hit is an HTTP
// request or a DNS query, and both show the same fields, so a name found by
// resolving is not a second-class result in a box that searches one feed.
export function searchResultRow(result) {
  return result?.protocol === 'dns' ? dnsSearchResultRow(result) : httpSearchResultRow(result)
}

// rowKey names one hit: the webhook it belongs to and the row id inside it.
function rowKey(result, id) {
  return `${result?.webhookSlug || ''}:${id}`
}

// A dns hit with a missing payload stays blank: the row must not borrow the
// HTTP half and claim an address that did not arrive.
function dnsSearchResultRow(result) {
  const query = result?.dnsQuery || {}
  return {
    key: rowKey(result, query.publicId || ''),
    isDns: true,
    method: query.qType || '',
    target: query.qName || '',
    time: query.createdAt || '',
    remoteIp: query.remoteIp || ''
  }
}

function httpSearchResultRow(result) {
  const request = result?.request || {}
  return {
    key: rowKey(result, request.id || ''),
    isDns: false,
    method: request.method || '',
    target: formatSearchResultTarget(result),
    time: request.createdAt || '',
    remoteIp: request.remoteIp || ''
  }
}

export function formatSearchResultTarget(result) {
  const target = result?.request?.target || result?.request?.path || ''
  return stripCapturePrefix(target, result?.webhookSlug || '')
}

export function formatReadableDate(value) {
  const parts = new Intl.DateTimeFormat(undefined, {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).formatToParts(new Date(value))
  const byType = Object.fromEntries(parts.map((part) => [part.type, part.value]))
  return `${byType.day} ${byType.month} ${byType.year} ${byType.hour}:${byType.minute}:${byType.second}`
}

export function formatBytes(value) {
  if (value < 0) return 'unknown'
  if (value < 1024) return `${value} B`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`
  return `${(value / 1024 / 1024).toFixed(1)} MiB`
}
