import test from 'node:test'
import assert from 'node:assert/strict'

import {
  DNS_TTL_DEFAULT,
  dnsRowFromRule,
  dnsRowProblem,
  dnsRowValues,
  dnsRulesFromRows,
  emptyDNSRow,
  rebindAllowed,
  strategyAllowed
} from './dnsResponses.js'

test('a value list is split on lines, trimmed and left without blanks', () => {
  assert.deepEqual(dnsRowValues({ values: ' 10.0.0.1 \n\n10.0.0.2\n  ' }), ['10.0.0.1', '10.0.0.2'])
})

test('a missing value list is empty, not a single blank value', () => {
  assert.deepEqual(dnsRowValues({}), [])
  assert.deepEqual(dnsRowValues(null), [])
})

test('a new row is a wildcard A answer with the default ttl', () => {
  const row = { key: 'k1', name: '*', type: 'A', ttl: DNS_TTL_DEFAULT, strategy: 'all', values: '' }
  assert.deepEqual(dnsRowFromRule(undefined, 'k1'), row)
  assert.deepEqual(emptyDNSRow('k1'), row)
})

test('a stored rule loads as one value per line with an upper-case type', () => {
  const row = dnsRowFromRule({ name: 'abc', type: 'txt', ttl: 30, strategy: 'all', values: ['a', 'b'] }, 'k2')
  assert.equal(row.name, 'abc')
  assert.equal(row.type, 'TXT')
  assert.equal(row.ttl, 30)
  assert.equal(row.values, 'a\nb')
})

test('rebind is only offered where a name can hold addresses', () => {
  assert.equal(rebindAllowed('A'), true)
  assert.equal(rebindAllowed('AAAA'), true)
  assert.equal(rebindAllowed('TXT'), false)
  assert.equal(strategyAllowed('TXT', 'rebind'), false)
  assert.equal(strategyAllowed('TXT', 'all'), true)
})

test('rows become the payload the server stores', () => {
  const rules = dnsRulesFromRows([
    { key: 'a', name: 'demo', type: 'a', ttl: '30', strategy: 'round-robin', values: '10.0.0.1\n10.0.0.2' },
    { key: 'b', name: '', type: 'TXT', ttl: 0, strategy: 'rebind', values: 'hello' }
  ])
  assert.deepEqual(rules, [
    { name: 'demo', type: 'A', ttl: 30, values: ['10.0.0.1', '10.0.0.2'], strategy: 'round-robin' },
    { name: '*', type: 'TXT', ttl: DNS_TTL_DEFAULT, values: ['hello'], strategy: 'all' }
  ])
})

test('a strategy the type cannot hold is dropped rather than sent', () => {
  const [rule] = dnsRulesFromRows([{ key: 'a', name: '*', type: 'CNAME', ttl: 60, strategy: 'rebind', values: 'x.example.com' }])
  assert.equal(rule.strategy, 'all')
})

test('an empty card sends an empty set', () => {
  assert.deepEqual(dnsRulesFromRows([]), [])
  assert.deepEqual(dnsRulesFromRows(undefined), [])
})

test('a row without values is named before the request', () => {
  assert.equal(dnsRowProblem({ ttl: 60, values: '  ' }), 'add at least one value')
})

test('a ttl outside the range is named before the request', () => {
  assert.equal(dnsRowProblem({ ttl: 86401, values: 'a' }), 'ttl must be 0 to 86400')
  assert.equal(dnsRowProblem({ ttl: -1, values: 'a' }), 'ttl must be 0 to 86400')
  assert.equal(dnsRowProblem({ ttl: 'x', values: 'a' }), 'ttl must be 0 to 86400')
})

// The edges are the whole point of the check: 0 asks for the server default and
// the maximum is still a legal ttl, so neither may be refused here.
test('both ends of the ttl range are accepted', () => {
  assert.equal(dnsRowProblem({ ttl: 0, values: 'a' }), '')
  assert.equal(dnsRowProblem({ ttl: 86400, values: 'a' }), '')
  assert.equal(dnsRowProblem({ ttl: 1, values: 'a' }), '')
})

test('a complete row has no problem', () => {
  assert.equal(dnsRowProblem({ ttl: 60, values: '10.0.0.1' }), '')
})
