import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const srcDir = fileURLToPath(new URL('../', import.meta.url))
const css = readFileSync(new URL('../styles.css', import.meta.url), 'utf8')

function rootBlock() {
  const start = css.indexOf(':root {')
  return css.slice(start, css.indexOf('}', start))
}

function declarations(selector) {
  const block = new RegExp(`${selector}\\s*\\{([^}]*)\\}`).exec(css)
  return block ? block[1] : ''
}

function templateClassNames() {
  const files = readdirSync(srcDir, { recursive: true }).filter((name) => name.endsWith('.vue'))
  const texts = files.map((name) => readFileSync(`${srcDir}${name}`, 'utf8'))
  const tokens = texts.flatMap((text) =>
    [...text.matchAll(/class="([^"]*)"/g)].flatMap((attr) => attr[1].split(/\s+/)),
  )
  return new Set(tokens)
}

test('text selection is painted from a palette token, not the browser default', () => {
  const selection = declarations('::selection')
  assert.notEqual(selection, '', '::selection must be themed; the browser default paints it')
  const background = /background:\s*var\((--[\w-]+)\)/.exec(selection)
  assert.ok(background, `selection background must come from a palette token, got: ${selection.trim()}`)
  assert.match(rootBlock(), new RegExp(`${background[1]}:`), `${background[1]} must be defined in :root`)
})

test('the selection wash reuses the palette hue instead of repeating the colour', () => {
  const wash = /--selection-wash:\s*([^;]+);/.exec(rootBlock())
  assert.ok(wash, '--selection-wash must be declared in :root')
  const source = /var\((--[\w-]+)\)/.exec(wash[1])
  assert.ok(source, `the wash must derive from a palette token, got: ${wash[1].trim()}`)
  assert.match(rootBlock(), new RegExp(`${source[1]}:\\s*#[0-9a-fA-F]{6}`), `${source[1]} must hold the hue`)
})

test('unselectable chrome names classes that exist in the templates', () => {
  const rule = /([^{}]+)\{[^}]*user-select:\s*none[^}]*\}/.exec(css)
  assert.ok(rule, 'the chrome rule marking furniture unselectable must exist')
  const classes = rule[1]
    .split(',')
    .map((selector) => selector.trim())
    .filter((selector) => selector.startsWith('.'))
  assert.ok(classes.length > 0, 'the chrome rule must name the furniture classes')
  const present = templateClassNames()
  assert.ok(present.has('request-item'), 'the template scan must find the classes it checks against')
  for (const selector of classes) {
    assert.ok(present.has(selector.slice(1)), `${selector} is not used by any template — dead selector`)
  }
})
