import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  durationIn,
  isBlankRule,
  isRedirectStatus,
  newResponseRule,
  joinDuration,
  responseRuleFromApi,
  responseRuleToApi,
  ruleMeta,
  ruleSummary,
  shortContentType,
  splitDuration,
  unitFactor
} from './responseRules.js'

test('a rule reads as one sentence, whatever it matches on', () => {
  assert.equal(ruleSummary({ field: 'path', mode: 'contains', value: '/admin' }), 'when Path contains /admin')
  assert.equal(ruleSummary({ field: 'method', mode: 'equals', value: 'POST' }), 'when Method equals POST')
  assert.equal(
    ruleSummary({ field: 'header', name: 'User-Agent', mode: 'regex', value: '(?i)sqlmap|nikto' }),
    'when User-Agent matches (?i)sqlmap|nikto'
  )
})

test('a rule that names no header still reads as a sentence', () => {
  assert.equal(ruleSummary({ field: 'header', mode: 'regex', value: 'curl' }), 'when Header matches curl')
})

test('an unfinished rule reads as a sentence with its value missing', () => {
  assert.equal(ruleSummary({ field: 'body', mode: 'contains', value: '   ' }), 'when Body contains …')
  assert.equal(ruleSummary({ field: 'body', mode: 'contains' }), 'when Body contains …')
})

test('a rule with an unknown field or mode falls back rather than reading wrong', () => {
  assert.equal(ruleSummary({ field: 'cookie', mode: 'contains', value: 'x' }), 'when Match contains x')
  assert.equal(ruleSummary({ field: 'path', mode: 'glob', value: 'x' }), 'when Path matches x')
})

test('the collapsed row shows the type without its charset', () => {
  assert.equal(shortContentType('text/html; charset=utf-8'), 'text/html')
  assert.equal(shortContentType('application/json'), 'application/json')
  assert.equal(shortContentType(''), 'text/plain')
  assert.equal(ruleMeta({ status: 404, type: 'text/html; charset=utf-8' }), '404 · text/html')
  assert.equal(ruleMeta({}), '200 · text/plain')
})

test('a stored wait reads back in the largest unit that divides it', () => {
  assert.deepEqual(splitDuration(0), { value: 0, unit: 'ms' })
  assert.deepEqual(splitDuration(500), { value: 500, unit: 'ms' })
  assert.deepEqual(splitDuration(2000), { value: 2, unit: 's' })
  assert.deepEqual(splitDuration(1500), { value: 1500, unit: 'ms' })
})

test('a wait field and its unit mean milliseconds', () => {
  assert.equal(joinDuration(2, 's'), 2000)
  assert.equal(joinDuration('500', 'ms'), 500)
  assert.equal(joinDuration(0, 's'), 0)
  assert.equal(joinDuration(-1, 's'), 0)
  assert.equal(joinDuration('', 'ms'), 0)
  assert.equal(joinDuration('abc', 'ms'), 0)
  assert.equal(unitFactor('s'), 1000)
  assert.equal(unitFactor('ms'), 1)
  assert.equal(unitFactor('minutes'), 1)
})

test('a wait shows the same duration in whichever unit is on screen', () => {
  assert.equal(durationIn(2000, 's'), 2)
  assert.equal(durationIn(2000, 'ms'), 2000)
  assert.equal(durationIn(500, 's'), 0.5)
  assert.equal(durationIn(undefined, 'ms'), 0)
})

test('a rule survives the round trip to the API and back', () => {
  const rule = {
    field: 'header',
    name: ' User-Agent ',
    mode: 'regex',
    value: '(?i)sqlmap',
    status: 403,
    type: 'text/plain; charset=utf-8',
    body: 'scanner'
  }
  const sent = responseRuleToApi(rule)
  assert.deepEqual(sent, {
    field: 'header',
    name: 'User-Agent',
    mode: 'regex',
    value: '(?i)sqlmap',
    status: 403,
    contentType: 'text/plain; charset=utf-8',
    body: 'scanner',
    location: ''
  })
  assert.deepEqual(responseRuleFromApi(sent), {
    field: 'header',
    name: 'User-Agent',
    mode: 'regex',
    value: '(?i)sqlmap',
    status: 403,
    type: 'text/plain; charset=utf-8',
    body: 'scanner',
    location: ''
  })
})

test('a header name is only sent for a rule that matches a header', () => {
  assert.equal(responseRuleToApi({ field: 'path', name: 'stale', mode: 'contains', value: '/x' }).name, '')
})

test('a rule from the API with fields this build does not know is still usable', () => {
  const rule = responseRuleFromApi({ field: 'cookie', mode: 'glob', value: '/x' })
  assert.equal(rule.field, 'path')
  assert.equal(rule.mode, 'contains')
  assert.equal(rule.status, 200)
  assert.equal(rule.type, 'text/plain; charset=utf-8')
})

// A 3xx rule is a redirect, and a redirect is its destination: the location is
// carried to the API and read back, or the rule would be saved pointing nowhere.
test('a redirect rule keeps the location it was given', () => {
  const saved = responseRuleToApi({
    field: 'path', name: '', mode: 'equals', value: '/go',
    status: 302, type: 'text/plain', body: '', location: '  https://example.com/next  '
  })
  assert.equal(saved.location, 'https://example.com/next')
  assert.equal(responseRuleFromApi(saved).location, 'https://example.com/next')
})

test('a rule that is not a redirect drops the location it was left with', () => {
  const saved = responseRuleToApi({
    field: 'path', name: '', mode: 'equals', value: '/go',
    status: 200, type: 'text/plain', body: '', location: 'https://example.com/next'
  })
  assert.equal(saved.location, '')
})

test('3xx is the range that redirects', () => {
  assert.equal(isRedirectStatus(302), true)
  assert.equal(isRedirectStatus(399), true)
  assert.equal(isRedirectStatus(200), false)
  assert.equal(isRedirectStatus(404), false)
  assert.equal(isRedirectStatus(''), false)
})

test('a new rule starts without a location', () => {
  assert.equal(newResponseRule().location, '')
})

test('a rule with no match value is a row left blank', () => {
  assert.equal(isBlankRule({ value: '   ' }), true)
  assert.equal(isBlankRule({}), true)
  assert.equal(isBlankRule({ value: '/admin' }), false)
})
