<template>
  <div class="modal-backdrop" @click="$emit('close')">
    <section
      class="telegram-modal response-modal"
      :class="{ 'showing-help': helpOpen }"
      role="dialog"
      aria-modal="true"
      aria-labelledby="response-settings-title"
      @click.stop
    >
      <header class="modal-head response-head">
        <div>
          <p class="overline">Response settings</p>
          <h2 id="response-settings-title">{{ webhookName }}</h2>
        </div>
        <div class="response-head-tools">
          <button
            ref="helpToggle"
            class="usage-guide-toggle"
            type="button"
            aria-controls="response-usage"
            :aria-expanded="helpOpen"
            :title="helpOpen ? 'Return to the response fields.' : 'What each control in this card does.'"
            @click="toggleHelp"
          >
            {{ helpOpen ? 'Back' : 'Usage' }}
          </button>
          <div class="response-switch" role="tablist" aria-label="Response protocol">
            <button
              v-for="option in panes"
              :key="option.value"
              class="response-switch-option"
              type="button"
              role="tab"
              :aria-selected="pane === option.value"
              :class="{ active: pane === option.value }"
              :title="option.hint"
              @click="$emit('switch-pane', option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </div>
      </header>

      <UsageGuide
        v-if="helpOpen"
        id="response-usage"
        ref="helpPanel"
        :guide="guide"
        :title-id="helpTitleId"
      />

      <form v-if="pane === 'http'" class="telegram-form response-form" @submit.prevent="$emit('save')">
        <section class="response-rules">
          <div class="response-headers-head">
            <span>Rules</span>
            <button
              class="small-action icon-only"
              type="button"
              title="Add a rule. The first rule that matches answers the request."
              :disabled="form.rules.length >= RULE_LIMIT"
              @click="$emit('add-response-rule')"
            >
              <Plus :size="15" :stroke-width="1.8" aria-hidden="true" />
            </button>
          </div>

          <p v-if="!form.rules.length" class="dns-note">
            Every capture gets the reply below. Add a rule to answer a capture differently.
          </p>

          <div
            v-for="rule in form.rules"
            :key="rule.id"
            class="response-rule"
            :class="{ open: openRuleId === rule.id }"
          >
            <div class="response-rule-head">
              <button
                class="response-rule-toggle"
                type="button"
                :aria-expanded="openRuleId === rule.id"
                :aria-controls="ruleBodyId(rule.id)"
                :title="openRuleId === rule.id ? 'Collapse this rule.' : 'Open this rule to change what it matches or answers.'"
                @click="toggleRule(rule.id)"
              >
                <ChevronRight :size="15" :stroke-width="2" aria-hidden="true" />
                <span class="response-rule-summary">{{ ruleSummary(rule) }}</span>
              </button>
              <span class="response-rule-meta">{{ ruleMeta(rule) }}</span>
              <button
                class="small-action icon-only danger-action"
                type="button"
                title="Remove this rule. Saved rules are untouched until you save."
                @click="$emit('remove-response-rule', rule.id)"
              >
                <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
              </button>
            </div>

            <div v-if="openRuleId === rule.id" :id="ruleBodyId(rule.id)" class="response-rule-body">
              <div class="response-rule-match">
                <label class="field" title="The part of the capture this rule reads.">
                  <span>On</span>
                  <select v-model="rule.field">
                    <option v-for="field in RULE_FIELDS" :key="field.value" :value="field.value">{{ field.label }}</option>
                  </select>
                </label>
                <label v-if="rule.field === 'header'" class="field" title="Header name, matched without regard to case.">
                  <span>Name</span>
                  <input v-model.trim="rule.name" type="text" autocomplete="off" placeholder="User-Agent" />
                </label>
                <label class="field" title="How the value is compared. contains and equals ignore case, matches is a regular expression.">
                  <span>Condition</span>
                  <select v-model="rule.mode">
                    <option v-for="mode in RULE_MODES" :key="mode.value" :value="mode.value">{{ mode.label }}</option>
                  </select>
                </label>
                <label class="field rule-match-value" title="The text this rule looks for.">
                  <span>Value</span>
                  <input v-model="rule.value" type="text" autocomplete="off" :placeholder="matchPlaceholder(rule)" />
                </label>
                <label class="field rule-match-status" title="Status returned to the client when this rule answers.">
                  <span>Status</span>
                  <input v-model.number="rule.status" type="number" :min="RULE_STATUS_MIN" :max="RULE_STATUS_MAX" />
                </label>
              </div>

              <label class="field" title="Content-Type sent with this rule's body.">
                <span>Content-Type</span>
                <input v-model.trim="rule.type" type="text" autocomplete="off" placeholder="text/plain; charset=utf-8" />
              </label>

              <label
                v-if="isRedirectStatus(rule.status)"
                class="field"
                title="Where this rule sends the client. Required: a 3xx without a location is not an answer."
              >
                <span>Location</span>
                <input
                  v-model.trim="rule.location"
                  type="text"
                  required
                  autocomplete="off"
                  placeholder="https://example.com/next"
                />
              </label>

              <label class="field" title="Body returned to the client when this rule answers.">
                <span>Answer body</span>
                <textarea v-model="rule.body" rows="7" spellcheck="false"></textarea>
              </label>
            </div>
          </div>

          <p v-if="form.rules.length" class="dns-note">
            The first rule that matches answers the request. Nothing matches, and the fields below answer it.
          </p>
        </section>

        <hr class="response-divider" />

        <div class="form-grid response-grid">
          <label class="field" title="Status returned to the client instead of the capture acknowledgement.">
            <span>Status code</span>
            <input
              v-model.number="form.statusCode"
              type="number"
              min="100"
              max="599"
              required
            />
          </label>

          <label class="field" title="Content-Type sent with the response body.">
            <span>Content-Type</span>
            <input
              v-model.trim="form.contentType"
              type="text"
              required
              autocomplete="off"
              placeholder="text/plain; charset=utf-8"
            />
          </label>
        </div>

        <label v-if="isRedirect" class="field">
          <span>Location</span>
          <input
            v-model.trim="form.location"
            type="text"
            required
            autocomplete="off"
            placeholder="https://example.com/next"
          />
        </label>

        <section class="response-headers">
          <div class="response-headers-head">
            <span>Response headers</span>
            <button class="small-action icon-only" type="button" title="Add a header. Every header listed here replaces the default one in the reply." @click="$emit('add-header')">
              <Plus :size="15" :stroke-width="1.8" aria-hidden="true" />
            </button>
          </div>

          <div
            v-for="header in form.headers"
            :key="header.id"
            class="response-header-row"
          >
            <label class="field" title="Header name as the client receives it.">
              <span>Name</span>
              <input v-model.trim="header.name" type="text" autocomplete="off" placeholder="X-Webhook" />
            </label>
            <label class="field" title="Header value as the client receives it.">
              <span>Value</span>
              <input v-model="header.value" type="text" autocomplete="off" placeholder="debug" />
            </label>
            <button class="small-action icon-only danger-action" type="button" title="Remove this header from the reply." @click="$emit('remove-header', header.id)">
              <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
          </div>
        </section>

        <label class="field" title="Body returned to the client.">
          <span>Response body</span>
          <textarea
            v-model="form.body"
            rows="10"
            spellcheck="false"
          ></textarea>
        </label>

        <hr class="response-divider" />

        <div class="response-timing">
          <label class="field" title="How long to wait before replying. 0 replies at once.">
            <span>Delay before reply</span>
            <input v-model.number="form.delayValue" type="number" min="0" />
          </label>
          <label class="field" title="Unit the delay is written in.">
            <span>Unit</span>
            <select v-model="form.delayUnit">
              <option v-for="unit in DELAY_UNITS" :key="unit.value" :value="unit.value">{{ unit.label }}</option>
            </select>
          </label>
          <label class="field" title="Extra wait chosen at random up to this much, so a retry meets a different timing. 0 adds nothing.">
            <span>Jitter</span>
            <input v-model.number="form.jitterValue" type="number" min="0" />
          </label>
          <label class="field" title="Unit the jitter is written in.">
            <span>Unit</span>
            <select v-model="form.jitterUnit">
              <option v-for="unit in DELAY_UNITS" :key="unit.value" :value="unit.value">{{ unit.label }}</option>
            </select>
          </label>
        </div>

        <div class="modal-actions">
          <button class="small-action primary-action" type="submit" :disabled="saving">
            Save response
          </button>
        </div>
      </form>

      <form v-else class="telegram-form response-form" @submit.prevent="$emit('save')">
        <section class="response-headers">
          <p class="dns-note">Rules answer names under this channel. A name with no rule falls back to the capture address, which still records the query. Each rule covers one name and one record type.</p>
          <div class="response-headers-head">
            <span>Answers</span>
            <button
              class="small-action icon-only"
              type="button"
              title="Add an answer rule. Each rule answers one name and one record type for this channel."
              :disabled="dnsRows.length >= dnsLimit"
              @click="$emit('add-rule')"
            >
              <Plus :size="15" :stroke-width="1.8" aria-hidden="true" />
            </button>
          </div>

          <p v-if="dnsLoading" class="dns-note">Loading answers…</p>
          <p v-else-if="!dnsRows.length" class="dns-note">No answers are configured for this channel.</p>

          <div v-for="row in dnsRows" :key="row.key" class="dns-rule">
            <div class="dns-rule-head">
              <label class="field" title="Name this rule answers, relative to the channel. * matches every name that has no exact rule.">
                <span>Name</span>
                <input v-model.trim="row.name" type="text" autocomplete="off" placeholder="*" />
              </label>
              <label class="field" title="Record type. A and AAAA carry addresses, CNAME and NS carry names, TXT carries text.">
                <span>Type</span>
                <select v-model="row.type" @change="onTypeChange(row)">
                  <option v-for="type in dnsTypes" :key="type" :value="type">{{ type }}</option>
                </select>
              </label>
              <label class="field" title="Seconds a resolver may cache this answer. Default 60, maximum 86400.">
                <span>TTL</span>
                <input v-model.number="row.ttl" type="number" min="1" :max="dnsTtlMax" />
              </label>
              <label class="field" title="How the values are handed out: all of them, one after another, or alternating addresses for rebinding.">
                <span>Strategy</span>
                <select v-model="row.strategy">
                  <option
                    v-for="strategy in dnsStrategies"
                    :key="strategy.value"
                    :value="strategy.value"
                    :disabled="!strategyAllowed(row.type, strategy.value)"
                  >
                    {{ strategy.label }}
                  </option>
                </select>
              </label>
              <button
                class="small-action icon-only danger-action"
                type="button"
                title="Remove this answer rule from the channel. Saved rules are untouched until you save."
                @click="$emit('remove-rule', row.key)"
              >
                <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
              </button>
            </div>

            <label class="field" title="One value per line. Addresses for A and AAAA, hostnames for CNAME and NS, text for TXT.">
              <span>Values</span>
              <textarea
                v-model="row.values"
                rows="3"
                spellcheck="false"
                :placeholder="valuePlaceholder(row.type)"
              ></textarea>
              <small v-if="row.strategy === 'rebind'" class="field-note">
                The capture address answers first. These values follow on later lookups.
              </small>
            </label>
          </div>
        </section>

        <div class="modal-actions">
          <button class="small-action primary-action" type="submit" :disabled="saving">
            Save response
          </button>
        </div>
      </form>
    </section>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChevronRight, Plus, Trash2 } from '@lucide/vue'
import UsageGuide from './UsageGuide.vue'
import { DNS_RESPONSE_STRATEGIES, DNS_RESPONSE_TYPES, DNS_TTL_MAX, strategyAllowed } from '../../utils/dnsResponses'
import { responseGuide } from '../../utils/usageGuide'
import {
  DELAY_UNITS,
  RULE_FIELDS,
  RULE_LIMIT,
  RULE_MODES,
  RULE_STATUS_MAX,
  RULE_STATUS_MIN,
  isRedirectStatus,
  ruleMeta,
  ruleSummary
} from '../../utils/responseRules'

const panes = [
  {
    value: 'http',
    label: 'HTTP',
    hint: 'Answer the webhook over HTTP with a status, headers, and a body.'
  },
  {
    value: 'dns',
    label: 'DNS',
    hint: 'Answer names under this channel with A, AAAA, CNAME, NS, or TXT records.'
  }
]

const placeholders = {
  A: '10.0.0.1',
  AAAA: '2001:db8::1',
  CNAME: 'target.example.com',
  TXT: 'text value',
  NS: 'ns1.example.com'
}

const props = defineProps({
  webhookName: { type: String, default: '' },
  form: { type: Object, required: true },
  isRedirect: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  pane: { type: String, default: 'http' },
  dnsRows: { type: Array, default: () => [] },
  dnsLoading: { type: Boolean, default: false },
  dnsLimit: { type: Number, default: 20 },
  dnsTypes: { type: Array, default: () => DNS_RESPONSE_TYPES },
  dnsStrategies: { type: Array, default: () => DNS_RESPONSE_STRATEGIES },
  dnsTtlMax: { type: Number, default: DNS_TTL_MAX }
})

defineEmits([
  'close',
  'save',
  'add-header',
  'remove-header',
  'switch-pane',
  'add-rule',
  'remove-rule',
  'add-response-rule',
  'remove-response-rule'
])

// The guide is the visible form of what the hover titles only hint at: one
// entry per control, for whichever protocol the switch is showing.
const helpOpen = ref(false)
const helpPanel = ref(null)
const helpToggle = ref(null)
const helpTitleId = 'response-usage-title'
const guide = computed(() => responseGuide(props.pane))

function openHelp() {
  helpOpen.value = true
  nextTick(() => helpPanel.value?.focus())
}

// The toggle carries focus back, so a keyboard user who closes the guide is
// standing on the control that opened it rather than at the top of the card.
function closeHelp() {
  if (!helpOpen.value) return
  helpOpen.value = false
  nextTick(() => helpToggle.value?.focus())
}

function toggleHelp() {
  if (helpOpen.value) closeHelp()
  else openHelp()
}

// No outside-click dismissal: the guide replaces the body rather than floating
// over it, so there is no layer to click out of. A pointerdown handler here also
// closed the guide before the toggle's own click landed, which reopened it.
function onKeydown(event) {
  if (event.key === 'Escape' && helpOpen.value) closeHelp()
}

onMounted(() => {
  document.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})

// Switching protocol switches the guide, so no pane inherits the other's text.
watch(() => props.pane, closeHelp)

// One rule is open at a time: the list stays a list you can read, and the rule
// being written is the only thing that grew.
const openRuleId = ref(null)

function toggleRule(id) {
  openRuleId.value = openRuleId.value === id ? null : id
}

function ruleBodyId(id) {
  return `response-rule-body-${id}`
}

// A rule the operator just added opens itself, so a new rule is never a row
// that appears to have done nothing.
watch(
  () => props.form.rules?.length ?? 0,
  (length, previous) => {
    if (length === previous + 1) openRuleId.value = props.form.rules[length - 1]?.id ?? null
    else if (length === 0) openRuleId.value = null
  }
)

// Selecting another channel is a different set of rules, so nothing stays open
// across the change.
watch(() => props.webhookName, () => {
  openRuleId.value = null
})

const matchPlaceholders = {
  method: 'POST',
  path: '/admin',
  query: 'status=paid',
  body: 'paid',
  header: 'sqlmap'
}

function matchPlaceholder(rule) {
  if (rule.mode === 'regex') return '(?i)sqlmap|nikto'
  return matchPlaceholders[rule.field] || ''
}

// A type that cannot hold addresses drops a strategy it cannot honour, so the
// card never shows a choice the save would silently discard.
function onTypeChange(row) {
  if (!strategyAllowed(row.type, row.strategy)) row.strategy = 'all'
}

function valuePlaceholder(type) {
  return placeholders[type] || 'one value per line'
}
</script>
