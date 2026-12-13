<template>
  <div v-if="chain.length > 1" class="chain-block">
    <div class="section-label">Interaction chain</div>
    <p class="chain-sub">{{ chain.length }} events &middot; {{ chain[0].remoteIp }}</p>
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
