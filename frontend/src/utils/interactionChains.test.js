import test from 'node:test'
import assert from 'node:assert/strict'
import { buildChains, chainFor, chainRuns, interactionChainsEnabled, CHAIN_WINDOW_MS } from './interactionChains.js'

// One address, two lookups and the request that carries what they named: the
// three events are one interaction, so they read as one chain.
const at = (seconds) => new Date(Date.UTC(2026, 11, 13, 18, 0, seconds)).toISOString()

function feed() {
  return [
    { id: 'dns-1', protocol: 'dns', remoteIp: '203.0.113.7', createdAt: at(10) },
    { id: 'dns-2', protocol: 'dns', remoteIp: '203.0.113.7', createdAt: at(12) },
    { id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(14) }
  ]
}

test('events from one address inside the window form one chain, oldest first', () => {
  const chains = buildChains(feed())
  assert.equal(chains.length, 1)
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-1', 'dns-2', 'http-1'])
})

// The rail hands rows over newest first, so reading them as a chain means
// putting them back in the order they happened.
test('a newest-first feed still reads oldest first', () => {
  const chains = buildChains(feed().reverse())
  assert.equal(chains.length, 1)
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-1', 'dns-2', 'http-1'])
})

test('a lone event is not a chain', () => {
  const chains = buildChains([{ id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(10) }])
  assert.deepEqual(chains, [])
})

test('a later event from the same address starts a new chain', () => {
  const late = { id: 'http-9', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(700) }
  const chains = buildChains([...feed(), late])
  assert.equal(chains.length, 1, 'the late event is alone, so it is not a chain')
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-1', 'dns-2', 'http-1'])
})

test('two chains can sit in one feed, each from its own address', () => {
  const other = [
    { id: 'a-1', protocol: 'dns', remoteIp: '198.51.100.9', createdAt: at(20) },
    { id: 'a-2', protocol: 'dns', remoteIp: '198.51.100.9', createdAt: at(21) },
    { id: 'a-3', protocol: 'http', remoteIp: '198.51.100.9', createdAt: at(23) }
  ]
  const chains = buildChains([...feed(), ...other])
  assert.equal(chains.length, 2)
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-1', 'dns-2', 'http-1'])
  assert.deepEqual(chains[1].map((item) => item.id), ['a-1', 'a-2', 'a-3'])
})

test('a gap wider than the window breaks the chain', () => {
  const window = 60_000
  const chains = buildChains([
    { id: 'a', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(0) },
    { id: 'b', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(30) },
    { id: 'c', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(91) }
  ], { windowMs: window })
  assert.deepEqual(chains.map((chain) => chain.map((item) => item.id)), [['a', 'b']])
})

// The window includes its own edge: an event one window later is still the
// same visit, not the start of a new one.
test('an event exactly one window later continues the chain', () => {
  const chains = buildChains([
    { id: 'a', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(0) },
    { id: 'b', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(60) }
  ], { windowMs: 60_000 })
  assert.deepEqual(chains.map((chain) => chain.map((item) => item.id)), [['a', 'b']])
})

test('the window is measured from the previous event, so a slow drip still chains', () => {
  const chains = buildChains([
    { id: 'a', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(0) },
    { id: 'b', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(50) },
    { id: 'c', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(100) }
  ], { windowMs: 60_000 })
  assert.equal(chains.length, 1)
  assert.deepEqual(chains[0].map((item) => item.id), ['a', 'b', 'c'])
})

test('an event with no address is never chained', () => {
  const chains = buildChains([
    { id: 'x', protocol: 'http', remoteIp: '', createdAt: at(10) },
    { id: 'y', protocol: 'http', remoteIp: '', createdAt: at(11) }
  ])
  assert.deepEqual(chains, [])
})

test('an event with no timestamp is never chained', () => {
  const chains = buildChains([
    { id: 'x', protocol: 'http', remoteIp: '203.0.113.7', createdAt: '' },
    { id: 'y', protocol: 'http', remoteIp: '203.0.113.7', createdAt: '' }
  ])
  assert.deepEqual(chains, [])
})

// A feed can hold a hole while a page is loading; a missing row is skipped, not
// a crash.
test('a missing row is skipped', () => {
  assert.deepEqual(buildChains([null, undefined]), [])
})

test('chains stay off until a webhook turns them on', () => {
  assert.equal(interactionChainsEnabled(undefined, 'hook'), false)
  assert.equal(interactionChainsEnabled({}, 'hook'), false)
  assert.equal(interactionChainsEnabled({ hook: false }, 'hook'), false)
  assert.equal(interactionChainsEnabled({ hook: true }, 'other'), false)
  assert.equal(interactionChainsEnabled({ hook: true }, 'hook'), true)
})

test('chainFor returns the chain holding the named event, and nothing for a stranger', () => {
  const items = feed()
  assert.deepEqual(chainFor(items, 'dns-2').map((item) => item.id), ['dns-1', 'dns-2', 'http-1'])
  assert.deepEqual(chainFor(items, 'nope'), [])
  assert.deepEqual(chainFor(items, ''), [])
})

// The rail draws one line per run of rows, so what it needs is the runs
// themselves, in order, and nothing about single rows.
test('chainRuns gives the rail one run of row ids per chain', () => {
  const runs = chainRuns(feed())
  assert.deepEqual(runs, [['dns-1', 'dns-2', 'http-1']])
})

test('a row on its own is not a run, so it draws no line', () => {
  assert.deepEqual(chainRuns([{ id: 'solo', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(1) }]), [])
  assert.deepEqual(chainRuns([]), [])
})

test('the default window is two minutes', () => {
  assert.equal(CHAIN_WINDOW_MS, 120_000)
})

// A lookup comes from the browser's resolver, the call from the browser itself,
// so the two addresses differ. They are still one interaction: the lookup named
// the host that was about to call back.
test('a lookup and the call it announced are one chain, across addresses', () => {
  const chains = buildChains([
    { id: 'dns-1', protocol: 'dns', remoteIp: '1.1.1.1', createdAt: at(10) },
    { id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(12) }
  ])
  assert.equal(chains.length, 1)
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-1', 'http-1'])
})

test('the whole visit is one chain: every lookup and every call in it', () => {
  const chains = buildChains([
    { id: 'dns-a', protocol: 'dns', remoteIp: '1.1.1.1', createdAt: at(10) },
    { id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(11) },
    { id: 'dns-aaaa', protocol: 'dns', remoteIp: '1.1.1.1', createdAt: at(12) },
    { id: 'http-2', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(13) }
  ])
  assert.equal(chains.length, 1)
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-a', 'http-1', 'dns-aaaa', 'http-2'])
})

test('a call exactly one lookup window after the lookup still joins it', () => {
  const chains = buildChains([
    { id: 'dns-1', protocol: 'dns', remoteIp: '1.1.1.1', createdAt: at(10) },
    { id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(20) }
  ], { lookupWindowMs: 10_000 })
  assert.deepEqual(chains.map((chain) => chain.map((item) => item.id)), [['dns-1', 'http-1']])
})

test('a call long after the lookup is not the call it announced', () => {
  const chains = buildChains([
    { id: 'dns-1', protocol: 'dns', remoteIp: '1.1.1.1', createdAt: at(10) },
    { id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(40) }
  ], { lookupWindowMs: 10_000 })
  assert.deepEqual(chains, [])
})

test('two visits keep their own chains', () => {
  const chains = buildChains([
    { id: 'dns-a', protocol: 'dns', remoteIp: '1.1.1.1', createdAt: at(10) },
    { id: 'http-1', protocol: 'http', remoteIp: '203.0.113.7', createdAt: at(11) },
    { id: 'dns-b', protocol: 'dns', remoteIp: '9.9.9.9', createdAt: at(60) },
    { id: 'http-2', protocol: 'http', remoteIp: '198.51.100.9', createdAt: at(61) }
  ])
  assert.equal(chains.length, 2)
  assert.deepEqual(chains[0].map((item) => item.id), ['dns-a', 'http-1'])
  assert.deepEqual(chains[1].map((item) => item.id), ['dns-b', 'http-2'])
})

