import test from 'node:test'
import assert from 'node:assert/strict'

import { responseGuide, searchPrefixes, stripSearchPrefix, usageGuideForSearch } from './usageGuide.js'

test('each pane has a guide with a title, an intro, and at least three entries', () => {
  for (const pane of ['http', 'dns']) {
    const guide = responseGuide(pane)
    assert.ok(guide.title.length > 0, `${pane} has no title`)
    assert.ok(guide.intro.length > 0, `${pane} has no intro`)
    assert.ok(guide.entries.length >= 3, `${pane} explains too little`)
    for (const entry of guide.entries) {
      assert.ok(entry.term.length > 0, `${pane} has an entry without a term`)
      assert.ok(entry.text.length > 20, `${pane} entry ${entry.term} is too thin`)
      assert.ok(entry.text.endsWith('.'), `${pane} entry ${entry.term} is not a sentence`)
    }
  }
})

test('the dns guide names the wildcard, the ttl, and every strategy', () => {
  const text = responseGuide('dns').entries.map((entry) => `${entry.term} ${entry.text}`).join(' ')
  for (const word of ['*', 'TTL', 'cache', 'Round-robin', 'Rebind']) {
    assert.ok(text.includes(word), `dns guide never mentions ${word}`)
  }
})

test('the dns guide says the capture address answers first when rebinding', () => {
  const entries = responseGuide('dns').entries
  const strategy = entries.find((entry) => entry.term === 'Strategy')
  assert.match(strategy.text, /capture address/, 'rebind never says which address answers first')
  const values = entries.find((entry) => entry.term === 'Values')
  assert.match(values.text, /rebind/i, 'values never says what they mean for rebinding')
})

test('the http guide names the status, the headers, and the body', () => {
  const text = responseGuide('http').entries.map((entry) => `${entry.term} ${entry.text}`).join(' ')
  for (const word of ['Status code', 'headers', 'body']) {
    assert.ok(text.includes(word), `http guide never mentions ${word}`)
  }
})

test('an unknown pane falls back to the http guide instead of rendering nothing', () => {
  assert.equal(responseGuide('nope').title, responseGuide('http').title)
})

test('no guide uses a middot separator or an em dash', () => {
  for (const pane of ['http', 'dns']) {
    const guide = responseGuide(pane)
    const text = [guide.title, guide.intro, ...guide.entries.map((entry) => `${entry.term} ${entry.text}`)].join(' ')
    assert.ok(!text.includes('·'), `${pane} guide uses a middot`)
    assert.ok(!text.includes('—'), `${pane} guide uses an em dash`)
  }
})

// The chips and the guide are two views of one list: a chip that names a filter
// the guide never explains is a promise the console does not keep.
test('every filter chip names a filter the guide explains', () => {
  const terms = usageGuideForSearch().entries.map((entry) => entry.term)
  for (const prefix of searchPrefixes) {
    assert.ok(
      terms.some((term) => term.startsWith(prefix)),
      `${prefix} has no entry in the search guide`
    )
  }
})

test('the search guide is a filter list, not prose about searching', () => {
  const guide = usageGuideForSearch()
  assert.equal(guide.title, undefined, 'the search guide grew a title')
  assert.equal(guide.intro, undefined, 'the search guide grew an intro')
  const text = guide.entries.map((entry) => `${entry.term} ${entry.text}`).join(' ')
  assert.ok(!text.includes('both feeds'), 'the search guide still talks about feeds')
  assert.ok(!text.includes('~'), 'the search guide still explains a tilde')
  assert.ok(!text.includes('·'), 'the search guide uses a middot')
  assert.ok(!text.includes('—'), 'the search guide uses an em dash')
})

test('the search guide names the fields the server reads', () => {
  const terms = usageGuideForSearch().entries.map((entry) => entry.term).join(' ')
  for (const prefix of ['ua:', 'body:', 'ip:', 'type:']) {
    assert.ok(terms.includes(prefix), `the guide never names ${prefix}`)
  }
})

test('a chip narrows what is typed instead of replacing it', () => {
  assert.equal(stripSearchPrefix('sqlmap'), 'sqlmap')
  assert.equal(stripSearchPrefix('ua:sqlmap'), 'sqlmap')
  assert.equal(stripSearchPrefix('UA:Sqlmap/1.7'), 'Sqlmap/1.7')
  assert.equal(stripSearchPrefix('body:'), '')
  assert.equal(stripSearchPrefix('  ip:203.0.113.7  '), '203.0.113.7')
  assert.equal(stripSearchPrefix('cloudflare'), 'cloudflare')
})

// The search reads the caller's network, so the guide that lists what a search
// reaches has to name it, or the feature is undiscoverable.
test('the guide says a bare word reaches the caller network', () => {
  const word = usageGuideForSearch().entries.find((entry) => entry.term === '<word>')
  assert.ok(word, 'the guide has no entry for a bare word')
  assert.ok(word.text.includes('network'), 'the guide does not name the caller network')
})
