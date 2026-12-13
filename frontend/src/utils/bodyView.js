// Which readable form a body deserves. The whole request and each part of a
// multipart body ask this one question, so the answer lives here once.

export function isJSONContent(contentType, trimmed) {
  const type = contentType.toLowerCase()
  return type.includes('/json') || type.includes('+json') || trimmed.startsWith('{') || trimmed.startsWith('[')
}

export function isHTMLContent(contentType, trimmed) {
  const type = contentType.toLowerCase()
  return type.includes('text/html') || /^<!doctype\s+html/i.test(trimmed) || /^<html[\s>]/i.test(trimmed)
}

export function isXMLContent(contentType, trimmed) {
  const type = contentType.toLowerCase()
  return type.includes('/xml') || type.includes('+xml') || /^<\?xml[\s>]/i.test(trimmed)
}

// bodyFormat returns 'json', 'html', 'xml' or '' for a body whose content type
// and first characters say nothing readable. The order is the preference:
// application/xhtml+xml is HTML only if it does not look like JSON first.
export function bodyFormat(contentType, text) {
  const trimmed = (text || '').trim()
  if (isJSONContent(contentType, trimmed)) return 'json'
  if (isHTMLContent(contentType, trimmed)) return 'html'
  if (isXMLContent(contentType, trimmed)) return 'xml'
  return ''
}
