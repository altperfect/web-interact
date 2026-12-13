<template>
  <div v-if="chain.length > 1" class="chain-block">
    <div class="section-label">Interaction chain</div>
    <p class="chain-sub">{{ chain.length }} events &middot; {{ caller }}</p>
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
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { formatRequestPath, formatTime } from '../../utils/formatters'
import { callerAddress } from '../../utils/interactionChains'

const props = defineProps({
  chain: { type: Array, default: () => [] },
  currentId: { type: String, default: '' },
  slug: { type: String, default: '' }
})

defineEmits(['select'])

// A chain may open with a lookup from the caller's resolver, so the caller is
// the address behind the calls, not whatever the first row happens to show.
const caller = computed(() => callerAddress(props.chain))

// The rail already knows how to name a row; the chain names it the same way so
// a row here and a row there are recognisably the same event.
function label(item) {
  if (item.protocol === 'dns') return `${item.method} ${item.payloadLabel || item.target}`
  return `${item.method} ${formatRequestPath(item, props.slug)}`
}
</script>
