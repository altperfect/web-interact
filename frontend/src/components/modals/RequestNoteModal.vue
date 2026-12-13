<template>
  <ModalFrame
    title-id="request-note-title"
    title="Request note"
    overline="Request"
    card-class="compact-modal"
    @close="$emit('close')"
  >
    <form class="telegram-form" @submit.prevent="$emit('save')">
      <label class="field">
        <span>Note</span>
        <textarea
          v-model="noteModel"
          rows="5"
          :maxlength="maxSymbols"
        ></textarea>
        <small class="field-hint">{{ remaining }}/{{ maxSymbols }} symbols remaining</small>
      </label>

      <div class="modal-actions">
        <button class="small-action primary-action" type="submit" :disabled="saving">
          <span class="button-label">Save note</span>
        </button>
      </div>
    </form>
  </ModalFrame>
</template>

<script setup>
import { computed } from 'vue'
import { symbolCount } from '../../utils/formatters'
import ModalFrame from './ModalFrame.vue'

const props = defineProps({
  note: { type: String, default: '' },
  maxSymbols: { type: Number, required: true },
  saving: { type: Boolean, default: false }
})

const emit = defineEmits(['update:note', 'close', 'save'])

const noteModel = computed({
  get: () => props.note,
  set: (value) => emit('update:note', value)
})

const remaining = computed(() => Math.max(0, props.maxSymbols - symbolCount(props.note)))
</script>
