<template>
  <ModalFrame
    title-id="delete-all-title"
    title="Delete all webhooks?"
    card-class="compact-modal"
    @close="close"
  >
    <p class="confirm-copy">
      {{ consequence }}
    </p>

    <div class="modal-actions">
      <button ref="cancelButton" class="small-action" type="button" :disabled="saving" @click="close">
        Cancel
      </button>
      <button class="small-action danger-solid" type="button" :disabled="saving" @click="$emit('confirm')">
        {{ saving ? 'Deleting…' : submitLabel }}
      </button>
    </div>
  </ModalFrame>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import ModalFrame from './ModalFrame.vue'

const props = defineProps({
  count: { type: Number, required: true },
  saving: { type: Boolean, default: false }
})

const emit = defineEmits(['close', 'confirm'])
const cancelButton = ref(null)

const consequence = computed(() =>
  props.count === 1
    ? 'This removes this webhook and every request it captured. It cannot be undone.'
    : `This removes all ${props.count} webhooks and every request they captured. It cannot be undone.`
)
const submitLabel = computed(() => (props.count === 1 ? 'Delete webhook' : `Delete ${props.count} webhooks`))

onMounted(() => cancelButton.value?.focus())

function close() {
  if (props.saving) return
  emit('close')
}
</script>
