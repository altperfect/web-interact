// The rail draws one line per chain, from the chain's first row to its last.
//
// Where one visit ends and the next begins the two lines each reach the row on
// the other side of the gap, so their ends overlap and the seam is a dip in one
// thread rather than a hole between two. Stopping at their own rows instead left
// the 6px gap to the background, and a column of short chains (which is what
// hiding a protocol produces) read as a dashed line.

const seatOf = (rows) => new Map(rows.map((row, at) => [row.id, at]))

export function threadSegments(rows, chains) {
  const seat = seatOf(rows)
  const segments = []
  for (const ids of chains) {
    const seats = ids.map((id) => seat.get(id)).filter((at) => at !== undefined)
    if (seats.length < 2) continue
    const first = Math.min(...seats)
    const last = Math.max(...seats)
    const top = rows[first].top - reach(rows, first, -1)
    const bottom = rows[last].bottom + reach(rows, last, 1)
    segments.push({ key: rows[first].id, top, height: bottom - top })
  }
  return segments
}

// Half way into the gap on the way to the seat `step` away, so two neighbouring
// lines meet in the middle of it: the thread never leaves a strip of background
// between two chains, which is what makes a column of short chains look dashed.
function reach(rows, at, step) {
  const neighbour = rows[at + step]
  if (!neighbour) return 0
  const gap = step < 0 ? rows[at].top - neighbour.bottom : neighbour.top - rows[at].bottom
  return gap / 2
}
