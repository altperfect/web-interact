<script setup>
import { computed, ref } from 'vue'
import { locationLabel } from '../utils/clientInfo'

const props = defineProps({
  info: { type: Object, default: null }
})

const asnOpen = ref(false)
const location = computed(() => locationLabel(props.info))
</script>

<template>
  <div v-if="info" class="client-block">
    <div class="client-row">
      <span class="client-row-label">Location</span>
      <span class="client-location">
        <span v-if="info.flag" class="client-flag" :title="info.country">{{ info.flag }}</span>
        <span>{{ location }}</span>
      </span>
    </div>
    <div v-if="info.asn" class="client-row">
      <span class="client-row-label">ASN</span>
      <button
        class="client-asn"
        type="button"
        aria-haspopup="dialog"
        :aria-expanded="asnOpen"
        @click.stop="asnOpen = !asnOpen"
        @keydown.escape.prevent="asnOpen = false"
      >
        {{ info.asn }}
      </button>
    </div>
    <div v-if="asnOpen && info.asn" class="client-popover" role="dialog" @click.stop>
      <div class="client-popover-row">
        <span class="client-row-label">ASN</span>
        <span class="client-popover-value client-popover-mono">{{ info.asn }}</span>
      </div>
      <div v-if="info.company" class="client-popover-row">
        <span class="client-row-label">Company</span>
        <span class="client-popover-value">{{ info.company }}</span>
      </div>
    </div>
  </div>
</template>
