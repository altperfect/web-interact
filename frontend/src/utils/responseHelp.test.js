import test from 'node:test'
import assert from 'node:assert/strict'

import { responseGuide } from './responseHelp.js'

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
