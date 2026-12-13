<template>
  <details v-if="chain.length > 1" class="data-disclosure chain-block">
    <summary>
      <span class="section-label body-section-label">Interaction chain</span>
      <span class="disclosure-actions">
        <span>{{ chain.length }} events</span>
        <ChevronDown class="disclosure-chevron" :size="15" :stroke-width="1.8" aria-hidden="true" />
      </span>
    </summary>
    <ol class="chain-rows">
      <li v-for="item in chain" :key="item.id">
        <button
          class="chain-row"
          type="button"
          :class="{ 'is-current': item.id === currentId }"
          :title="`Open ${label(item)}`"
          @click="$emit('select', item)"
        >
          <span class="chain-time">{{ formatTime(item.createdAt) }}</span>
          <span class="chain-proto">{{ item.protocol === 'dns' ? 'DNS' : 'HTTP' }}</span>
          <span class="chain-what">{{ label(item) }}</span>
        </button>
      </li>
    </ol>
  </details>
</template>

<script setup>
import { ChevronDown } from '@lucide/vue'
import { formatRequestPath, formatTime } from '../../utils/formatters'

const props = defineProps({
  chain: { type: Array, default: () => [] },
  currentId: { type: String, default: '' },
  slug: { type: String, default: '' }
})

defineEmits(['select'])

// The rail already knows how to name a row; the chain names it the same way so
// a row here and a row there are recognisably the same event.
function label(item) {
  if (item.protocol === 'dns') return `${item.method} ${item.payloadLabel || item.target}`
  return `${item.method} ${formatRequestPath(item, props.slug)}`
}
</script>
