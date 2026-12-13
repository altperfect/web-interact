<template>
  <div ref="layer" class="chain-threads" :class="{ 'is-at-end': atEnd }" aria-hidden="true">
    <span
      v-for="segment in segments"
      :key="segment.key"
      class="chain-thread"
      :style="{ top: `${segment.top}px`, height: `${segment.height}px` }"
    ></span>
  </div>
</template>

<script setup>
// One line per chain, drawn once from where its rows actually are.
//
// The rows used to paint the thread themselves, each row its own piece with a
// negative gap at either end. That only holds if every row is the same height
// and the gap between rows never changes, and it lost the last piece at the
// edge of a scrolled list. Measuring the first and last row of a chain instead
// gives one line that cannot come apart, and the layer can fade the line at the
// bottom of the list without touching the rows.
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps({
  // One entry per chain: the ids of the rows it holds, oldest first.
  threads: { type: Array, default: () => [] },
  // The scrolling list the lines are drawn over.
  scroller: { type: Object, default: null }
})

const layer = ref(null)
const segments = ref([])
const atEnd = ref(true)

let frame = 0

// The line fades where the list continues past the visible edge, and stops
// fading once the last row is in view: there is nothing below it to fade into.
function syncEndState() {
  const scroller = props.scroller
  if (!scroller) return
  atEnd.value = scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 2
}

function draw() {
  frame = 0
  const scroller = props.scroller
  const host = layer.value
  if (!scroller || !host) return
  syncEndState()

  const rows = new Map()
  for (const row of scroller.querySelectorAll('[data-row-id]')) {
    rows.set(row.dataset.rowId, row)
  }

  const hostTop = host.getBoundingClientRect().top
  const next = []
  for (const ids of props.threads) {
    const first = rows.get(ids[0])
    const last = rows.get(ids[ids.length - 1])
    if (!first || !last) continue
    const a = first.getBoundingClientRect()
    const b = last.getBoundingClientRect()
    // The rail stacks newest first, so the chain's first row is the lower one.
    const top = Math.min(a.top, b.top)
    next.push({ key: ids[0], top: top - hostTop, height: Math.max(a.bottom, b.bottom) - top })
  }
  segments.value = next
}

// A scroll frame can paint many events; measuring every one of them is wasted
// work, so the events only ask for a frame.
function schedule() {
  if (frame) return
  frame = requestAnimationFrame(draw)
}

const onScroll = () => schedule()

let resizeObserver = null

onMounted(() => {
  const scroller = props.scroller
  if (scroller) {
    scroller.addEventListener('scroll', onScroll, { passive: true })
    if (typeof ResizeObserver === 'function') {
      resizeObserver = new ResizeObserver(schedule)
      resizeObserver.observe(scroller)
    }
  }
  // Rows change height when the font arrives, which a box observer does not see.
  document.fonts?.ready.then(schedule)
  nextTick(draw)
})

onBeforeUnmount(() => {
  props.scroller?.removeEventListener('scroll', onScroll)
  resizeObserver?.disconnect()
  if (frame) cancelAnimationFrame(frame)
})

// A changed chain, or a changed list, moves the rows the line follows.
watch(
  [() => props.threads, () => props.scroller],
  () => nextTick(draw)
)
</script>
