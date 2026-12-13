<template>
  <div class="modal-backdrop" @click="$emit('close')">
    <section
      :class="['telegram-modal', cardClass]"
      role="dialog"
      aria-modal="true"
      :aria-labelledby="titleId"
      @click.stop
    >
      <header class="modal-head" :class="headClass">
        <div v-if="overline">
          <p class="overline">{{ overline }}</p>
          <h2 :id="titleId">{{ title }}</h2>
        </div>
        <!-- No overline means no wrapper either: `.modal-head > h2` drops the
             margin the overline exists to separate, so the shape has to match. -->
        <h2 v-else :id="titleId">{{ title }}</h2>
        <slot name="head-tools" />
      </header>

      <slot />
    </section>
  </div>
</template>

<script setup>
// The shell every modal in this folder shares: backdrop that closes on click,
// dialog section, and the titled head. The body and the actions stay with the
// modal, because the form that submits them has to wrap both.
defineProps({
  titleId: { type: String, required: true },
  title: { type: String, required: true },
  overline: { type: String, default: '' },
  headClass: { type: [String, Array, Object], default: '' },
  cardClass: { type: [String, Array, Object], default: '' }
})

defineEmits(['close'])
</script>
