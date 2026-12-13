<template>
  <div class="modal-backdrop search-backdrop" @click="$emit('close')">
    <section
      class="search-modal"
      :class="{ 'showing-help': helpOpen }"
      role="dialog"
      aria-modal="true"
      aria-labelledby="request-search-title"
      @click.stop
    >
      <div class="search-box">
        <Search :size="19" :stroke-width="1.8" aria-hidden="true" />
        <input
          ref="inputEl"
          v-model="queryModel"
          type="search"
          autocomplete="off"
          placeholder="Search requests"
          aria-labelledby="request-search-title"
          @input="$emit('schedule-search')"
          @keydown.enter.prevent="$emit('open-first')"
          @keydown.esc.prevent="$emit('close')"
        />
        <button v-if="queryModel" class="search-clear-button" type="button" title="Clear search" @click="clearQuery">
          <X :size="16" :stroke-width="1.9" aria-hidden="true" />
        </button>
      </div>

      <div class="search-controls">
        <h2 id="request-search-title">Search</h2>
        <label class="toggle-field search-scope-toggle" :class="{ disabled: !selectedWebhook }">
          <input
            v-model="currentOnlyModel"
            type="checkbox"
            :disabled="!selectedWebhook"
            @change="$emit('schedule-search')"
          />
          <span>Current webhook</span>
        </label>
        <span v-if="loading" class="search-status">Searching</span>
        <button
          class="usage-guide-toggle"
          type="button"
          aria-controls="search-usage"
          :aria-expanded="helpOpen"
          :title="helpOpen ? 'Return to the search results.' : 'What each filter in this box does.'"
          @click="toggleHelp"
        >
          {{ helpOpen ? 'Back' : 'Usage' }}
        </button>
      </div>

      <template v-if="!helpOpen">
        <div class="filter-hints">
          <button
            v-for="hint in searchPrefixes"
            :key="hint"
            class="filter-hint"
            type="button"
            :title="`Narrow the search to ${hint.slice(0, -1)}`"
            @click="applyHint(hint)"
          >
            {{ hint }}
          </button>
        </div>

        <div class="search-results">
          <button
            v-for="{ result, row } in rows"
            :key="row.key"
            class="search-result"
            type="button"
            @click="$emit('open-result', result)"
          >
            <span class="search-result-method">{{ row.method }}</span>
            <span class="search-result-main">
              <span class="search-result-target">{{ row.target }}</span>
              <span class="search-result-meta">
                <span>{{ result.webhookName || result.webhookSlug }}</span>
                <span>{{ formatTime(row.time) }}</span>
                <span>{{ row.remoteIp }}</span>
                <span v-if="row.network">{{ row.network }}</span>
              </span>
            </span>
          </button>

          <div v-if="query.trim() && !loading && results.length === 0" class="search-empty">
            No matches
          </div>
        </div>
      </template>

      <UsageGuide v-else id="search-usage" :guide="searchGuide" title-id="search-usage-title" />
    </section>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { Search, X } from '@lucide/vue'
import UsageGuide from './UsageGuide.vue'
import { formatTime, searchResultRow } from '../../utils/formatters'
import { searchPrefixes, stripSearchPrefix, usageGuideForSearch } from '../../utils/usageGuide'

const props = defineProps({
  query: { type: String, default: '' },
  currentOnly: { type: Boolean, default: false },
  selectedWebhook: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  results: { type: Array, default: () => [] }
})

const emit = defineEmits([
  'update:query',
  'update:currentOnly',
  'close',
  'clear',
  'schedule-search',
  'open-first',
  'open-result'
])

const inputEl = ref(null)
const searchGuide = usageGuideForSearch()

// The guide takes the results area in place of them, the same way the response
// card shows its usage instead of its fields.
const helpOpen = ref(false)

// One row shape for both transports, so a DNS hit renders beside an HTTP one.
const rows = computed(() => props.results.map((result) => ({ result, row: searchResultRow(result) })))

const queryModel = computed({
  get: () => props.query,
  set: (value) => emit('update:query', value)
})

const currentOnlyModel = computed({
  get: () => props.currentOnly,
  set: (value) => emit('update:currentOnly', value)
})

onMounted(() => {
  void nextTick(() => {
    inputEl.value?.focus()
  })
})

// A chip narrows what is already typed rather than replacing it, so choosing a
// field after typing a word keeps the word. Nothing is searched until there is
// something after the prefix, because a prefix alone is not a question.
function applyHint(prefix) {
  const rest = stripSearchPrefix(props.query)
  emit('update:query', prefix + rest)
  if (rest) {
    emit('schedule-search')
  }
  void nextTick(() => {
    inputEl.value?.focus()
  })
}

function toggleHelp() {
  helpOpen.value = !helpOpen.value
  if (!helpOpen.value) {
    void nextTick(() => {
      inputEl.value?.focus()
    })
  }
}

function clearQuery() {
  emit('clear')
  void nextTick(() => {
    inputEl.value?.focus()
  })
}
</script>
