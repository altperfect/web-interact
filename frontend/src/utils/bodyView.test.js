import { test } from 'node:test'
import assert from 'node:assert/strict'
import { bodyFormat } from './bodyView.js'

test('bodyFormat names the readable form a body deserves', () => {
  const cases = [
    ['application/json', '{"a":1}', 'json'],
    ['application/vnd.api+json', '{"a":1}', 'json'],
    ['text/plain', '{not json}', 'json'],
    ['text/plain', '[1,2]', 'json'],
    ['text/html', '<!doctype html><html></html>', 'html'],
    ['text/plain', '<html><body></body></html>', 'html'],
    ['application/xml', '<?xml version="1.0"?><a/>', 'xml'],
    ['application/atom+xml', '<a/>', 'xml'],
    ['text/plain', 'plain words', ''],
    ['', 'plain words', ''],
    ['application/octet-stream', '\u0000\u0001binary', '']
  ]
  for (const [contentType, text, want] of cases) {
    assert.equal(bodyFormat(contentType, text), want, `${JSON.stringify(contentType)} ${JSON.stringify(text)}`)
  }
})

test('bodyFormat reads a body with no text as plain', () => {
  assert.equal(bodyFormat('text/html', ''), 'html')
  assert.equal(bodyFormat('text/plain', ''), '')
})
