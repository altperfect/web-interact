<template>
  <div class="modal-backdrop" @click="$emit('close')">
    <section class="telegram-modal response-modal" role="dialog" aria-modal="true" aria-labelledby="response-settings-title" @click.stop>
      <header class="modal-head response-head">
        <div>
          <p class="overline">Response settings</p>
          <h2 id="response-settings-title">{{ webhookName }}</h2>
        </div>
        <div class="response-switch" role="tablist" aria-label="Response protocol">
          <button
            v-for="option in panes"
            :key="option.value"
            class="response-switch-option"
            type="button"
            role="tab"
            :aria-selected="pane === option.value"
            :class="{ active: pane === option.value }"
            @click="$emit('switch-pane', option.value)"
          >
            {{ option.label }}
          </button>
        </div>
      </header>

      <form v-if="pane === 'http'" class="telegram-form response-form" @submit.prevent="$emit('save')">
        <div class="form-grid response-grid">
          <label class="field">
            <span>Status code</span>
            <input
              v-model.number="form.statusCode"
              type="number"
              min="100"
              max="599"
              required
            />
          </label>

          <label class="field">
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
            <button class="small-action icon-only" type="button" title="Add response header" @click="$emit('add-header')">
              <Plus :size="15" :stroke-width="1.8" aria-hidden="true" />
            </button>
          </div>

          <div
            v-for="header in form.headers"
            :key="header.id"
            class="response-header-row"
          >
            <label class="field">
              <span>Name</span>
              <input v-model.trim="header.name" type="text" autocomplete="off" placeholder="X-Webhook" />
            </label>
            <label class="field">
              <span>Value</span>
              <input v-model="header.value" type="text" autocomplete="off" placeholder="debug" />
            </label>
            <button class="small-action icon-only danger-action" type="button" title="Remove response header" @click="$emit('remove-header', header.id)">
              <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
          </div>
        </section>

        <label class="field">
          <span>Response body</span>
          <textarea
            v-model="form.body"
            rows="10"
            spellcheck="false"
          ></textarea>
        </label>

        <div class="modal-actions">
          <button class="small-action primary-action" type="submit" :disabled="saving">
            Save response
          </button>
        </div>
      </form>

      <form v-else class="telegram-form response-form" @submit.prevent="$emit('save')">
        <section class="response-headers">
          <div class="response-headers-head">
            <span>Answers</span>
            <button
              class="small-action icon-only"
              type="button"
              title="Add DNS answer"
              :disabled="dnsRows.length >= dnsLimit"
              @click="$emit('add-rule')"
            >
              <Plus :size="15" :stroke-width="1.8" aria-hidden="true" />
            </button>
          </div>

          <p v-if="dnsLoading" class="dns-note">Loading answers…</p>
          <p v-else-if="!dnsRows.length" class="dns-note">
            No answers yet. Every name under this channel resolves to the capture address.
          </p>

          <div v-for="row in dnsRows" :key="row.key" class="dns-rule">
            <div class="dns-rule-head">
              <label class="field">
                <span>Name</span>
                <input v-model.trim="row.name" type="text" autocomplete="off" placeholder="*" />
              </label>
              <label class="field">
                <span>Type</span>
                <select v-model="row.type" @change="onTypeChange(row)">
                  <option v-for="type in dnsTypes" :key="type" :value="type">{{ type }}</option>
                </select>
              </label>
              <label class="field">
                <span>TTL</span>
                <input v-model.number="row.ttl" type="number" min="0" :max="dnsTtlMax" />
              </label>
              <label class="field">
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
                title="Remove DNS answer"
                @click="$emit('remove-rule', row.key)"
              >
                <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
              </button>
            </div>

            <label class="field">
              <span>Values</span>
              <textarea
                v-model="row.values"
                rows="3"
                spellcheck="false"
                :placeholder="valuePlaceholder(row.type)"
              ></textarea>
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
import { Plus, Trash2 } from '@lucide/vue'
import { DNS_RESPONSE_STRATEGIES, DNS_RESPONSE_TYPES, DNS_TTL_MAX, strategyAllowed } from '../../utils/dnsResponses'

const panes = [
  { value: 'http', label: 'HTTP' },
  { value: 'dns', label: 'DNS' }
]

const placeholders = {
  A: '10.0.0.1',
  AAAA: '2001:db8::1',
  CNAME: 'target.example.com',
  TXT: 'text value',
  NS: 'ns1.example.com'
}

defineProps({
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

defineEmits(['close', 'save', 'add-header', 'remove-header', 'switch-pane', 'add-rule', 'remove-rule'])

// A type that cannot hold addresses drops a strategy it cannot honour, so the
// card never shows a choice the save would silently discard.
function onTypeChange(row) {
  if (!strategyAllowed(row.type, row.strategy)) row.strategy = 'all'
}

function valuePlaceholder(type) {
  return placeholders[type] || 'one value per line'
}
</script>
