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
import { threadSegments } from '../../utils/chainThreads'

const props = defineProps({
  // One entry per chain: the ids of the rows it holds, oldest first.
  threads: { type: Array, default: () => [] },
  // The scrolling list the lines are drawn over, and the rows in it. The rows
  // are a dependency because hiding a protocol re-lays them without changing
  // the chains that remain.
  scroller: { type: Object, default: null },
  rows: { type: Array, default: () => [] }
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

  const hostTop = host.getBoundingClientRect().top
  const rows = []
  for (const row of scroller.querySelectorAll('[data-row-id]')) {
    const box = row.getBoundingClientRect()
    rows.push({ id: row.dataset.rowId, top: box.top - hostTop, bottom: box.bottom - hostTop })
  }
  segments.value = threadSegments(rows, props.threads)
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

// A changed chain, or a changed list, moves the rows the line follows. The list
// is a dependency in its own right: switching a protocol off keeps every chain
// that survives but re-lays every row, and a line measured against the old
// layout sits beside the rows it claims to join.
watch(
  [() => props.threads, () => props.rows, () => props.scroller],
  () => nextTick(draw)
)
</script>
