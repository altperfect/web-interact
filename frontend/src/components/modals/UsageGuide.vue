<template>
  <aside
    :id="id"
    ref="panel"
    class="usage-guide"
    role="region"
    :aria-labelledby="guide.title ? titleId : undefined"
    :aria-label="guide.title ? undefined : 'Usage'"
    tabindex="-1"
  >
    <h3 v-if="guide.title" :id="titleId">{{ guide.title }}</h3>
    <p v-if="guide.intro" class="usage-guide-intro">{{ guide.intro }}</p>
    <dl class="usage-guide-list">
      <template v-for="entry in guide.entries" :key="entry.term">
        <dt>{{ entry.term }}</dt>
        <dd>{{ entry.text }}</dd>
      </template>
    </dl>
  </aside>
</template>

<script setup>
import { ref } from 'vue'

// One guide, shown by every card that explains itself: a term the operator
// types or clicks, and what the console does with it. A guide without a title
// or an intro is a plain list of terms, which is all a filter list needs.
defineProps({
  guide: { type: Object, required: true },
  id: { type: String, required: true },
  titleId: { type: String, required: true }
})

const panel = ref(null)

defineExpose({
  focus: () => panel.value?.focus()
})
</script>
