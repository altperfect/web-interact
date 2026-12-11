<template>
  <div class="modal-backdrop" @click="close">
    <section class="telegram-modal compact-modal" role="dialog" aria-modal="true" aria-labelledby="delete-all-title" @click.stop>
      <header class="modal-head">
        <h2 id="delete-all-title">Delete all webhooks?</h2>
      </header>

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
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'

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
