<template>
  <ModalFrame
    title-id="rename-webhook-title"
    title="Rename webhook"
    overline="Webhook"
    card-class="compact-modal"
    @close="$emit('close')"
  >
    <form class="telegram-form" @submit.prevent="$emit('save')">
      <label class="field">
        <span>Name</span>
        <input
          v-model="nameModel"
          type="text"
          autocomplete="off"
          required
          :maxlength="maxSymbols"
        />
      </label>

      <div class="modal-actions">
        <button class="small-action" type="button" :disabled="saving" @click="revertName">
          Revert
        </button>
        <button class="small-action primary-action" type="submit" :disabled="saving">
          Save changes
        </button>
      </div>
    </form>
  </ModalFrame>
</template>

<script setup>
import { computed } from 'vue'
import ModalFrame from './ModalFrame.vue'

const props = defineProps({
  name: { type: String, default: '' },
  initialName: { type: String, default: '' },
  maxSymbols: { type: Number, required: true },
  saving: { type: Boolean, default: false }
})

const emit = defineEmits(['update:name', 'close', 'save'])

const nameModel = computed({
  get: () => props.name,
  set: (value) => emit('update:name', value)
})

function revertName() {
  emit('update:name', props.initialName)
}
</script>
