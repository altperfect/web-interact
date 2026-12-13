// A response rule is read as one sentence. The collapsed row and the fields it
// opens say the same thing in the same words, so a rule is never something you
// have to open to understand.
export const RULE_FIELDS = [
  { value: 'method', label: 'Method' },
  { value: 'path', label: 'Path' },
  { value: 'query', label: 'Query' },
  { value: 'body', label: 'Body' },
  { value: 'header', label: 'Header' }
]

export const RULE_MODES = [
  { value: 'contains', label: 'contains' },
  { value: 'equals', label: 'equals' },
  { value: 'regex', label: 'matches' }
]

export const RULE_STATUS_MIN = 100
export const RULE_STATUS_MAX = 599
export const RULE_LIMIT = 20
export const RESPONSE_DELAY_MAX = 30000

export const DELAY_UNITS = [
  { value: 'ms', label: 'ms', factor: 1 },
  { value: 's', label: 's', factor: 1000 }
]

const DEFAULT_TYPE = 'text/plain; charset=utf-8'

// A rule that answers 3xx is a redirect, and a redirect without an address is
// not an answer: the rule carries a Location, the same way the default reply
// does.
export function isRedirectStatus(status) {
  const code = Number(status)
  return code >= 300 && code <= 399
}

function fieldLabel(rule) {
  if (rule.field === 'header') return rule.name?.trim() || 'Header'
  return RULE_FIELDS.find((field) => field.value === rule.field)?.label || 'Match'
}

function modeLabel(rule) {
  return RULE_MODES.find((mode) => mode.value === rule.mode)?.label || 'matches'
}

// The sentence a collapsed row shows. An unfinished rule still reads as a
// sentence, with the missing value standing in for itself.
export function ruleSummary(rule) {
  const value = String(rule.value ?? '').trim()
  return `when ${fieldLabel(rule)} ${modeLabel(rule)} ${value || '…'}`
}

// The collapsed row says what the rule answers with at a glance, so the type
// loses the charset the editor still carries in full.
export function shortContentType(type) {
  const [first] = String(type ?? '').split(';')
  return first.trim() || 'text/plain'
}

export function ruleMeta(rule) {
  return `${Number(rule.status) || 200} · ${shortContentType(rule.type)}`
}

// A saved wait is milliseconds. The field shows it in the largest unit that
// divides it exactly, so 2000 reads back as 2 s and 500 as 500 ms.
export function splitDuration(ms) {
  const value = Number(ms) || 0
  if (value > 0 && value % 1000 === 0) return { value: value / 1000, unit: 's' }
  return { value, unit: 'ms' }
}

export function unitFactor(unit) {
  return DELAY_UNITS.find((entry) => entry.value === unit)?.factor ?? 1
}

// What the number field shows for a stored wait: the same duration, in the unit
// the operator is looking at.
export function durationIn(ms, unit) {
  return (Number(ms) || 0) / unitFactor(unit)
}

// What a number field and its unit mean in milliseconds. A field that cannot be
// read waits nothing rather than guessing.
export function joinDuration(value, unit) {
  const amount = Number(value)
  if (!Number.isFinite(amount) || amount < 0) return 0
  return Math.round(amount * unitFactor(unit))
}

export function newResponseRule() {
  return { field: 'path', name: '', mode: 'contains', value: '', status: 200, type: DEFAULT_TYPE, body: '', location: '' }
}

// A rule as the API hands it over.
export function responseRuleFromApi(rule) {
  return {
    field: RULE_FIELDS.some((field) => field.value === rule.field) ? rule.field : 'path',
    name: rule.name || '',
    mode: RULE_MODES.some((mode) => mode.value === rule.mode) ? rule.mode : 'contains',
    value: rule.value || '',
    status: Number(rule.status) || 200,
    type: rule.contentType || DEFAULT_TYPE,
    body: rule.body || '',
    location: rule.location || ''
  }
}

// A rule as the API takes it back.
export function responseRuleToApi(rule) {
  return {
    field: rule.field,
    name: rule.field === 'header' ? rule.name.trim() : '',
    mode: rule.mode,
    value: rule.value,
    status: Number(rule.status) || 200,
    contentType: rule.type,
    body: rule.body,
    location: isRedirectStatus(rule.status) ? String(rule.location ?? '').trim() : ''
  }
}

// A rule with no match value matches nothing, so it is a row the operator left
// blank rather than a rule they wrote.
export function isBlankRule(rule) {
  return !String(rule.value ?? '').trim()
}
